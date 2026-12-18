package simulator

import (
	"errors"
	"sync"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestNewMultiFarmStore_TwelveFarmsAndVanChucBaseline(t *testing.T) {
	st := NewMultiFarmStore()
	ov := st.Overview(nil)

	if ov.TotalFarms != 12 {
		t.Fatalf("TotalFarms = %d, want 12", ov.TotalFarms)
	}

	expectedNames := map[string]bool{
		"Phạm Hoàng Phúc":         false,
		"VN-Dinh Van Tan":         false,
		"VN-HuyenThoai Farm":      false,
		"VN-LOI TUOI FARM":        false,
		"VN-Quang Vinh Farm":      false,
		"VN-Quyet Thang Farm":     false,
		"VN-TAN BAO AGTECH FARM":  false,
		"VN - Tran Nhu Hoan Farm": false,
		"VN-Van Chuc FARM":        false,
		"VN-Van Hieu Farm":        false,
		"VN-Van Uan Farm":         false,
		"VN-VH DAIRYFARM":         false,
	}

	var vanChuc *domain.Farm
	var loiTuoi *domain.Farm
	for i := range ov.Farms {
		f := &ov.Farms[i]
		if f.TenantID != TenantID {
			t.Fatalf("farm %s TenantID = %q, want %q", f.Name, f.TenantID, TenantID)
		}
		if _, ok := expectedNames[f.Name]; !ok {
			t.Fatalf("unexpected farm name %q", f.Name)
		}
		expectedNames[f.Name] = true
		if f.Name == "VN-Van Chuc FARM" {
			vanChuc = f
		}
		if f.Name == "VN-LOI TUOI FARM" {
			loiTuoi = f
		}
	}
	for name, seen := range expectedNames {
		if !seen {
			t.Fatalf("missing expected farm %q", name)
		}
	}

	if vanChuc == nil {
		t.Fatalf("VN-Van Chuc FARM not found")
	}
	if vanChuc.TotalAnimals != 64 || vanChuc.TagTotal != 66 || vanChuc.TagOK != 57 || vanChuc.TagOffAnimal != 2 || vanChuc.TagOffline != 5 || vanChuc.TagLowBattery != 2 {
		t.Fatalf("VN-Van Chuc FARM counts mismatch: %+v", *vanChuc)
	}
	if !vanChuc.GatewayOnline || vanChuc.GatewayTotal != 1 {
		t.Fatalf("VN-Van Chuc gateway mismatch: %+v", *vanChuc)
	}

	devs := st.ListDevices(nil, vanChuc.ID, "", "")
	if len(devs.Gateways) != 1 || devs.Gateways[0].MAC != "10:CE:45:01:64:87" {
		t.Fatalf("VN-Van Chuc gateway MAC mismatch: %+v", devs.Gateways)
	}
	if len(devs.Readers) != 1 || devs.Readers[0].DeviceModel != "XRS2i" || devs.Readers[0].DeviceCategory != "EID Stick Reader" {
		t.Fatalf("VN-Van Chuc reader mismatch: %+v", devs.Readers)
	}
	if len(devs.ActiveTags) != 66 || devs.ActiveTags[0].Type != domain.TagTypeCollar {
		t.Fatalf("VN-Van Chuc active tags mismatch: len=%d first=%+v", len(devs.ActiveTags), devs.ActiveTags[0])
	}

	dinhTanDevs := st.ListDevices(nil, "farm-02-dinh-van-tan", "", "")
	if len(dinhTanDevs.Gateways) != 1 || len(dinhTanDevs.Readers) != 0 {
		t.Fatalf("VN-Dinh Van Tan hardware mismatch (expected 1 gateway, 0 readers): %+v", dinhTanDevs)
	}
	if len(dinhTanDevs.ActiveTags) == 0 || dinhTanDevs.ActiveTags[0].Type != domain.TagTypeEar {
		t.Fatalf("VN-Dinh Van Tan active tag type mismatch: %+v", dinhTanDevs.ActiveTags[0])
	}

	dinhTanOffline := st.ListDevices(nil, "farm-02-dinh-van-tan", "Offline", "")
	if len(dinhTanOffline.Gateways) != 1 || len(dinhTanOffline.ActiveTags) != 2 {
		t.Fatalf("VN-Dinh Van Tan Offline filter mismatch: gw=%d tags=%d", len(dinhTanOffline.Gateways), len(dinhTanOffline.ActiveTags))
	}
	if dinhTanOffline.Summary.TagsTotal != 80 || dinhTanOffline.Summary.TagsOK != 76 || dinhTanOffline.Summary.TagsOffline != 2 {
		t.Fatalf("VN-Dinh Van Tan Offline summary should retain full farm counts: %+v", dinhTanOffline.Summary)
	}

	// Verify VN-Van Chuc repro issues: 0612, 809932, 0617.
	issues := st.ListReproIssues(nil, vanChuc.ID, "")
	if len(issues) != 3 {
		t.Fatalf("VN-Van Chuc repro issues len = %d, want 3", len(issues))
	}
	issueMap := map[string]domain.ReproIssue{}
	for _, ri := range issues {
		issueMap[ri.VID] = ri
	}
	if issueMap["0612"].IssueType != domain.ReproIssueAnestrous || issueMap["0612"].DetectedDaysAgo != 27 {
		t.Fatalf("unexpected 0612 repro issue: %+v", issueMap["0612"])
	}
	if issueMap["809932"].IssueType != domain.ReproIssueAnestrous || issueMap["809932"].DetectedDaysAgo != 27 {
		t.Fatalf("unexpected 809932 repro issue: %+v", issueMap["809932"])
	}
	if issueMap["0617"].IssueType != domain.ReproIssueIrregularHeats || issueMap["0617"].DetectedDaysAgo != 162 {
		t.Fatalf("unexpected 0617 repro issue: %+v", issueMap["0617"])
	}

	// Verify VN-Van Chuc health alerts: 0616, 0100, 0617.
	has := st.ListHealthAlerts(nil, vanChuc.ID, nil, "")
	if len(has) != 3 {
		t.Fatalf("VN-Van Chuc health alerts len = %d, want 3", len(has))
	}
	haMap := map[string]domain.HealthAlert{}
	for _, ha := range has {
		haMap[ha.VID] = ha
	}
	if haMap["0616"].HealthIndexPct != 100 || haMap["0616"].Trend6h != domain.TrendIncreasing {
		t.Fatalf("unexpected 0616 health alert: %+v", haMap["0616"])
	}
	if haMap["0100"].HealthIndexPct != 0 || haMap["0100"].DurationHours != 136 || countAbnormal(haMap["0100"].Behaviors) != 5 {
		t.Fatalf("unexpected 0100 health alert: %+v", haMap["0100"])
	}
	if haMap["0617"].HealthIndexPct != 0 || haMap["0617"].DurationHours != 969 || haMap["0617"].Trend6h != domain.TrendDecreasing || countAbnormal(haMap["0617"].Behaviors) != 4 {
		t.Fatalf("unexpected 0617 health alert: %+v", haMap["0617"])
	}

	// Verify VN-LOI TUOI FARM gateway offline & root-cause suppression.
	if loiTuoi == nil || loiTuoi.GatewayOnline {
		t.Fatalf("expected VN-LOI TUOI FARM gateway offline")
	}
	alerts := st.ListAlerts(nil, loiTuoi.ID, string(domain.SeverityP0))
	if len(alerts) != 1 || alerts[0].Category != domain.CategoryGateway || alerts[0].SuppressedCount < 10 {
		t.Fatalf("expected P0 gateway suppression alert on VN-LOI TUOI FARM, got %+v", alerts)
	}
}

func TestISO11784EIDsAndHeatsAndInjuries(t *testing.T) {
	st := NewMultiFarmStore()
	st.mu.RLock()
	for _, ani := range st.animals {
		if !IsValidISO11784EID(ani.EID) {
			st.mu.RUnlock()
			t.Fatalf("invalid ISO 11784 EID %q on animal %s", ani.EID, ani.ID)
		}
	}
	st.mu.RUnlock()

	heats := st.ListHeats(nil, "", "")
	var has15, has55, has80, hasInsem bool
	for _, h := range heats {
		if !IsValidISO11784EID(h.EID) {
			t.Fatalf("invalid EID on heat %s: %q", h.ID, h.EID)
		}
		if h.RemainingHours == 1.5 && h.Urgency == domain.HeatUrgencyCritical {
			has15 = true
		}
		if h.RemainingHours == 5.5 && h.Urgency == domain.HeatUrgencyOptimal {
			has55 = true
		}
		if h.RemainingHours == 8.0 && h.Urgency == domain.HeatUrgencyOptimal {
			has80 = true
		}
		if h.IsInseminated && h.Urgency == domain.HeatUrgencyInseminated {
			hasInsem = true
		}
	}
	if !has15 || !has55 || !has80 || !hasInsem {
		t.Fatalf("missing expected heat varieties: 1.5h=%v 5.5h=%v 8.0h=%v insem=%v", has15, has55, has80, hasInsem)
	}

	injured := true
	injuries := st.ListHealthAlerts(nil, "", &injured, "")
	if len(injuries) < 2 {
		t.Fatalf("expected suspected injured cows >= 2, got %d", len(injuries))
	}
}

func TestThreadSafeMutationsAndTelemetryValidation(t *testing.T) {
	st := NewMultiFarmStore()

	// UpdateHealthTriage concurrency & snapshot check.
	pre, post, err := st.UpdateHealthTriage("ha-09-0100", "vet-1", domain.RoleVetBreeder, domain.TriageUpdateRequest{
		NextState:        domain.TriageTreating,
		ClinicalCategory: domain.ClinicalInjuryLameness,
		VetNote:          "Analgesic + hoof block applied",
		WithdrawalDays:   4,
	}, nil)
	if err != nil {
		t.Fatalf("UpdateHealthTriage failed: %v", err)
	}
	if pre.TriageState != domain.TriageNew || post.TriageState != domain.TriageTreating || post.WithdrawalDays != 4 {
		t.Fatalf("unexpected pre/post triage state: pre=%+v post=%+v", pre, post)
	}

	// DEVICE_TECH is forbidden at domain engine FSM boundary.
	if _, _, err := st.UpdateHealthTriage("ha-09-0100", "tech-1", domain.RoleDeviceTech, domain.TriageUpdateRequest{NextState: domain.TriageRecovered}, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for DEVICE_TECH, got %v", err)
	}

	// Cross-farm mutation returns ErrForbidden.
	scoped := map[string]bool{"farm-01-pham-hoang-phuc": true}
	if _, _, err := st.UpdateHealthTriage("ha-09-0100", "vet-1", domain.RoleVetBreeder, domain.TriageUpdateRequest{NextState: domain.TriageRecovered}, scoped); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	// Validation rejection on invalid EID & SI out-of-bounds.
	_, _, err = st.IngestTelemetry(domain.TelemetryIngestPayload{
		SchemaVersion: domain.SchemaVersion,
		TenantID:      TenantID,
		FarmID:        "farm-09-van-chuc",
		DeviceID:      "AT-09-0100",
		AnimalEID:     "BAD-EID",
		TimestampUTC:  "2026-12-18T05:10:00Z",
		BatteryPct:    80,
		RSSIDbm:       -65,
		TemperatureC:  38.5,
		TagState:      domain.TagStateOK,
	}, nil)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for bad EID, got %v", err)
	}

	_, _, err = st.IngestTelemetry(domain.TelemetryIngestPayload{
		SchemaVersion: domain.SchemaVersion,
		TenantID:      TenantID,
		FarmID:        "farm-09-van-chuc",
		DeviceID:      "AT-09-0100",
		AnimalEID:     "704000900000100",
		TimestampUTC:  "2026-12-18T05:10:00Z",
		BatteryPct:    140, // out of SI/percent bounds
		RSSIDbm:       -65,
		TemperatureC:  38.5,
		TagState:      domain.TagStateOK,
	}, nil)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for out-of-bounds battery, got %v", err)
	}

	// Concurrent reads + ticket creation + telemetry ingest.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_ = st.Overview(nil)
			_, _ = st.CreateTicket(domain.CreateTicketRequest{
				FarmID:     "farm-09-van-chuc",
				DeviceID:   "AT-09-0059",
				DeviceKind: "ACTIVE_TAG",
				IssueType:  "OFF_ANIMAL",
				AssignedTo: "tech-1",
				Notes:      "Concurrent check",
			}, nil)
			_, _, _ = st.IngestTelemetry(domain.TelemetryIngestPayload{
				SchemaVersion: domain.SchemaVersion,
				TenantID:      TenantID,
				FarmID:        "farm-09-van-chuc",
				DeviceID:      "AT-09-0100",
				AnimalEID:     "704000900000100",
				TimestampUTC:  "2026-12-18T05:10:00Z",
				BatteryPct:    82.5,
				RSSIDbm:       -66.0,
				TemperatureC:  38.6,
				TagState:      domain.TagStateOK,
			}, nil)
		}(i)
	}
	wg.Wait()
}

