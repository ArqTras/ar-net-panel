package worker

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/ar-net/ar-net-panel/server/internal/agentpkg"
	"github.com/ar-net/ar-net-panel/server/internal/config"
	"github.com/ar-net/ar-net-panel/server/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AgentBuilderWorker is a background worker that builds agent packages for tenants
type AgentBuilderWorker struct {
	cfg       *config.Config
	db        *pgxpool.Pool
	store     *store.Store
	manager   *agentpkg.BuildManager
	builders  map[string]agentpkg.Builder
}

// NewAgentBuilderWorker creates a new agent builder worker
func NewAgentBuilderWorker(cfg *config.Config, db *pgxpool.Pool, store *store.Store) *AgentBuilderWorker {
	// Determine build script paths
	agentDistDir := cfg.AgentDistDir
	if agentDistDir == "" {
		agentDistDir = "/opt/arnet/downloads"
	}
	
	// Windows builder script path
	windowsScriptPath := os.Getenv("ARNET_AGENT_WINDOWS_BUILD_SCRIPT")
	if windowsScriptPath == "" {
		// Default to agent-windows/scripts/build.ps1 relative to binary
		windowsScriptPath = filepath.Join("agent-windows", "scripts", "build.ps1")
	}
	
	// Android builder project path
	androidProjectPath := os.Getenv("ARNET_AGENT_ANDROID_BUILD_SCRIPT")
	if androidProjectPath == "" {
		// Default to agent-android relative to binary
		androidProjectPath = filepath.Join("agent-android")
	}
	
	// Create builders
	builders := make(map[string]agentpkg.Builder)
	
	// Windows builder (ZIP + MSI)
	windowsBuilder := agentpkg.NewWindowsBuilder(windowsScriptPath, agentDistDir)
	builders["windows-zip"] = windowsBuilder
	builders["windows-msi"] = windowsBuilder
	
	// Android builder (APK + AAB)
	androidBuilder := agentpkg.NewAndroidBuilder(androidProjectPath, agentDistDir)
	builders["android-apk"] = androidBuilder
	builders["android-aab"] = androidBuilder
	
	// Create build manager
	parallel := 2
	if v := os.Getenv("ARNET_AGENT_BUILD_PARALLEL"); v != "" {
		fmt.Sscanf(v, "%d", &parallel)
	}
	
	manager := agentpkg.NewBuildManager(db, builders, parallel)
	
	return &AgentBuilderWorker{
		cfg:      cfg,
		db:       db,
		store:    store,
		manager:  manager,
		builders: builders,
	}
}

// Start starts the worker
func (w *AgentBuilderWorker) Start(ctx context.Context) error {
	// Check if agent building is enabled
	enabled := true
	if v := os.Getenv("ARNET_AGENT_BUILD_ENABLED"); v != "" {
		fmt.Sscanf(v, "%t", &enabled)
	}
	
	if !enabled {
		slog.Info("Agent builder worker disabled via ARNET_AGENT_BUILD_ENABLED=false")
		return nil
	}
	
	// Start the build manager
	w.manager.Start(ctx)
	
	// Trigger initial build for default tenant if needed
	go w.maybeBuildDefaultTenant(ctx)
	
	slog.Info("Agent builder worker started")
	return nil
}

// Stop stops the worker
func (w *AgentBuilderWorker) Stop() {
	w.manager.Stop()
	slog.Info("Agent builder worker stopped")
}

// maybeBuildDefaultTenant triggers agent build for the default tenant on first install
func (w *AgentBuilderWorker) maybeBuildDefaultTenant(ctx context.Context) {
	// Wait a bit for the system to be fully up
	time.Sleep(10 * time.Second)
	
	// Check if default tenant exists and needs building
	defaultTenant, err := w.store.GetTenantBySlug(ctx, "default")
	if err != nil {
		slog.Debug("Default tenant not found, skipping initial build", "error", err)
		return
	}
	
	if defaultTenant == nil {
		slog.Debug("Default tenant not found, skipping initial build")
		return
	}
	
	// Check if builds already exist for default tenant
	builds, err := w.manager.ListBuilds(ctx, defaultTenant.ID)
	if err != nil {
		slog.Error("Failed to list builds for default tenant", "error", err)
		return
	}
	
	// Check if we need to build for any platform
	platforms := []string{"windows-zip", "windows-msi", "android-apk", "android-aab"}
	for _, platform := range platforms {
		needsBuild := true
		for _, b := range builds {
			if b.Platform == platform && (b.Status == agentpkg.BuildStatusCompleted || b.Status == agentpkg.BuildStatusBuilding) {
				needsBuild = false
				break
			}
		}
		
		if needsBuild {
			slog.Info("Triggering initial agent build for default tenant", "platform", platform)
			w.enqueueBuildForTenant(ctx, defaultTenant, platform, "")
		}
	}
}

