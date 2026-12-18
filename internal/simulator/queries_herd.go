package simulator

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"livestock-monitor/internal/domain"
)

// Overview returns aggregated multi-farm metrics and prioritized alerts visible to allowedFarms.
func (s *Store) Overview(allowedFarms map[string]bool) domain.OverviewResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	resp := domain.OverviewResponse{
		GeneratedAt:   time.Now().UTC(),
		SchemaVersion: domain.SchemaVersion,
		Farms:         make([]domain.Farm, 0, len(s.farms)),
		TopAlerts:     make([]domain.CorrelatedAlert, 0, len(s.alerts)),
	}

	for _, f := range s.farms {
		if !farmAllowed(allowedFarms, f.ID) {
			continue
		}
		resp.Farms = append(resp.Farms, f)
		resp.TotalFarms++
		resp.TotalAnimals += f.TotalAnimals
		resp.TotalInHeat += f.InHeatCount
		resp.TotalHealthAlerts += f.HealthAlertCount
		resp.TotalSuspectedInjury += f.SuspectedInjuryCount
		resp.TotalReproIssues += f.ReproIssueCount
		resp.TotalGateways += f.GatewayTotal
		if f.GatewayOnline {
			resp.TotalGatewaysOnline += f.GatewayTotal
		}
		resp.TotalTags += f.TagTotal
		resp.TotalTagsFaulty += f.TagOffAnimal + f.TagOffline + f.TagLowBattery
	}

	for _, al := range s.alerts {
		if !farmAllowed(allowedFarms, al.FarmID) {
			continue
		}
		resp.TopAlerts = append(resp.TopAlerts, al)
	}
	sort.SliceStable(resp.TopAlerts, func(i, j int) bool {
		ri, rj := severityRank(resp.TopAlerts[i].Severity), severityRank(resp.TopAlerts[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return resp.TopAlerts[i].CreatedAt.After(resp.TopAlerts[j].CreatedAt)
	})

	return resp
}

// ListHeats returns active heat events filtered by allowedFarms, farmID, and urgency.
func (s *Store) ListHeats(allowedFarms map[string]bool, farmID, urgency string) []domain.HeatEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.HeatEvent, 0, len(s.heats))
	for _, h := range s.heats {
		if !farmAllowed(allowedFarms, h.FarmID) {
			continue
		}
		if farmID != "" && h.FarmID != farmID {
			continue
		}
		if urgency != "" && !strings.EqualFold(string(h.Urgency), urgency) {
			continue
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].RemainingHours < out[j].RemainingHours
	})
	return out
}

// ListReproIssues returns reproductive issues filtered by allowedFarms, farmID, and issueType.
func (s *Store) ListReproIssues(allowedFarms map[string]bool, farmID, issueType string) []domain.ReproIssue {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.ReproIssue, 0, len(s.reproIssues))
	for _, r := range s.reproIssues {
		if !farmAllowed(allowedFarms, r.FarmID) {
			continue
		}
		if farmID != "" && r.FarmID != farmID {
			continue
		}
		if issueType != "" && !strings.EqualFold(string(r.IssueType), issueType) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// ListActivity returns daily behavioral activity rows and per-group averages.
func (s *Store) ListActivity(allowedFarms map[string]bool, farmID, query string) ([]domain.AnimalActivity, []domain.GroupActivitySummary) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	animals := make([]domain.AnimalActivity, 0)
	type acc struct {
		count int
		rum   int
		feed  int
		stand int
		lying int
		rest  int
	}
	groupOrder := make([]string, 0, 4)
	groupsMap := make(map[string]*acc)

	for _, act := range s.activities {
		if !farmAllowed(allowedFarms, act.FarmID) {
			continue
		}
		if farmID != "" && act.FarmID != farmID {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(act.VID), q) &&
			!strings.Contains(strings.ToLower(act.EID), q) &&
			!strings.Contains(strings.ToLower(act.Group), q) {
			continue
		}
		animals = append(animals, act)
		g, ok := groupsMap[act.Group]
		if !ok {
			g = &acc{}
			groupsMap[act.Group] = g
			groupOrder = append(groupOrder, act.Group)
		}
		g.count++
		g.rum += act.RuminationMin
		g.feed += act.FeedingMin
		g.stand += act.StandingMin
		g.lying += act.LyingMin
		g.rest += act.RestingMin
	}

	sort.Strings(groupOrder)
	groups := make([]domain.GroupActivitySummary, 0, len(groupOrder))
	for _, name := range groupOrder {
		g := groupsMap[name]
		n := float64(g.count)
		groups = append(groups, domain.GroupActivitySummary{
			Group:            name,
			AnimalCount:      g.count,
			AvgRuminationMin: float64(g.rum) / n,
			AvgFeedingMin:    float64(g.feed) / n,
			AvgStandingMin:   float64(g.stand) / n,
			AvgLyingMin:      float64(g.lying) / n,
			AvgRestingMin:    float64(g.rest) / n,
		})
	}
	return animals, groups
}

