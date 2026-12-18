package ratelimit

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestCircuitBreaker_StateTransitions(t *testing.T) {
	cb := NewCircuitBreaker(3, 10*time.Second)
	t0 := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)

	if cb.StateAt(t0) != StateClosed {
		t.Fatalf("initial state = %s, want CLOSED", cb.StateAt(t0))
	}

	// 2 failures keep it CLOSED; success resets counter.
	cb.RecordFailureAt(t0)
	cb.RecordFailureAt(t0)
	if cb.StateAt(t0) != StateClosed {
		t.Fatalf("expected CLOSED after 2 failures")
	}
	cb.RecordSuccess()

	// 3 consecutive failures trip CLOSED -> OPEN.
	for i := 0; i < 3; i++ {
		if !cb.AllowAt(t0) {
			t.Fatalf("should allow before threshold")
		}
		cb.RecordFailureAt(t0)
	}
	if cb.StateAt(t0) != StateOpen {
		t.Fatalf("expected OPEN after 3 failures, got %s", cb.StateAt(t0))
	}
	if cb.AllowAt(t0.Add(5 * time.Second)) {
		t.Fatalf("should reject while OPEN before timeout")
	}

	// After openTimeout, transitions to HALF_OPEN for a single probe.
	tHalf := t0.Add(10 * time.Second)
	if cb.StateAt(tHalf) != StateHalfOpen {
		t.Fatalf("expected HALF_OPEN after timeout, got %s", cb.StateAt(tHalf))
	}
	if !cb.AllowAt(tHalf) {
		t.Fatalf("first probe in HALF_OPEN should be allowed")
	}
	if cb.AllowAt(tHalf) {
		t.Fatalf("concurrent second probe in HALF_OPEN should be rejected")
	}

	// Failed probe returns HALF_OPEN -> OPEN.
	cb.RecordFailureAt(tHalf)
	if cb.StateAt(tHalf) != StateOpen {
		t.Fatalf("expected OPEN after failed HALF_OPEN probe")
	}

	// After another timeout, probe succeeds -> CLOSED.
	tRecover := tHalf.Add(10 * time.Second)
	if !cb.AllowAt(tRecover) {
		t.Fatalf("expected probe allowed after second openTimeout")
	}
	cb.RecordSuccess()
	if cb.StateAt(tRecover) != StateClosed {
		t.Fatalf("expected CLOSED after successful HALF_OPEN probe, got %s", cb.StateAt(tRecover))
	}
}

func TestCircuitBreaker_ExecuteAndConcurrency(t *testing.T) {
	cb := NewCircuitBreaker(2, 5*time.Second)
	sentinel := errors.New("downstream timeout")

	if err := cb.Execute(func() error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("got %v, want sentinel", err)
	}
	if err := cb.Execute(func() error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("got %v, want sentinel", err)
	}
	if err := cb.Execute(func() error { return nil }); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}

	// Concurrent reads/writes must be race-free.
	cb2 := NewCircuitBreaker(50, time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_ = cb2.Execute(func() error {
				if idx%2 == 0 {
					return sentinel
				}
				return nil
			})
			_ = cb2.State()
		}(i)
	}
	wg.Wait()
}
