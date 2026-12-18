package engine

import (
	"testing"

	"livestock-monitor/internal/domain"
)

func makeBehaviors(abnormal ...domain.BehaviorName) []domain.BehaviorStatus {
	set := make(map[domain.BehaviorName]bool, len(abnormal))
	for _, name := range abnormal {
		set[name] = true
	}
	all := []domain.BehaviorName{
		domain.BehaviorRumination,
		domain.BehaviorFeeding,
		domain.BehaviorResting,
		domain.BehaviorStanding,
		domain.BehaviorActivity,
	}
	out := make([]domain.BehaviorStatus, 0, len(all))
	for _, name := range all {
		state := domain.BehaviorNoChange
		if set[name] {
			state = domain.BehaviorAbnormal
		}
		out = append(out, domain.BehaviorStatus{Name: name, State: state})
	}
	return out
}

func TestEvaluateHealthSeverity(t *testing.T) {
	tests := []struct {
		name           string
		healthIndexPct int
		trend          domain.HealthTrend
		durationHours  int
		behaviors      []domain.BehaviorStatus
		want           domain.AlertSeverity
	}{
		{
			name:           "P0 when healthIndexPct <= 15 regardless of behaviors",
			healthIndexPct: 15,
			trend:          domain.TrendStable,
			durationHours:  1,
			behaviors:      nil,
			want:           domain.SeverityP0,
		},
		{
			name:           "P0 when healthIndexPct <= 30 and 4 abnormal behaviors",
			healthIndexPct: 30,
			trend:          domain.TrendStable,
			durationHours:  2,
			behaviors:      makeBehaviors(domain.BehaviorRumination, domain.BehaviorFeeding, domain.BehaviorResting, domain.BehaviorStanding),
			want:           domain.SeverityP0,
		},
		{
			name:           "P1 when healthIndexPct is 30 and only 3 abnormal behaviors",
			healthIndexPct: 30,
			trend:          domain.TrendIncreasing,
			durationHours:  2,
			behaviors:      makeBehaviors(domain.BehaviorRumination, domain.BehaviorFeeding, domain.BehaviorResting),
			want:           domain.SeverityP1,
		},
		{
			name:           "P1 when healthIndexPct <= 50 boundary",
			healthIndexPct: 50,
			trend:          domain.TrendStable,
			durationHours:  3,
			behaviors:      nil,
			want:           domain.SeverityP1,
		},
		{
			name:           "P1 when trend decreasing and 2 abnormal behaviors with high health index",
			healthIndexPct: 75,
			trend:          domain.TrendDecreasing,
			durationHours:  4,
			behaviors:      makeBehaviors(domain.BehaviorRumination, domain.BehaviorFeeding),
			want:           domain.SeverityP1,
		},
		{
			name:           "P2 when trend decreasing and 1 abnormal behavior with high health index",
			healthIndexPct: 75,
			trend:          domain.TrendDecreasing,
			durationHours:  4,
			behaviors:      makeBehaviors(domain.BehaviorRumination),
			want:           domain.SeverityP2,
		},
		{
			name:           "P2 when trend stable and 3 abnormal behaviors with high health index",
			healthIndexPct: 80,
			trend:          domain.TrendStable,
			durationHours:  2,
			behaviors:      makeBehaviors(domain.BehaviorRumination, domain.BehaviorFeeding, domain.BehaviorActivity),
			want:           domain.SeverityP2,
		},
		{
			name:           "P3 when healthy index and zero abnormal behaviors",
			healthIndexPct: 85,
			trend:          domain.TrendIncreasing,
			durationHours:  1,
			behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorRecovered},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorNoChange},
			},
			want: domain.SeverityP3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateHealthSeverity(tc.healthIndexPct, tc.trend, tc.durationHours, tc.behaviors)
			if got != tc.want {
				t.Fatalf("EvaluateHealthSeverity() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectSuspectedInjury(t *testing.T) {
	tests := []struct {
		name           string
		healthIndexPct int
		trend          domain.HealthTrend
		durationHours  int
		behaviors      []domain.BehaviorStatus
		wantSuspected  bool
	}{
		{
			name:           "suspected when standing and activity abnormal",
			healthIndexPct: 75,
			trend:          domain.TrendStable,
			durationHours:  1,
			behaviors:      makeBehaviors(domain.BehaviorStanding, domain.BehaviorActivity),
			wantSuspected:  true,
		},
		{
			name:           "suspected when standing and resting abnormal",
			healthIndexPct: 75,
			trend:          domain.TrendStable,
			durationHours:  1,
			behaviors:      makeBehaviors(domain.BehaviorStanding, domain.BehaviorResting),
			wantSuspected:  true,
		},
		{
			name:           "not suspected when standing and rumination abnormal only",
			healthIndexPct: 75,
			trend:          domain.TrendStable,
			durationHours:  1,
			behaviors:      makeBehaviors(domain.BehaviorStanding, domain.BehaviorRumination),
			wantSuspected:  false,
		},
		{
			name:           "not suspected when activity and resting abnormal without standing",
			healthIndexPct: 75,
			trend:          domain.TrendStable,
			durationHours:  1,
			behaviors:      makeBehaviors(domain.BehaviorActivity, domain.BehaviorResting),
			wantSuspected:  false,
		},
		{
			name:           "suspected when healthIndex <= 35, decreasing, duration >= 6h",
			healthIndexPct: 35,
			trend:          domain.TrendDecreasing,
			durationHours:  6,
			behaviors:      nil,
			wantSuspected:  true,
		},
		{
			name:           "not suspected when healthIndex == 36 with decreasing and >= 6h",
			healthIndexPct: 36,
			trend:          domain.TrendDecreasing,
			durationHours:  6,
			behaviors:      nil,
			wantSuspected:  false,
		},
		{
			name:           "not suspected when trend stable despite low healthIndex and >= 6h",
			healthIndexPct: 30,
			trend:          domain.TrendStable,
			durationHours:  8,
			behaviors:      nil,
			wantSuspected:  false,
		},
		{
			name:           "not suspected when duration == 5h despite low healthIndex and decreasing",
			healthIndexPct: 30,
			trend:          domain.TrendDecreasing,
			durationHours:  5,
			behaviors:      nil,
			wantSuspected:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := DetectSuspectedInjury(tc.healthIndexPct, tc.trend, tc.durationHours, tc.behaviors)
			if got != tc.wantSuspected {
				t.Fatalf("DetectSuspectedInjury() = (%v, %q), want %v", got, reason, tc.wantSuspected)
			}
			if tc.wantSuspected && reason == "" {
				t.Fatalf("DetectSuspectedInjury() expected non-empty reason when suspected is true")
			}
			if !tc.wantSuspected && reason != "" {
				t.Fatalf("DetectSuspectedInjury() expected empty reason when suspected is false, got %q", reason)
			}
		})
	}
}

