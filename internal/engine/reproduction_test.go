package engine

import (
	"math"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestCalculateAIWindowRemainingHours(t *testing.T) {
	base := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		windowEnd time.Time
		now       time.Time
		want      float64
	}{
		{
			name:      "positive remaining 6.5 hours",
			windowEnd: base.Add(6*time.Hour + 30*time.Minute),
			now:       base,
			want:      6.5,
		},
		{
			name:      "exact boundary zero",
			windowEnd: base,
			now:       base,
			want:      0.0,
		},
		{
			name:      "expired negative 2.25 hours",
			windowEnd: base.Add(-2*time.Hour - 15*time.Minute),
			now:       base,
			want:      -2.25,
		},
		{
			name:      "different timezones compared accurately",
			windowEnd: base.In(time.FixedZone("ICT", 7*3600)).Add(4 * time.Hour),
			now:       base,
			want:      4.0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateAIWindowRemainingHours(tc.windowEnd, tc.now)
			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("CalculateAIWindowRemainingHours() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClassifyHeatUrgency(t *testing.T) {
	tests := []struct {
		name           string
		remainingHours float64
		isInseminated  bool
		want           domain.HeatUrgency
	}{
		{name: "inseminated overrides expired", remainingHours: -5, isInseminated: true, want: domain.HeatUrgencyInseminated},
		{name: "inseminated overrides critical", remainingHours: 1.5, isInseminated: true, want: domain.HeatUrgencyInseminated},
		{name: "inseminated overrides optimal", remainingHours: 12, isInseminated: true, want: domain.HeatUrgencyInseminated},
		{name: "expired negative small", remainingHours: -0.01, isInseminated: false, want: domain.HeatUrgencyExpired},
		{name: "critical at zero boundary", remainingHours: 0, isInseminated: false, want: domain.HeatUrgencyCritical},
		{name: "critical at 4.0 boundary", remainingHours: 4.0, isInseminated: false, want: domain.HeatUrgencyCritical},
		{name: "optimal just above 4.0", remainingHours: 4.01, isInseminated: false, want: domain.HeatUrgencyOptimal},
		{name: "optimal high remaining", remainingHours: 16.0, isInseminated: false, want: domain.HeatUrgencyOptimal},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyHeatUrgency(tc.remainingHours, tc.isInseminated)
			if got != tc.want {
				t.Fatalf("ClassifyHeatUrgency(%v, %v) = %q, want %q", tc.remainingHours, tc.isInseminated, got, tc.want)
			}
		})
	}
}

func TestClassifyReproIssue(t *testing.T) {
	tests := []struct {
		name            string
		daysSinceLastAI int
		irregularHeats  bool
		pregnancyLoss   bool
		vwpDays         int
		wantType        domain.ReproIssueType
		wantIssue       bool
	}{
		{
			name:            "pregnancy loss takes highest priority over irregular and anestrous",
			daysSinceLastAI: 150,
			irregularHeats:  true,
			pregnancyLoss:   true,
			vwpDays:         60,
			wantType:        domain.ReproIssuePregnancyLoss,
			wantIssue:       true,
		},
		{
			name:            "irregular heats takes priority over anestrous",
			daysSinceLastAI: 150,
			irregularHeats:  true,
			pregnancyLoss:   false,
			vwpDays:         60,
			wantType:        domain.ReproIssueIrregularHeats,
			wantIssue:       true,
		},
		{
			name:            "anestrous with vwpDays > 0 triggered at vwp+31",
			daysSinceLastAI: 91,
			irregularHeats:  false,
			pregnancyLoss:   false,
			vwpDays:         60,
			wantType:        domain.ReproIssueAnestrous,
			wantIssue:       true,
		},
		{
			name:            "not anestrous at exact vwp+30 boundary",
			daysSinceLastAI: 90,
			irregularHeats:  false,
			pregnancyLoss:   false,
			vwpDays:         60,
			wantType:        "",
			wantIssue:       false,
		},
		{
			name:            "anestrous with vwpDays == 0 triggered at 90",
			daysSinceLastAI: 90,
			irregularHeats:  false,
			pregnancyLoss:   false,
			vwpDays:         0,
			wantType:        domain.ReproIssueAnestrous,
			wantIssue:       true,
		},
		{
			name:            "not anestrous with vwpDays == 0 at 89",
			daysSinceLastAI: 89,
			irregularHeats:  false,
			pregnancyLoss:   false,
			vwpDays:         0,
			wantType:        "",
			wantIssue:       false,
		},
		{
			name:            "negative vwpDays falls back to 90 day threshold",
			daysSinceLastAI: 95,
			irregularHeats:  false,
			pregnancyLoss:   false,
			vwpDays:         -10,
			wantType:        domain.ReproIssueAnestrous,
			wantIssue:       true,
		},
		{
			name:            "healthy reproduction no issue",
			daysSinceLastAI: 45,
			irregularHeats:  false,
			pregnancyLoss:   false,
			vwpDays:         60,
			wantType:        "",
			wantIssue:       false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotIssue := ClassifyReproIssue(tc.daysSinceLastAI, tc.irregularHeats, tc.pregnancyLoss, tc.vwpDays)
			if gotType != tc.wantType || gotIssue != tc.wantIssue {
				t.Fatalf("ClassifyReproIssue(%d, %v, %v, %d) = (%q, %v), want (%q, %v)",
					tc.daysSinceLastAI, tc.irregularHeats, tc.pregnancyLoss, tc.vwpDays,
					gotType, gotIssue, tc.wantType, tc.wantIssue)
			}
		})
	}
}

