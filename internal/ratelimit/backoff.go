package ratelimit

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
)

// ComputeBackoffDelay computes the retry delay honoring an integer Retry-After
// header when present and positive, or otherwise using capped exponential
// backoff with full jitter: delay in [0, min(max, base * 2^attempt)].
func ComputeBackoffDelay(attempt int, retryAfterHeader string, base, max time.Duration, jitterFn func(float64) float64) time.Duration {
	if trimmed := strings.TrimSpace(retryAfterHeader); trimmed != "" {
		if secs, err := strconv.Atoi(trimmed); err == nil && secs > 0 {
			delay := time.Duration(secs) * time.Second
			if max > 0 && delay > max {
				return max
			}
			return delay
		}
	}

	if base <= 0 {
		base = 100 * time.Millisecond
	}
	if max <= 0 || max < base {
		max = base
	}
	if attempt < 0 {
		attempt = 0
	}

	capDelay := max
	if attempt < 62 {
		factor := time.Duration(1) << attempt
		if base <= max/factor {
			capDelay = base * factor
		}
	}

	if jitterFn == nil {
		jitterFn = func(maxVal float64) float64 {
			return rand.Float64() * maxVal
		}
	}

	jittered := jitterFn(float64(capDelay))
	if jittered < 0 {
		return 0
	}
	if jittered > float64(capDelay) {
		return capDelay
	}
	return time.Duration(jittered)
}
