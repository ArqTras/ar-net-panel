package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/ar-net/ar-net-panel/server/internal/agentpkg"
	"github.com/ar-net/ar-net-panel/server/internal/audit"
	"github.com/ar-net/ar-net-panel/server/internal/auth"
	"github.com/ar-net/ar-net-panel/server/internal/store"
)

var reSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// TenantDetail represents a tenant (client) with its branches.
type TenantDetail struct {
	ID          string       `json:"id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Name        string       `json:"name" example:"Acme Corp"`
	Slug        string       `json:"slug" example:"acme-corp"`
	CreatedAt   string       `json:"created_at" example:"2024-01-15T10:30:00Z"`
	Branches    []BranchInfo `json:"branches,omitempty"`
}

// BranchInfo represents a branch/office of a tenant.
type BranchInfo struct {
	ID        string `json:"id" example:"550e8400-e29b-41d4-a716-446655440001"`
	Name      string `json:"name" example:"Main Office"`
	Code      string `json:"code" example:"HQ"`
	City      string `json:"city" example:"Warsaw"`
	Address   string `json:"address" example:"ul. Przykładowa 1"`
	Enabled   bool   `json:"enabled" example:"true"`
	TenantID  string `json:"tenant_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	CreatedAt string `json:"created_at" example:"2024-01-15T10:30:00Z"`
}

// ClientsListResponse represents the response for listing clients.
type ClientsListResponse struct {
	Clients  []TenantDetail `json:"clients"`
	Branches []BranchInfo   `json:"branches"`
}

// ClientCreateRequest represents the request to create a client.
type ClientCreateRequest struct {
	Name     string `json:"name" example:"Acme Corp"`
	Slug     string `json:"slug" example:"acme-corp"`
	TOTPCode string `json:"totp_code" example:"123456"`
}

// ClientCreateResponse represents the response after creating a client.
type ClientCreateResponse struct {
	OK   bool   `json:"ok" example:"true"`
	ID   string `json:"id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Slug string `json:"slug" example:"acme-corp"`
}

// ClientPatchRequest represents the request to update a client.
type ClientPatchRequest struct {
	Name                 string `json:"name" example:"Acme Corp Updated"`
	OfflineGraceSeconds  *int   `json:"offline_grace_seconds" example:"300"`
	TOTPCode             string `json:"totp_code" example:"123456"`
}

// BranchCreateRequest represents the request to create a branch.
type BranchCreateRequest struct {
	TenantID string `json:"tenant_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Name     string `json:"name" example:"Branch Office"`
	Code     string `json:"code" example:"BR1"`
	City     string `json:"city" example:"Krakow"`
	Address  string `json:"address" example:"ul. Inna 5"`
	TOTPCode string `json:"totp_code" example:"123456"`
}

// BranchCreateResponse represents the response after creating a branch.
type BranchCreateResponse struct {
	OK  bool   `json:"ok" example:"true"`
	ID  string `json:"id" example:"550e8400-e29b-41d4-a716-446655440001"`
}

// BranchPatchRequest represents the request to update a branch.
type BranchPatchRequest struct {
	Name     string `json:"name" example:"Branch Office Updated"`
	Code     string `json:"code" example:"BR1"`
	City     string `json:"city" example:"Krakow"`
	Address  string `json:"address" example:"ul. Inna 5"`
	Enabled  *bool  `json:"enabled" example:"true"`
	TOTPCode string `json:"totp_code" example:"123456"`
}

// handleClientsList godoc
// @Summary List clients/tenants
// @Description Get all clients (tenants) and their branches. Scoped to current tenant for client users.
// @Tags Clients
// @Security CookieAuth
// @Produce json
// @Success 200 {object} ClientsListResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Router /clients [get]
func (s *Server) handleClientsList(w http.ResponseWriter, r *http.Request) {
	tid, _ := tenantScope(current(r).User)
	if tid != "" {
		// Client portal: only own tenant summary.
		all, err := s.Store.ListTenantDetails(r.Context())
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		var mine []store.TenantDetail
		for _, t := range all {
			if t.ID == tid {
				mine = append(mine, t)
				break
			}
		}
		branches, err := s.Store.ListBranches(r.Context(), tid)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"clients": nz(mine), "branches": nz(branches)})
		return
	}
	clients, err := s.Store.ListTenantDetails(r.Context())
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	branches, err := s.Store.ListBranches(r.Context(), "")
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"clients": nz(clients), "branches": nz(branches)})
}

