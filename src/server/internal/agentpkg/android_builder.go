package agentpkg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// AndroidBuilder builds Android agent packages (APK and AAB)
type AndroidBuilder struct {
	projectPath    string
	agentDistDir   string
	gradlePath     string
	javaHome       string
	androidHome    string
}

// NewAndroidBuilder creates a new Android builder
func NewAndroidBuilder(projectPath, agentDistDir string) *AndroidBuilder {
	return &AndroidBuilder{
		projectPath:  projectPath,
		agentDistDir: agentDistDir,
		gradlePath:   "./gradlew",
	}
}

// Platform returns the platform identifier
func (b *AndroidBuilder) Platform() string {
	return "android"
}

// IsAvailable checks if the required tools are available
func (b *AndroidBuilder) IsAvailable(ctx context.Context) (bool, error) {
	// Check for gradle wrapper
	gradleWrapper := filepath.Join(b.projectPath, b.gradlePath)
	if _, err := os.Stat(gradleWrapper); err != nil {
		// Try system gradle
		if _, err := exec.LookPath("gradle"); err != nil {
			return false, fmt.Errorf("gradle not found: %w", err)
		}
		b.gradlePath = "gradle"
	}
	
	// Check for Java
	if _, err := exec.LookPath("java"); err != nil {
		return false, fmt.Errorf("java not found: %w", err)
	}
	
	// Check Android SDK (optional, may use Docker)
	if androidHome := os.Getenv("ANDROID_HOME"); androidHome == "" {
		// Not strictly required if using Docker
		fmt.Println("Warning: ANDROID_HOME not set, will use Docker if available")
	} else {
		b.androidHome = androidHome
	}
	
	return true, nil
}

// EstimatedDuration returns estimated build time for Android agent
func (b *AndroidBuilder) EstimatedDuration() time.Duration {
	return 10 * time.Minute
}

// Build builds the Android agent packages (APK and AAB)
func (b *AndroidBuilder) Build(ctx context.Context, config BuildConfig) (*BuildResult, error) {
	// Prepare output directory
	tenantOutDir := filepath.Join(b.agentDistDir, fmt.Sprintf("tenant-%s", config.TenantID))
	if err := os.MkdirAll(tenantOutDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}
	
	// Generate tenant-specific configuration files
	if err := b.generateTenantConfig(config); err != nil {
		return nil, fmt.Errorf("failed to generate tenant config: %w", err)
	}
	
	results := make([]*BuildResult, 0)
	
	// Build APK
	apkResult, err := b.buildAPK(ctx, config, tenantOutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to build APK: %w", err)
	}
	results = append(results, apkResult)
	
	// Build AAB (Android App Bundle)
	aabResult, err := b.buildAAB(ctx, config, tenantOutDir)
	if err != nil {
		// Log warning but don't fail - AAB is optional
		fmt.Printf("Warning: AAB build failed: %v\n", err)
	} else {
		results = append(results, aabResult)
	}
	
	// Return the primary result (APK)
	return results[0], nil
}

// generateTenantConfig generates tenant-specific configuration files for the Android build
func (b *AndroidBuilder) generateTenantConfig(config BuildConfig) error {
	// Create tenant-specific gradle properties
	gradleProps := filepath.Join(b.projectPath, "tenant-build.properties")
	
	content := fmt.Sprintf(`# Tenant-specific build configuration (auto-generated)
tenant.id=%s
tenant.name=%s
tenant.slug=%s
tenant.server.url=%s
tenant.server.pin=%s
tenant.enrollment.token=%s
tenant.version=%s
`, config.TenantID, config.TenantName, config.TenantSlug, config.ServerURL, config.ServerPin, config.EnrollmentToken, config.Version)
	
	if err := os.WriteFile(gradleProps, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write tenant-build.properties: %w", err)
	}
	
	// Copy CA certificate to the project if provided
	if config.CACertPath != "" {
		destCert := filepath.Join(b.projectPath, "app", "src", "main", "res", "raw", "server_ca.crt")
		if err := copyFile(config.CACertPath, destCert); err != nil {
			return fmt.Errorf("failed to copy CA certificate: %w", err)
		}
	}
	
	// Apply branding if available
	if config.Branding.LogoPath != "" {
		// Copy logo to mipmap directories
		for _, density := range []string{"mdpi", "hdpi", "xhdpi", "xxhdpi", "xxxhdpi"} {
			destDir := filepath.Join(b.projectPath, "app", "src", "main", "res", fmt.Sprintf("mipmap-%s", density))
			if err := os.MkdirAll(destDir, 0755); err != nil {
				continue
			}
			destLogo := filepath.Join(destDir, "ic_launcher.png")
			if err := copyFile(config.Branding.LogoPath, destLogo); err != nil {
				fmt.Printf("Warning: failed to copy logo to %s: %v\n", destDir, err)
			}
		}
	}
	
	// Generate colors.xml if branding colors provided
	if config.Branding.PrimaryColor != "" || config.Branding.AccentColor != "" {
		colorsXML := filepath.Join(b.projectPath, "app", "src", "main", "res", "values", "tenant_colors.xml")
		colorContent := `<?xml version="1.0" encoding="utf-8"?>
<resources>`
		if config.Branding.PrimaryColor != "" {
			colorContent += fmt.Sprintf("\n    <color name=\"tenant_primary\">%s</color>", config.Branding.PrimaryColor)
		}
		if config.Branding.AccentColor != "" {
			colorContent += fmt.Sprintf("\n    <color name=\"tenant_accent\">%s</color>", config.Branding.AccentColor)
		}
		colorContent += "\n</resources>"
		
		if err := os.WriteFile(colorsXML, []byte(colorContent), 0644); err != nil {
			return fmt.Errorf("failed to write tenant_colors.xml: %w", err)
		}
	}
	
	return nil
}

