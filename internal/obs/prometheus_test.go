package obs

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPrometheusTextExposition(t *testing.T) {
	m := NewMetrics()
	m.RecordHTTP("GET /api/v1/overview", http.StatusOK, 12*time.Millisecond)
	m.RecordHTTP("POST /api/v1/ingest/telemetry", http.StatusUnprocessableEntity, 4*time.Millisecond)
	m.RecordDLQ()

	txt := m.PrometheusText("OPEN", time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	checks := []string{
		"livestock_http_requests_total 2",
		"livestock_http_errors_total 1",
		"livestock_dlq_rejected_total 1",
		"livestock_circuit_breaker_open 1",
		`livestock_route_requests_total{route="GET /api/v1/overview"} 1`,
	}
	for _, want := range checks {
		if !strings.Contains(txt, want) {
			t.Fatalf("missing %q in Prometheus output:\n%s", want, txt)
		}
	}
}