// ListHerd returns animals filtered by farm, search query (VID/EID/LID/Tag), and reproductive status,
// along with counts per reproductive status.
func (s *Store) ListHerd(allowedFarms map[string]bool, farmID, query, reproStatus string) ([]domain.Animal, map[string]int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	rs := strings.TrimSpace(reproStatus)
	out := make([]domain.Animal, 0)
	summary := map[string]int{
		string(domain.ReproOpen):        0,
		string(domain.ReproInseminated): 0,
		string(domain.ReproPregnant):    0,
		string(domain.ReproNotPregnant): 0,
		string(domain.ReproFresh):       0,
	}

	for _, ani := range s.animals {
		if !farmAllowed(allowedFarms, ani.FarmID) {
			continue
		}
		if farmID != "" && ani.FarmID != farmID {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(ani.VID), q) &&
			!strings.Contains(strings.ToLower(ani.EID), q) &&
			!strings.Contains(strings.ToLower(ani.LID), q) &&
			!strings.Contains(strings.ToLower(ani.ActiveTagID), q) {
			continue
		}
		summary[string(ani.ReproductiveStatus)]++
		if rs != "" && !strings.EqualFold(string(ani.ReproductiveStatus), rs) {
			continue
		}
		out = append(out, ani)
	}
	return out, summary
}

// GetAnimalProfile returns a 360-degree animal, collar, 7-day telemetry, health, heat, and event record.
func (s *Store) GetAnimalProfile(allowedFarms map[string]bool, vid string) (domain.AnimalProfileResponse, error) {
	return s.GetAnimalProfileWithWindow(allowedFarms, vid, 3, time.Time{})
}

