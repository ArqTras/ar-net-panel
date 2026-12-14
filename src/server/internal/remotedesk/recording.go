package remotedesk

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/google/uuid"
)

// StorageBackend defines the interface for recording storage.
type StorageBackend interface {
	// UploadChunk uploads a chunk of recording data.
	UploadChunk(ctx context.Context, key string, data io.Reader, size int64) (string, error)
	// CompleteMultipartUpload completes a multipart upload.
	CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []types.CompletedPart) (string, error)
	// CreateMultipartUpload initiates a multipart upload.
	CreateMultipartUpload(ctx context.Context, key, contentType string) (string, error)
	// UploadPart uploads a part in a multipart upload.
	UploadPart(ctx context.Context, key string, uploadID string, partNumber int, data io.Reader, size int64) (types.CompletedPart, error)
	// AbortMultipartUpload aborts a multipart upload.
	AbortMultipartUpload(ctx context.Context, key string, uploadID string) error
	// GetPresignedURL generates a presigned URL for downloading/streaming.
	GetPresignedURL(ctx context.Context, key string, expiry time.Duration) (string, error)
	// DeleteRecording deletes a recording and its chunks.
	DeleteRecording(ctx context.Context, keyPrefix string) error
	// GetStorageType returns the storage type identifier.
	GetStorageType() string
}

// RecordingConfig holds configuration for recording.
type RecordingConfig struct {
	Enabled            bool
	StorageType        string // "s3" or "local"
	S3Endpoint         string
	S3Bucket           string
	S3Region           string
	S3AccessKey        string
	S3SecretKey        string
	S3UsePathStyle     bool
	LocalPath          string
	ChunkDuration      time.Duration
	MaxDuration        time.Duration
	RequireConsent     bool
	MimeType           string
	VideoCodec         string
	AudioCodec         string
}

// Recording represents an active or completed recording session.
type Recording struct {
	ID                   string
	SessionID            string
	AgentID              string
	RecordedBy           string
	StorageBackend       StorageBackend
	StorageBucket        string
	StorageKeyPrefix     string
	ChunkDuration        time.Duration
	MimeType             string
	VideoCodec           string
	AudioCodec           string
	StartedAt            time.Time
	EndedAt              *time.Time
	DurationSeconds      int
	TotalSizeBytes       int64
	Status               string // recording, completed, failed, partial
	ErrorMessage         string
	mu                   sync.Mutex
	uploadID             string
	partNumber           int
	parts                []types.CompletedPart
	chunkTimer           *time.Timer
	chunkBuffer          *chunkBuffer
	ctx                  context.Context
	cancel               context.CancelFunc
}

// chunkBuffer accumulates data for chunked uploads.
type chunkBuffer struct {
	data  []byte
	size  int64
	mu    sync.Mutex
}

// NewRecording creates a new recording instance.
func NewRecording(cfg *RecordingConfig, sessionID, agentID, recordedBy string) (*Recording, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("recording is disabled")
	}

	ctx, cancel := context.WithCancel(context.Background())

	// Generate unique recording ID and key prefix
	recID := uuid.New().String()
	keyPrefix := fmt.Sprintf("recordings/%s/%s", sessionID, recID)

	var backend StorageBackend
	switch cfg.StorageType {
	case "s3":
		s3Backend, err := newS3Backend(ctx, cfg)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("failed to create S3 backend: %w", err)
		}
		backend = s3Backend
	case "local":
		localBackend, err := newLocalBackend(cfg)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("failed to create local backend: %w", err)
		}
		backend = localBackend
	default:
		cancel()
		return nil, fmt.Errorf("unsupported storage type: %s", cfg.StorageType)
	}

	rec := &Recording{
		ID:               recID,
		SessionID:        sessionID,
		AgentID:          agentID,
		RecordedBy:       recordedBy,
		StorageBackend:   backend,
		StorageBucket:    cfg.S3Bucket,
		StorageKeyPrefix: keyPrefix,
		ChunkDuration:    cfg.ChunkDuration,
		MimeType:         cfg.MimeType,
		VideoCodec:       cfg.VideoCodec,
		AudioCodec:       cfg.AudioCodec,
		StartedAt:        time.Now(),
		Status:           "recording",
		ctx:              ctx,
		cancel:           cancel,
		chunkBuffer:      &chunkBuffer{data: make([]byte, 0)},
	}

	// Start chunk timer
	rec.startChunkTimer()

	return rec, nil
}

// Write implements io.Writer for streaming recording data.
func (r *Recording) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Status != "recording" {
		return 0, fmt.Errorf("recording not active: %s", r.Status)
	}

	r.chunkBuffer.mu.Lock()
	r.chunkBuffer.data = append(r.chunkBuffer.data, p...)
	r.chunkBuffer.size += int64(len(p))
	r.chunkBuffer.mu.Unlock()

	r.TotalSizeBytes += int64(len(p))
	return len(p), nil
}

