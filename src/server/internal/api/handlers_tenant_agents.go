package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ar-net/ar-net-panel/server/internal/agentpkg"
	"github.com/ar-net/ar-net-panel/server/internal/store"
)

// ErrBuildNotFound is returned when a build record is not found
var ErrBuildNotFound = errors.New("build not found")

// AgentBuildTriggerRequest represents the request to trigger an agent build
type AgentBuildTriggerRequest struct {
	Platform  string `json:"platform"`            // windows-zip, windows-msi, android-apk, android-aab, all
	TOTPCode  string `json:"totp_code,omitempty"` // For admin actions requiring re-auth
}

// AgentBuildTriggerResponse represents the response after triggering a build
type AgentBuildTriggerResponse struct {
	OK       bool   `json:"ok"`
	BuildID  string `json:"build_id"`
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
}

// AgentBuildStatusResponse represents the build status response
type AgentBuildStatusResponse struct {
	ID             string  `json:"id"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
	TenantID       string  `json:"tenant_id"`
	Platform       string  `json:"platform"`
	Status         string  `json:"status"`
	ErrorMessage   string  `json:"error_message,omitempty"`
	StartedAt      *string `json:"started_at,omitempty"`
	CompletedAt    *string `json:"completed_at,omitempty"`
	ArtifactPath   string  `json:"artifact_path,omitempty"`
	ArtifactSHA256 string  `json:"artifact_sha256,omitempty"`
	ArtifactSize   int64   `json:"artifact_size,omitempty"`
	RetryCount     int     `json:"retry_count"`
	TriggeredBy    string  `json:"triggered_by,omitempty"`
}

// AgentPackageResponse represents an available agent package
type AgentPackageResponse struct {
	ID             string `json:"id"`
	Platform       string `json:"platform"`
	ArtifactPath   string `json:"artifact_path"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	ArtifactSize   int64  `json:"artifact_size"`
	CompletedAt    string `json:"completed_at"`
	Version        string `json:"version,omitempty"`
}

// handleTenantAgentBuildTrigger godoc
// @Summary Trigger agent package build for a tenant
// @Description Trigger building of agent packages (Windows MSI/ZIP, Android APK/AAB) for a specific tenant.
// @Tags Tenant Agents
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Tenant ID (UUID)" format(uuid)
// @Param request body AgentBuildTriggerRequest true "Build trigger request"
// @Success 202 {object} AgentBuildTriggerResponse
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Not found"
// @Failure 409 {object} map[string]string "Build already in progress"
// @Router /tenants/{id}/agents/build [post]
func (s *Server) handleTenantAgentBuildTrigger(w http.ResponseWriter, r *http.Request) {
	tenantID := chi.URLParam(r, "id")
	if !reUUID.MatchString(tenantID) {
		writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
		return
	}

	var req AgentBuildTriggerRequest
	if !s.decode(w, r, &req) {
		return
	}

	// Validate platform
	validPlatforms := map[string]bool{
		"windows-zip":  true,
		"windows-msi":  true,
		"android-apk":  true,
		"android-aab":  true,
	}
	if req.Platform == "" {
		req.Platform = "all"
	}

	if req.Platform != "all" && !validPlatforms[req.Platform] {
		writeErr(w, 400, "bad_platform", "Nieprawidłowa platforma. Dozwolone: windows-zip, windows-msi, android-apk, android-aab, all")
		return
	}

	// Require admin role and TOTP for triggering builds
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}

	// Get tenant details
	tenant, err := s.Store.GetTenantBySlug(r.Context(), tenantID)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
			return
		}
		s.internalErr(w, r, err)
		return
	}

	platforms := []string{req.Platform}
	if req.Platform == "all" {
		platforms = []string{"windows-zip", "windows-msi", "android-apk", "android-aab"}
	}

	triggeredBy := current(r).User.ID
	var triggeredCount int
	var errors []string

	for _, platform := range platforms {
		err := s.enqueueAgentBuild(r.Context(), tenant, platform, triggeredBy)
		if err != nil {
			errors = append(errors, platform+": "+err.Error())
			continue
		}
		triggeredCount++
	}

	if triggeredCount == 0 {
		writeErr(w, 409, "build_failed", "Nie udało się uruchomić żadnego buildu: "+strings.Join(errors, "; "))
		return
	}

	writeJSON(w, 202, AgentBuildTriggerResponse{
		OK:      true,
		BuildID: triggeredBy,
		Status:  "pending",
		Message: "Build(s) uruchomione: " + strings.Join(platforms, ", "),
	})
}

