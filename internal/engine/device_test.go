package engine

import (
	"math"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestEvaluateTagHealth(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-30 * time.Minute)

	tests := []struct {
		name        string
		state       domain.ActiveTagState
		batteryPct  float64
		rssiDbm     float64
		lastSeenAt  time.Time
		wantSev     domain.AlertSeverity
		wantSummary string
	}{
		{
			name:        "off animal takes priority over everything",
			state:       domain.TagStateOffAnimal,
			batteryPct:  5,
			rssiDbm:     -110,
			lastSeenAt:  now.Add(-5 * time.Hour),
			wantSev:     domain.SeverityP1,
			wantSummary: "Active Tag off animal",
		},
		{
			name:        "offline state returns P1",
			state:       domain.TagStateOffline,
			batteryPct:  90,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP1,
			wantSummary: "Tag offline > 2h",
		},
		{
			name:        "stale lastSeenAt > 2h returns P1 even with OK state",
			state:       domain.TagStateOK,
			batteryPct:  90,
			rssiDbm:     -60,
			lastSeenAt:  now.Add(-2*time.Hour - time.Second),
			wantSev:     domain.SeverityP1,
			wantSummary: "Tag offline > 2h",
		},
		{
			name:        "exact 2h boundary is not offline",
			state:       domain.TagStateOK,
			batteryPct:  90,
			rssiDbm:     -60,
			lastSeenAt:  now.Add(-2 * time.Hour),
			wantSev:     "",
			wantSummary: "OK",
		},
		{
			name:        "critical low battery < 10% returns P1",
			state:       domain.TagStateOK,
			batteryPct:  9.9,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP1,
			wantSummary: "Critical low battery <10%",
		},
		{
			name:        "battery exactly 10% falls into < 20% P2",
			state:       domain.TagStateOK,
			batteryPct:  10.0,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP2,
			wantSummary: "Low battery <20%",
		},
		{
			name:        "low battery < 20% returns P2",
			state:       domain.TagStateOK,
			batteryPct:  19.9,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP2,
			wantSummary: "Low battery <20%",
		},
		{
			name:        "battery exactly 20% is healthy",
			state:       domain.TagStateOK,
			batteryPct:  20.0,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     "",
			wantSummary: "OK",
		},
		{
			name:        "weak RSSI < -85 returns P3",
			state:       domain.TagStateOK,
			batteryPct:  80,
			rssiDbm:     -85.1,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP3,
			wantSummary: "Weak RSSI <-85 dBm",
		},
		{
			name:        "RSSI exactly -85 is healthy",
			state:       domain.TagStateOK,
			batteryPct:  80,
			rssiDbm:     -85.0,
			lastSeenAt:  recent,
			wantSev:     "",
			wantSummary: "OK",
		},
		{
			name:        "warranty state returns P3",
			state:       domain.TagStateWarranty,
			batteryPct:  80,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP3,
			wantSummary: string(domain.TagStateWarranty),
		},
		{
			name:        "not paired state returns P3",
			state:       domain.TagStateNotPaired,
			batteryPct:  80,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP3,
			wantSummary: string(domain.TagStateNotPaired),
		},
		{
			name:        "unknown state returns P3",
			state:       domain.ActiveTagState("Unknown"),
			batteryPct:  80,
			rssiDbm:     -60,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP3,
			wantSummary: "Unknown tag state",
		},
		{
			name:        "healthy tag returns empty severity and OK",
			state:       domain.TagStateOK,
			batteryPct:  88,
			rssiDbm:     -65,
			lastSeenAt:  recent,
			wantSev:     "",
			wantSummary: "OK",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotSev, gotSummary := EvaluateTagHealth(tc.state, tc.batteryPct, tc.rssiDbm, tc.lastSeenAt, now)
			if gotSev != tc.wantSev || gotSummary != tc.wantSummary {
				t.Fatalf("EvaluateTagHealth() = (%q, %q), want (%q, %q)", gotSev, gotSummary, tc.wantSev, tc.wantSummary)
			}
		})
	}
}

