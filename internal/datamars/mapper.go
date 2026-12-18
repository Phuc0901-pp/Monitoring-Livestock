package datamars

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/engine"
	"livestock-monitor/internal/simulator"
	"livestock-monitor/internal/validation"
)

type dmPage[T any] struct {
	Content    []T  `json:"content"`
	TotalPages int  `json:"totalPages"`
	Last       bool `json:"last"`
}

type dmFarm struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
	Deleted  bool   `json:"deleted"`
}

type dmGateway struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Location        string     `json:"location"`
	SerialNumber    string     `json:"serialNumber"`
	FirmwareVersion string     `json:"firmwareVersion"`
	SupplyVoltage   *float64   `json:"supplyVoltage"`
	BatteryVoltage  *float64   `json:"batteryVoltage"`
	Online          bool       `json:"online"`
	LastSeenAt      *time.Time `json:"lastSeenAt"`
	CreatedAt       *time.Time `json:"createdAt"`
}

type dmLPMDevice struct {
	ID              string     `json:"id"`
	Model           string     `json:"model"`
	DeviceCategory  string     `json:"category"`
	SerialNumber    string     `json:"serialNumber"`
	FirmwareVersion string     `json:"firmwareVersion"`
	LastSeenAt      *time.Time `json:"lastSeenAt"`
}

type dmTagRef struct {
	Value string `json:"value"`
}

type dmGroupRef struct {
	Name string `json:"name"`
}

type dmReproProfile struct {
	LastCalvingAt               *time.Time `json:"lastCalvingAt"`
	LastInseminationAt          *time.Time `json:"lastInseminationAt"`
	ExpectedCalvingAt           *time.Time `json:"expectedCalvingAt"`
	InseminationWindowStartedAt *time.Time `json:"inseminationWindowStartedAt"`
	InseminationWindowEndedAt   *time.Time `json:"inseminationWindowEndedAt"`
}

type dmAnimal struct {
	ID                      string          `json:"id"`
	VisualIdentifierTag     *dmTagRef       `json:"visualIdentifierTag"`
	ElectronicIdentifierTag *dmTagRef       `json:"electronicIdentifierTag"`
	LifetimeIdentifierTag   *dmTagRef       `json:"lifetimeIdentifierTag"`
	FateStatus              string          `json:"fateStatus"`
	Group                   *dmGroupRef     `json:"group"`
	LactationNumber         int             `json:"lactationNumber"`
	ReproductiveStatus      string          `json:"reproductiveStatus"`
	ReproductiveProfile     *dmReproProfile `json:"reproductiveProfile"`
}

type dmActiveTag struct {
	ID                 string     `json:"id"`
	Type               string     `json:"type"`
	BatteryRemaining   *float64   `json:"batteryRemaining"`
	HardwareVersion    string     `json:"hardwareVersion"`
	SoftwareVersion    string     `json:"softwareVersion"`
	RSSI               *float64   `json:"rssi"`
	AmbientTemperature *float64   `json:"ambientTemperature"`
	Online             bool       `json:"online"`
	State              string     `json:"state"`
	LastSeenAt         *time.Time `json:"lastSeenAt"`
	Animal             *dmAnimal  `json:"animal"`
}

type dmHeatObs struct {
	ID                          string     `json:"id"`
	StartedAt                   time.Time  `json:"startedAt"`
	EndedAt                     time.Time  `json:"endedAt"`
	InseminationWindowStartedAt *time.Time `json:"inseminationWindowStartedAt"`
	Strength                    int        `json:"strength"`
	Ongoing                     bool       `json:"ongoing"`
	Animal                      *dmAnimal  `json:"animal"`
}

type dmHealthObs struct {
	ID          string     `json:"id"`
	StartedAt   time.Time  `json:"startedAt"`
	EndedAt     *time.Time `json:"endedAt"`
	HealthIndex *int       `json:"healthIndex"`
	Ongoing     bool       `json:"ongoing"`
	Note        string     `json:"note"`
	Animal      *dmAnimal  `json:"animal"`
}

type dmReproObs struct {
	ID         string    `json:"id"`
	DetectedAt time.Time `json:"detectedAt"`
	Ongoing    bool      `json:"ongoing"`
	Animal     *dmAnimal `json:"animal"`
}

type snapshotBuilder struct {
	now      time.Time
	snap     simulator.Snapshot
	usedEIDs map[string]bool
	usedVIDs map[string]bool
}