// WriteChunk writes a complete chunk (for MediaRecorder dataavailable events).
func (r *Recording) WriteChunk(chunkData []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Status != "recording" {
		return fmt.Errorf("recording not active: %s", r.Status)
	}

	// Upload chunk directly
	key := fmt.Sprintf("%s/chunk_%05d.webm", r.StorageKeyPrefix, r.partNumber)
	_, err := r.StorageBackend.UploadChunk(r.ctx, key, bytes.NewReader(chunkData), int64(len(chunkData)))
	if err != nil {
		r.Status = "failed"
		r.ErrorMessage = err.Error()
		return err
	}

	r.partNumber++
	r.TotalSizeBytes += int64(len(chunkData))
	return nil
}

// startChunkTimer starts the periodic chunk upload timer.
func (r *Recording) startChunkTimer() {
	r.chunkTimer = time.AfterFunc(r.ChunkDuration, func() {
		r.flushChunk()
		r.startChunkTimer()
	})
}

// flushChunk uploads the current buffer as a chunk.
func (r *Recording) flushChunk() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Status != "recording" {
		return
	}

	r.chunkBuffer.mu.Lock()
	if r.chunkBuffer.size == 0 {
		r.chunkBuffer.mu.Unlock()
		return
	}
	data := r.chunkBuffer.data
	size := r.chunkBuffer.size
	r.chunkBuffer.data = make([]byte, 0)
	r.chunkBuffer.size = 0
	r.chunkBuffer.mu.Unlock()

	// For simplicity, upload as single part (could use multipart for large chunks)
	key := fmt.Sprintf("%s/chunk_%05d.webm", r.StorageKeyPrefix, r.partNumber)
	_, err := r.StorageBackend.UploadChunk(r.ctx, key, bytes.NewReader(data), size)
	if err != nil {
		r.Status = "failed"
		r.ErrorMessage = err.Error()
		return
	}

	r.partNumber++
}

// Stop ends the recording and finalizes uploads.
func (r *Recording) Stop() error {
	r.mu.Lock()
	if r.Status != "recording" {
		r.mu.Unlock()
		return fmt.Errorf("recording not active: %s", r.Status)
	}
	r.Status = "finalizing"
	r.mu.Unlock()

	// Flush any remaining data
	r.flushChunk()

	// Stop chunk timer
	if r.chunkTimer != nil {
		r.chunkTimer.Stop()
	}

	// Calculate duration
	endedAt := time.Now()
	duration := int(endedAt.Sub(r.StartedAt).Seconds())

	r.mu.Lock()
	r.EndedAt = &endedAt
	r.DurationSeconds = duration
	r.Status = "completed"
	r.mu.Unlock()

	r.cancel()
	return nil
}

// Pause pauses the recording.
func (r *Recording) Pause() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Status != "recording" {
		return fmt.Errorf("recording not active: %s", r.Status)
	}

	r.Status = "paused"
	if r.chunkTimer != nil {
		r.chunkTimer.Stop()
	}
	return nil
}

// Resume resumes a paused recording.
func (r *Recording) Resume() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Status != "paused" {
		return fmt.Errorf("recording not paused: %s", r.Status)
	}

	r.Status = "recording"
	r.startChunkTimer()
	return nil
}

// GetStatus returns the current recording status.
func (r *Recording) GetStatus() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()

	status := map[string]any{
		"id":                  r.ID,
		"session_id":          r.SessionID,
		"agent_id":            r.AgentID,
		"recorded_by":         r.RecordedBy,
		"started_at":          r.StartedAt,
		"ended_at":            r.EndedAt,
		"duration_seconds":    r.DurationSeconds,
		"storage_backend":     r.StorageBackend.GetStorageType(),
		"storage_bucket":      r.StorageBucket,
		"storage_key_prefix":  r.StorageKeyPrefix,
		"chunk_duration_sec":  int(r.ChunkDuration.Seconds()),
		"mime_type":           r.MimeType,
		"video_codec":         r.VideoCodec,
		"audio_codec":         r.AudioCodec,
		"total_size_bytes":    r.TotalSizeBytes,
		"status":              r.Status,
		"error_message":       r.ErrorMessage,
	}
	return status
}

// GetPresignedDownloadURL generates a presigned URL for downloading the recording.
func (r *Recording) GetPresignedDownloadURL(expiry time.Duration) (string, error) {
	// For chunked recordings, we'd typically create a manifest or concat
	// For now, return the first chunk or a playlist URL
	key := fmt.Sprintf("%s/chunk_00000.webm", r.StorageKeyPrefix)
	return r.StorageBackend.GetPresignedURL(r.ctx, key, expiry)
}

