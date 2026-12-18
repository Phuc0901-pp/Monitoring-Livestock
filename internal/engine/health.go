package engine

import (
	"fmt"

	"livestock-monitor/internal/domain"
)

var allowedTriageRoles = map[domain.Role]struct{}{
	domain.RoleSystemOwner: {},
	domain.RoleFarmManager: {},
	domain.RoleVetBreeder:  {},
}

var allowedTriageTransitions = map[domain.TriageState]map[domain.TriageState]struct{}{
	domain.TriageNew: {
		domain.TriageInvestigating: {},
		domain.TriageTreating:      {},
		domain.TriageRecovered:     {},
	},
	domain.TriageInvestigating: {
		domain.TriageTreating:  {},
		domain.TriageRecovered: {},
	},
	domain.TriageTreating: {
		domain.TriageRecovered: {},
	},
}

func countAbnormalBehaviors(behaviors []domain.BehaviorStatus) int {
	count := 0
	for _, b := range behaviors {
		if b.State == domain.BehaviorAbnormal {
			count++
		}
	}
	return count
}

// EvaluateHealthSeverity computes the clinical AlertSeverity tier from the
// animal's health index, 6h trend, alert duration, and abnormal behaviors.
func EvaluateHealthSeverity(healthIndexPct int, trend domain.HealthTrend, durationHours int, behaviors []domain.BehaviorStatus) domain.AlertSeverity {
	_ = durationHours
	abnormalCount := countAbnormalBehaviors(behaviors)

	if healthIndexPct <= 15 || (healthIndexPct <= 30 && abnormalCount >= 4) {
		return domain.SeverityP0
	}
	if healthIndexPct <= 50 || (trend == domain.TrendDecreasing && abnormalCount >= 2) {
		return domain.SeverityP1
	}
	if abnormalCount >= 1 {
		return domain.SeverityP2
	}
	return domain.SeverityP3
}

// DetectSuspectedInjury flags potential injury or lameness based on correlated
// behavioral anomalies (Standing + Activity/Resting) or sustained low health
// index with a decreasing trend.
func DetectSuspectedInjury(healthIndexPct int, trend domain.HealthTrend, durationHours int, behaviors []domain.BehaviorStatus) (bool, string) {
	var standingAbnormal, activityAbnormal, restingAbnormal bool
	for _, b := range behaviors {
		if b.State != domain.BehaviorAbnormal {
			continue
		}
		switch b.Name {
		case domain.BehaviorStanding:
			standingAbnormal = true
		case domain.BehaviorActivity:
			activityAbnormal = true
		case domain.BehaviorResting:
			restingAbnormal = true
		}
	}

	if standingAbnormal && (activityAbnormal || restingAbnormal) {
		return true, "Abnormal standing combined with abnormal activity or resting"
	}
	if healthIndexPct <= 35 && trend == domain.TrendDecreasing && durationHours >= 6 {
		return true, "Health index <=35% with decreasing trend for >=6h"
	}
	return false, ""
}

// TransitionTriageState enforces RBAC and the strict forward veterinary triage FSM:
// NEW -> {INVESTIGATING, TREATING, RECOVERED},
// INVESTIGATING -> {TREATING, RECOVERED},
// TREATING -> {RECOVERED}.
func TransitionTriageState(current, next domain.TriageState, role domain.Role) error {
	if _, ok := allowedTriageRoles[role]; !ok {
		return fmt.Errorf("role %q is forbidden from updating veterinary triage", role)
	}
	targets, ok := allowedTriageTransitions[current]
	if !ok {
		return fmt.Errorf("triage state %q allows no further transitions", current)
	}
	if _, allowed := targets[next]; !allowed {
		return fmt.Errorf("invalid triage state transition from %q to %q", current, next)
	}
	return nil
}