func (b *snapshotBuilder) build() simulator.Snapshot {
	return b.snap
}

func (b *snapshotBuilder) addFarmData(
	f dmFarm,
	gws []dmGateway,
	lpms []dmLPMDevice,
	tags []dmActiveTag,
	animals []dmAnimal,
	heats []dmHeatObs,
	healths []dmHealthObs,
	anestrous []dmReproObs,
	irreg []dmReproObs,
	pregLoss []dmReproObs,
) {
	tz := f.TimeZone
	if tz == "" {
		tz = "Asia/Ho_Chi_Minh"
	}

	gwMac := ""
	gwOnline := false
	for _, g := range gws {
		mac := formatMAC(g.ID)
		if gwMac == "" {
			gwMac = mac
		}
		if g.Online {
			gwOnline = true
		}
		lastSeen := b.now
		if g.LastSeenAt != nil && !g.LastSeenAt.IsZero() {
			lastSeen = g.LastSeenAt.UTC()
		}
		installed := lastSeen
		if g.CreatedAt != nil && !g.CreatedAt.IsZero() {
			installed = g.CreatedAt.UTC()
		}
		sev, _ := engine.EvaluateGatewayHealth(g.Online, floatOr(g.SupplyVoltage, 0), floatOr(g.BatteryVoltage, 0), lastSeen, b.now)
		gwName := g.Name
		if gwName == "" {
			gwName = f.Name
		}
		b.snap.Gateways = append(b.snap.Gateways, domain.Gateway{
			ID:             "gw-" + g.ID,
			TenantID:       simulator.TenantID,
			FarmID:         f.ID,
			FarmName:       f.Name,
			MAC:            mac,
			SerialNumber:   firstNonEmpty(g.SerialNumber, g.ID),
			Name:           gwName,
			Location:       g.Location,
			Firmware:       firstNonEmpty(g.FirmwareVersion, "4.x"),
			BatteryVoltage: floatOr(g.BatteryVoltage, 0),
			SupplyVoltage:  floatOr(g.SupplyVoltage, 0),
			Online:         g.Online,
			ConnectedTags:  len(tags),
			LastSeenAt:     lastSeen,
			InstalledAt:    installed,
			UptimePct30d:   boolUptime(g.Online),
			Severity:       sev,
		})
		if !g.Online {
			b.snap.Alerts = append(b.snap.Alerts, domain.CorrelatedAlert{
				ID:          "al-gw-" + g.ID,
				TenantID:    simulator.TenantID,
				FarmID:      f.ID,
				FarmName:    f.Name,
				Category:    domain.CategoryGateway,
				Severity:    domain.SeverityP0,
				Title:       fmt.Sprintf("Gateway Offline — %s", gwName),
				Description: fmt.Sprintf("Farm gateway %s is offline on %s.", gwName, f.Name),
				EntityID:    "gw-" + g.ID,
				CreatedAt:   lastSeen,
			})
		}
	}

	for _, r := range lpms {
		lastSeen := b.now
		if r.LastSeenAt != nil && !r.LastSeenAt.IsZero() {
			lastSeen = r.LastSeenAt.UTC()
		}
		b.snap.Readers = append(b.snap.Readers, domain.Reader{
			ID:              "rdr-" + r.ID,
			TenantID:        simulator.TenantID,
			FarmID:          f.ID,
			FarmName:        f.Name,
			DeviceModel:     firstNonEmpty(r.Model, "XR5000"),
			DeviceCategory:  firstNonEmpty(r.DeviceCategory, "Reader"),
			SerialNumber:    firstNonEmpty(r.SerialNumber, r.ID),
			FirmwareVersion: firstNonEmpty(r.FirmwareVersion, "2.x"),
			LastSeenAt:      lastSeen,
		})
	}

	tagByAnimalID := make(map[string]string, len(tags))
	aniByID := make(map[string]domain.Animal, len(animals))

	for _, t := range tags {
		tagState := mapTagState(t.State, t.Online)
		batt := floatOr(t.BatteryRemaining, 95)
		rssi := floatOr(t.RSSI, -75)
		temp := floatOr(t.AmbientTemperature, 38.5)
		lastSeen := b.now
		if t.LastSeenAt != nil && !t.LastSeenAt.IsZero() {
			lastSeen = t.LastSeenAt.UTC()
		}
		vid, eid, grp := "", "", ""
		if t.Animal != nil {
			vid = animalVID(t.Animal)
			eid = b.uniqueEID(f.ID, t.Animal)
			if t.Animal.Group != nil {
				grp = t.Animal.Group.Name
			}
			tagByAnimalID[t.Animal.ID] = t.ID
		}
		tagType := domain.TagTypeCollar
		if strings.Contains(strings.ToUpper(t.Type), "EAR") {
			tagType = domain.TagTypeEar
		}
		sev, issueSum := engine.EvaluateTagHealth(tagState, batt, rssi, lastSeen, b.now)
		if !gwOnline && len(gws) > 0 && sev == "" {
			sev = domain.SeverityP2
		}
		b.snap.Tags = append(b.snap.Tags, domain.ActiveTag{
			ID:              t.ID,
			TenantID:        simulator.TenantID,
			FarmID:          f.ID,
			FarmName:        f.Name,
			Type:            tagType,
			AnimalVID:       vid,
			AnimalEID:       eid,
			Group:           grp,
			State:           tagState,
			BatteryPct:      batt,
			TemperatureC:    temp,
			RSSIDbm:         rssi,
			HardwareVersion: firstNonEmpty(t.HardwareVersion, "21"),
			SoftwareVersion: firstNonEmpty(t.SoftwareVersion, "268"),
			LastGatewayMAC:  gwMac,
			FirstSeenAt:     lastSeen,
			LastSeenAt:      lastSeen,
			HealthSeverity:  sev,
			IssueSummary:    issueSum,
		})
	}

	for _, a := range animals {
		if strings.EqualFold(a.FateStatus, "SOLD") || strings.EqualFold(a.FateStatus, "DEAD") {
			continue
		}
		vid := b.uniqueVID(f.ID, animalVID(&a))
		eid := b.uniqueEID(f.ID, &a)
		lid := vid
		if a.LifetimeIdentifierTag != nil && a.LifetimeIdentifierTag.Value != "" {
			lid = a.LifetimeIdentifierTag.Value
		}
		grp := "General"
		if a.Group != nil && strings.TrimSpace(a.Group.Name) != "" {
			grp = a.Group.Name
		}
		lac := a.LactationNumber
		if lac <= 0 {
			lac = 1
		}
		domAni := domain.Animal{
			ID:                 "ani-" + a.ID,
			TenantID:           simulator.TenantID,
			FarmID:             f.ID,
			FarmName:           f.Name,
			VID:                vid,
			EID:                eid,
			LID:                lid,
			Group:              grp,
			Lactation:          lac,
			LifetimeStatus:     domain.LifetimeCurrent,
			ReproductiveStatus: mapReproStatus(a.ReproductiveStatus),
			ActiveTagID:        tagByAnimalID[a.ID],
		}
		if a.ReproductiveProfile != nil {
			domAni.LastCalvingAt = a.ReproductiveProfile.LastCalvingAt
			domAni.LastAIAt = a.ReproductiveProfile.LastInseminationAt
			domAni.ExpectedCalvingAt = a.ReproductiveProfile.ExpectedCalvingAt
		}
		aniByID[a.ID] = domAni
		b.snap.Animals = append(b.snap.Animals, domAni)
	}

	b.snap.Farms = append(b.snap.Farms, domain.Farm{
		ID:            f.ID,
		TenantID:      simulator.TenantID,
		Name:          f.Name,
		Timezone:      tz,
		TotalAnimals:  len(aniByID),
		GatewayOnline: gwOnline || len(gws) == 0,
		GatewayTotal:  len(gws),
		TagTotal:      len(tags),
		LastSyncAt:    b.now,
	})

	b.addHeatObservations(f, heats, aniByID)
	b.addHealthObservations(f, healths, aniByID)
	b.addReproIssues(f, domain.ReproIssueAnestrous, anestrous, aniByID)
	b.addReproIssues(f, domain.ReproIssueIrregularHeats, irreg, aniByID)
	b.addReproIssues(f, domain.ReproIssuePregnancyLoss, pregLoss, aniByID)
}

