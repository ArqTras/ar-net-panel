package store

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Branch is a client oddział (site/office) under a tenant.
type Branch struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenant_id"`
	Tenant    string `json:"tenant,omitempty"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	City      string `json:"city"`
	Address   string `json:"address"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at,omitempty"`
}

// TenantDetail extends Tenant with optional counts for admin UI.
type TenantDetail struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Slug              string `json:"slug"`
	BranchCount       int    `json:"branch_count"`
	AgentCount        int    `json:"agent_count"`
	UserCount         int    `json:"user_count"`
	OfflineGraceSeconds int    `json:"offline_grace_seconds"`
	CreatedAt         string `json:"created_at,omitempty"`
}

var slugSanitizer = regexp.MustCompile(`[^a-z0-9]+`)

var polishFold = strings.NewReplacer(
	"ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z",
	"Ą", "a", "Ć", "c", "Ę", "e", "Ł", "l", "Ń", "n", "Ó", "o", "Ś", "s", "Ź", "z", "Ż", "z",
)

// Slugify builds a URL-safe slug from a display name.
func Slugify(name string) string {
	s := polishFold.Replace(strings.ToLower(strings.TrimSpace(name)))
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, _ = transform.String(t, s)
	s = slugSanitizer.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "client"
	}
	if len(s) > 48 {
		s = s[:48]
		s = strings.Trim(s, "-")
	}
	return s
}

// ListTenantDetails returns tenants with branch/agent/user counts.
func (s *Store) ListTenantDetails(ctx context.Context) ([]TenantDetail, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT t.id::text, t.name, t.slug, t.created_at::text,
			(SELECT count(*) FROM branches b WHERE b.tenant_id=t.id),
			(SELECT count(*) FROM agents a WHERE a.tenant_id=t.id AND a.status<>'revoked'),
			(SELECT count(*) FROM users u WHERE u.tenant_id=t.id),
			COALESCE(t.offline_grace_seconds, 180)
		FROM tenants t ORDER BY t.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TenantDetail, error) {
		var t TenantDetail
		return t, r.Scan(&t.ID, &t.Name, &t.Slug, &t.CreatedAt, &t.BranchCount, &t.AgentCount, &t.UserCount, &t.OfflineGraceSeconds)
	})
}

// CreateTenantTx inserts a client (tenant) and default agent policy.
func CreateTenantTx(ctx context.Context, tx pgx.Tx, name, slug string) (string, error) {
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO tenants (name, slug) VALUES ($1,$2) RETURNING id::text`, name, slug).Scan(&id); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tenant_agent_policy (tenant_id, min_agent_version) VALUES ($1::uuid,'0.0.0')
		ON CONFLICT (tenant_id) DO NOTHING`, id); err != nil {
		return "", err
	}
	return id, nil
}

// UpdateTenantTx renames a tenant (slug stays stable).
func UpdateTenantTx(ctx context.Context, tx pgx.Tx, id, name string) error {
	tag, err := tx.Exec(ctx, `UPDATE tenants SET name=$2 WHERE id=$1::uuid`, id, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// TenantSlugTx returns the slug for a tenant id (empty + ErrNotFound if missing).
func TenantSlugTx(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var slug string
	err := tx.QueryRow(ctx, `SELECT slug FROM tenants WHERE id=$1::uuid`, id).Scan(&slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return slug, nil
}

// DeleteTenantTx hard-deletes a client; FK CASCADE removes branches and related tenant rows.
// Callers must refuse slug=default (system tenant).
func DeleteTenantTx(ctx context.Context, tx pgx.Tx, id string) (name, slug string, err error) {
	err = tx.QueryRow(ctx, `SELECT name, slug FROM tenants WHERE id=$1::uuid`, id).Scan(&name, &slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	// Drop sessions for users that will cascade-delete with the tenant.
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE tenant_id=$1::uuid)`, id); err != nil {
		return "", "", err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM tenants WHERE id=$1::uuid`, id)
	if err != nil {
		return "", "", err
	}
	if tag.RowsAffected() == 0 {
		return "", "", ErrNotFound
	}
	return name, slug, nil
}

// ListBranches returns branches, optionally filtered by tenant.
func (s *Store) ListBranches(ctx context.Context, tenantID string) ([]Branch, error) {
	q := `SELECT b.id::text, b.tenant_id::text, t.name, b.name, b.code, b.city, b.address, b.enabled, b.created_at::text
		FROM branches b JOIN tenants t ON t.id=b.tenant_id`
	var args []any
	if tenantID != "" {
		q += ` WHERE b.tenant_id=$1::uuid`
		args = append(args, tenantID)
	}
	q += ` ORDER BY t.name, b.name`
	rows, err := s.DB.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Branch, error) {
		var b Branch
		return b, r.Scan(&b.ID, &b.TenantID, &b.Tenant, &b.Name, &b.Code, &b.City, &b.Address, &b.Enabled, &b.CreatedAt)
	})
}