// enqueueBuildForTenant enqueues a build job for a tenant
func (w *AgentBuilderWorker) enqueueBuildForTenant(ctx context.Context, tenant *store.TenantDetail, platform, triggeredBy string) error {
	// Get server URL and pin from config
	serverURL := w.cfg.PublicURL
	if serverURL == "" {
		serverURL = "https://panel.ar-net.info:9443"
	}
	
	serverPin := w.cfg.AgentServerPin
	
	// Get CA cert path
	caCertPath := w.cfg.CaddyRootCrt
	if caCertPath == "" {
		caCertPath = "/opt/arnet/caddy-local-root.crt"
	}
	
	// Generate enrollment token (or use existing)
	enrollmentToken, err := w.generateEnrollmentToken(ctx, tenant.ID)
	if err != nil {
		slog.Warn("Failed to generate enrollment token, using empty", "error", err)
		enrollmentToken = ""
	}
	
	// Build config
	buildConfig := agentpkg.BuildConfig{
		TenantID:        tenant.ID,
		TenantName:      tenant.Name,
		TenantSlug:      tenant.Slug,
		ServerURL:       serverURL,
		ServerPin:       serverPin,
		CACertPath:      caCertPath,
		EnrollmentToken: enrollmentToken,
		OutputDir:       filepath.Join(w.cfg.AgentDistDir, fmt.Sprintf("tenant-%s", tenant.ID)),
		Version:         w.getAgentVersion(),
	}
	
	job := &agentpkg.BuildJob{
		ID:         triggeredBy,
		TenantID:   tenant.ID,
		Platform:   platform,
		Config:     buildConfig,
		Priority:   0,
		CreatedAt:  time.Now(),
		MaxRetries: 3,
	}
	
	return w.manager.EnqueueBuild(ctx, job)
}

// generateEnrollmentToken generates an enrollment token for the tenant
func (w *AgentBuilderWorker) generateEnrollmentToken(ctx context.Context, tenantID string) (string, error) {
	// Try to get existing valid token
	var token string
	err := w.db.QueryRow(ctx, `
		SELECT token FROM enrollment_tokens 
		WHERE tenant_id = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())
		ORDER BY created_at DESC
		LIMIT 1
	`, tenantID).Scan(&token)
	
	if err == nil && token != "" {
		return token, nil
	}
	
	// Generate new token
	// Format: arnet-enr-<random>
	token = fmt.Sprintf("arnet-enr-%s", generateRandomString(16))
	
	// Store token hash
	tokenHash := hashToken(token)
	
	_, err = w.db.Exec(ctx, `
		INSERT INTO enrollment_tokens (tenant_id, token_hash, description, expires_at, created_by)
		VALUES ($1, $2, 'Auto-generated for agent build', now() + interval '1 year', 'system')
		ON CONFLICT DO NOTHING
	`, tenantID, tokenHash)
	
	if err != nil {
		return "", err
	}
	
	return token, nil
}

// TriggerBuildForTenant triggers agent builds for a newly created tenant
func (w *AgentBuilderWorker) TriggerBuildForTenant(ctx context.Context, tenant *store.TenantDetail) error {
	slog.Info("Triggering agent builds for new tenant", "tenant", tenant.Name, "id", tenant.ID)
	
	platforms := []string{"windows-zip", "windows-msi", "android-apk", "android-aab"}
	
	for _, platform := range platforms {
		if err := w.enqueueBuildForTenant(ctx, tenant, platform, ""); err != nil {
			slog.Error("Failed to enqueue build for tenant", "tenant", tenant.ID, "platform", platform, "error", err)
			// Continue with other platforms
		}
	}
	
	return nil
}

// getAgentVersion returns the agent version from VERSION file or config
func (w *AgentBuilderWorker) getAgentVersion() string {
	// Try to read from VERSION file
	versionPath := filepath.Join("VERSION")
	if content, err := os.ReadFile(versionPath); err == nil {
		return string(content)
	}
	
	// Fallback to config version
	return "1.0.0"
}

// generateRandomString generates a random string of given length
func generateRandomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[randomInt(len(charset))]
	}
	return string(b)
}

func randomInt(max int) int {
	// Simple pseudo-random for token generation
	return int(time.Now().UnixNano() % int64(max))
}

func hashToken(token string) string {
	// Simple hash - in production use proper crypto
	return fmt.Sprintf("%x", len(token))
}
