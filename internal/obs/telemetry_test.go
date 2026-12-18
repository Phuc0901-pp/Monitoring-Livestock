package obs

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetricsREDAndDLQ(t *testing.T) {
	m := NewMetrics()
	now := time.Date(2026, 12, 18, 5, 30, 0, 0, time.UTC)

	m.RecordHTTP("GET /api/v1/overview", http.StatusOK, 10*time.Millisecond)
	m.RecordHTTP("GET /api/v1/overview", http.StatusOK, 30*time.Millisecond)
	m.RecordHTTP("POST /api/v1/ingest/telemetry", http.StatusUnprocessableEntity, 5*time.Millisecond)
	m.RecordHTTP("GET /api/v1/boom", http.StatusInternalServerError, 12*time.Millisecond)
	m.RecordDLQ()
	m.RecordDLQ()

	snap := m.Snapshot("HALF_OPEN", now)
	if snap.TotalRequests != 4 {
		t.Fatalf("TotalRequests = %d, want 4", snap.TotalRequests)
	}
	if snap.ErrorRequests != 2 {
		t.Fatalf("ErrorRequests = %d, want 2", snap.ErrorRequests)
	}
	if snap.DLQRejectedTotal != 2 {
		t.Fatalf("DLQRejectedTotal = %d, want 2", snap.DLQRejectedTotal)
	}
	if snap.CircuitBreakerState != "HALF_OPEN" {
		t.Fatalf("CircuitBreakerState = %q, want HALF_OPEN", snap.CircuitBreakerState)
	}

	ov := snap.ByRoute["GET /api/v1/overview"]
	if ov.Requests != 2 || ov.Status2xx != 2 || ov.AvgLatencyMs != 20 || ov.MaxLatencyMs != 30 {
		t.Fatalf("unexpected overview route metrics: %+v", ov)
	}
	ing := snap.ByRoute["POST /api/v1/ingest/telemetry"]
	if ing.Status4xx != 1 || ing.Errors != 1 {
		t.Fatalf("unexpected ingest route metrics: %+v", ing)
	}
	boom := snap.ByRoute["GET /api/v1/boom"]
	if boom.Status5xx != 1 || boom.Errors != 1 {
		t.Fatalf("unexpected boom route metrics: %+v", boom)
	}
}

func TestRequestIDMiddlewarePropagationAndStructuredLogging(t *testing.T) {
	var logBuf bytes.Buffer
	logger := NewLogger(&logBuf)
	m := NewMetrics()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /api/v1/fail", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	h := RequestIDMiddleware(logger, m, nil, mux)

	// Case 1: generates X-Request-ID when absent.
	rr1 := httptest.NewRecorder()
	h.ServeHTTP(rr1, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	genID := rr1.Header().Get("X-Request-ID")
	if !strings.HasPrefix(genID, "req-") || len(genID) < 12 {
		t.Fatalf("expected generated req- ID, got %q", genID)
	}

	// Case 2: preserves caller X-Request-ID and emits JSON log line with entryPoint.
	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/fail", nil)
	req2.Header.Set("X-Request-ID", "trace-abc-123")
	h.ServeHTTP(rr2, req2)
	if rr2.Header().Get("X-Request-ID") != "trace-abc-123" {
		t.Fatalf("expected preserved request ID, got %q", rr2.Header().Get("X-Request-ID"))
	}

	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON log lines, got %d: %s", len(lines), logBuf.String())
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &entry); err != nil {
		t.Fatalf("invalid JSON log line: %v", err)
	}
	if entry["entryPoint"] != "http_api" || entry["request_id"] != "trace-abc-123" || entry["level"] != "WARN" {
		t.Fatalf("unexpected structured log entry: %+v", entry)
	}
}