func countAbnormal(behaviors []domain.BehaviorStatus) int {
	n := 0
	for _, b := range behaviors {
		if b.State == domain.BehaviorAbnormal {
			n++
		}
	}
	return n
}

func TestActivityHerdAnimalProfileAndEvents(t *testing.T) {
	st := NewMultiFarmStore()

	acts, groups := st.ListActivity(nil, "farm-09-van-chuc", "")
	if len(acts) != 64 || len(groups) != 3 {
		t.Fatalf("VN-Van Chuc activity len=%d groups=%d, want 64 and 3", len(acts), len(groups))
	}

	herd, summary := st.ListHerd(nil, "farm-09-van-chuc", "0100", "")
	if len(herd) != 1 || herd[0].VID != "0100" || summary[string(herd[0].ReproductiveStatus)] < 1 {
		t.Fatalf("ListHerd search 0100 mismatch: len=%d summary=%+v", len(herd), summary)
	}

	prof, err := st.GetAnimalProfile(nil, "0100")
	if err != nil {
		t.Fatalf("GetAnimalProfile(0100) failed: %v", err)
	}
	if prof.Animal.VID != "0100" || len(prof.Telemetry7d) != 7 || prof.HealthAlert == nil || prof.Activity == nil {
		t.Fatalf("incomplete 360 profile for 0100: %+v", prof)
	}
	if len(prof.Series6h) != 12 || len(prof.GroupBaseline6h) != 12 || len(prof.History) < 4 {
		t.Fatalf("expected 12 6h series + group baseline + >=4 history items, got series=%d group=%d hist=%d", len(prof.Series6h), len(prof.GroupBaseline6h), len(prof.History))
	}

	// Lookup by Active Tag ID must resolve to the same animal.
	byTag, err := st.GetAnimalProfile(nil, "AT-09-0100")
	if err != nil || byTag.Animal.VID != "0100" {
		t.Fatalf("GetAnimalProfile by tag AT-09-0100 failed: err=%v resp=%+v", err, byTag)
	}

	// In-heat animal must expose dual-track AIWindow diagram.
	heats := st.ListHeats(nil, "", "")
	if len(heats) == 0 {
		t.Fatalf("expected seeded heats")
	}
	heatProf, err := st.GetAnimalProfile(nil, heats[0].VID)
	if err != nil || heatProf.AIWindow == nil || heatProf.AIWindow.ConvOptStartAt.IsZero() || heatProf.AIWindow.SexedOptStartAt.IsZero() {
		t.Fatalf("expected AIWindow for in-heat VID %s: err=%v ai=%+v", heats[0].VID, err, heatProf.AIWindow)
	}

	histProf, err := st.GetAnimalProfileWithWindow(nil, "0100", 7, time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC))
	if err != nil || len(histProf.Series6h) != 14 || histProf.Series6h[13].TimestampUTC.Format("02/01") != "25/11" || len(histProf.Telemetry7d) != 7 || histProf.Telemetry7d[6].DayLabel != "25/11" {
		t.Fatalf("historical window mismatch: err=%v series=%d tel=%+v", err, len(histProf.Series6h), histProf.Telemetry7d)
	}

	// Cross-farm profile blocked.
	if _, err := st.GetAnimalProfile(map[string]bool{"farm-01-pham-hoang-phuc": true}, "0100"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on cross-farm animal profile, got %v", err)
	}

	ev, err := st.CreateAnimalEvent("dr-minh", domain.CreateEventRequest{
		FarmID:    "farm-09-van-chuc",
		VID:       "0100",
		EventType: "HOOF_TRIM",
		Note:      "Trimmed rear right claw",
	}, nil)
	if err != nil || ev.ID == "" {
		t.Fatalf("CreateAnimalEvent failed: err=%v ev=%+v", err, ev)
	}
	evList := st.ListEvents(nil, "farm-09-van-chuc")
	if len(evList) < 2 {
		t.Fatalf("expected >= 2 events on VN-Van Chuc, got %d", len(evList))
	}
}

