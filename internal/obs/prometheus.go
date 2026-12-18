package obs

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// PrometheusText formats collected HTTP RED, DLQ, and circuit-breaker telemetry
// into Prometheus text exposition format (version 0.0.4).
func (m *Metrics) PrometheusText(cbState string, now time.Time) string {
	snap := m.Snapshot(cbState, now)
	cbOpen := 0
	if strings.EqualFold(snap.CircuitBreakerState, "OPEN") {
		cbOpen = 1
	}

	var b strings.Builder
	b.WriteString("# HELP livestock_http_requests_total Total HTTP requests handled.\n")
	b.WriteString("# TYPE livestock_http_requests_total counter\n")
	b.WriteString(fmt.Sprintf("livestock_http_requests_total %d\n", snap.TotalRequests))

	b.WriteString("# HELP livestock_http_errors_total Total HTTP requests returning status >= 400.\n")
	b.WriteString("# TYPE livestock_http_errors_total counter\n")
	b.WriteString(fmt.Sprintf("livestock_http_errors_total %d\n", snap.ErrorRequests))

	b.WriteString("# HELP livestock_dlq_rejected_total Total telemetry payloads rejected to DLQ.\n")
	b.WriteString("# TYPE livestock_dlq_rejected_total counter\n")
	b.WriteString(fmt.Sprintf("livestock_dlq_rejected_total %d\n", snap.DLQRejectedTotal))

	b.WriteString("# HELP livestock_circuit_breaker_open 1 if upstream sync circuit breaker is OPEN.\n")
	b.WriteString("# TYPE livestock_circuit_breaker_open gauge\n")
	b.WriteString(fmt.Sprintf("livestock_circuit_breaker_open %d\n", cbOpen))

	b.WriteString("# HELP livestock_route_requests_total HTTP requests by route pattern.\n")
	b.WriteString("# TYPE livestock_route_requests_total counter\n")
	b.WriteString("# HELP livestock_route_avg_latency_ms Average route latency in milliseconds.\n")
	b.WriteString("# TYPE livestock_route_avg_latency_ms gauge\n")

	keys := make([]string, 0, len(snap.ByRoute))
	for k := range snap.ByRoute {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rm := snap.ByRoute[k]
		escRoute := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(k)
		b.WriteString(fmt.Sprintf("livestock_route_requests_total{route=%q} %d\n", escRoute, rm.Requests))
		b.WriteString(fmt.Sprintf("livestock_route_avg_latency_ms{route=%q} %.3f\n", escRoute, rm.AvgLatencyMs))
	}
	return b.String()
}