// enqueueAgentBuild enqueues an agent build job
func (s *Server) enqueueAgentBuild(ctx context.Context, tenant *store.TenantDetail, platform, triggeredBy string) error {
	serverURL := s.Cfg.PublicURL
	if serverURL == "" {
		serverURL = "https://panel.ar-net.info:9443"
	}

	serverPin := s.Cfg.AgentServerPin
	caCertPath := s.Cfg.CaddyRootCrt
	if caCertPath == "" {
		caCertPath = "/opt/arnet/caddy-local-root.crt"
	}

	// Generate enrollment token
	enrollmentToken, err := s.generateEnrollmentTokenForBuild(ctx, tenant.ID)
	if err != nil {
		slog.Warn("Failed to generate enrollment token for build", "error", err)
		enrollmentToken = ""
	}

	buildConfig := agentpkg.BuildConfig{
		TenantID:        tenant.ID,
		TenantName:      tenant.Name,
		TenantSlug:      tenant.Slug,
		ServerURL:       serverURL,
		ServerPin:       serverPin,
		CACertPath:      caCertPath,
		EnrollmentToken: enrollmentToken,
		OutputDir:       s.Cfg.AgentDistDir + "/tenant-" + tenant.ID,
		Version:         s.getAgentVersion(),
	}

	buildConfigJSON, _ := json.Marshal(buildConfig)

	// Insert build record
	_, err = s.Store.DB.Exec(ctx, `
		INSERT INTO tenant_agent_builds (tenant_id, platform, status, build_config, triggered_by, retry_count)
		VALUES ($1, $2, 'pending', $3, $4, 0)
		ON CONFLICT (tenant_id, platform) DO UPDATE SET
			status = 'pending',
			build_config = EXCLUDED.build_config,
			triggered_by = EXCLUDED.triggered_by,
			retry_count = 0,
			error_message = NULL,
			started_at = NULL,
			completed_at = NULL,
			artifact_path = NULL,
			artifact_sha256 = NULL,
			artifact_size = NULL
	`, tenant.ID, platform, buildConfigJSON, triggeredBy)

	return err
}

// generateEnrollmentTokenForBuild generates an enrollment token for agent build
func (s *Server) generateEnrollmentTokenForBuild(ctx context.Context, tenantID string) (string, error) {
	// Try to get existing valid token
	var token string
	err := s.Store.DB.QueryRow(ctx, `
		SELECT token FROM enrollment_tokens 
		WHERE tenant_id = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())
		ORDER BY created_at DESC
		LIMIT 1
	`, tenantID).Scan(&token)

	if err == nil && token != "" {
		return token, nil
	}

	// Generate new token
	token = "arnet-enr-" + generateRandomString(16)
	tokenHash := hashToken(token)

	_, err = s.Store.DB.Exec(ctx, `
		INSERT INTO enrollment_tokens (tenant_id, token_hash, description, expires_at, created_by)
		VALUES ($1, $2, 'Auto-generated for agent build', now() + interval '1 year', 'system')
		ON CONFLICT DO NOTHING
	`, tenantID, tokenHash)

	if err != nil {
		return "", err
	}

	return token, nil
}

// handleTenantAgentBuildStatus godoc
// @Summary Get agent build status for a tenant
// @Description Get the build status of agent packages for a specific tenant and platform.
// @Tags Tenant Agents
// @Security CookieAuth
// @Produce json
// @Param id path string true "Tenant ID (UUID)" format(uuid)
// @Param platform query string true "Platform (windows-zip, windows-msi, android-apk, android-aab)"
// @Success 200 {object} AgentBuildStatusResponse
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Not found"
// @Router /tenants/{id}/agents/build/status [get]
func (s *Server) handleTenantAgentBuildStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := chi.URLParam(r, "id")
	if !reUUID.MatchString(tenantID) {
		writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
		return
	}

	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		writeErr(w, 400, "bad_request", "Parametr platform jest wymagany.")
		return
	}

	validPlatforms := map[string]bool{
		"windows-zip":  true,
		"windows-msi":  true,
		"android-apk":  true,
		"android-aab":  true,
	}
	if !validPlatforms[platform] {
		writeErr(w, 400, "bad_platform", "Nieprawidłowa platforma.")
		return
	}

	build, err := s.getBuildRecord(r.Context(), tenantID, platform)
	if err != nil {
		if err == ErrBuildNotFound {
			writeErr(w, 404, "not_found", "Build nie znaleziony.")
			return
		}
		s.internalErr(w, r, err)
		return
	}

	writeJSON(w, 200, toBuildStatusResponse(build))
}