func TestExportSnapshot_UniqueConstraintsAndEIDs(t *testing.T) {
	snap := NewMultiFarmStore().ExportSnapshot()
	if len(snap.Farms) != 12 || len(snap.Animals) == 0 || len(snap.Tags) == 0 {
		t.Fatalf("unexpected snapshot counts: farms=%d animals=%d tags=%d", len(snap.Farms), len(snap.Animals), len(snap.Tags))
	}
	seenEID := make(map[string]string, len(snap.Animals))
	seenFarmVID := make(map[string]bool, len(snap.Animals))
	for _, a := range snap.Animals {
		if !IsValidISO11784EID(a.EID) {
			t.Fatalf("invalid EID %q on animal %s", a.EID, a.ID)
		}
		if prev, ok := seenEID[a.EID]; ok {
			t.Fatalf("duplicate EID %q on animals %s and %s", a.EID, prev, a.ID)
		}
		seenEID[a.EID] = a.ID
		k := a.FarmID + "|" + a.VID
		if seenFarmVID[k] {
			t.Fatalf("duplicate (farm_id, vid) %q", k)
		}
		seenFarmVID[k] = true
	}
	seenMAC := make(map[string]bool, len(snap.Gateways))
	for _, g := range snap.Gateways {
		if seenMAC[g.MAC] {
			t.Fatalf("duplicate gateway MAC %q", g.MAC)
		}
		seenMAC[g.MAC] = true
	}
}
