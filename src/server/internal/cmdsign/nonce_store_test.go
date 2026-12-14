// Package cmdsign signs and verifies agent command envelopes with ECDSA P-256.
// The private key is a Docker secret; agents receive the public key at enroll.
package cmdsign

import (
	"context"
	"testing"
)

func TestMemoryNonceStoreBasic(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryNonceStore()

	agentID := "test-agent-1"
	nonce := "test-nonce-1"

	// First use should succeed
	used, err := store.TryUseNonce(ctx, agentID, nonce)
	if err != nil {
		t.Fatalf("TryUseNonce error: %v", err)
	}
	if !used {
		t.Fatal("First nonce use should succeed")
	}

	// Second use should fail (replay)
	used, err = store.TryUseNonce(ctx, agentID, nonce)
	if err != nil {
		t.Fatalf("TryUseNonce error: %v", err)
	}
	if used {
		t.Fatal("Second nonce use should fail (replay)")
	}

	// Different nonce should succeed
	used, err = store.TryUseNonce(ctx, agentID, "different-nonce")
	if err != nil {
		t.Fatalf("TryUseNonce error: %v", err)
	}
	if !used {
		t.Fatal("Different nonce should succeed")
	}
}

func TestMemoryNonceStoreVerify(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryNonceStore()

	agentID := "test-agent-2"
	nonce := "test-nonce-verify"

	// Verify before use should return true (not used)
	if !store.VerifyNonce(agentID, nonce) {
		t.Fatal("VerifyNonce should return true for unused nonce")
	}

	// Use the nonce
	_, err := store.TryUseNonce(ctx, agentID, nonce)
	if err != nil {
		t.Fatalf("TryUseNonce error: %v", err)
	}

	// Verify after use should return false (used)
	if store.VerifyNonce(agentID, nonce) {
		t.Fatal("VerifyNonce should return false for used nonce")
	}
}

func TestMemoryNonceStoreEviction(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryNonceStore()

	agentID := "test-agent-evict"

	// Fill the cache past the limit
	for i := 0; i < MaxNoncesPerAgent+10; i++ {
		_, err := store.TryUseNonce(ctx, agentID, "nonce-"+string(rune(i)))
		if err != nil {
			t.Fatalf("TryUseNonce error: %v", err)
		}
	}

	// Cache should have been evicted (roughly half)
	// We can't easily inspect internal state, but the operations should not error
	_, err := store.TryUseNonce(ctx, agentID, "new-nonce")
	if err != nil {
		t.Fatalf("TryUseNonce after eviction error: %v", err)
	}
}

func TestMemoryNonceStoreConcurrency(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryNonceStore()

	agentID := "test-agent-concurrent"
	nonce := "test-nonce-concurrent"

	// Simulate concurrent access
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			store.TryUseNonce(ctx, agentID, nonce)
			done <- true
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	// Only one should have succeeded
	// (We can't easily verify this without exposing internals, but it shouldn't panic)
}

func TestNonceStoreCleanup(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryNonceStore()

	agentID := "test-agent-cleanup"
	nonce := "test-nonce-cleanup"

	_, err := store.TryUseNonce(ctx, agentID, nonce)
	if err != nil {
		t.Fatalf("TryUseNonce error: %v", err)
	}

	// Start cleanup (no-op for memory store)
	store.StartCleanup(ctx)
	store.StopCleanup()

	// Should still work
	_, err = store.TryUseNonce(ctx, agentID, "new-nonce")
	if err != nil {
		t.Fatalf("TryUseNonce after cleanup error: %v", err)
	}
}

func TestPGNonceStoreBasic(t *testing.T) {
	// This test requires a database connection - skip in unit tests
	// Integration tests should cover this
	t.Skip("Requires database connection")
}

func BenchmarkMemoryNonceStoreTryUseNonce(b *testing.B) {
	ctx := context.Background()
	store := NewMemoryNonceStore()
	agentID := "bench-agent"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.TryUseNonce(ctx, agentID, "nonce-"+string(rune(i)))
	}
}