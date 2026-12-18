// Package engine implements core domain decision logic across livestock
// reproduction, veterinary health triage, device diagnostics, and cross-pillar
// alert correlation.
package engine

import (
	"time"

	"livestock-monitor/internal/domain"
)

const (
	// DefaultGestationDays is the standard bovine gestation period.
	DefaultGestationDays = 283

	criticalHeatWindowHours    = 4.0
	anestrousDefaultThreshold  = 90
	anestrousPostVWPBufferDays = 30
)

// CalculateAIWindowRemainingHours returns the remaining hours until windowEnd
// relative to now, returning a negative value if the AI window has expired.
func CalculateAIWindowRemainingHours(windowEnd, now time.Time) float64 {
	return windowEnd.Sub(now).Hours()
}

// ClassifyHeatUrgency maps remaining AI window hours and insemination status
// into a HeatUrgency tier.
func ClassifyHeatUrgency(remainingHours float64, isInseminated bool) domain.HeatUrgency {
	if isInseminated {
		return domain.HeatUrgencyInseminated
	}
	if remainingHours < 0 {
		return domain.HeatUrgencyExpired
	}
	if remainingHours <= criticalHeatWindowHours {
		return domain.HeatUrgencyCritical
	}
	return domain.HeatUrgencyOptimal
}

// ClassifyReproIssue determines the highest-priority reproductive anomaly:
// Pregnancy loss > Irregular heats > Anestrous (daysSinceLastAI > vwpDays+30,
// or >= 90 when vwpDays <= 0).
func ClassifyReproIssue(daysSinceLastAI int, irregularHeats bool, pregnancyLoss bool, vwpDays int) (domain.ReproIssueType, bool) {
	if pregnancyLoss {
		return domain.ReproIssuePregnancyLoss, true
	}
	if irregularHeats {
		return domain.ReproIssueIrregularHeats, true
	}
	if vwpDays <= 0 {
		if daysSinceLastAI >= anestrousDefaultThreshold {
			return domain.ReproIssueAnestrous, true
		}
		return "", false
	}
	if daysSinceLastAI > vwpDays+anestrousPostVWPBufferDays {
		return domain.ReproIssueAnestrous, true
	}
	return "", false
}

// CalculateExpectedCalving projects the expected calving timestamp in UTC from
// lastAI, defaulting gestationDays to 283 when <= 0.
func CalculateExpectedCalving(lastAI time.Time, gestationDays int) time.Time {
	if gestationDays <= 0 {
		gestationDays = DefaultGestationDays
	}
	return lastAI.UTC().AddDate(0, 0, gestationDays)
}

// IsDueToCalveWithinDays reports whether expectedCalving falls within
// [now, now + withinDays*24h].
func IsDueToCalveWithinDays(expectedCalving, now time.Time, withinDays int) bool {
	if withinDays < 0 {
		return false
	}
	delta := expectedCalving.Sub(now)
	return delta >= 0 && delta <= time.Duration(withinDays)*24*time.Hour
}
