package agentpkg

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BuildManager manages the build queue and tracks build status
type BuildManager struct {
	db           *pgxpool.Pool
	builders     map[string]Builder
	queue        chan *BuildJob
	workers      int
	mu           sync.Mutex
	running      map[string]*BuildJob // tenantID:platform -> job
	wg           sync.WaitGroup
	shutdown     chan struct{}
	maxRetries   int
	retryDelay   time.Duration
}

// NewBuildManager creates a new build manager
func NewBuildManager(db *pgxpool.Pool, builders map[string]Builder, workers int) *BuildManager {
	if workers <= 0 {
		workers = 2
	}
	return &BuildManager{
		db:         db,
		builders:   builders,
		queue:      make(chan *BuildJob, 100),
		workers:    workers,
		running:    make(map[string]*BuildJob),
		shutdown:   make(chan struct{}),
		maxRetries: 3,
		retryDelay: 5 * time.Minute,
	}
}

// Start starts the build workers
func (m *BuildManager) Start(ctx context.Context) {
	for i := 0; i < m.workers; i++ {
		m.wg.Add(1)
		go m.worker(ctx, i)
	}
	slog.Info("Agent build manager started", "workers", m.workers)
}

// Stop stops the build manager
func (m *BuildManager) Stop() {
	close(m.shutdown)
	m.wg.Wait()
	slog.Info("Agent build manager stopped")
}

// EnqueueBuild adds a build job to the queue
func (m *BuildManager) EnqueueBuild(ctx context.Context, job *BuildJob) error {
	// Check if there's already a build for this tenant/platform
	key := job.TenantID + ":" + job.Platform
	m.mu.Lock()
	if _, exists := m.running[key]; exists {
		m.mu.Unlock()
		return fmt.Errorf("build already in progress for tenant %s platform %s", job.TenantID, job.Platform)
	}
	
	// Check database for existing pending/building job
	var count int
	err := m.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM tenant_agent_builds 
		WHERE tenant_id = $1 AND platform = $2 AND status IN ('pending', 'building')
	`, job.TenantID, job.Platform).Scan(&count)
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("failed to check existing builds: %w", err)
	}
	if count > 0 {
		m.mu.Unlock()
		return fmt.Errorf("build already queued or in progress for tenant %s platform %s", job.TenantID, job.Platform)
	}
	m.mu.Unlock()
	
	// Create database record
	buildConfigJSON, _ := json.Marshal(job.Config)
	_, err = m.db.Exec(ctx, `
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
	`, job.TenantID, job.Platform, buildConfigJSON, job.ID)
	if err != nil {
		return fmt.Errorf("failed to create build record: %w", err)
	}
	
	// Add to queue
	select {
	case m.queue <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return fmt.Errorf("build queue is full")
	}
}

// GetBuildStatus retrieves the build status for a tenant/platform
func (m *BuildManager) GetBuildStatus(ctx context.Context, tenantID, platform string) (*BuildRecord, error) {
	row := m.db.QueryRow(ctx, `
		SELECT id, created_at, updated_at, tenant_id, platform, status, error_message,
		       started_at, completed_at, artifact_path, artifact_sha256, artifact_size,
		       build_config, retry_count, triggered_by
		FROM tenant_agent_builds
		WHERE tenant_id = $1 AND platform = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, tenantID, platform)
	
	return m.scanBuildRecord(row)
}