// buildAPK builds the Android APK
func (b *AndroidBuilder) buildAPK(ctx context.Context, config BuildConfig, outDir string) (*BuildResult, error) {
	args := []string{"assembleRelease", "-PtenantBuild=true"}
	
	cmd := exec.CommandContext(ctx, b.gradlePath, args...)
	cmd.Dir = b.projectPath
	
	if b.javaHome != "" {
		cmd.Env = append(os.Environ(), "JAVA_HOME="+b.javaHome)
	}
	if b.androidHome != "" {
		cmd.Env = append(cmd.Env, "ANDROID_HOME="+b.androidHome)
	}
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("gradle build failed: %w\nOutput: %s", err, string(output))
	}
	
	// Find the generated APK
	apkPattern := filepath.Join(b.projectPath, "app", "build", "outputs", "apk", "release", "*.apk")
	matches, err := filepath.Glob(apkPattern)
	if err != nil || len(matches) == 0 {
		return nil, fmt.Errorf("no APK artifact found")
	}
	
	// Get the latest APK (usually app-release.apk)
	var latestApk string
	for _, m := range matches {
		if strings.Contains(m, "release") && !strings.Contains(m, "unsigned") {
			latestApk = m
			break
		}
	}
	if latestApk == "" && len(matches) > 0 {
		latestApk = matches[0]
	}
	
	// Copy to tenant output directory with tenant-specific name
	apkName := fmt.Sprintf("ArNetAgent-%s-%s.apk", config.Version, config.TenantSlug)
	destApk := filepath.Join(outDir, apkName)
	
	if err := copyFile(latestApk, destApk); err != nil {
		return nil, fmt.Errorf("failed to copy APK: %w", err)
	}
	
	// Calculate SHA256
	sha256sum, size, err := calculateSHA256(destApk)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate SHA256: %w", err)
	}
	
	return &BuildResult{
		ArtifactPath:   destApk,
		ArtifactSHA256: sha256sum,
		ArtifactSize:   size,
		Platform:       "android-apk",
		CompletedAt:    time.Now(),
	}, nil
}

// buildAAB builds the Android App Bundle
func (b *AndroidBuilder) buildAAB(ctx context.Context, config BuildConfig, outDir string) (*BuildResult, error) {
	args := []string{"bundleRelease", "-PtenantBuild=true"}
	
	cmd := exec.CommandContext(ctx, b.gradlePath, args...)
	cmd.Dir = b.projectPath
	
	if b.javaHome != "" {
		cmd.Env = append(os.Environ(), "JAVA_HOME="+b.javaHome)
	}
	if b.androidHome != "" {
		cmd.Env = append(cmd.Env, "ANDROID_HOME="+b.androidHome)
	}
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("gradle bundle failed: %w\nOutput: %s", err, string(output))
	}
	
	// Find the generated AAB
	aabPattern := filepath.Join(b.projectPath, "app", "build", "outputs", "bundle", "release", "*.aab")
	matches, err := filepath.Glob(aabPattern)
	if err != nil || len(matches) == 0 {
		return nil, fmt.Errorf("no AAB artifact found")
	}
	
	latestAab := matches[0]
	
	// Copy to tenant output directory with tenant-specific name
	aabName := fmt.Sprintf("ArNetAgent-%s-%s.aab", config.Version, config.TenantSlug)
	destAab := filepath.Join(outDir, aabName)
	
	if err := copyFile(latestAab, destAab); err != nil {
		return nil, fmt.Errorf("failed to copy AAB: %w", err)
	}
	
	// Calculate SHA256
	sha256sum, size, err := calculateSHA256(destAab)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate SHA256: %w", err)
	}
	
	return &BuildResult{
		ArtifactPath:   destAab,
		ArtifactSHA256: sha256sum,
		ArtifactSize:   size,
		Platform:       "android-aab",
		CompletedAt:    time.Now(),
	}, nil
}