// handleClientCreate godoc
// @Summary Create a new client/tenant
// @Description Create a new tenant (client) with optional slug. Requires admin role.
// @Tags Clients
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param request body ClientCreateRequest true "Client creation data"
// @Success 201 {object} ClientCreateResponse
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 409 {object} map[string]string "Slug already exists"
// @Router /clients [post]
func (s *Server) handleClientCreate(w http.ResponseWriter, r *http.Request) {
	var req ClientCreateRequest
	if !s.decode(w, r, &req) {
		return
	}
	name := cleanText(req.Name, 120)
	if name == "" {
		writeErr(w, 400, "bad_name", "Nazwa klienta jest wymagana.")
		return
	}
	slug := strings.TrimSpace(strings.ToLower(req.Slug))
	if slug == "" {
		var err error
		slug, err = s.Store.UniqueTenantSlug(r.Context(), name)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
	}
	if !reSlug.MatchString(slug) || len(slug) > 48 {
		writeErr(w, 400, "bad_slug", "Slug: małe litery, cyfry i myślniki (max 48).")
		return
	}
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	var id string
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		var err error
		id, err = store.CreateTenantTx(r.Context(), tx, name, slug)
		return audit.Entry{Action: "tenant.create", ObjectType: "tenant", ObjectID: id, Details: map[string]any{"name": name, "slug": slug}}, err
	})
	if err != nil {
		if strings.Contains(err.Error(), "tenants_slug_key") {
			writeErr(w, 409, "exists", "Klient o tym slug już istnieje.")
			return
		}
		s.txErr(w, r, err)
		return
	}
	
	// Trigger agent builds for the new tenant asynchronously
	go s.triggerAgentBuildsForNewTenant(r.Context(), id, name, slug)
	
	writeJSON(w, 201, map[string]any{"ok": true, "id": id, "slug": slug})
}