// ListBuilds lists all builds for a tenant
func (m *BuildManager) ListBuilds(ctx context.Context, tenantID string) ([]*BuildRecord, error) {
	rows, err := m.db.Query(ctx, `
		SELECT id, created_at, updated_at, tenant_id, platform, status, error_message,
		       started_at, completed_at, artifact_path, artifact_sha256, artifact_size,
		       build_config, retry_count, triggered_by
		FROM tenant_agent_builds
		WHERE tenant_id = $1
		ORDER BY created_at DESC
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var records []*BuildRecord
	for rows.Next() {
		rec, err := m.scanBuildRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

// GetAvailablePackages lists available agent packages for a tenant
func (m *BuildManager) GetAvailablePackages(ctx context.Context, tenantID string) ([]*BuildRecord, error) {
	rows, err := m.db.Query(ctx, `
		SELECT id, created_at, updated_at, tenant_id, platform, status, error_message,
		       started_at, completed_at, artifact_path, artifact_sha256, artifact_size,
		       build_config, retry_count, triggered_by
		FROM tenant_agent_builds
		WHERE tenant_id = $1 AND status = 'completed' AND artifact_path IS NOT NULL
		ORDER BY completed_at DESC
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var records []*BuildRecord
	for rows.Next() {
		rec, err := m.scanBuildRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

// scanBuildRecord scans a build record from a row
func (m *BuildManager) scanBuildRecord(row interface {
	Scan(dest ...any) error
}) (*BuildRecord, error) {
	var rec BuildRecord
	var buildConfig []byte
	var startedAt, completedAt sql.NullTime
	var errorMessage, artifactPath, artifactSHA256 sql.NullString
	var artifactSize sql.NullInt64
	var triggeredBy sql.NullString
	
	err := row.Scan(
		&rec.ID, &rec.CreatedAt, &rec.UpdatedAt, &rec.TenantID, &rec.Platform,
		&rec.Status, &errorMessage, &startedAt, &completedAt,
		&artifactPath, &artifactSHA256, &artifactSize,
		&buildConfig, &rec.RetryCount, &triggeredBy,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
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

// worker processes build jobs from the queue
func (m *BuildManager) worker(ctx context.Context, workerID int) {
	defer m.wg.Done()
	
	slog.Info("Agent build worker started", "worker", workerID)
	
	for {
		select {
		case <-m.shutdown:
			return
		case <-ctx.Done():
			return
		case job := <-m.queue:
			m.processJob(ctx, job, workerID)
		}
	}
}

// processJob processes a single build job
func (m *BuildManager) processJob(ctx context.Context, job *BuildJob, workerID int) {
	key := job.TenantID + ":" + job.Platform
	
	// Mark as running
	m.mu.Lock()
	m.running[key] = job
	m.mu.Unlock()
	
	defer func() {
		m.mu.Lock()
		delete(m.running, key)
		m.mu.Unlock()
	}()
	
	slog.Info("Starting agent build", "worker", workerID, "tenant", job.TenantID, "platform", job.Platform)
	
	// Update status to building
	now := time.Now()
	_, err := m.db.Exec(ctx, `
		UPDATE tenant_agent_builds 
		SET status = 'building', started_at = $1, updated_at = $1
		WHERE tenant_id = $2 AND platform = $3 AND status = 'pending'
	`, now, job.TenantID, job.Platform)
	if err != nil {
		slog.Error("Failed to update build status to building", "error", err)
	}
	
	// Get builder
	builder, ok := m.builders[job.Platform]
	if !ok {
		m.failBuild(ctx, job, fmt.Errorf("no builder for platform %s", job.Platform))
		return
	}
	
	// Check builder availability
	available, err := builder.IsAvailable(ctx)
	if !available || err != nil {
		m.failBuild(ctx, job, fmt.Errorf("builder not available: %w", err))
		return
	}
	
	// Run the build with timeout
	buildCtx, cancel := context.WithTimeout(ctx, builder.EstimatedDuration()*2)
	defer cancel()
	
	result, err := builder.Build(buildCtx, job.Config)
	if err != nil {
		m.failBuild(ctx, job, err)
		return
	}
	
	// Update status to completed
	completedAt := time.Now()
	_, err = m.db.Exec(ctx, `
		UPDATE tenant_agent_builds 
		SET status = 'completed', 
		    completed_at = $1, 
		    updated_at = $1,
		    artifact_path = $2,
		    artifact_sha256 = $3,
		    artifact_size = $4
		WHERE tenant_id = $5 AND platform = $6 AND status = 'building'
	`, completedAt, result.ArtifactPath, result.ArtifactSHA256, result.ArtifactSize, job.TenantID, job.Platform)
	if err != nil {
		slog.Error("Failed to update build status to completed", "error", err)
	}
	
	slog.Info("Agent build completed", "worker", workerID, "tenant", job.TenantID, "platform", job.Platform, "artifact", result.ArtifactPath)
}

// failBuild marks a build as failed and handles retry logic
func (m *BuildManager) failBuild(ctx context.Context, job *BuildJob, err error) {
	errorMsg := err.Error()
	slog.Error("Agent build failed", "tenant", job.TenantID, "platform", job.Platform, "error", errorMsg, "retry", job.RetryCount)
	
	job.RetryCount++
	
	if job.RetryCount < m.maxRetries {
		// Schedule retry
		_, dbErr := m.db.Exec(ctx, `
			UPDATE tenant_agent_builds 
			SET status = 'pending', 
			    retry_count = $1,
			    error_message = $2,
			    updated_at = now()
			WHERE tenant_id = $3 AND platform = $4
		`, job.RetryCount, errorMsg, job.TenantID, job.Platform)
		if dbErr != nil {
			slog.Error("Failed to update build for retry", "error", dbErr)
		}
		
		// Re-queue after delay
		time.AfterFunc(m.retryDelay, func() {
			select {
			case m.queue <- job:
			case <-m.shutdown:
			}
		})
	} else {
		// Max retries exceeded, mark as failed
		_, dbErr := m.db.Exec(ctx, `
			UPDATE tenant_agent_builds 
			SET status = 'failed', 
			    error_message = $1,
			    completed_at = now(),
			    updated_at = now()
			WHERE tenant_id = $2 AND platform = $3
		`, errorMsg, job.TenantID, job.Platform)
		if dbErr != nil {
			slog.Error("Failed to update build status to failed", "error", dbErr)
		}
	}
}

// ErrBuildNotFound is returned when a build record is not found
var ErrBuildNotFound = errors.New("build not found")
