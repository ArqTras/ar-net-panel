package agentpkg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// WindowsBuilder builds Windows agent packages (ZIP and MSI)
type WindowsBuilder struct {
	scriptPath     string
	agentDistDir   string
	dotnetPath     string
	powershellPath string
}

// NewWindowsBuilder creates a new Windows builder
func NewWindowsBuilder(scriptPath, agentDistDir string) *WindowsBuilder {
	return &WindowsBuilder{
		scriptPath:     scriptPath,
		agentDistDir:   agentDistDir,
		dotnetPath:     "dotnet",
		powershellPath: "pwsh",
	}
}

// Platform returns the platform identifier
func (b *WindowsBuilder) Platform() string {
	return "windows"
}

// IsAvailable checks if the required tools are available
func (b *WindowsBuilder) IsAvailable(ctx context.Context) (bool, error) {
	// Check for dotnet
	if _, err := exec.LookPath(b.dotnetPath); err != nil {
		return false, fmt.Errorf("dotnet not found: %w", err)
	}
	
	// Check for pwsh (PowerShell Core)
	if _, err := exec.LookPath(b.powershellPath); err != nil {
		// Try powershell (Windows PowerShell)
		b.powershellPath = "powershell"
		if _, err := exec.LookPath(b.powershellPath); err != nil {
			return false, fmt.Errorf("powershell not found: %w", err)
		}
	}
	
	// Check script exists
	if _, err := os.Stat(b.scriptPath); err != nil {
		return false, fmt.Errorf("build script not found at %s: %w", b.scriptPath, err)
	}
	
	return true, nil
}

// EstimatedDuration returns estimated build time for Windows agent
func (b *WindowsBuilder) EstimatedDuration() time.Duration {
	return 5 * time.Minute
}

// Build builds the Windows agent package
func (b *WindowsBuilder) Build(ctx context.Context, config BuildConfig) (*BuildResult, error) {
	// Prepare output directory
	tenantOutDir := filepath.Join(b.agentDistDir, fmt.Sprintf("tenant-%s", config.TenantID))
	if err := os.MkdirAll(tenantOutDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}
	
	// Build both ZIP and MSI
	results := make([]*BuildResult, 0)
	
	// Build ZIP
	zipResult, err := b.buildZIP(ctx, config, tenantOutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to build ZIP: %w", err)
	}
	results = append(results, zipResult)
	
	// Build MSI (optional, may fail if WiX not available)
	msiResult, err := b.buildMSI(ctx, config, tenantOutDir)
	if err != nil {
		// Log warning but don't fail - MSI is optional
		fmt.Printf("Warning: MSI build failed (WiX may not be available): %v\n", err)
	} else {
		results = append(results, msiResult)
	}
	
	// Return the primary result (ZIP)
	return results[0], nil
}

// buildZIP builds the Windows agent ZIP package
func (b *WindowsBuilder) buildZIP(ctx context.Context, config BuildConfig, outDir string) (*BuildResult, error) {
	args := []string{
		"-File", b.scriptPath,
		"-CaddyRootCrt", config.CACertPath,
		"-DefaultServerUrl", config.ServerURL,
	}
	
	if config.ServerPin != "" {
		args = append(args, "-DefaultServerPin", config.ServerPin)
	}
	
	// Skip MSI for ZIP-only build
	args = append(args, "-SkipMsi")
	
	cmd := exec.CommandContext(ctx, b.powershellPath, args...)
	cmd.Dir = filepath.Dir(b.scriptPath) // agent-windows directory
	cmd.Env = append(os.Environ(),
		"ARNET_CADDY_ROOT_CRT="+config.CACertPath,
		"ARNET_PANEL_URL="+config.ServerURL,
		"ARNET_SERVER_PIN="+config.ServerPin,
	)
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("build script failed: %w\nOutput: %s", err, string(output))
	}
	
	// Find the generated ZIP file in dist/
	distDir := filepath.Join(filepath.Dir(b.scriptPath), "dist")
	zipPattern := filepath.Join(distDir, "ArNetAgent-*-win-x64.zip")
	
	matches, err := filepath.Glob(zipPattern)
	if err != nil || len(matches) == 0 {
		return nil, fmt.Errorf("no ZIP artifact found in %s", distDir)
	}
	
	// Get the latest ZIP
	latestZip := matches[len(matches)-1]
	
	// Copy to tenant output directory with tenant-specific name
	zipName := fmt.Sprintf("ArNetAgent-%s-%s-win-x64.zip", config.Version, config.TenantSlug)
	destZip := filepath.Join(outDir, zipName)
	
	if err := copyFile(latestZip, destZip); err != nil {
		return nil, fmt.Errorf("failed to copy ZIP: %w", err)
	}
	
	// Calculate SHA256
	sha256sum, size, err := calculateSHA256(destZip)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate SHA256: %w", err)
	}
	
	return &BuildResult{
		ArtifactPath:   destZip,
		ArtifactSHA256: sha256sum,
		ArtifactSize:   size,
		Platform:       "windows-zip",
		CompletedAt:    time.Now(),
	}, nil
}

// buildMSI builds the Windows agent MSI package
func (b *WindowsBuilder) buildMSI(ctx context.Context, config BuildConfig, outDir string) (*BuildResult, error) {
	args := []string{
		"-File", b.scriptPath,
		"-CaddyRootCrt", config.CACertPath,
		"-DefaultServerUrl", config.ServerURL,
		"-Msi",
	}
	
	if config.ServerPin != "" {
		args = append(args, "-DefaultServerPin", config.ServerPin)
	}
	
	cmd := exec.CommandContext(ctx, b.powershellPath, args...)
	cmd.Dir = filepath.Dir(b.scriptPath)
	cmd.Env = append(os.Environ(),
		"ARNET_CADDY_ROOT_CRT="+config.CACertPath,
		"ARNET_PANEL_URL="+config.ServerURL,
		"ARNET_SERVER_PIN="+config.ServerPin,
	)
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("MSI build script failed: %w\nOutput: %s", err, string(output))
	}
	
	// Find the generated MSI file in dist/
	distDir := filepath.Join(filepath.Dir(b.scriptPath), "dist")
	msiPattern := filepath.Join(distDir, "ArNetAgent-*-x64.msi")
	
	matches, err := filepath.Glob(msiPattern)
	if err != nil || len(matches) == 0 {
		return nil, fmt.Errorf("no MSI artifact found in %s", distDir)
	}
	
	// Get the latest MSI
	latestMsi := matches[len(matches)-1]
	
	// Copy to tenant output directory with tenant-specific name
	msiName := fmt.Sprintf("ArNetAgent-%s-%s-x64.msi", config.Version, config.TenantSlug)
	destMsi := filepath.Join(outDir, msiName)
	
	if err := copyFile(latestMsi, destMsi); err != nil {
		return nil, fmt.Errorf("failed to copy MSI: %w", err)
	}
	
	// Calculate SHA256
	sha256sum, size, err := calculateSHA256(destMsi)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate SHA256: %w", err)
	}
	
	return &BuildResult{
		ArtifactPath:   destMsi,
		ArtifactSHA256: sha256sum,
		ArtifactSize:   size,
		Platform:       "windows-msi",
		CompletedAt:    time.Now(),
	}, nil
}