func TestTransitionTriageState(t *testing.T) {
	tests := []struct {
		name    string
		current domain.TriageState
		next    domain.TriageState
		role    domain.Role
		wantErr bool
	}{
		// Allowed forward transitions with allowed roles
		{name: "NEW -> INVESTIGATING by VET_BREEDER", current: domain.TriageNew, next: domain.TriageInvestigating, role: domain.RoleVetBreeder, wantErr: false},
		{name: "NEW -> TREATING by FARM_MANAGER", current: domain.TriageNew, next: domain.TriageTreating, role: domain.RoleFarmManager, wantErr: false},
		{name: "NEW -> RECOVERED by SYSTEM_OWNER", current: domain.TriageNew, next: domain.TriageRecovered, role: domain.RoleSystemOwner, wantErr: false},
		{name: "INVESTIGATING -> TREATING by VET_BREEDER", current: domain.TriageInvestigating, next: domain.TriageTreating, role: domain.RoleVetBreeder, wantErr: false},
		{name: "INVESTIGATING -> RECOVERED by FARM_MANAGER", current: domain.TriageInvestigating, next: domain.TriageRecovered, role: domain.RoleFarmManager, wantErr: false},
		{name: "TREATING -> RECOVERED by SYSTEM_OWNER", current: domain.TriageTreating, next: domain.TriageRecovered, role: domain.RoleSystemOwner, wantErr: false},

		// Forbidden roles
		{name: "DEVICE_TECH forbidden", current: domain.TriageNew, next: domain.TriageInvestigating, role: domain.RoleDeviceTech, wantErr: true},
		{name: "unknown role forbidden", current: domain.TriageNew, next: domain.TriageInvestigating, role: domain.Role("GUEST"), wantErr: true},
		{name: "empty role forbidden", current: domain.TriageNew, next: domain.TriageInvestigating, role: "", wantErr: true},

		// Disallowed backwards / self / out-of-recovered transitions
		{name: "NEW -> NEW self transition disallowed", current: domain.TriageNew, next: domain.TriageNew, role: domain.RoleVetBreeder, wantErr: true},
		{name: "INVESTIGATING -> NEW backwards disallowed", current: domain.TriageInvestigating, next: domain.TriageNew, role: domain.RoleVetBreeder, wantErr: true},
		{name: "TREATING -> INVESTIGATING backwards disallowed", current: domain.TriageTreating, next: domain.TriageInvestigating, role: domain.RoleVetBreeder, wantErr: true},
		{name: "TREATING -> NEW backwards disallowed", current: domain.TriageTreating, next: domain.TriageNew, role: domain.RoleSystemOwner, wantErr: true},
		{name: "RECOVERED -> TREATING out of terminal disallowed", current: domain.TriageRecovered, next: domain.TriageTreating, role: domain.RoleSystemOwner, wantErr: true},
		{name: "RECOVERED -> NEW out of terminal disallowed", current: domain.TriageRecovered, next: domain.TriageNew, role: domain.RoleVetBreeder, wantErr: true},
		{name: "unknown current state disallowed", current: domain.TriageState("UNKNOWN"), next: domain.TriageRecovered, role: domain.RoleSystemOwner, wantErr: true},
		{name: "unknown next state disallowed", current: domain.TriageNew, next: domain.TriageState("UNKNOWN"), role: domain.RoleSystemOwner, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := TransitionTriageState(tc.current, tc.next, tc.role)
			if (err != nil) != tc.wantErr {
				t.Fatalf("TransitionTriageState(%q, %q, %q) error = %v, wantErr = %v",
					tc.current, tc.next, tc.role, err, tc.wantErr)
			}
		})
	}
}
