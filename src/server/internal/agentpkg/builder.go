package agentpkg

import (
	"context"
	"time"
)

// BuildConfig holds tenant-specific configuration for agent builds
type BuildConfig struct {
	TenantID          string
	TenantName        string
	TenantSlug        string
	ServerURL         string
	ServerPin         string
	CACertPath        string
	EnrollmentToken   string
	Branding          BrandingConfig
	OutputDir         string
	Version           string
}

// BrandingConfig holds tenant-specific branding assets
type BrandingConfig struct {
	LogoPath     string
	PrimaryColor string
	AccentColor  string
}

// BuildResult represents the outcome of a build
type BuildResult struct {
	ArtifactPath  string
	ArtifactSHA256 string
	ArtifactSize  int64
	Platform      string
	CompletedAt   time.Time
}

// Builder defines the interface for building agent packages
type Builder interface {
	// Build builds the agent package for the given platform and config
	Build(ctx context.Context, config BuildConfig) (*BuildResult, error)
	
	// Platform returns the platform identifier (e.g., "windows-msi", "windows-zip", "android-apk", "android-aab")
	Platform() string
	
	// IsAvailable checks if the builder can run (tools, dependencies available)
	IsAvailable(ctx context.Context) (bool, error)
	
	// EstimatedDuration returns estimated build time
	EstimatedDuration() time.Duration
}

// BuildJob represents a queued build job
type BuildJob struct {
	ID          string
	TenantID    string
	Platform    string
	Config      BuildConfig
	Priority    int
	CreatedAt   time.Time
	MaxRetries  int
	RetryCount  int
}

// BuildStatus represents the status of a build
type BuildStatus string

const (
	BuildStatusPending   BuildStatus = "pending"
	BuildStatusBuilding  BuildStatus = "building"
	BuildStatusCompleted BuildStatus = "completed"
	BuildStatusFailed    BuildStatus = "failed"
)

// BuildRecord represents a build record in the database
type BuildRecord struct {
	ID              string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	TenantID        string
	Platform        string
	Status          BuildStatus
	ErrorMessage    string
	StartedAt       *time.Time
	CompletedAt     *time.Time
	ArtifactPath    string
	ArtifactSHA256  string
	ArtifactSize    int64
	BuildConfig     map[string]any
	RetryCount      int
	TriggeredBy     string
}
