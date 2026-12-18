package ratelimit

import (
	"testing"
	"time"
)

func TestComputeBackoffDelay_RetryAfter(t *testing.T) {
	d := ComputeBackoffDelay(3, " 7 ", 100*time.Millisecond, 30*time.Second, nil)
	if d != 7*time.Second {
		t.Fatalf("got %v, want 7s", d)
	}

	// Retry-After exceeding max should be clamped to max.
	clamped := ComputeBackoffDelay(1, "120", 100*time.Millisecond, 30*time.Second, nil)
	if clamped != 30*time.Second {
		t.Fatalf("got %v, want 30s clamped", clamped)
	}
}

func TestComputeBackoffDelay_ExponentialAndJitter(t *testing.T) {
	halfJitter := func(v float64) float64 { return v * 0.5 }
	fullMax := func(v float64) float64 { return v }

	base := 100 * time.Millisecond
	max := 1 * time.Second

	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 50 * time.Millisecond},  // cap 100ms * 0.5
		{1, 100 * time.Millisecond}, // cap 200ms * 0.5
		{2, 200 * time.Millisecond}, // cap 400ms * 0.5
		{3, 400 * time.Millisecond}, // cap 800ms * 0.5
		{4, 500 * time.Millisecond}, // cap 1000ms * 0.5
		{80, 500 * time.Millisecond}, // overflow-safe cap 1000ms * 0.5
	}

	for _, tc := range cases {
		got := ComputeBackoffDelay(tc.attempt, "invalid", base, max, halfJitter)
		if got != tc.want {
			t.Fatalf("attempt %d: got %v, want %v", tc.attempt, got, tc.want)
		}
	}

	// Verify default nil jitterFn stays within [0, cap].
	for attempt := 0; attempt < 6; attempt++ {
		got := ComputeBackoffDelay(attempt, "", base, max, nil)
		capD := ComputeBackoffDelay(attempt, "", base, max, fullMax)
		if got < 0 || got > capD {
			t.Fatalf("attempt %d: default jitter %v out of [0, %v]", attempt, got, capD)
		}
	}
}
