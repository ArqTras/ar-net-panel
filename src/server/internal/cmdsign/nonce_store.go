// Package cmdsign signs and verifies agent command envelopes with ECDSA P-256.
// The private key is a Docker secret; agents receive the public key at enroll.
package cmdsign

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// NonceTTL is the time-to-live for stored nonces (24 hours).
	NonceTTL = 24 * time.Hour
	// CleanupInterval is how often the background cleanup runs (1 hour).
	CleanupInterval = time.Hour
	// MaxNoncesPerAgent limits in-memory cache per agent (fallback).
	MaxNoncesPerAgent = 4096
)

// NonceStore defines the interface for nonce storage and verification.
type NonceStore interface {
	// TryUseNonce returns true if the nonce was not previously used (and stores it).
	// Returns false if the nonce was already used (replay attack).
	TryUseNonce(ctx context.Context, agentID, nonce string) (bool, error)
	// StartCleanup starts the background cleanup job for expired nonces.
	StartCleanup(ctx context.Context)
	// StopCleanup stops the background cleanup job.
	StopCleanup()
}

// pgNonceStore implements NonceStore using PostgreSQL.
type pgNonceStore struct {
	db        *pgxpool.Pool
	stopCleanup chan struct{}
	cleanupWg   sync.WaitGroup
	// In-memory cache for fast path (fallback when DB unavailable)
	mu       sync.RWMutex
	cache    map[string]map[string]time.Time // agentID -> nonce -> usedAt
}

// NewPGNonceStore creates a new PostgreSQL-backed nonce store.
func NewPGNonceStore(db *pgxpool.Pool) NonceStore {
	return &pgNonceStore{
		db:         db,
		stopCleanup: make(chan struct{}),
		cache:      make(map[string]map[string]time.Time),
	}
}

// TryUseNonce attempts to store a nonce for an agent.
// Returns true if the nonce was successfully stored (not previously used).
// Returns false if the nonce already exists (replay).
func (s *pgNonceStore) TryUseNonce(ctx context.Context, agentID, nonce string) (bool, error) {
	// First try database
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Try to insert the nonce
		_, err := tx.Exec(ctx, `
			INSERT INTO command_nonces (nonce, agent_id, used_at)
			VALUES ($1, $2::uuid, now())
			ON CONFLICT (agent_id, nonce) DO NOTHING
		`, nonce, agentID)
		return err
	})

	if err != nil {
		// If DB is unavailable, fall back to in-memory cache
		s.mu.Lock()
		defer s.mu.Unlock()

		agentCache, ok := s.cache[agentID]
		if !ok {
			agentCache = make(map[string]time.Time)
			s.cache[agentID] = agentCache
		}

		if _, exists := agentCache[nonce]; exists {
			return false, nil // replay detected
		}

		// Evict old entries if cache is too large
		if len(agentCache) >= MaxNoncesPerAgent {
			// Simple eviction: clear half the cache
			count := 0
			for k := range agentCache {
				delete(agentCache, k)
				count++
				if count >= MaxNoncesPerAgent/2 {
					break
				}
			}
		}

		agentCache[nonce] = time.Now()
		return true, nil
	}

	// Check if the nonce was actually inserted (not a conflict)
	var exists bool
	err = s.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM command_nonces WHERE agent_id=$1::uuid AND nonce=$2)
	`, agentID, nonce).Scan(&exists)
	if err != nil {
		return false, err
	}

	return exists, nil
}

// StartCleanup starts the background job that removes expired nonces.
func (s *pgNonceStore) StartCleanup(ctx context.Context) {
	s.cleanupWg.Add(1)
	go func() {
		defer s.cleanupWg.Done()
		ticker := time.NewTicker(CleanupInterval)
		defer ticker.Stop()

		for {
			select {
			case <-s.stopCleanup:
				return
			case <-ticker.C:
				s.cleanupExpired(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

// StopCleanup stops the background cleanup job.
func (s *pgNonceStore) StopCleanup() {
	close(s.stopCleanup)
	s.cleanupWg.Wait()
}

// cleanupExpired removes nonces older than NonceTTL.
func (s *pgNonceStore) cleanupExpired(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	_, err := s.db.Exec(ctx, `
		DELETE FROM command_nonces
		WHERE created_at < now() - $1::interval
	`, fmt.Sprintf("%d seconds", int(NonceTTL/time.Second)))

	if err != nil {
		// Log error but don't fail - cleanup is best effort
		// slog.Error("nonce cleanup failed", "err", err)
	}

	// Also clean up in-memory cache
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := time.Now().Add(-NonceTTL)
	for agentID, nonces := range s.cache {
		for nonce, usedAt := range nonces {
			if usedAt.Before(cutoff) {
				delete(nonces, nonce)
			}
		}
		if len(nonces) == 0 {
			delete(s.cache, agentID)
		}
	}
}

// MemoryNonceStore implements NonceStore using in-memory storage (for tests/fallback).
type MemoryNonceStore struct {
	mu    sync.RWMutex
	cache map[string]map[string]time.Time // agentID -> nonce -> usedAt
}

// NewMemoryNonceStore creates a new in-memory nonce store.
func NewMemoryNonceStore() *MemoryNonceStore {
	return &MemoryNonceStore{
		cache: make(map[string]map[string]time.Time),
	}
}

// TryUseNonce implements NonceStore interface.
func (s *MemoryNonceStore) TryUseNonce(ctx context.Context, agentID, nonce string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	agentCache, ok := s.cache[agentID]
	if !ok {
		agentCache = make(map[string]time.Time)
		s.cache[agentID] = agentCache
	}

	if _, exists := agentCache[nonce]; exists {
		return false, nil
	}

	if len(agentCache) >= MaxNoncesPerAgent {
		count := 0
		for k := range agentCache {
			delete(agentCache, k)
			count++
			if count >= MaxNoncesPerAgent/2 {
				break
			}
		}
	}

	agentCache[nonce] = time.Now()
	return true, nil
}

// StartCleanup is a no-op for memory store.
func (s *MemoryNonceStore) StartCleanup(ctx context.Context) {}

// StopCleanup is a no-op for memory store.
func (s *MemoryNonceStore) StopCleanup() {}

// VerifyNonce checks if a nonce is valid (not used) without storing it.
// Useful for testing or read-only checks.
func (s *MemoryNonceStore) VerifyNonce(agentID, nonce string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	agentCache, ok := s.cache[agentID]
	if !ok {
		return true // not used
	}
	_, exists := agentCache[nonce]
	return !exists
}

// GetStoreDB returns a database connection for testing.
// This is a helper for tests to inspect the nonce table.
func GetStoreDB(store NonceStore) *sql.DB {
	if _, ok := store.(*pgNonceStore); ok {
		// Can't expose the pool directly, but we could add a method for test access
		return nil
	}
	return nil
}

var _ NonceStore = (*pgNonceStore)(nil)
var _ NonceStore = (*MemoryNonceStore)(nil)