func TestEvaluateGatewayHealth(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-2 * time.Minute)

	tests := []struct {
		name        string
		online      bool
		supplyV     float64
		batteryV    float64
		lastSeenAt  time.Time
		wantSev     domain.AlertSeverity
		wantSummary string
	}{
		{
			name:        "offline flag returns P0",
			online:      false,
			supplyV:     12.5,
			batteryV:    4.1,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP0,
			wantSummary: "Gateway offline",
		},
		{
			name:        "stale lastSeenAt > 10m returns P0",
			online:      true,
			supplyV:     12.5,
			batteryV:    4.1,
			lastSeenAt:  now.Add(-10*time.Minute - time.Second),
			wantSev:     domain.SeverityP0,
			wantSummary: "Gateway offline",
		},
		{
			name:        "exact 10m boundary is healthy",
			online:      true,
			supplyV:     12.5,
			batteryV:    4.1,
			lastSeenAt:  now.Add(-10 * time.Minute),
			wantSev:     "",
			wantSummary: "OK",
		},
		{
			name:        "low supply voltage < 10.5 returns P1",
			online:      true,
			supplyV:     10.4,
			batteryV:    4.1,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP1,
			wantSummary: "Low supply voltage",
		},
		{
			name:        "supply voltage zero ignored, low battery < 3.3 returns P2",
			online:      true,
			supplyV:     0,
			batteryV:    3.29,
			lastSeenAt:  recent,
			wantSev:     domain.SeverityP2,
			wantSummary: "Low backup battery",
		},
		{
			name:        "supply voltage 10.5 and battery 3.3 are healthy",
			online:      true,
			supplyV:     10.5,
			batteryV:    3.3,
			lastSeenAt:  recent,
			wantSev:     "",
			wantSummary: "OK",
		},
		{
			name:        "battery voltage zero ignored when supply healthy",
			online:      true,
			supplyV:     12.0,
			batteryV:    0,
			lastSeenAt:  recent,
			wantSev:     "",
			wantSummary: "OK",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotSev, gotSummary := EvaluateGatewayHealth(tc.online, tc.supplyV, tc.batteryV, tc.lastSeenAt, now)
			if gotSev != tc.wantSev || gotSummary != tc.wantSummary {
				t.Fatalf("EvaluateGatewayHealth() = (%q, %q), want (%q, %q)", gotSev, gotSummary, tc.wantSev, tc.wantSummary)
			}
		})
	}
}

func TestCalculateDeviceUptimePct(t *testing.T) {
	tests := []struct {
		name          string
		onlineMinutes float64
		totalMinutes  float64
		want          float64
	}{
		{name: "zero totalMinutes returns 0", onlineMinutes: 100, totalMinutes: 0, want: 0},
		{name: "negative totalMinutes returns 0", onlineMinutes: 100, totalMinutes: -60, want: 0},
		{name: "NaN totalMinutes returns 0", onlineMinutes: 100, totalMinutes: math.NaN(), want: 0},
		{name: "NaN onlineMinutes returns 0", onlineMinutes: math.NaN(), totalMinutes: 100, want: 0},
		{name: "negative onlineMinutes clamped to 0", onlineMinutes: -10, totalMinutes: 100, want: 0},
		{name: "onlineMinutes > totalMinutes clamped to 100", onlineMinutes: 120, totalMinutes: 100, want: 100},
		{name: "exact 100%", onlineMinutes: 43200, totalMinutes: 43200, want: 100},
		{name: "rounded to 2 decimals", onlineMinutes: 2, totalMinutes: 3, want: 66.67},
		{name: "99.946 rounds to 99.95", onlineMinutes: 999.46, totalMinutes: 1000, want: 99.95},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateDeviceUptimePct(tc.onlineMinutes, tc.totalMinutes)
			if got != tc.want {
				t.Fatalf("CalculateDeviceUptimePct(%v, %v) = %v, want %v", tc.onlineMinutes, tc.totalMinutes, got, tc.want)
			}
		})
	}
}

func TestCalculateMTTRHours(t *testing.T) {
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		openedAt   time.Time
		resolvedAt time.Time
		want       float64
	}{
		{
			name:       "resolved before opened returns 0",
			openedAt:   base,
			resolvedAt: base.Add(-time.Minute),
			want:       0,
		},
		{
			name:       "resolved at same instant returns 0",
			openedAt:   base,
			resolvedAt: base,
			want:       0,
		},
		{
			name:       "exact 2.5 hours",
			openedAt:   base,
			resolvedAt: base.Add(2*time.Hour + 30*time.Minute),
			want:       2.5,
		},
		{
			name:       "20 minutes rounds to 0.33 hours",
			openedAt:   base,
			resolvedAt: base.Add(20 * time.Minute),
			want:       0.33,
		},
		{
			name:       "40 minutes rounds to 0.67 hours",
			openedAt:   base,
			resolvedAt: base.Add(40 * time.Minute),
			want:       0.67,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateMTTRHours(tc.openedAt, tc.resolvedAt)
			if got != tc.want {
				t.Fatalf("CalculateMTTRHours() = %v, want %v", got, tc.want)
			}
		})
	}
}