func TestCalculateExpectedCalving(t *testing.T) {
	ict := time.FixedZone("ICT", 7*3600)
	tests := []struct {
		name          string
		lastAI        time.Time
		gestationDays int
		want          time.Time
	}{
		{
			name:          "default gestation 283 when zero",
			lastAI:        time.Date(2026, 1, 1, 8, 30, 0, 0, time.UTC),
			gestationDays: 0,
			want:          time.Date(2026, 10, 11, 8, 30, 0, 0, time.UTC),
		},
		{
			name:          "default gestation 283 when negative",
			lastAI:        time.Date(2026, 1, 1, 8, 30, 0, 0, time.UTC),
			gestationDays: -5,
			want:          time.Date(2026, 10, 11, 8, 30, 0, 0, time.UTC),
		},
		{
			name:          "custom gestation 280 converts timezone to UTC",
			lastAI:        time.Date(2026, 1, 1, 15, 0, 0, 0, ict), // 08:00 UTC
			gestationDays: 280,
			want:          time.Date(2026, 10, 8, 8, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateExpectedCalving(tc.lastAI, tc.gestationDays)
			if !got.Equal(tc.want) {
				t.Fatalf("CalculateExpectedCalving() = %v, want %v", got, tc.want)
			}
			if got.Location() != time.UTC {
				t.Fatalf("CalculateExpectedCalving() location = %v, want UTC", got.Location())
			}
		})
	}
}

func TestIsDueToCalveWithinDays(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name            string
		expectedCalving time.Time
		now             time.Time
		withinDays      int
		want            bool
	}{
		{
			name:            "due right now",
			expectedCalving: now,
			now:             now,
			withinDays:      7,
			want:            true,
		},
		{
			name:            "due in 3 days within 7",
			expectedCalving: now.Add(3 * 24 * time.Hour),
			now:             now,
			withinDays:      7,
			want:            true,
		},
		{
			name:            "due at exact 7 day boundary",
			expectedCalving: now.Add(7 * 24 * time.Hour),
			now:             now,
			withinDays:      7,
			want:            true,
		},
		{
			name:            "due 1 second past 7 day boundary",
			expectedCalving: now.Add(7*24*time.Hour + time.Second),
			now:             now,
			withinDays:      7,
			want:            false,
		},
		{
			name:            "already past due (negative delta)",
			expectedCalving: now.Add(-time.Second),
			now:             now,
			withinDays:      7,
			want:            false,
		},
		{
			name:            "withinDays zero matches exact now",
			expectedCalving: now,
			now:             now,
			withinDays:      0,
			want:            true,
		},
		{
			name:            "negative withinDays returns false",
			expectedCalving: now,
			now:             now,
			withinDays:      -1,
			want:            false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IsDueToCalveWithinDays(tc.expectedCalving, tc.now, tc.withinDays)
			if got != tc.want {
				t.Fatalf("IsDueToCalveWithinDays() = %v, want %v", got, tc.want)
			}
		})
	}
}