func (b *snapshotBuilder) addHeatObservations(f dmFarm, heats []dmHeatObs, aniByID map[string]domain.Animal) {
	for _, h := range heats {
		if !h.Ongoing || h.Animal == nil {
			continue
		}
		ani, ok := aniByID[h.Animal.ID]
		if !ok {
			vid := animalVID(h.Animal)
			ani = domain.Animal{VID: vid, EID: b.uniqueEID(f.ID, h.Animal), Group: "General", ReproductiveStatus: domain.ReproOpen}
		}
		winStart := h.StartedAt.Add(6 * time.Hour)
		if h.InseminationWindowStartedAt != nil && !h.InseminationWindowStartedAt.IsZero() {
			winStart = h.InseminationWindowStartedAt.UTC()
		}
		winEnd := h.EndedAt.UTC()
		if winEnd.IsZero() {
			winEnd = winStart.Add(18 * time.Hour)
		}
		rem := engine.CalculateAIWindowRemainingHours(winEnd, b.now)
		urg := engine.ClassifyHeatUrgency(rem, ani.ReproductiveStatus == domain.ReproInseminated)
		b.snap.Heats = append(b.snap.Heats, domain.HeatEvent{
			ID:                 "heat-" + h.ID,
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           simulator.TenantID,
			FarmID:             f.ID,
			FarmName:           f.Name,
			VID:                ani.VID,
			EID:                ani.EID,
			Group:              ani.Group,
			ReproductiveStatus: ani.ReproductiveStatus,
			HeatIntensity:      h.Strength,
			HeatStartAt:        h.StartedAt.UTC(),
			AIWindowStartAt:    winStart,
			AIWindowEndAt:      winEnd,
			RemainingHours:     rem,
			Urgency:            urg,
			IsInseminated:      ani.ReproductiveStatus == domain.ReproInseminated,
			EventType:          domain.EventHeat,
		})
	}
}

