// Package ratelimit provides token-bucket rate limiting, inbound sliding-window
// limiting, exponential backoff with jitter, circuit breaking, and idempotency
// deduplication for the livestock monitoring platform.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

type bucket struct {
	tokens     float64
	lastRefill time.Time
}

// TokenBucketLimiter implements a thread-safe two-tier (per-key + global)
// token-bucket rate limiter.
type TokenBucketLimiter struct {
	mu               sync.Mutex
	farmCapacity     float64
	farmRefillPerSec float64
	globalCapacity   float64
	globalRefillSec  float64
	global           bucket
	farms            map[string]*bucket
}

// NewTokenBucketLimiter constructs a two-tier TokenBucketLimiter.
// If any capacity or refill rate is <= 0, sensible minimum defaults (1) are applied.
func NewTokenBucketLimiter(farmCapacity, farmRefillPerSec, globalCapacity, globalRefillPerSec float64) *TokenBucketLimiter {
	if farmCapacity <= 0 {
		farmCapacity = 1
	}
	if farmRefillPerSec <= 0 {
		farmRefillPerSec = 1
	}
	if globalCapacity <= 0 {
		globalCapacity = 1
	}
	if globalRefillPerSec <= 0 {
		globalRefillPerSec = 1
	}
	return &TokenBucketLimiter{
		farmCapacity:     farmCapacity,
		farmRefillPerSec: farmRefillPerSec,
		globalCapacity:   globalCapacity,
		globalRefillSec:  globalRefillPerSec,
		global: bucket{
			tokens: globalCapacity,
		},
		farms: make(map[string]*bucket),
	}
}

func refillBucket(b *bucket, capacity, refillPerSec float64, now time.Time) {
	if b.lastRefill.IsZero() {
		b.lastRefill = now
		return
	}
	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(capacity, b.tokens+elapsed*refillPerSec)
		b.lastRefill = now
	}
}

// Allow checks whether 1 token can be consumed from both the per-key bucket and
// the global bucket at time now. Neither bucket is decremented on rejection.
func (l *TokenBucketLimiter) Allow(key string, now time.Time) (allowed bool, remaining int, resetAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	refillBucket(&l.global, l.globalCapacity, l.globalRefillSec, now)

	fb, ok := l.farms[key]
	if !ok {
		fb = &bucket{
			tokens:     l.farmCapacity,
			lastRefill: now,
		}
		l.farms[key] = fb
	} else {
		refillBucket(fb, l.farmCapacity, l.farmRefillPerSec, now)
	}

	if fb.tokens < 1.0 || l.global.tokens < 1.0 {
		var waitSec float64
		if fb.tokens < 1.0 {
			w := (1.0 - fb.tokens) / l.farmRefillPerSec
			if w > waitSec {
				waitSec = w
			}
		}
		if l.global.tokens < 1.0 {
			w := (1.0 - l.global.tokens) / l.globalRefillSec
			if w > waitSec {
				waitSec = w
			}
		}
		return false, 0, time.Duration(math.Ceil(waitSec * float64(time.Second)))
	}

	fb.tokens -= 1.0
	l.global.tokens -= 1.0

	remFarm := int(math.Floor(fb.tokens))
	remGlobal := int(math.Floor(l.global.tokens))
	rem := remFarm
	if remGlobal < rem {
		rem = remGlobal
	}

	farmResetSec := (l.farmCapacity - fb.tokens) / l.farmRefillPerSec
	globalResetSec := (l.globalCapacity - l.global.tokens) / l.globalRefillSec
	resetSec := farmResetSec
	if globalResetSec > resetSec {
		resetSec = globalResetSec
	}
	if resetSec < 0 {
		resetSec = 0
	}
	return true, rem, time.Duration(math.Ceil(resetSec * float64(time.Second)))
}

// InboundDecision describes the outcome and IETF RateLimit metadata for an inbound check.
type InboundDecision struct {
	Allowed           bool
	Limit             int
	Remaining         int
	ResetSeconds      int
	RetryAfterSeconds int
}

// InboundLimiter enforces a thread-safe per-key sliding-window rate limit for
// inbound HTTP requests (e.g., keyed by client IP or user ID).
type InboundLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string][]time.Time
}

// NewInboundLimiter constructs an InboundLimiter permitting up to limit requests per window.
func NewInboundLimiter(limit int, window time.Duration) *InboundLimiter {
	if limit <= 0 {
		limit = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &InboundLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string][]time.Time),
	}
}

// Allow evaluates whether a request for key at time now is permitted and returns
// IETF RateLimit header values.
func (il *InboundLimiter) Allow(key string, now time.Time) InboundDecision {
	il.mu.Lock()
	defer il.mu.Unlock()

	cutoff := now.Add(-il.window)
	if len(il.entries) > 500 {
		for k, ts := range il.entries {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(il.entries, k)
			}
		}
	}
	timestamps := il.entries[key]

	// Evict timestamps outside the sliding window.
	validStart := 0
	for validStart < len(timestamps) && !timestamps[validStart].After(cutoff) {
		validStart++
	}
	if validStart > 0 {
		timestamps = append([]time.Time(nil), timestamps[validStart:]...)
	}

	if len(timestamps) >= il.limit {
		oldest := timestamps[0]
		wait := oldest.Add(il.window).Sub(now)
		retrySec := int(math.Ceil(wait.Seconds()))
		if retrySec < 1 {
			retrySec = 1
		}
		il.entries[key] = timestamps
		return InboundDecision{
			Allowed:           false,
			Limit:             il.limit,
			Remaining:         0,
			ResetSeconds:      retrySec,
			RetryAfterSeconds: retrySec,
		}
	}

	timestamps = append(timestamps, now)
	il.entries[key] = timestamps

	remaining := il.limit - len(timestamps)
	oldest := timestamps[0]
	resetDur := oldest.Add(il.window).Sub(now)
	resetSec := int(math.Ceil(resetDur.Seconds()))
	if resetSec < 1 {
		resetSec = 1
	}

	return InboundDecision{
		Allowed:           true,
		Limit:             il.limit,
		Remaining:         remaining,
		ResetSeconds:      resetSec,
		RetryAfterSeconds: 0,
	}
}
