package ratelimit

import (
	"sync"
	"testing"
	"time"
)

func TestBuildIdempotencyKey(t *testing.T) {
	k1 := BuildIdempotencyKey("farm-1", "tag-1", "2026-12-18T05:00:00Z", "abc")
	k2 := BuildIdempotencyKey("farm-1", "tag-1", "2026-12-18T05:00:00Z", "abc")
	k3 := BuildIdempotencyKey("farm-1", "tag-2", "2026-12-18T05:00:00Z", "abc")

	if len(k1) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex digest, got %d", len(k1))
	}
	if k1 != k2 {
		t.Fatalf("expected deterministic key equality")
	}
	if k1 == k3 {
		t.Fatalf("expected distinct keys for distinct entityIDs")
	}
}

func TestDeduplicator_TTLAndConcurrency(t *testing.T) {
	d := NewDeduplicator(5 * time.Minute)
	t0 := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)

	key := BuildIdempotencyKey("farm-09", "tag-0100", "2026-12-18T05:00:00Z", "hash1")

	if dup := d.CheckAndMark(key, t0); dup {
		t.Fatalf("first CheckAndMark should not be duplicate")
	}
	if dup := d.CheckAndMark(key, t0.Add(1*time.Minute)); !dup {
		t.Fatalf("second CheckAndMark within TTL should be duplicate")
	}

	// After TTL expires, cleanup removes it and re-submission succeeds.
	purged := d.Cleanup(t0.Add(5 * time.Minute))
	if purged != 1 || d.Len() != 0 {
		t.Fatalf("expected 1 purged and len 0, got purged=%d len=%d", purged, d.Len())
	}
	if dup := d.CheckAndMark(key, t0.Add(5*time.Minute)); dup {
		t.Fatalf("CheckAndMark after TTL expiration should not be duplicate")
	}

	// Concurrent CheckAndMark on same key: exactly 1 winner, rest duplicates.
	raceKey := "race-key"
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !d.CheckAndMark(raceKey, t0) {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 {
		t.Fatalf("expected exactly 1 accepted under race, got %d", accepted)
	}
}