// GetPresignedPlaybackURL generates a presigned URL for streaming playback.
func (r *Recording) GetPresignedPlaybackURL(expiry time.Duration) (string, error) {
	// Return a playlist/manifest URL for chunked playback
	key := fmt.Sprintf("%s/playlist.m3u8", r.StorageKeyPrefix)
	return r.StorageBackend.GetPresignedURL(r.ctx, key, expiry)
}

// RecordingManager manages active recordings.
type RecordingManager struct {
	mu         sync.Mutex
	recordings map[string]*Recording
	config     *RecordingConfig
}

// NewRecordingManager creates a new recording manager.
func NewRecordingManager(cfg *RecordingConfig) *RecordingManager {
	return &RecordingManager{
		recordings: make(map[string]*Recording),
		config:     cfg,
	}
}

// StartRecording starts a new recording for a session.
func (m *RecordingManager) StartRecording(sessionID, agentID, recordedBy string) (*Recording, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check if already recording
	for _, rec := range m.recordings {
		if rec.SessionID == sessionID && rec.Status == "recording" {
			return nil, fmt.Errorf("recording already in progress for session %s", sessionID)
		}
	}

	rec, err := NewRecording(m.config, sessionID, agentID, recordedBy)
	if err != nil {
		return nil, err
	}

	m.recordings[rec.ID] = rec
	return rec, nil
}

// StopRecording stops a recording by ID.
func (m *RecordingManager) StopRecording(recordingID string) error {
	m.mu.Lock()
	rec, ok := m.recordings[recordingID]
	m.mu.Unlock()

	if !ok {
		return fmt.Errorf("recording not found: %s", recordingID)
	}

	return rec.Stop()
}

// GetRecording returns a recording by ID.
func (m *RecordingManager) GetRecording(recordingID string) (*Recording, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.recordings[recordingID]
	return rec, ok
}

// GetRecordingBySession returns the active recording for a session.
func (m *RecordingManager) GetRecordingBySession(sessionID string) (*Recording, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rec := range m.recordings {
		if rec.SessionID == sessionID && rec.Status == "recording" {
			return rec, true
		}
	}
	return nil, false
}

// ListRecordings returns all recordings (optionally filtered).
func (m *RecordingManager) ListRecordings(filter map[string]string) []*Recording {
	m.mu.Lock()
	defer m.mu.Unlock()

	var result []*Recording
	for _, rec := range m.recordings {
		match := true
		if agentID, ok := filter["agent_id"]; ok && rec.AgentID != agentID {
			match = false
		}
		if status, ok := filter["status"]; ok && rec.Status != status {
			match = false
		}
		if match {
			result = append(result, rec)
		}
	}
	return result
}

// CleanupCompleted removes completed recordings from memory (they persist in DB/storage).
func (m *RecordingManager) CleanupCompleted() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for id, rec := range m.recordings {
		if rec.Status == "completed" || rec.Status == "failed" {
			delete(m.recordings, id)
		}
	}
}

// s3Backend implements StorageBackend for S3-compatible storage.
type s3Backend struct {
	client     *s3.Client
	bucket     string
	uploader   *manager.Uploader
	downloader *manager.Downloader
	presigner  *s3.PresignClient
	region     string
	endpoint   string
	usePathStyle bool
}

func newS3Backend(ctx context.Context, cfg *RecordingConfig) (*s3Backend, error) {
	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(cfg.S3Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.S3AccessKey, cfg.S3SecretKey, "",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Custom endpoint for MinIO
	var options []func(*s3.Options)
	if cfg.S3Endpoint != "" {
		options = append(options, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(cfg.S3Endpoint)
			o.UsePathStyle = cfg.S3UsePathStyle
		})
	}

	client := s3.NewFromConfig(awsCfg, options...)
	presigner := s3.NewPresignClient(client)

	return &s3Backend{
		client:       client,
		bucket:       cfg.S3Bucket,
		uploader:     manager.NewUploader(client),
		downloader:   manager.NewDownloader(client),
		presigner:    presigner,
		region:       cfg.S3Region,
		endpoint:     cfg.S3Endpoint,
		usePathStyle: cfg.S3UsePathStyle,
	}, nil
}

func (b *s3Backend) UploadChunk(ctx context.Context, key string, data io.Reader, size int64) (string, error) {
	_, err := b.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(b.bucket),
		Key:           aws.String(key),
		Body:          data,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String("video/webm"),
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("s3://%s/%s", b.bucket, key), nil
}

func (b *s3Backend) CreateMultipartUpload(ctx context.Context, key, contentType string) (string, error) {
	resp, err := b.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:      aws.String(b.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", err
	}
	return *resp.UploadId, nil
}