// GetAnimalProfileWithWindow returns a 360-degree profile anchored to a historical rangeDays & endDate window.
func (s *Store) GetAnimalProfileWithWindow(allowedFarms map[string]bool, vid string, rangeDays int, endDate time.Time) (domain.AnimalProfileResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if rangeDays != 1 && rangeDays != 3 && rangeDays != 7 && rangeDays != 30 && rangeDays != 90 {
		rangeDays = 3
	}
	windowEnd := s.baseTime
	if !endDate.IsZero() {
		anchored := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), s.baseTime.Hour(), s.baseTime.Minute(), 0, 0, time.UTC)
		if anchored.After(s.baseTime) {
			anchored = s.baseTime
		}
		earliest := s.baseTime.AddDate(0, 0, -180)
		if anchored.Before(earliest) {
			anchored = earliest
		}
		windowEnd = anchored
	}

	var target *domain.Animal
	for i := range s.animals {
		if strings.EqualFold(s.animals[i].VID, vid) || strings.EqualFold(s.animals[i].EID, vid) || strings.EqualFold(s.animals[i].ActiveTagID, vid) {
			if !farmAllowed(allowedFarms, s.animals[i].FarmID) {
				return domain.AnimalProfileResponse{}, ErrForbidden
			}
			c := s.animals[i]
			target = &c
			break
		}
	}
	if target == nil {
		return domain.AnimalProfileResponse{}, fmt.Errorf("%w: animal %q", ErrNotFound, vid)
	}

	resp := domain.AnimalProfileResponse{
		Animal:      *target,
		Telemetry7d: make([]domain.TelemetryPoint7d, 0, 7),
		Events:      make([]domain.AnimalEvent, 0),
	}

	for i := range s.tags {
		if s.tags[i].FarmID == target.FarmID && (s.tags[i].ID == target.ActiveTagID || s.tags[i].AnimalVID == target.VID) {
			c := s.tags[i]
			resp.ActiveTag = &c
			break
		}
	}

	baseBatt, baseRSSI, baseTemp := 84.0, -67.0, 38.5
	if resp.ActiveTag != nil {
		baseBatt = resp.ActiveTag.BatteryPct
		baseRSSI = resp.ActiveTag.RSSIDbm
		baseTemp = resp.ActiveTag.TemperatureC
	}
	for d := 6; d >= 0; d-- {
		dt := windowEnd.AddDate(0, 0, -d)
		day := dt.Format("02/01")
		shift := int(s.baseTime.Sub(dt).Hours() / 24)
		batt := baseBatt + float64(shift)*0.35
		if batt > 100 {
			batt = 100
		}
		rssi := baseRSSI - float64((d+shift)%3)*1.5
		temp := baseTemp + float64(((d+shift)%3)-1)*0.2
		resp.Telemetry7d = append(resp.Telemetry7d, domain.TelemetryPoint7d{
			DayLabel:     day,
			BatteryPct:   batt,
			RSSIDbm:      rssi,
			TemperatureC: temp,
		})
	}

	for i := range s.activities {
		if s.activities[i].FarmID == target.FarmID && s.activities[i].VID == target.VID {
			c := s.activities[i]
			resp.Activity = &c
			break
		}
	}
	for i := range s.healthAlerts {
		if s.healthAlerts[i].FarmID == target.FarmID && s.healthAlerts[i].VID == target.VID {
			c := s.healthAlerts[i]
			c.History6h = append([]int(nil), c.History6h...)
			c.Behaviors = append([]domain.BehaviorStatus(nil), c.Behaviors...)
			resp.HealthAlert = &c
			break
		}
	}
	for i := range s.heats {
		if s.heats[i].FarmID == target.FarmID && s.heats[i].VID == target.VID {
			c := s.heats[i]
			resp.HeatEvent = &c
			break
		}
	}
	for i := range s.reproIssues {
		if s.reproIssues[i].FarmID == target.FarmID && s.reproIssues[i].VID == target.VID {
			c := s.reproIssues[i]
			resp.ReproIssue = &c
			break
		}
	}
	for i := len(s.events) - 1; i >= 0; i-- {
		ev := s.events[i]
		if ev.FarmID == target.FarmID && ev.VID == target.VID {
			resp.Events = append(resp.Events, ev)
		}
	}

	// Build historical interval series across requested rangeDays ending at windowEnd.
	pointCount := 12
	stepHours := 6
	switch rangeDays {
	case 1:
		pointCount = 8
		stepHours = 3
	case 3:
		pointCount = 12
		stepHours = 6
	case 7:
		pointCount = 14
		stepHours = 12
	case 30:
		pointCount = 15
		stepHours = 48
	case 90:
		pointCount = 18
		stepHours = 120
	}

	resp.Series6h = make([]domain.BehaviorPoint6h, 0, pointCount)
	resp.GroupBaseline6h = make([]domain.BehaviorPoint6h, 0, pointCount)
	clamp360 := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 360 {
			return 360
		}
		return v
	}
	clamp100 := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 100 {
			return 100
		}
		return v
	}
	diurnal := []float64{0.88, 1.06, 0.94, 1.12}
	for idx := 0; idx < pointCount; idx++ {
		stepsAgo := (pointCount - 1) - idx
		ts := windowEnd.Add(-time.Duration(stepsAgo*stepHours) * time.Hour)
		lbl := ts.Format("02/01")
		if rangeDays <= 3 {
			lbl = ts.Format("02/01 15h")
		}
		daysFromNow := int(s.baseTime.Sub(ts).Hours() / 24)
		if daysFromNow < 0 {
			daysFromNow = 0
		}
		phase := (idx + daysFromNow) % 4
		f := diurnal[phase]

		baseRum := 125
		baseFeed := 78
		baseStand := 102
		baseLying := 162
		baseRest := 128
		if resp.Activity != nil {
			baseRum = resp.Activity.RuminationMin / 4
			baseFeed = resp.Activity.FeedingMin / 4
			baseStand = resp.Activity.StandingMin / 4
			baseLying = resp.Activity.LyingMin / 4
			baseRest = resp.Activity.RestingMin / 4
		}

		gRum := clamp360(int(float64(baseRum) * f))
		gFeed := clamp360(int(float64(baseFeed) * diurnal[(phase+1)%4]))
		gRest := clamp360(int(float64(baseRest) * diurnal[(phase+2)%4]))
		gStand := clamp360(int(float64(baseStand) * diurnal[(phase+3)%4]))
		gLying := clamp360(int(float64(baseLying) * diurnal[(phase+1)%4]))
		gOther := clamp360(360 - gRum - gFeed - gRest)

		resp.GroupBaseline6h = append(resp.GroupBaseline6h, domain.BehaviorPoint6h{
			Label:         lbl,
			TimestampUTC:  ts,
			HeatIntensity: 8 + (phase%3)*4,
			HealthIndex:   96,
			RuminationMin: gRum,
			FeedingMin:    gFeed,
			RestingMin:    gRest,
			OtherMin:      gOther,
			StandingMin:   gStand,
			LyingMin:      gLying,
		})

		cHeat := 6 + ((idx+daysFromNow)%3)*3
		// Current active heat (within last 48h of s.baseTime) OR synthetic 21-day estrus cycle peaks in history.
		hoursFromNow := s.baseTime.Sub(ts).Hours()
		if resp.HeatEvent != nil && hoursFromNow >= 0 && hoursFromNow <= 24 {
			if idx >= pointCount-4 {
				ramp := []int{38, 72, 92, resp.HeatEvent.HeatIntensity}
				cHeat = clamp100(ramp[idx-(pointCount-4)])
			}
		} else if daysFromNow >= 20 && daysFromNow <= 23 {
			cHeat = clamp100(76 + ((23 - daysFromNow) * 5))
		} else if daysFromNow >= 65 && daysFromNow <= 68 {
			cHeat = clamp100(72 + ((68 - daysFromNow) * 6))
		}

		cHealth := 95 - (daysFromNow % 3)
		if resp.HealthAlert != nil && hoursFromNow >= 0 && hoursFromNow <= 36 {
			cHealth = clamp100(resp.HealthAlert.HealthIndexPct)
			if len(resp.HealthAlert.History6h) > 0 && idx >= pointCount-len(resp.HealthAlert.History6h) {
				hIdx := idx - (pointCount - len(resp.HealthAlert.History6h))
				if hIdx >= 0 && hIdx < len(resp.HealthAlert.History6h) {
					cHealth = clamp100(resp.HealthAlert.HealthIndexPct + (hIdx%2)*2)
					_ = resp.HealthAlert.History6h[hIdx]
				}
			}
		}
		cRum := clamp360(int(float64(gRum) * (0.97 + float64(((idx+daysFromNow)%3)-1)*0.04)))
		cFeed := clamp360(int(float64(gFeed) * (0.96 + float64(((idx+daysFromNow+1)%3)-1)*0.05)))
		cRest := clamp360(int(float64(gRest) * (0.98 - float64(cHeat)/400.0)))
		cStand := clamp360(int(float64(gStand) * (1.0 + float64(cHeat)/280.0)))
		if cHealth < 65 {
			cRum = clamp360(int(float64(cRum) * 0.65))
			cFeed = clamp360(int(float64(cFeed) * 0.62))
			cStand = clamp360(cStand + 36)
		}
		cLying := clamp360(360 - cStand)
		cOther := clamp360(360 - cRum - cFeed - cRest)

		resp.Series6h = append(resp.Series6h, domain.BehaviorPoint6h{
			Label:         lbl,
			TimestampUTC:  ts,
			HeatIntensity: cHeat,
			HealthIndex:   cHealth,
			RuminationMin: cRum,
			FeedingMin:    cFeed,
			RestingMin:    cRest,
			OtherMin:      cOther,
			StandingMin:   cStand,
			LyingMin:      cLying,
		})
	}

	// Build Optimal AI Window diagram when animal is in heat.
	if resp.HeatEvent != nil {
		elapsedH := 24.0 - resp.HeatEvent.RemainingHours
		if elapsedH < 2.0 {
			elapsedH = 2.0
		}
		if elapsedH > 22.0 {
			elapsedH = 22.0
		}
		startedAt := s.baseTime.Add(-time.Duration(elapsedH * float64(time.Hour)))
		endsAt := startedAt.Add(24 * time.Hour)
		convOptStart := startedAt.Add(9 * time.Hour)
		convOptEnd := startedAt.Add(20 * time.Hour)
		sexedStart := startedAt.Add(13 * time.Hour)
		sexedOptStart := startedAt.Add(17 * time.Hour)
		convRem := convOptEnd.Sub(s.baseTime).Hours()
		if convRem < 0 {
			convRem = 0
		}
		sexedRem := endsAt.Sub(s.baseTime).Hours()
		if sexedRem < 0 {
			sexedRem = 0
		}
		resp.AIWindow = &domain.AIWindowDiagram{
			StartedAt:              startedAt,
			CurrentAt:              s.baseTime,
			EndsAt:                 endsAt,
			ConvStartAt:            startedAt,
			ConvOptStartAt:         convOptStart,
			ConvOptEndAt:           convOptEnd,
			ConvEndAt:              endsAt,
			ConvOptRemainingHours:  convRem,
			SexedStartAt:           sexedStart,
			SexedOptStartAt:        sexedOptStart,
			SexedOptEndAt:          endsAt,
			SexedEndAt:             endsAt,
			SexedOptRemainingHours: sexedRem,
			HeatIntensity:          resp.HeatEvent.HeatIntensity,
			IsInseminated:          resp.HeatEvent.IsInseminated,
			PregnancyLossWatch:     resp.ReproIssue != nil && resp.ReproIssue.IssueType == domain.ReproIssuePregnancyLoss,
		}
	}

	// Build Reproduction Summary and chronological Multi-Month History.
	reproSum := domain.AnimalReproSummary{
		PreviousHeatDaysAgo: 22,
		HeatsCount:          2 + target.Lactation,
		LastAIDaysAgo:       67,
		AIsLifetime:         1 + target.Lactation,
		AIsLactation:        1,
		LastCalvingDaysAgo:  140 + (target.Lactation * 45),
		LastHealthDaysAgo:   180,
	}
	if resp.ReproIssue != nil {
		if resp.ReproIssue.LastAIDaysAgo != nil {
			reproSum.LastAIDaysAgo = *resp.ReproIssue.LastAIDaysAgo
		}
		if resp.ReproIssue.LastCalvingDaysAgo != nil {
			reproSum.LastCalvingDaysAgo = *resp.ReproIssue.LastCalvingDaysAgo
		}
	}
	if resp.HealthAlert != nil {
		reproSum.LastHealthDaysAgo = 0
	}
	resp.ReproSummary = reproSum

	history := make([]domain.AnimalHistoryItem, 0, 8)
	addHist := func(id string, dt time.Time, kind, title, detail string) {
		history = append(history, domain.AnimalHistoryItem{
			ID:         id,
			DateUTC:    dt,
			MonthLabel: dt.Format("January 2006"),
			Kind:       kind,
			Title:      title,
			Detail:     detail,
		})
	}

	if resp.HeatEvent != nil {
		addHist("hist-heat-curr", s.baseTime.Add(-4*time.Hour), "HEAT",
			fmt.Sprintf("Heat (Intensity %d%%)", resp.HeatEvent.HeatIntensity),
			fmt.Sprintf("Urgency: %s · AI Window %.1fh remaining", resp.HeatEvent.Urgency, resp.HeatEvent.RemainingHours))
	}
	if resp.HealthAlert != nil {
		addHist("hist-health-curr", s.baseTime.Add(-6*time.Hour), "HEALTH",
			fmt.Sprintf("Health Alert (%d%% · %s)", resp.HealthAlert.HealthIndexPct, resp.HealthAlert.TriageState),
			resp.HealthAlert.InjuryReason)
	}
	if resp.ReproIssue != nil {
		kind := "HEAT"
		if resp.ReproIssue.IssueType == domain.ReproIssuePregnancyLoss {
			kind = "PREGNANCY_LOSS"
		}
		addHist("hist-issue-curr", s.baseTime.AddDate(0, 0, -1), kind,
			string(resp.ReproIssue.IssueType),
			fmt.Sprintf("Detected %dd ago · VWP %dd", resp.ReproIssue.DetectedDaysAgo, resp.ReproIssue.VWP))
	}
	for _, ev := range resp.Events {
		kind := "NOTE"
		switch ev.EventType {
		case "INSEMINATION":
			kind = "INSEMINATION"
		case "TREATMENT", "HOOF_TRIM", "PREGNANCY_CHECK":
			kind = "HEALTH"
		}
		addHist(ev.ID, ev.CreatedAt, kind, ev.EventType, fmt.Sprintf("%s (by %s)", ev.Note, ev.CreatedBy))
	}

	// Deterministic baseline historical milestones across Sep–Nov 2026.
	addHist("hist-nov-heat", s.baseTime.AddDate(0, 0, -23), "HEAT",
		"Heat", "Previous estrus cycle (21-day interval · 86% intensity)")
	addHist("hist-oct-ai", s.baseTime.AddDate(0, 0, -67), "INSEMINATION",
		"Insemination", fmt.Sprintf("AI service recorded for group %s · L%d", target.Group, target.Lactation))
	addHist("hist-oct-heat", s.baseTime.AddDate(0, 0, -68), "HEAT",
		"Heat", "Standing heat onset detected by Active Tag")
	addHist("hist-sep-ai", s.baseTime.AddDate(0, 0, -90), "INSEMINATION",
		"Insemination", "Earlier insemination cycle logged")

	sort.Slice(history, func(i, j int) bool {
		return history[i].DateUTC.After(history[j].DateUTC)
	})
	resp.History = history
	return resp, nil
}