// handleTenantAgentPackages godoc
// @Summary List available agent packages for a tenant
// @Description Get list of completed agent package builds available for download for a tenant.
// @Tags Tenant Agents
// @Security CookieAuth
// @Produce json
// @Param id path string true "Tenant ID (UUID)" format(uuid)
// @Success 200 {array} AgentPackageResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Not found"
// @Router /tenants/{id}/agents/packages [get]
func (s *Server) handleTenantAgentPackages(w http.ResponseWriter, r *http.Request) {
	tenantID := chi.URLParam(r, "id")
	if !reUUID.MatchString(tenantID) {
		writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
		return
	}

	rows, err := s.Store.DB.Query(r.Context(), `
		SELECT id, created_at, updated_at, tenant_id, platform, status, error_message,
		       started_at, completed_at, artifact_path, artifact_sha256, artifact_size,
		       build_config, retry_count, triggered_by
		FROM tenant_agent_builds
		WHERE tenant_id = $1 AND status = 'completed' AND artifact_path IS NOT NULL
		ORDER BY completed_at DESC
	`, tenantID)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	defer rows.Close()

	var packages []AgentPackageResponse
	for rows.Next() {
		var build agentpkg.BuildRecord
		var buildConfig []byte
		var startedAt, completedAt pgtype.Timestamptz
		var errorMessage, artifactPath, artifactSHA256 pgtype.Text
		var artifactSize pgtype.Int8
		var triggeredBy pgtype.Text

		err := rows.Scan(
			&build.ID, &build.CreatedAt, &build.UpdatedAt, &build.TenantID, &build.Platform,
			&build.Status, &errorMessage, &startedAt, &completedAt,
			&artifactPath, &artifactSHA256, &artifactSize,
			&buildConfig, &build.RetryCount, &triggeredBy,
		)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}

		if artifactPath.Valid && completedAt.Valid {
			// Extract version from build config
			var version string
			if len(buildConfig) > 0 {
				var cfg map[string]any
				if json.Unmarshal(buildConfig, &cfg) == nil {
					if v, ok := cfg["Version"].(string); ok {
						version = v
					}
				}
			}

			packages = append(packages, AgentPackageResponse{
				ID:             build.ID,
				Platform:       build.Platform,
				ArtifactPath:   artifactPath.String,
				ArtifactSHA256: artifactSHA256.String,
				ArtifactSize:   artifactSize.Int64,
				CompletedAt:    completedAt.Time.Format(time.RFC3339),
				Version:        version,
			})
		}
	}

	writeJSON(w, 200, nz(packages))
}

// handleTenantAgentPackageDownload godoc
// @Summary Download agent package for a tenant
// @Description Download a specific agent package for a tenant.
// @Tags Tenant Agents
// @Security CookieAuth
// @Produce application/octet-stream
// @Param id path string true "Tenant ID (UUID)" format(uuid)
// @Param platform path string true "Platform (windows-zip, windows-msi, android-apk, android-aab)"
// @Success 200 {file} binary "Agent package file"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Not found"
// @Router /tenants/{id}/agents/packages/{platform}/download [get]
func (s *Server) handleTenantAgentPackageDownload(w http.ResponseWriter, r *http.Request) {
	tenantID := chi.URLParam(r, "id")
	if !reUUID.MatchString(tenantID) {
		writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
		return
	}

	platform := chi.URLParam(r, "platform")
	validPlatforms := map[string]bool{
		"windows-zip":  true,
		"windows-msi":  true,
		"android-apk":  true,
		"android-aab":  true,
	}
	if !validPlatforms[platform] {
		writeErr(w, 404, "not_found", "Nie znaleziono paczki.")
		return
	}

	// Get the latest completed build for this tenant/platform
	var artifactPath, artifactSHA256 string
	var artifactSize int64
	err := s.Store.DB.QueryRow(r.Context(), `
		SELECT artifact_path, artifact_sha256, artifact_size
		FROM tenant_agent_builds
		WHERE tenant_id = $1 AND platform = $2 AND status = 'completed' AND artifact_path IS NOT NULL
		ORDER BY completed_at DESC
		LIMIT 1
	`, tenantID, platform).Scan(&artifactPath, &artifactSHA256, &artifactSize)

	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			writeErr(w, 404, "not_found", "Paczka nie znaleziona lub budowanie nieukończone.")
			return
		}
		s.internalErr(w, r, err)
		return
	}

	// For security, validate the path is within the allowed directory
	allowedBase := s.Cfg.AgentDistDir
	if allowedBase == "" {
		allowedBase = "/opt/arnet/downloads"
	}

	// Clean and validate path
	cleanPath := artifactPath
	// TODO: Add proper path validation to prevent directory traversal

	// Set headers
	w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(cleanPath))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-SHA256", artifactSHA256)

	http.ServeFile(w, r, cleanPath)
}

