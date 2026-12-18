package ratelimit

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestTokenBucketLimiter_TwoTierAndRefill(t *testing.T) {
	// Per-farm: cap 3, 1/sec; Global: cap 5, 2/sec
	lim := NewTokenBucketLimiter(3, 1, 5, 2)
	t0 := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)

	// Farm A consumes 3 tokens (farm capacity exhausted, global has 2 left).
	for i := 0; i < 3; i++ {
		allowed, rem, _ := lim.Allow("farm-a", t0)
		if !allowed {
			t.Fatalf("farm-a request %d should be allowed", i)
		}
		wantRem := 2 - i
		if rem != wantRem {
			t.Fatalf("farm-a request %d remaining = %d, want %d", i, rem, wantRem)
		}
	}

	// 4th request for farm-a is denied by per-farm limit, and MUST NOT consume global tokens.
	allowed, rem, resetAfter := lim.Allow("farm-a", t0)
	if allowed || rem != 0 || resetAfter <= 0 {
		t.Fatalf("expected farm-a 4th request denied with positive resetAfter, got allowed=%v rem=%d reset=%v", allowed, rem, resetAfter)
	}

	// Farm B should still be able to consume the remaining 2 global tokens.
	for i := 0; i < 2; i++ {
		allowed, _, _ := lim.Allow("farm-b", t0)
		if !allowed {
			t.Fatalf("farm-b request %d should be allowed (global still had 2)", i)
		}
	}

	// 3rd request for farm-b is denied by global limit even though farm-b has 1 farm token left.
	allowed, _, resetAfter = lim.Allow("farm-b", t0)
	if allowed || resetAfter <= 0 {
		t.Fatalf("expected farm-b 3rd request denied by global bucket, got allowed=%v reset=%v", allowed, resetAfter)
	}

	// Advance 1 second: farm-a regains 1 token, global regains 2 tokens.
	t1 := t0.Add(1 * time.Second)
	allowed, _, _ = lim.Allow("farm-a", t1)
	if !allowed {
		t.Fatalf("expected farm-a allowed after 1s refill")
	}
}

func TestTokenBucketLimiter_Concurrency(t *testing.T) {
	lim := NewTokenBucketLimiter(50, 10, 100, 20)
	now := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)

	var wg sync.WaitGroup
	var mu sync.Mutex
	allowedCount := 0
	for g := 0; g < 10; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("farm-%d", id%3)
			for i := 0; i < 20; i++ {
				if ok, _, _ := lim.Allow(key, now); ok {
					mu.Lock()
					allowedCount++
					mu.Unlock()
				}
			}
		}(g)
	}
	wg.Wait()

	// Global capacity is 100, total attempts = 200 -> exactly 100 allowed.
	if allowedCount != 100 {
		t.Fatalf("allowedCount = %d, want 100", allowedCount)
	}
}

func TestInboundLimiter_SlidingWindow(t *testing.T) {
	il := NewInboundLimiter(3, 10*time.Second)
	t0 := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)

	for i := 0; i < 3; i++ {
		dec := il.Allow("10.0.0.1", t0.Add(time.Duration(i)*time.Second))
		if !dec.Allowed {
			t.Fatalf("request %d should be allowed", i)
		}
		if dec.Limit != 3 || dec.Remaining != 2-i || dec.RetryAfterSeconds != 0 {
			t.Fatalf("unexpected decision %+v", dec)
		}
	}

	// 4th request at t0+3s should be rejected with RetryAfterSeconds = 7.
	dec := il.Allow("10.0.0.1", t0.Add(3*time.Second))
	if dec.Allowed {
		t.Fatalf("4th request should be denied")
	}
	if dec.Remaining != 0 || dec.RetryAfterSeconds != 7 || dec.ResetSeconds != 7 {
		t.Fatalf("unexpected rejected decision %+v", dec)
	}

	// Different key is unaffected.
	other := il.Allow("10.0.0.2", t0.Add(3*time.Second))
	if !other.Allowed || other.Remaining != 2 {
		t.Fatalf("other key should be allowed, got %+v", other)
	}

	// At t0+10s, the first timestamp at t0 expires from the sliding window.
	decAfter := il.Allow("10.0.0.1", t0.Add(10*time.Second))
	if !decAfter.Allowed || decAfter.Remaining != 0 {
		t.Fatalf("expected request allowed after window slide, got %+v", decAfter)
	}
}
