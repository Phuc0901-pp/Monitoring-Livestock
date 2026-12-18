package ratelimit

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// BuildIdempotencyKey deterministically computes a SHA-256 hex digest from
// farmID, entityID, timestampUTC, and payloadHash.
func BuildIdempotencyKey(farmID, entityID, timestampUTC, payloadHash string) string {
	joined := strings.Join([]string{farmID, entityID, timestampUTC, payloadHash}, "|")
	sum := sha256.Sum256([]byte(joined))
	return hex.EncodeToString(sum[:])
}

// Deduplicator is a thread-safe TTL-bounded idempotency store.
type Deduplicator struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]time.Time
}

// NewDeduplicator creates a Deduplicator retaining keys for ttl duration.
func NewDeduplicator(ttl time.Duration) *Deduplicator {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Deduplicator{
		ttl:     ttl,
		entries: make(map[string]time.Time),
	}
}

// CheckAndMark returns true if key was already recorded and has not expired at now.
// Otherwise it records key with expiration now+ttl and returns false.
func (d *Deduplicator) CheckAndMark(key string, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	if exp, ok := d.entries[key]; ok {
		if now.Before(exp) {
			return true
		}
		delete(d.entries, key)
	}
	d.entries[key] = now.Add(d.ttl)
	return false
}

// Cleanup removes all expired keys as of now and returns the number of purged entries.
func (d *Deduplicator) Cleanup(now time.Time) int {
	d.mu.Lock()
	defer d.mu.Unlock()

	removed := 0
	for k, exp := range d.entries {
		if !now.Before(exp) {
			delete(d.entries, k)
			removed++
		}
	}
	return removed
}

// Len returns the current number of stored keys (including unexpired ones).
func (d *Deduplicator) Len() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.entries)
}