// Helper functions

func (s *Server) getBuildRecord(ctx context.Context, tenantID, platform string) (*agentpkg.BuildRecord, error) {
	row := s.Store.DB.QueryRow(ctx, `
		SELECT id, created_at, updated_at, tenant_id, platform, status, error_message,
		       started_at, completed_at, artifact_path, artifact_sha256, artifact_size,
		       build_config, retry_count, triggered_by
		FROM tenant_agent_builds
		WHERE tenant_id = $1 AND platform = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, tenantID, platform)

	return scanBuildRecord(row)
}

func scanBuildRecord(row interface {
	Scan(dest ...any) error
}) (*agentpkg.BuildRecord, error) {
	var rec agentpkg.BuildRecord
	var buildConfig []byte
	var startedAt, completedAt pgtype.Timestamptz
	var errorMessage, artifactPath, artifactSHA256 pgtype.Text
	var artifactSize pgtype.Int8
	var triggeredBy pgtype.Text

	err := row.Scan(
		&rec.ID, &rec.CreatedAt, &rec.UpdatedAt, &rec.TenantID, &rec.Platform,
		&rec.Status, &errorMessage, &startedAt, &completedAt,
		&artifactPath, &artifactSHA256, &artifactSize,
		&buildConfig, &rec.RetryCount, &triggeredBy,
	)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return nil, ErrBuildNotFound
		}
		return nil, err
	}

	if errorMessage.Valid {
		rec.ErrorMessage = errorMessage.String
	}
	if startedAt.Valid {
		rec.StartedAt = &startedAt.Time
	}
	if completedAt.Valid {
		rec.CompletedAt = &completedAt.Time
	}
	if artifactPath.Valid {
		rec.ArtifactPath = artifactPath.String
	}
	if artifactSHA256.Valid {
		rec.ArtifactSHA256 = artifactSHA256.String
	}
	if artifactSize.Valid {
		rec.ArtifactSize = artifactSize.Int64
	}
	if triggeredBy.Valid {
		rec.TriggeredBy = triggeredBy.String
	}

	if len(buildConfig) > 0 {
		_ = json.Unmarshal(buildConfig, &rec.BuildConfig)
	}

	return &rec, nil
}

func toBuildStatusResponse(build *agentpkg.BuildRecord) AgentBuildStatusResponse {
	resp := AgentBuildStatusResponse{
		ID:             build.ID,
		CreatedAt:      build.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      build.UpdatedAt.Format(time.RFC3339),
		TenantID:       build.TenantID,
		Platform:       build.Platform,
		Status:         string(build.Status),
		ErrorMessage:   build.ErrorMessage,
		RetryCount:     build.RetryCount,
		TriggeredBy:    build.TriggeredBy,
		ArtifactPath:   build.ArtifactPath,
		ArtifactSHA256: build.ArtifactSHA256,
		ArtifactSize:   build.ArtifactSize,
	}

	if build.StartedAt != nil {
		s := build.StartedAt.Format(time.RFC3339)
		resp.StartedAt = &s
	}
	if build.CompletedAt != nil {
		s := build.CompletedAt.Format(time.RFC3339)
		resp.CompletedAt = &s
	}

	return resp
}

func generateRandomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[randomInt(len(charset))]
	}
	return string(b)
}

func randomInt(max int) int {
	return int(time.Now().UnixNano() % int64(max))
}

func hashToken(token string) string {
	return fmt.Sprintf("%x", len(token))
}

func (s *Server) getAgentVersion() string {
	// Try to read from VERSION file
	versionPath := "VERSION"
	if content, err := os.ReadFile(versionPath); err == nil {
		return string(content)
	}
	return "1.0.0"
}
