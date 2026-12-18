package engine

import (
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestCorrelateCrossPillarPriority(t *testing.T) {
	tests := []struct {
		name          string
		heat          *domain.HeatEvent
		health        *domain.HealthAlert
		tag           *domain.ActiveTag
		gatewayOnline bool
		want          domain.AlertSeverity
	}{
		{
			name:          "gateway offline always P0",
			heat:          nil,
			health:        nil,
			tag:           nil,
			gatewayOnline: false,
			want:          domain.SeverityP0,
		},
		{
			name:          "tag off animal + critical heat -> P0",
			heat:          &domain.HeatEvent{Urgency: domain.HeatUrgencyCritical},
			health:        nil,
			tag:           &domain.ActiveTag{State: domain.TagStateOffAnimal, BatteryPct: 90},
			gatewayOnline: true,
			want:          domain.SeverityP0,
		},
		{
			name:          "tag offline + health index < 30 -> P0",
			heat:          nil,
			health:        &domain.HealthAlert{HealthIndexPct: 29, Severity: domain.SeverityP1},
			tag:           &domain.ActiveTag{State: domain.TagStateOffline, BatteryPct: 90},
			gatewayOnline: true,
			want:          domain.SeverityP0,
		},
		{
			name:          "tag offline + health index == 30 (not < 30) -> P1 from health severity",
			heat:          nil,
			health:        &domain.HealthAlert{HealthIndexPct: 30, Severity: domain.SeverityP1},
			tag:           &domain.ActiveTag{State: domain.TagStateOffline, BatteryPct: 90},
			gatewayOnline: true,
			want:          domain.SeverityP1,
		},
		{
			name:          "critical heat with healthy tag -> P1",
			heat:          &domain.HeatEvent{Urgency: domain.HeatUrgencyCritical},
			health:        nil,
			tag:           &domain.ActiveTag{State: domain.TagStateOK, BatteryPct: 90},
			gatewayOnline: true,
			want:          domain.SeverityP1,
		},
		{
			name:          "health P0 with healthy tag -> P1",
			heat:          nil,
			health:        &domain.HealthAlert{HealthIndexPct: 12, Severity: domain.SeverityP0},
			tag:           &domain.ActiveTag{State: domain.TagStateOK, BatteryPct: 90},
			gatewayOnline: true,
			want:          domain.SeverityP1,
		},
		{
			name:          "health P1 with nil tag -> P1",
			heat:          nil,
			health:        &domain.HealthAlert{HealthIndexPct: 45, Severity: domain.SeverityP1},
			tag:           nil,
			gatewayOnline: true,
			want:          domain.SeverityP1,
		},
		{
			name:          "tag off animal alone -> P2",
			heat:          &domain.HeatEvent{Urgency: domain.HeatUrgencyOptimal},
			health:        &domain.HealthAlert{HealthIndexPct: 70, Severity: domain.SeverityP2},
			tag:           &domain.ActiveTag{State: domain.TagStateOffAnimal, BatteryPct: 80},
			gatewayOnline: true,
			want:          domain.SeverityP2,
		},
		{
			name:          "tag offline alone -> P2",
			heat:          nil,
			health:        nil,
			tag:           &domain.ActiveTag{State: domain.TagStateOffline, BatteryPct: 80},
			gatewayOnline: true,
			want:          domain.SeverityP2,
		},
		{
			name:          "tag low battery < 15 -> P2",
			heat:          nil,
			health:        nil,
			tag:           &domain.ActiveTag{State: domain.TagStateOK, BatteryPct: 14.9},
			gatewayOnline: true,
			want:          domain.SeverityP2,
		},
		{
			name:          "tag battery exactly 15 with no critical heat/health -> P3",
			heat:          &domain.HeatEvent{Urgency: domain.HeatUrgencyOptimal},
			health:        &domain.HealthAlert{HealthIndexPct: 80, Severity: domain.SeverityP2},
			tag:           &domain.ActiveTag{State: domain.TagStateOK, BatteryPct: 15.0},
			gatewayOnline: true,
			want:          domain.SeverityP3,
		},
		{
			name:          "all nil with gateway online -> P3",
			heat:          nil,
			health:        nil,
			tag:           nil,
			gatewayOnline: true,
			want:          domain.SeverityP3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CorrelateCrossPillarPriority(tc.heat, tc.health, tc.tag, tc.gatewayOnline)
			if got != tc.want {
				t.Fatalf("CorrelateCrossPillarPriority() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSuppressByGatewayRootCause(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		gateways       []domain.Gateway
		alerts         []domain.CorrelatedAlert
		wantLen        int
		checkResult    func(t *testing.T, got []domain.CorrelatedAlert)
	}{
		{
			name:     "empty inputs return empty",
			gateways: nil,
			alerts:   nil,
			wantLen:  0,
		},
		{
			name: "all gateways offline suppresses tag offline alerts and increments existing gateway alert",
			gateways: []domain.Gateway{
				{ID: "gw-1", TenantID: "t1", FarmID: "f1", FarmName: "Farm One", Online: false, LastSeenAt: now.Add(-15 * time.Minute)},
				{ID: "gw-2", TenantID: "t1", FarmID: "f1", FarmName: "Farm One", Online: false, LastSeenAt: now.Add(-10 * time.Minute)},
			},
			alerts: []domain.CorrelatedAlert{
				{ID: "a-gw", FarmID: "f1", Category: domain.CategoryGateway, Severity: domain.SeverityP0, Title: "Gateway offline", SuppressedCount: 1},
				{ID: "a-tag-1", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP1, Title: "Tag offline > 2h"},
				{ID: "a-tag-2", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP1, Title: "Tag unreachable", Description: "Device went offline"},
				{ID: "a-tag-batt", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP2, Title: "Low battery <20%"},
				{ID: "a-health", FarmID: "f1", Category: domain.CategoryHealth, Severity: domain.SeverityP1, Title: "Health alert"},
			},
			wantLen: 3,
			checkResult: func(t *testing.T, got []domain.CorrelatedAlert) {
				if got[0].ID != "a-gw" || got[0].SuppressedCount != 3 {
					t.Fatalf("expected existing gateway alert SuppressedCount=3, got %+v", got[0])
				}
				if got[1].ID != "a-tag-batt" || got[2].ID != "a-health" {
					t.Fatalf("unexpected remaining alerts: %+v", got)
				}
			},
		},
		{
			name: "all gateways offline creates missing gateway alert when tag offline alerts suppressed",
			gateways: []domain.Gateway{
				{ID: "gw-1", TenantID: "t1", FarmID: "f1", FarmName: "Farm One", Online: false, LastSeenAt: now.Add(-20 * time.Minute)},
				{ID: "gw-2", TenantID: "t1", FarmID: "f1", FarmName: "Farm One", Online: false, LastSeenAt: now.Add(-5 * time.Minute)},
			},
			alerts: []domain.CorrelatedAlert{
				{ID: "a-tag-1", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP1, Title: "Offline"},
				{ID: "a-tag-2", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP1, Title: "Tag offline"},
				{ID: "a-off-animal", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP1, Title: "Active Tag is off animal"},
			},
			wantLen: 2,
			checkResult: func(t *testing.T, got []domain.CorrelatedAlert) {
				if got[0].ID != "a-off-animal" {
					t.Fatalf("expected off-animal alert to remain, got %+v", got[0])
				}
				gwAlert := got[1]
				if gwAlert.Category != domain.CategoryGateway || gwAlert.Severity != domain.SeverityP0 {
					t.Fatalf("expected synthesized P0 GATEWAY alert, got %+v", gwAlert)
				}
				if gwAlert.SuppressedCount != 2 {
					t.Fatalf("expected SuppressedCount=2, got %d", gwAlert.SuppressedCount)
				}
				if gwAlert.FarmID != "f1" || gwAlert.TenantID != "t1" || gwAlert.FarmName != "Farm One" {
					t.Fatalf("unexpected metadata on synthesized gateway alert: %+v", gwAlert)
				}
				if !gwAlert.CreatedAt.Equal(now.Add(-5 * time.Minute)) {
					t.Fatalf("expected latest LastSeenAt on synthesized gateway alert, got %v", gwAlert.CreatedAt)
				}
			},
		},
		{
			name: "partial gateway outage (one online) does not suppress tag offline alerts",
			gateways: []domain.Gateway{
				{ID: "gw-1", FarmID: "f1", Online: false},
				{ID: "gw-2", FarmID: "f1", Online: true},
			},
			alerts: []domain.CorrelatedAlert{
				{ID: "a-tag-1", FarmID: "f1", Category: domain.CategoryDevice, Severity: domain.SeverityP1, Title: "Tag offline > 2h"},
			},
			wantLen: 1,
			checkResult: func(t *testing.T, got []domain.CorrelatedAlert) {
				if got[0].ID != "a-tag-1" {
					t.Fatalf("expected tag offline alert preserved, got %+v", got[0])
				}
			},
		},
		{
			name: "all gateways offline with no tag offline alerts does not create synthetic alert",
			gateways: []domain.Gateway{
				{ID: "gw-1", FarmID: "f1", Online: false},
			},
			alerts: []domain.CorrelatedAlert{
				{ID: "a-heat", FarmID: "f1", Category: domain.CategoryHeat, Severity: domain.SeverityP1, Title: "Heat"},
			},
			wantLen: 1,
			checkResult: func(t *testing.T, got []domain.CorrelatedAlert) {
				if got[0].ID != "a-heat" {
					t.Fatalf("expected heat alert preserved, got %+v", got[0])
				}
			},
		},
		{
			name: "multi-farm isolation suppresses only affected farm",
			gateways: []domain.Gateway{
				{ID: "gw-f1", TenantID: "t1", FarmID: "f1", FarmName: "F1", Online: false},
				{ID: "gw-f2", TenantID: "t1", FarmID: "f2", FarmName: "F2", Online: true},
			},
			alerts: []domain.CorrelatedAlert{
				{ID: "f1-tag", FarmID: "f1", Category: domain.CategoryDevice, Title: "Offline"},
				{ID: "f2-tag", FarmID: "f2", Category: domain.CategoryDevice, Title: "Offline"},
				{ID: "f3-tag", FarmID: "f3", Category: domain.CategoryDevice, Title: "Offline"},
			},
			wantLen: 3,
			checkResult: func(t *testing.T, got []domain.CorrelatedAlert) {
				if got[0].ID != "f2-tag" || got[1].ID != "f3-tag" {
					t.Fatalf("expected f2 and f3 alerts kept, got %+v", got)
				}
				if got[2].Category != domain.CategoryGateway || got[2].FarmID != "f1" || got[2].SuppressedCount != 1 {
					t.Fatalf("expected synthesized gateway alert for f1 with count 1, got %+v", got[2])
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SuppressByGatewayRootCause(tc.gateways, tc.alerts)
			if len(got) != tc.wantLen {
				t.Fatalf("SuppressByGatewayRootCause() len = %d, want %d; got=%+v", len(got), tc.wantLen, got)
			}
			if tc.checkResult != nil {
				tc.checkResult(t, got)
			}
		})
	}
}

func TestShouldThrottleAlert(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	cooldown := 30 * time.Minute

	sent15mAgo := now.Add(-15 * time.Minute)
	sent30mAgo := now.Add(-30 * time.Minute)
	sent45mAgo := now.Add(-45 * time.Minute)
	sentFuture := now.Add(5 * time.Minute)

	tests := []struct {
		name       string
		lastSentAt *time.Time
		cooldown   time.Duration
		want       bool
	}{
		{name: "nil lastSentAt never throttled", lastSentAt: nil, cooldown: cooldown, want: false},
		{name: "within cooldown throttled", lastSentAt: &sent15mAgo, cooldown: cooldown, want: true},
		{name: "exact cooldown boundary not throttled", lastSentAt: &sent30mAgo, cooldown: cooldown, want: false},
		{name: "past cooldown not throttled", lastSentAt: &sent45mAgo, cooldown: cooldown, want: false},
		{name: "zero cooldown not throttled when sent in past", lastSentAt: &sent15mAgo, cooldown: 0, want: false},
		{name: "future lastSentAt throttled", lastSentAt: &sentFuture, cooldown: cooldown, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ShouldThrottleAlert(tc.lastSentAt, tc.cooldown, now)
			if got != tc.want {
				t.Fatalf("ShouldThrottleAlert() = %v, want %v", got, tc.want)
			}
		})
	}
}