func (b *snapshotBuilder) addHealthObservations(f dmFarm, healths []dmHealthObs, aniByID map[string]domain.Animal) {
	for _, h := range healths {
		if !h.Ongoing || h.Animal == nil {
			continue
		}
		ani, ok := aniByID[h.Animal.ID]
		if !ok {
			vid := animalVID(h.Animal)
			ani = domain.Animal{VID: vid, EID: b.uniqueEID(f.ID, h.Animal), Group: "General"}
		}
		idx := 25
		if h.HealthIndex != nil {
			idx = *h.HealthIndex
		}
		endAt := b.now
		if h.EndedAt != nil && !h.EndedAt.IsZero() {
			endAt = h.EndedAt.UTC()
		}
		durHours := int(endAt.Sub(h.StartedAt).Hours())
		if durHours < 1 {
			durHours = 1
		}
		hist6h := []int{min(100, idx+25), min(100, idx+18), min(100, idx+12), min(100, idx+6), min(100, idx+2), idx}
		injSuspected, injReason := engine.DetectSuspectedInjury(idx, domain.TrendDecreasing, durHours, nil)
		sev := engine.EvaluateHealthSeverity(idx, domain.TrendDecreasing, durHours, nil)
		if injSuspected && (sev == "" || sev == domain.SeverityP3 || sev == domain.SeverityP2) {
			sev = domain.SeverityP1
		}
		b.snap.HealthAlerts = append(b.snap.HealthAlerts, domain.HealthAlert{
			ID:              "ha-" + h.ID,
			SchemaVersion:   domain.SchemaVersion,
			TenantID:        simulator.TenantID,
			FarmID:          f.ID,
			FarmName:        f.Name,
			VID:             ani.VID,
			EID:             ani.EID,
			Group:           ani.Group,
			ActiveTagID:     ani.ActiveTagID,
			StartedAt:       h.StartedAt.UTC(),
			DurationHours:   durHours,
			HealthIndexPct:  idx,
			Trend6h:         domain.TrendDecreasing,
			History6h:       hist6h,
			SuspectedInjury: injSuspected,
			InjuryReason:    injReason,
			Severity:        sev,
			TriageState:     domain.TriageNew,
			VetNote:         h.Note,
			UpdatedAt:       endAt,
		})
		if injSuspected {
			b.snap.Alerts = append(b.snap.Alerts, domain.CorrelatedAlert{
				ID:          "al-ha-" + h.ID,
				TenantID:    simulator.TenantID,
				FarmID:      f.ID,
				FarmName:    f.Name,
				Category:    domain.CategoryHealth,
				Severity:    domain.SeverityP1,
				Title:       fmt.Sprintf("Suspected Injury VID %s (%d%%)", ani.VID, idx),
				Description: injReason,
				EntityID:    "ha-" + h.ID,
				AnimalVID:   ani.VID,
				CreatedAt:   endAt,
			})
		}
	}
}