func (b *s3Backend) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, data io.Reader, size int64) (types.CompletedPart, error) {
	resp, err := b.client.UploadPart(ctx, &s3.UploadPartInput{
		Bucket:        aws.String(b.bucket),
		Key:           aws.String(key),
		UploadId:      aws.String(uploadID),
		PartNumber:    aws.Int32(int32(partNumber)),
		Body:          data,
		ContentLength: aws.Int64(size),
	})
	if err != nil {
		return types.CompletedPart{}, err
	}
	return types.CompletedPart{
		ETag:       resp.ETag,
		PartNumber: aws.Int32(int32(partNumber)),
	}, nil
}

func (b *s3Backend) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []types.CompletedPart) (string, error) {
	resp, err := b.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(b.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: parts,
		},
	})
	if err != nil {
		return "", err
	}
	return *resp.Location, nil
}

func (b *s3Backend) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	_, err := b.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(b.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	return err
}

func (b *s3Backend) GetPresignedURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	resp, err := b.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(b.bucket),
		Key:    aws.String(key),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expiry
	})
	if err != nil {
		return "", err
	}
	return resp.URL, nil
}

func (b *s3Backend) DeleteRecording(ctx context.Context, keyPrefix string) error {
	// List and delete all objects with the prefix
	paginator := s3.NewListObjectsV2Paginator(b.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(b.bucket),
		Prefix: aws.String(keyPrefix),
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}

		if len(page.Contents) > 0 {
			objects := make([]types.ObjectIdentifier, len(page.Contents))
			for i, obj := range page.Contents {
				objects[i] = types.ObjectIdentifier{Key: obj.Key}
			}

			_, err = b.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
				Bucket: aws.String(b.bucket),
				Delete: &types.Delete{Objects: objects},
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *s3Backend) GetStorageType() string {
	return "s3"
}

// localBackend implements StorageBackend for local filesystem storage.
type localBackend struct {
	basePath string
}

func newLocalBackend(cfg *RecordingConfig) (*localBackend, error) {
	if cfg.LocalPath == "" {
		return nil, fmt.Errorf("local storage path not configured")
	}
	// Ensure directory exists
	if err := os.MkdirAll(cfg.LocalPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create local storage directory: %w", err)
	}
	return &localBackend{basePath: cfg.LocalPath}, nil
}

func (b *localBackend) UploadChunk(ctx context.Context, key string, data io.Reader, size int64) (string, error) {
	fullPath := filepath.Join(b.basePath, key)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return "", err
	}

	f, err := os.Create(fullPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	written, err := io.Copy(f, data)
	if err != nil {
		return "", err
	}
	if written != size {
		return "", fmt.Errorf("short write: expected %d, wrote %d", size, written)
	}
	return fmt.Sprintf("file://%s", fullPath), nil
}

func (b *localBackend) CreateMultipartUpload(ctx context.Context, key, contentType string) (string, error) {
	// For local storage, we don't use multipart - just return a dummy upload ID
	return "local-" + key, nil
}

func (b *localBackend) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, data io.Reader, size int64) (types.CompletedPart, error) {
	// For local storage, append to file
	fullPath := filepath.Join(b.basePath, key)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return types.CompletedPart{}, err
	}

	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return types.CompletedPart{}, err
	}
	defer f.Close()

	written, err := io.Copy(f, data)
	if err != nil {
		return types.CompletedPart{}, err
	}
	if written != size {
		return types.CompletedPart{}, fmt.Errorf("short write: expected %d, wrote %d", size, written)
	}

	return types.CompletedPart{
		ETag:       aws.String(fmt.Sprintf("part-%d", partNumber)),
		PartNumber: aws.Int32(int32(partNumber)),
	}, nil
}

func (b *localBackend) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []types.CompletedPart) (string, error) {
	// For local storage, file is already complete
	fullPath := filepath.Join(b.basePath, key)
	return fmt.Sprintf("file://%s", fullPath), nil
}

func (b *localBackend) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	// Delete the partial file
	fullPath := filepath.Join(b.basePath, key)
	return os.Remove(fullPath)
}

func (b *localBackend) GetPresignedURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	// For local storage, return a file:// URL or HTTP endpoint
	fullPath := filepath.Join(b.basePath, key)
	// Check if file exists
	if _, err := os.Stat(fullPath); err != nil {
		return "", err
	}
	// Return a local file URL - in production this would be served via an HTTP handler
	return fmt.Sprintf("file://%s", fullPath), nil
}

func (b *localBackend) DeleteRecording(ctx context.Context, keyPrefix string) error {
	fullPath := filepath.Join(b.basePath, keyPrefix)
	return os.RemoveAll(fullPath)
}

func (b *localBackend) GetStorageType() string {
	return "local"
}