// CreateBranchTx inserts an oddział under a tenant.
func CreateBranchTx(ctx context.Context, tx pgx.Tx, tenantID, name, code, city, address string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO branches (tenant_id, name, code, city, address)
		VALUES ($1::uuid,$2,$3,$4,$5) RETURNING id::text`, tenantID, name, code, city, address).Scan(&id)
	return id, err
}

// UpdateBranchTx updates branch fields.
func UpdateBranchTx(ctx context.Context, tx pgx.Tx, id, name, code, city, address string, enabled bool) error {
	tag, err := tx.Exec(ctx, `UPDATE branches SET name=$2, code=$3, city=$4, address=$5, enabled=$6 WHERE id=$1::uuid`,
		id, name, code, city, address, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// BranchBelongsToTenant checks branch ownership.
func (s *Store) BranchBelongsToTenant(ctx context.Context, branchID, tenantID string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1::uuid AND tenant_id=$2::uuid)`, branchID, tenantID).Scan(&ok)
	return ok, err
}

// DeleteBranchTx hard-deletes an oddział. Agents/users with branch_id become unscoped (SET NULL).
func DeleteBranchTx(ctx context.Context, tx pgx.Tx, id string) (name, tenantID string, err error) {
	err = tx.QueryRow(ctx, `SELECT name, tenant_id::text FROM branches WHERE id=$1::uuid`, id).Scan(&name, &tenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM branches WHERE id=$1::uuid`, id)
	if err != nil {
		return "", "", err
	}
	if tag.RowsAffected() == 0 {
		return "", "", ErrNotFound
	}
	return name, tenantID, nil
}

// UniqueTenantSlug finds an unused slug based on base.
func (s *Store) UniqueTenantSlug(ctx context.Context, base string) (string, error) {
	slug := Slugify(base)
	for i := 0; i < 50; i++ {
		cand := slug
		if i > 0 {
			cand = slug + "-" + strconv.Itoa(i+1)
		}
		var exists bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tenants WHERE slug=$1)`, cand).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return cand, nil
		}
	}
	return "", errors.New("slug exhausted")
}

// GetTenantBySlug returns a tenant by slug
func (s *Store) GetTenantBySlug(ctx context.Context, slug string) (*TenantDetail, error) {
	var t TenantDetail
	err := s.DB.QueryRow(ctx, `
		SELECT t.id::text, t.name, t.slug, t.created_at::text,
			(SELECT count(*) FROM branches b WHERE b.tenant_id=t.id),
			(SELECT count(*) FROM agents a WHERE a.tenant_id=t.id AND a.status<>'revoked'),
			(SELECT count(*) FROM users u WHERE u.tenant_id=t.id),
			COALESCE(t.offline_grace_seconds, 180)
		FROM tenants t WHERE t.slug = $1
	`, slug).Scan(&t.ID, &t.Name, &t.Slug, &t.CreatedAt, &t.BranchCount, &t.AgentCount, &t.UserCount, &t.OfflineGraceSeconds)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