// handleClientPatch godoc
// @Summary Update a client/tenant
// @Description Update tenant name and/or offline grace period. Requires admin role.
// @Tags Clients
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Client ID (UUID)" format(uuid)
// @Param request body ClientPatchRequest true "Client update data"
// @Success 200 {object} map[string]bool
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Not found"
// @Router /clients/{id} [patch]
func (s *Server) handleClientPatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) {
		writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
		return
	}
	var req ClientPatchRequest
	if !s.decode(w, r, &req) {
		return
	}
	name := cleanText(req.Name, 120)
	if name == "" {
		writeErr(w, 400, "bad_name", "Nazwa klienta jest wymagana.")
		return
	}
	if req.OfflineGraceSeconds != nil {
		if *req.OfflineGraceSeconds < 30 || *req.OfflineGraceSeconds > 86400 {
			writeErr(w, 400, "bad_offline_grace", "Grace period musi być między 30 sekundami a 86400 sekundami (24h).")
			return
		}
	}
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		if req.OfflineGraceSeconds != nil {
			if _, err := tx.Exec(r.Context(), `UPDATE tenants SET offline_grace_seconds=$2 WHERE id=$1::uuid`, id, *req.OfflineGraceSeconds); err != nil {
				return audit.Entry{}, err
			}
		}
		if err := store.UpdateTenantTx(r.Context(), tx, id, name); err != nil {
			return audit.Entry{}, err
		}
		details := map[string]any{"name": name}
		if req.OfflineGraceSeconds != nil {
			details["offline_grace_seconds"] = *req.OfflineGraceSeconds
		}
		return audit.Entry{Action: "tenant.update", ObjectType: "tenant", ObjectID: id, Details: details}, nil
	})
	if err != nil {
		s.txErr(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleBranchCreate godoc
// @Summary Create a new branch/office
// @Description Create a new branch for a tenant. Requires admin role.
// @Tags Clients
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param request body BranchCreateRequest true "Branch creation data"
// @Success 201 {object} BranchCreateResponse
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 409 {object} map[string]string "Branch name already exists"
// @Router /branches [post]
func (s *Server) handleBranchCreate(w http.ResponseWriter, r *http.Request) {
	var req BranchCreateRequest
	if !s.decode(w, r, &req) {
		return
	}
	if !reUUID.MatchString(req.TenantID) {
		s.writeErrI18n(w, r, 400, "bad_tenant", "validation.tenant_required", nil)
		return
	}
	name := cleanText(req.Name, 120)
	if name == "" {
		writeErr(w, 400, "bad_name", "Nazwa oddziału jest wymagana.")
		return
	}
	code := cleanText(req.Code, 32)
	city := cleanText(req.City, 80)
	address := cleanText(req.Address, 200)
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	var id string
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		var err error
		id, err = store.CreateBranchTx(r.Context(), tx, req.TenantID, name, code, city, address)
		return audit.Entry{Action: "branch.create", ObjectType: "branch", ObjectID: id,
			Details: map[string]any{"tenant_id": req.TenantID, "name": name}}, err
	})
	if err != nil {
		if strings.Contains(err.Error(), "branches_tenant_id_name_key") {
			writeErr(w, 409, "exists", "Oddział o tej nazwie już istnieje u klienta.")
			return
		}
		s.txErr(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleBranchPatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) {
		writeErr(w, 404, "not_found", "Nie znaleziono oddziału.")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Code     string `json:"code"`
		City     string `json:"city"`
		Address  string `json:"address"`
		Enabled  *bool  `json:"enabled"`
		TOTPCode string `json:"totp_code"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	name := cleanText(req.Name, 120)
	if name == "" {
		writeErr(w, 400, "bad_name", "Nazwa oddziału jest wymagana.")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		err := store.UpdateBranchTx(r.Context(), tx, id, name, cleanText(req.Code, 32), cleanText(req.City, 80), cleanText(req.Address, 200), enabled)
		return audit.Entry{Action: "branch.update", ObjectType: "branch", ObjectID: id, Details: map[string]any{"name": name, "enabled": enabled}}, err
	})
	if err != nil {
		s.txErr(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleClientDelete godoc
// @Summary Delete a client/tenant
// @Description Hard-delete a tenant (CASCADE branches and related data). Refuses slug=default. Requires admin + TOTP.
// @Tags Clients
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Client ID (UUID)" format(uuid)
// @Param request body map[string]string true "totp_code"
// @Success 200 {object} map[string]bool
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /clients/{id} [delete]
func (s *Server) handleClientDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) {
		writeErr(w, 404, "not_found", "Nie znaleziono klienta.")
		return
	}
	var req struct {
		TOTPCode string `json:"totp_code"`
	}
	_ = s.decode(w, r, &req)
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		slug, err := store.TenantSlugTx(r.Context(), tx, id)
		if err != nil {
			return audit.Entry{}, err
		}
		if slug == "default" {
			return audit.Entry{}, userErr{409, "protected", "Nie można usunąć klienta systemowego (slug=default)."}
		}
		name, slug, err := store.DeleteTenantTx(r.Context(), tx, id)
		if err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{Action: "tenant.delete", ObjectType: "tenant", ObjectID: id,
			Details: map[string]any{"name": name, "slug": slug}}, nil
	})
	if err != nil {
		s.txErr(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleBranchDelete godoc
// @Summary Delete a branch/office
// @Description Hard-delete a branch. Agents/users keep tenant scope (branch_id SET NULL). Requires admin + TOTP.
// @Tags Clients
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Branch ID (UUID)" format(uuid)
// @Param request body map[string]string true "totp_code"
// @Success 200 {object} map[string]bool
// @Failure 404 {object} map[string]string
// @Router /branches/{id} [delete]
func (s *Server) handleBranchDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) {
		writeErr(w, 404, "not_found", "Nie znaleziono oddziału.")
		return
	}
	var req struct {
		TOTPCode string `json:"totp_code"`
	}
	_ = s.decode(w, r, &req)
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		name, tenantID, err := store.DeleteBranchTx(r.Context(), tx, id)
		if err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{Action: "branch.delete", ObjectType: "branch", ObjectID: id,
			Details: map[string]any{"name": name, "tenant_id": tenantID}}, nil
	})
	if err != nil {
		s.txErr(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleClientUserCreate(w http.ResponseWriter, r *http.Request) {
	// Convenience wrapper: always creates role=client under a tenant.
	c := current(r)
	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		TenantID    string `json:"tenant_id"`
		BranchID    string `json:"branch_id"`
		TOTPCode    string `json:"totp_code"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	email := normEmail(req.Email)
	if !validEmail(email) {
		s.writeErrI18n(w, r, 400, "bad_email", "settings.bad_email", nil)
		return
	}
	if !reUUID.MatchString(req.TenantID) {
		s.writeErrI18n(w, r, 400, "bad_tenant", "validation.tenant_required", nil)
		return
	}
	branchID := strings.TrimSpace(req.BranchID)
	if branchID != "" {
		if !reUUID.MatchString(branchID) {
			s.writeErrI18n(w, r, 400, "bad_branch", "settings.bad_branch", nil)
			return
		}
		ok, err := s.Store.BranchBelongsToTenant(r.Context(), branchID, req.TenantID)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if !ok {
			s.writeErrI18n(w, r, 400, "bad_branch", "settings.branch_not_in_client", nil)
			return
		}
	}
	name := strings.TrimSpace(req.DisplayName)
	if len([]rune(name)) > 100 {
		s.writeErrI18n(w, r, 400, "bad_name", "settings.bad_name", nil)
		return
	}
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	pw := auth.GeneratePassword(20)
	hash, err := auth.HashPassword(pw)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	var id string
	err = pgx.BeginFunc(r.Context(), s.Store.DB, func(tx pgx.Tx) error {
		var err error
		if id, err = store.CreateUserTx(r.Context(), tx, email, name, auth.RoleClient, hash, req.TenantID, branchID); err != nil {
			return err
		}
		return audit.RecordTx(r.Context(), tx, audit.Entry{ActorType: "user", ActorID: c.User.ID, IP: clientIP(r), Action: "user.create",
			ObjectType: "user", ObjectID: id, Result: "ok", Details: map[string]any{"email": email, "role": auth.RoleClient, "tenant_id": req.TenantID, "branch_id": branchID}})
	})
	if err != nil {
		if strings.Contains(err.Error(), "users_email_key") {
			s.writeErrI18n(w, r, 409, "exists", "settings.user_exists", nil)
			return
		}
		s.internalErr(w, r, err)
		return
	}
	tenantHint := req.TenantID
	var tname string
	if err := s.Store.DB.QueryRow(r.Context(), `SELECT name FROM tenants WHERE id=$1`, req.TenantID).Scan(&tname); err == nil && strings.TrimSpace(tname) != "" {
		tenantHint = strings.TrimSpace(tname)
	}
	sent, mailErr := s.sendAccountCredentialsEmail(r.Context(), r, email, name, pw, auth.RoleClient, tenantHint, "create")
	out := map[string]any{"id": id, "email": email, "one_time_password": pw, "role": auth.RoleClient, "email_sent": sent}
	if mailErr != nil {
		out["email_error"] = mailErr.Error()
		s.audit(r, c.User.ID, "user.invite_email", "user", id, "error", map[string]any{"email": email, "error": mailErr.Error()})
	} else if sent {
		s.audit(r, c.User.ID, "user.invite_email", "user", id, "ok", map[string]any{"email": email})
	} else {
		out["email_error"] = "SMTP serwera wyłączony lub nieukonfigurowany — hasło pokazane tylko tutaj."
	}
	writeJSON(w, 201, out)
}

// triggerAgentBuildsForNewTenant enqueues agent build jobs for a newly created tenant
func (s *Server) triggerAgentBuildsForNewTenant(ctx context.Context, tenantID, tenantName, tenantSlug string) {
	// Small delay to ensure transaction is committed
	time.Sleep(2 * time.Second)
	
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
	enrollmentToken, err := s.generateEnrollmentTokenForBuild(ctx, tenantID)
	if err != nil {
		slog.Warn("Failed to generate enrollment token for new tenant build", "tenant", tenantID, "error", err)
		enrollmentToken = ""
	}

	platforms := []string{"windows-zip", "windows-msi", "android-apk", "android-aab"}
	
	for _, platform := range platforms {
		buildConfig := agentpkg.BuildConfig{
			TenantID:        tenantID,
			TenantName:      tenantName,
			TenantSlug:      tenantSlug,
			ServerURL:       serverURL,
			ServerPin:       serverPin,
			CACertPath:      caCertPath,
			EnrollmentToken: enrollmentToken,
			OutputDir:       s.Cfg.AgentDistDir + "/tenant-" + tenantID,
			Version:         s.getAgentVersion(),
		}

		buildConfigJSON, _ := json.Marshal(buildConfig)

		_, err = s.Store.DB.Exec(ctx, `
			INSERT INTO tenant_agent_builds (tenant_id, platform, status, build_config, triggered_by, retry_count)
			VALUES ($1, $2, 'pending', $3, '00000000-0000-0000-0000-000000000000', 0)
			ON CONFLICT (tenant_id, platform) DO UPDATE SET
				status = 'pending',
				build_config = EXCLUDED.build_config,
				retry_count = 0,
				error_message = NULL,
				started_at = NULL,
				completed_at = NULL,
				artifact_path = NULL,
				artifact_sha256 = NULL,
				artifact_size = NULL
		`, tenantID, platform, buildConfigJSON)
		
		if err != nil {
			slog.Error("Failed to enqueue agent build for new tenant", "tenant", tenantID, "platform", platform, "error", err)
		} else {
			slog.Info("Enqueued agent build for new tenant", "tenant", tenantID, "platform", platform)
		}
	}
}