func (b *snapshotBuilder) addReproIssues(f dmFarm, issueType domain.ReproIssueType, items []dmReproObs, aniByID map[string]domain.Animal) {
	for _, it := range items {
		if !it.Ongoing || it.Animal == nil {
			continue
		}
		ani, ok := aniByID[it.Animal.ID]
		if !ok {
			ani = domain.Animal{VID: animalVID(it.Animal), EID: b.uniqueEID(f.ID, it.Animal), Group: "General", Lactation: 1}
		}
		daysAgo := int(b.now.Sub(it.DetectedAt).Hours() / 24)
		if daysAgo < 0 {
			daysAgo = 0
		}
		b.snap.ReproIssues = append(b.snap.ReproIssues, domain.ReproIssue{
			ID:                 "ri-" + it.ID,
			TenantID:           simulator.TenantID,
			FarmID:             f.ID,
			FarmName:           f.Name,
			VID:                ani.VID,
			EID:                ani.EID,
			Group:              ani.Group,
			Lactation:          max(1, ani.Lactation),
			ReproductiveStatus: ani.ReproductiveStatus,
			IssueType:          issueType,
			DetectedAt:         it.DetectedAt.UTC(),
			DetectedDaysAgo:    daysAgo,
		})
	}
}

func (b *snapshotBuilder) uniqueVID(farmID, rawVID string) string {
	vid := strings.TrimSpace(rawVID)
	if vid == "" {
		vid = "0000"
	}
	key := farmID + "|" + vid
	if !b.usedVIDs[key] {
		b.usedVIDs[key] = true
		return vid
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", vid, n)
		k2 := farmID + "|" + cand
		if !b.usedVIDs[k2] {
			b.usedVIDs[k2] = true
			return cand
		}
	}
}

func (b *snapshotBuilder) uniqueEID(farmID string, a *dmAnimal) string {
	if a.ElectronicIdentifierTag != nil {
		cand := strings.TrimSpace(a.ElectronicIdentifierTag.Value)
		if validation.ValidateISO11784EID(cand) == nil && !b.usedEIDs[cand] {
			b.usedEIDs[cand] = true
			return cand
		}
	}
	sum := sha256.Sum256([]byte(farmID + ":" + a.ID))
	num := binary.BigEndian.Uint64(sum[:8]) % 1000000000000
	cand := fmt.Sprintf("704%012d", num)
	for b.usedEIDs[cand] {
		num = (num + 1) % 1000000000000
		cand = fmt.Sprintf("704%012d", num)
	}
	b.usedEIDs[cand] = true
	return cand
}

func animalVID(a *dmAnimal) string {
	if a == nil {
		return ""
	}
	if a.VisualIdentifierTag != nil && strings.TrimSpace(a.VisualIdentifierTag.Value) != "" {
		return strings.TrimSpace(a.VisualIdentifierTag.Value)
	}
	if a.LifetimeIdentifierTag != nil && strings.TrimSpace(a.LifetimeIdentifierTag.Value) != "" {
		return strings.TrimSpace(a.LifetimeIdentifierTag.Value)
	}
	if len(a.ID) >= 6 {
		return a.ID[:6]
	}
	return a.ID
}

func formatMAC(raw string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(raw), ":", ""))
	if len(clean) == 12 {
		return fmt.Sprintf("%s:%s:%s:%s:%s:%s", clean[0:2], clean[2:4], clean[4:6], clean[6:8], clean[8:10], clean[10:12])
	}
	return raw
}

func mapTagState(raw string, online bool) domain.ActiveTagState {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "OK":
		return domain.TagStateOK
	case "OFF_ANIMAL", "OFF-ANIMAL":
		return domain.TagStateOffAnimal
	case "OFFLINE":
		return domain.TagStateOffline
	case "NOT_PAIRED", "WARRANTY":
		return domain.TagStateNotPaired
	default:
		if online {
			return domain.TagStateOK
		}
		return domain.TagStateOffline
	}
}

func mapReproStatus(raw string) domain.ReproductiveStatus {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "PREGNANT":
		return domain.ReproPregnant
	case "INSEMINATED", "BRED":
		return domain.ReproInseminated
	case "NOT_PREGNANT", "FRESH":
		return domain.ReproNotPregnant
	default:
		return domain.ReproOpen
	}
}

func floatOr(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

func boolUptime(online bool) float64 {
	if online {
		return 99.8
	}
	return 72.0
}
