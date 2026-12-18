// Package obs implements structured JSON logging (log/slog), HTTP RED metrics,
// request correlation IDs (X-Request-ID), and DLQ / circuit-breaker telemetry.
package obs

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NewLogger constructs a structured JSON logger writing to w (defaults to io.Discard if nil).
func NewLogger(w io.Writer) *slog.Logger {
	if w == nil {
		w = io.Discard
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// RouteMetrics summarizes RED (Rate, Errors, Duration) counters for one route pattern.
type RouteMetrics struct {
	Requests      uint64  `json:"requests"`
	Errors        uint64  `json:"errors"`
	Status2xx     uint64  `json:"status_2xx"`
	Status4xx     uint64  `json:"status_4xx"`
	Status5xx     uint64  `json:"status_5xx"`
	AvgLatencyMs  float64 `json:"avg_latency_ms"`
	MaxLatencyMs  float64 `json:"max_latency_ms"`
	totalLatencyMs float64
}

// MetricsSnapshot is an immutable point-in-time view returned by GET /api/v1/metrics.
type MetricsSnapshot struct {
	TimestampUTC        string                  `json:"timestamp_utc"`
	TotalRequests       uint64                  `json:"total_requests"`
	ErrorRequests       uint64                  `json:"error_requests"`
	DLQRejectedTotal    uint64                  `json:"dlq_rejected_total"`
	CircuitBreakerState string                  `json:"circuit_breaker_state"`
	ByRoute             map[string]RouteMetrics `json:"by_route"`
}

// Metrics collects thread-safe HTTP RED, DLQ, and circuit-breaker telemetry.
type Metrics struct {
	mu            sync.Mutex
	totalRequests uint64
	errorRequests uint64
	dlqRejected   uint64
	routes        map[string]*RouteMetrics
}

// NewMetrics initializes an empty Metrics registry.
func NewMetrics() *Metrics {
	return &Metrics{
		routes: make(map[string]*RouteMetrics),
	}
}

// RecordHTTP records one completed HTTP request into global and per-route RED buckets.
func (m *Metrics) RecordHTTP(route string, status int, dur time.Duration) {
	if m == nil {
		return
	}
	ms := float64(dur.Microseconds()) / 1000.0
	if ms < 0 {
		ms = 0
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.totalRequests++
	if status >= 400 {
		m.errorRequests++
	}

	rm, ok := m.routes[route]
	if !ok {
		rm = &RouteMetrics{}
		m.routes[route] = rm
	}
	rm.Requests++
	if status >= 400 {
		rm.Errors++
	}
	switch {
	case status >= 200 && status < 300:
		rm.Status2xx++
	case status >= 400 && status < 500:
		rm.Status4xx++
	case status >= 500:
		rm.Status5xx++
	}
	rm.totalLatencyMs += ms
	if ms > rm.MaxLatencyMs {
		rm.MaxLatencyMs = ms
	}
	rm.AvgLatencyMs = rm.totalLatencyMs / float64(rm.Requests)
}

// RecordDLQ increments the telemetry dead-letter / validation rejection counter.
func (m *Metrics) RecordDLQ() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.dlqRejected++
	m.mu.Unlock()
}

// Snapshot returns a copy of current RED metrics and external circuit-breaker state.
func (m *Metrics) Snapshot(cbState string, now time.Time) MetricsSnapshot {
	if cbState == "" {
		cbState = "CLOSED"
	}
	snap := MetricsSnapshot{
		TimestampUTC:        now.UTC().Format(time.RFC3339),
		CircuitBreakerState: cbState,
		ByRoute:             make(map[string]RouteMetrics),
	}
	if m == nil {
		return snap
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	snap.TotalRequests = m.totalRequests
	snap.ErrorRequests = m.errorRequests
	snap.DLQRejectedTotal = m.dlqRejected
	for k, v := range m.routes {
		snap.ByRoute[k] = *v
	}
	return snap
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func generateRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return "req-" + hex.EncodeToString(b[:])
}

func routeBucket(r *http.Request) string {
	if pat := r.Pattern; pat != "" {
		return pat
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return r.Method + " " + r.URL.Path
	}
	return r.Method + " /static"
}

// RequestIDMiddleware attaches X-Request-ID, records HTTP RED metrics, and emits
// one structured JSON completion log per request without logging sensitive bodies.
func RequestIDMiddleware(logger *slog.Logger, metrics *Metrics, nowFn func() time.Time, next http.Handler) http.Handler {
	if logger == nil {
		logger = NewLogger(io.Discard)
	}
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = generateRequestID()
		}
		w.Header().Set("X-Request-ID", reqID)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := nowFn()
		next.ServeHTTP(rec, r)
		dur := nowFn().Sub(start)
		if dur < 0 {
			dur = 0
		}

		route := routeBucket(r)
		metrics.RecordHTTP(route, rec.status, dur)

		if strings.HasPrefix(r.URL.Path, "/api/") {
			level := slog.LevelInfo
			if rec.status >= 500 {
				level = slog.LevelError
			} else if rec.status >= 400 {
				level = slog.LevelWarn
			}
			logger.Log(r.Context(), level, "http_request_completed",
				"entryPoint", "http_api",
				"request_id", reqID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", float64(dur.Microseconds())/1000.0,
			)
		}
	})
}
