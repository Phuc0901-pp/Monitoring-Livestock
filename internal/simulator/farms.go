// Package simulator provides a thread-safe in-memory multi-farm datastore
// pre-seeded with 12 Datamars Vietnam livestock farms under tenant "tbsg-vn",
// including exact observed records for VN-Van Chuc FARM and a gateway-offline
// root-cause suppression scenario on VN-LOI TUOI FARM.
package simulator

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/engine"
	"livestock-monitor/internal/validation"
)

// TenantID is the canonical Datamars Vietnam tenant identifier.
const TenantID = "tbsg-vn"

var (
	// ErrNotFound indicates the requested farm, alert, or device does not exist.
	ErrNotFound = errors.New("not found")
	// ErrValidation indicates an invalid request payload or SI/ISO constraint violation.
	ErrValidation = errors.New("validation error")
	// ErrForbidden indicates the resource belongs to a farm outside caller scope.
	ErrForbidden = errors.New("forbidden")
)

// IsValidISO11784EID checks whether eid is a 15-digit ISO 11784 numeric identifier.
func IsValidISO11784EID(eid string) bool {
	return validation.ValidateISO11784EID(eid) == nil
}

// DeviceSummary aggregates hardware counts across filtered farms.
type DeviceSummary struct {
	GatewaysTotal  int `json:"gateways_total"`
	GatewaysOnline int `json:"gateways_online"`
	TagsTotal      int `json:"tags_total"`
	TagsOK         int `json:"tags_ok"`
	TagsOffAnimal  int `json:"tags_off_animal"`
	TagsOffline    int `json:"tags_offline"`
	TagsNotPaired  int `json:"tags_not_paired"`
	TagsWarranty   int `json:"tags_warranty"`
	ReadersTotal   int `json:"readers_total"`
}

// DevicesResponse represents the consolidated devices inventory response.
type DevicesResponse struct {
	Summary    DeviceSummary      `json:"summary"`
	Gateways   []domain.Gateway   `json:"gateways"`
	ActiveTags []domain.ActiveTag `json:"active_tags"`
	Readers    []domain.Reader    `json:"readers"`
}

// Store is a thread-safe in-memory repository holding all 12 farms and telemetry.
type Store struct {
	mu           sync.RWMutex
	baseTime     time.Time
	farms        []domain.Farm
	farmIndex    map[string]int
	animals      []domain.Animal
	heats        []domain.HeatEvent
	reproIssues  []domain.ReproIssue
	healthAlerts []domain.HealthAlert
	gateways     []domain.Gateway
	tags         []domain.ActiveTag
	readers      []domain.Reader
	alerts       []domain.CorrelatedAlert
	tickets      []domain.MaintenanceTicket
	activities   []domain.AnimalActivity
	events       []domain.AnimalEvent
	ticketSeq    uint64
	eventSeq     uint64
}

type farmSeedSpec struct {
	id           string
	name         string
	totalAnimals int
	gatewayMAC   string
	gwOnline     bool
	tagTotal       int
	tagOK          int
	tagOffAnimal   int
	tagOffline     int
	tagLowBatt     int
	tagType        domain.ActiveTagType
	readerModel    string
	readerCategory string
	dueCalve7d     int
	pregScan       int
}

func makeEID(farmNum, seq int) string {
	// 704 = ISO 3166-1 numeric code for Vietnam, followed by 12 digits = 15 digits total.
	return fmt.Sprintf("704%04d%08d", farmNum, seq)
}

func makeEIDWithVID(farmNum int, vid string) string {
	digits := make([]byte, 0, len(vid))
	for i := 0; i < len(vid); i++ {
		if vid[i] >= '0' && vid[i] <= '9' {
			digits = append(digits, vid[i])
		}
	}
	numStr := string(digits)
	if len(numStr) > 8 {
		numStr = numStr[len(numStr)-8:]
	}
	for len(numStr) < 8 {
		numStr = "0" + numStr
	}
	return fmt.Sprintf("704%04d%s", farmNum, numStr)
}

// NewMultiFarmStore initializes and seeds all 12 Datamars farms under tenant "tbsg-vn".
func NewMultiFarmStore() *Store {
	base := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)

	specs := []farmSeedSpec{
		{id: "farm-01-pham-hoang-phuc", name: "Phạm Hoàng Phúc", totalAnimals: 92, gatewayMAC: "10:CE:45:01:64:11", gwOnline: true, tagTotal: 94, tagOK: 89, tagOffAnimal: 1, tagOffline: 2, tagLowBatt: 2, tagType: domain.TagTypeCollar, readerModel: "XRS2i", readerCategory: "EID Stick Reader", dueCalve7d: 3, pregScan: 7},
		{id: "farm-02-dinh-van-tan", name: "VN-Dinh Van Tan", totalAnimals: 78, gatewayMAC: "10:CE:45:01:64:22", gwOnline: true, tagTotal: 80, tagOK: 76, tagOffAnimal: 1, tagOffline: 2, tagLowBatt: 1, tagType: domain.TagTypeEar, dueCalve7d: 2, pregScan: 5},
		{id: "farm-03-huyenthoai", name: "VN-HuyenThoai Farm", totalAnimals: 115, gatewayMAC: "10:CE:45:01:64:33", gwOnline: true, tagTotal: 118, tagOK: 112, tagOffAnimal: 2, tagOffline: 2, tagLowBatt: 2, tagType: domain.TagTypeCollar, readerModel: "XR5000", readerCategory: "Weigh Scale Indicator", dueCalve7d: 4, pregScan: 9},
		{id: "farm-04-loi-tuoi", name: "VN-LOI TUOI FARM", totalAnimals: 84, gatewayMAC: "10:CE:45:01:64:44", gwOnline: false, tagTotal: 86, tagOK: 72, tagOffAnimal: 1, tagOffline: 12, tagLowBatt: 1, tagType: domain.TagTypeCollar, dueCalve7d: 2, pregScan: 6},
		{id: "farm-05-quang-vinh", name: "VN-Quang Vinh Farm", totalAnimals: 68, gatewayMAC: "10:CE:45:01:64:55", gwOnline: true, tagTotal: 70, tagOK: 67, tagOffAnimal: 0, tagOffline: 2, tagLowBatt: 1, tagType: domain.TagTypeEar, dueCalve7d: 1, pregScan: 4},
		{id: "farm-06-quyet-thang", name: "VN-Quyet Thang Farm", totalAnimals: 104, gatewayMAC: "10:CE:45:01:64:66", gwOnline: true, tagTotal: 106, tagOK: 101, tagOffAnimal: 1, tagOffline: 2, tagLowBatt: 2, tagType: domain.TagTypeCollar, readerModel: "SRS2i", readerCategory: "EID Stick Reader", dueCalve7d: 3, pregScan: 8},
		{id: "farm-07-tan-bao-agtech", name: "VN-TAN BAO AGTECH FARM", totalAnimals: 142, gatewayMAC: "10:CE:45:01:64:77", gwOnline: true, tagTotal: 146, tagOK: 139, tagOffAnimal: 2, tagOffline: 3, tagLowBatt: 2, tagType: domain.TagTypeCollar, readerModel: "XR5000", readerCategory: "Weigh Scale Indicator", dueCalve7d: 5, pregScan: 11},
		{id: "farm-08-tran-nhu-hoan", name: "VN - Tran Nhu Hoan Farm", totalAnimals: 58, gatewayMAC: "10:CE:45:01:64:81", gwOnline: true, tagTotal: 60, tagOK: 57, tagOffAnimal: 1, tagOffline: 1, tagLowBatt: 1, tagType: domain.TagTypeEar, dueCalve7d: 1, pregScan: 3},
		{id: "farm-09-van-chuc", name: "VN-Van Chuc FARM", totalAnimals: 64, gatewayMAC: "10:CE:45:01:64:87", gwOnline: true, tagTotal: 66, tagOK: 57, tagOffAnimal: 2, tagOffline: 5, tagLowBatt: 2, tagType: domain.TagTypeCollar, readerModel: "XRS2i", readerCategory: "EID Stick Reader", dueCalve7d: 2, pregScan: 4},
		{id: "farm-10-van-hieu", name: "VN-Van Hieu Farm", totalAnimals: 73, gatewayMAC: "10:CE:45:01:64:90", gwOnline: true, tagTotal: 75, tagOK: 71, tagOffAnimal: 1, tagOffline: 2, tagLowBatt: 1, tagType: domain.TagTypeEar, dueCalve7d: 2, pregScan: 5},
		{id: "farm-11-van-uan", name: "VN-Van Uan Farm", totalAnimals: 89, gatewayMAC: "10:CE:45:01:64:95", gwOnline: true, tagTotal: 90, tagOK: 86, tagOffAnimal: 1, tagOffline: 2, tagLowBatt: 1, tagType: domain.TagTypeCollar, dueCalve7d: 3, pregScan: 6},
		{id: "farm-12-vh-dairyfarm", name: "VN-VH DAIRYFARM", totalAnimals: 126, gatewayMAC: "10:CE:45:01:64:99", gwOnline: true, tagTotal: 130, tagOK: 124, tagOffAnimal: 1, tagOffline: 3, tagLowBatt: 2, tagType: domain.TagTypeCollar, readerModel: "ID5000", readerCategory: "Weigh Scale Indicator", dueCalve7d: 4, pregScan: 10},
	}

	s := &Store{
		baseTime:  base,
		farms:     make([]domain.Farm, 0, len(specs)),
		farmIndex: make(map[string]int, len(specs)),
	}

	for idx, sp := range specs {
		farmNum := idx + 1
		gwLastSeen := base.Add(-2 * time.Minute)
		gwSupply := 12.4
		gwBatt := 4.12
		if !sp.gwOnline {
			gwLastSeen = base.Add(-95 * time.Minute)
			gwSupply = 0.0
			gwBatt = 3.45
		}
		gwSeverity, _ := engine.EvaluateGatewayHealth(sp.gwOnline, gwSupply, gwBatt, gwLastSeen, base)
		if gwSeverity == "" {
			gwSeverity = domain.SeverityP3
		}

		s.farms = append(s.farms, domain.Farm{
			ID:               sp.id,
			TenantID:         TenantID,
			Name:             sp.name,
			Timezone:         "Asia/Ho_Chi_Minh",
			TotalAnimals:     sp.totalAnimals,
			GatewayOnline:    sp.gwOnline,
			GatewayTotal:     1,
			TagTotal:         sp.tagTotal,
			TagOK:            sp.tagOK,
			TagOffAnimal:     sp.tagOffAnimal,
			TagOffline:       sp.tagOffline,
			TagLowBattery:    sp.tagLowBatt,
			DueCalve7d:       sp.dueCalve7d,
			ForPregnancyScan: sp.pregScan,
			LastSyncAt:       gwLastSeen,
		})
		s.farmIndex[sp.id] = idx

		s.gateways = append(s.gateways, domain.Gateway{
			ID:             fmt.Sprintf("gw-%02d", farmNum),
			TenantID:       TenantID,
			FarmID:         sp.id,
			FarmName:       sp.name,
			MAC:            sp.gatewayMAC,
			SerialNumber:   fmt.Sprintf("DM-GW-2026-%04d", farmNum),
			Name:           fmt.Sprintf("Barn-01 Gateway (%s)", sp.name),
			Location:       "Main Milking Parlor",
			Firmware:       "4.12.3",
			BatteryVoltage: gwBatt,
			SupplyVoltage:  gwSupply,
			Online:         sp.gwOnline,
			ConnectedTags:  sp.tagOK + sp.tagOffAnimal,
			LastSeenAt:     gwLastSeen,
			InstalledAt:    base.AddDate(-1, -2, 0),
			UptimePct30d:   map[bool]float64{true: 99.8, false: 91.4}[sp.gwOnline],
			Severity:       gwSeverity,
		})

		if sp.readerModel != "" {
			s.readers = append(s.readers, domain.Reader{
				ID:              fmt.Sprintf("rdr-%02d", farmNum),
				TenantID:        TenantID,
				FarmID:          sp.id,
				FarmName:        sp.name,
				DeviceModel:     sp.readerModel,
				DeviceCategory:  sp.readerCategory,
				SerialNumber:    fmt.Sprintf("%s-%04d", strings.ToUpper(sp.readerModel), 2100+farmNum),
				FirmwareVersion: "2.8.1",
				LastSeenAt:      base.Add(-time.Duration(farmNum*15) * time.Minute),
				LastUser:        "farm-operator",
				SyncStale:       false,
			})
		}

		// Seed Animals and Active Tags matching exact counts.
		s.seedFarmAnimalsAndTags(farmNum, sp, base)
	}

	s.seedVanChucObservations(base)
	s.seedOtherFarmsEvents(base)
	s.seedInitialTicketsAndAlerts(base)
	s.recomputeFarmSummariesLocked()

	return s
}

func (s *Store) seedFarmAnimalsAndTags(farmNum int, sp farmSeedSpec, base time.Time) {
	// Special VIDs on VN-Van Chuc FARM (farmNum == 9) so every observed cow has a matching Animal+Tag.
	specialVIDs := map[int]string{}
	if farmNum == 9 {
		specialVIDs[0] = "0612"
		specialVIDs[1] = "809932"
		specialVIDs[2] = "0617"
		specialVIDs[3] = "0616"
		specialVIDs[4] = "0100"
	}

	for i := 0; i < sp.totalAnimals; i++ {
		vid := fmt.Sprintf("%04d", 1000+farmNum*100+i)
		if sv, ok := specialVIDs[i]; ok {
			vid = sv
		}
		eid := makeEIDWithVID(farmNum, vid)
		if _, exists := specialVIDs[i]; !exists {
			eid = makeEID(farmNum, i+1)
		}
		tagID := fmt.Sprintf("AT-%02d-%04d", farmNum, i+1)
		if sv, ok := specialVIDs[i]; ok {
			tagID = fmt.Sprintf("AT-09-%s", sv)
		}

		group := "High Yield"
		if i%3 == 1 {
			group = "Mid Lactation"
		} else if i%5 == 0 {
			group = "Fresh"
		}
		repro := domain.ReproOpen
		if i%4 == 0 {
			repro = domain.ReproPregnant
		} else if i%4 == 2 {
			repro = domain.ReproInseminated
		}

		calvingAt := base.AddDate(0, 0, -(45 + (i % 90)))
		s.animals = append(s.animals, domain.Animal{
			ID:                 fmt.Sprintf("ani-%02d-%03d", farmNum, i+1),
			TenantID:           TenantID,
			FarmID:             sp.id,
			FarmName:           sp.name,
			VID:                vid,
			EID:                eid,
			LID:                fmt.Sprintf("VN-%02d-%s", farmNum, vid),
			Group:              group,
			Lactation:          1 + (i % 4),
			LifetimeStatus:     domain.LifetimeCurrent,
			ReproductiveStatus: repro,
			ActiveTagID:        tagID,
			LastCalvingAt:      &calvingAt,
			VWP:                50,
		})

		rum := 475 + ((farmNum*17 + i*13) % 75)
		feed := 285 + ((farmNum*11 + i*7) % 55)
		stand := 390 + ((farmNum*7 + i*5) % 65)
		lying := 610 + ((farmNum*9 + i*11) % 70)
		rest := 515 + ((farmNum*5 + i*9) % 55)
		if vid == "0100" || vid == "0617" || vid == "1104" || vid == "1311" {
			rum = 185 + (i % 40)
			feed = 120 + (i % 35)
			stand = 560 + (i % 45)
			lying = 380 + (i % 40)
			rest = 320 + (i % 30)
		}
		s.activities = append(s.activities, domain.AnimalActivity{
			FarmID:        sp.id,
			FarmName:      sp.name,
			VID:           vid,
			EID:           eid,
			Group:         group,
			Lactation:     1 + (i % 4),
			RuminationMin: rum,
			FeedingMin:    feed,
			StandingMin:   stand,
			LyingMin:      lying,
			RestingMin:    rest,
		})
	}

	// Build exact tag distribution: tagOK + tagOffAnimal + tagOffline + tagLowBatt = tagTotal
	tagIdx := 0
	appendTag := func(state domain.ActiveTagState, batt, rssi, temp float64, lastSeen time.Time, issue string) {
		var vid, eid, group, tagID string
		if tagIdx < sp.totalAnimals {
			ani := s.animals[len(s.animals)-sp.totalAnimals+tagIdx]
			vid = ani.VID
			eid = ani.EID
			group = ani.Group
			tagID = ani.ActiveTagID
		} else {
			tagID = fmt.Sprintf("AT-%02d-SPARE-%02d", farmNum, tagIdx-sp.totalAnimals+1)
		}
		tagType := sp.tagType
		if tagType == "" {
			tagType = domain.TagTypeCollar
		}
		sev, diag := engine.EvaluateTagHealth(state, batt, rssi, lastSeen, base)
		if sev == "" {
			sev = domain.SeverityP3
		}
		if issue == "" && diag != "OK" {
			issue = diag
		}
		s.tags = append(s.tags, domain.ActiveTag{
			ID:              tagID,
			TenantID:        TenantID,
			FarmID:          sp.id,
			FarmName:        sp.name,
			Type:            tagType,
			AnimalVID:       vid,
			AnimalEID:       eid,
			Group:           group,
			State:           state,
			BatteryPct:      batt,
			TemperatureC:    temp,
			RSSIDbm:         rssi,
			HardwareVersion: "HW-3.4",
			SoftwareVersion: "FW-2.9.1",
			LastGatewayMAC:  sp.gatewayMAC,
			FirstSeenAt:     base.AddDate(-1, 0, 0),
			LastSeenAt:      lastSeen,
			HealthSeverity:  sev,
			IssueSummary:    issue,
		})
		tagIdx++
	}

	for i := 0; i < sp.tagOK; i++ {
		appendTag(domain.TagStateOK, 88.0-float64(i%20), -64.0-float64(i%15), 38.4+float64(i%5)*0.1, base.Add(-2*time.Minute), "")
	}
	for i := 0; i < sp.tagOffAnimal; i++ {
		appendTag(domain.TagStateOffAnimal, 82.0, -71.0, 29.5, base.Add(-15*time.Minute), "Collar removed / low motion detected")
	}
	for i := 0; i < sp.tagOffline; i++ {
		issue := "No packet received > 90m"
		if !sp.gwOnline {
			issue = "Suppressed: Gateway offline"
		}
		appendTag(domain.TagStateOffline, 76.0, -98.0, 38.2, base.Add(-110*time.Minute), issue)
	}
	for i := 0; i < sp.tagLowBatt; i++ {
		state := domain.TagStateNotPaired
		issue := "Not paired / low battery (<15%)"
		if i%2 == 1 {
			issue = "Low battery warning (11%)"
		}
		appendTag(state, 11.0, -78.0, 38.1, base.Add(-35*time.Minute), issue)
	}
}

func (s *Store) seedVanChucObservations(base time.Time) {
	farmID := "farm-09-van-chuc"
	farmName := "VN-Van Chuc FARM"

	// Repro issues: 0612 Anestrous 27d, 809932 Anestrous 27d, 0617 Irregular heats 162d
	s.reproIssues = append(s.reproIssues,
		domain.ReproIssue{
			ID:                 "ri-09-0612",
			TenantID:           TenantID,
			FarmID:             farmID,
			FarmName:           farmName,
			VID:                "0612",
			EID:                makeEIDWithVID(9, "0612"),
			Group:              "High Yield",
			Lactation:          2,
			ReproductiveStatus: domain.ReproOpen,
			IssueType:          domain.ReproIssueAnestrous,
			DetectedAt:         base.AddDate(0, 0, -27),
			DetectedDaysAgo:    27,
			LastCalvingDaysAgo: intPtr(89),
			VWP:                50,
		},
		domain.ReproIssue{
			ID:                 "ri-09-809932",
			TenantID:           TenantID,
			FarmID:             farmID,
			FarmName:           farmName,
			VID:                "809932",
			EID:                makeEIDWithVID(9, "809932"),
			Group:              "Mid Lactation",
			Lactation:          3,
			ReproductiveStatus: domain.ReproOpen,
			IssueType:          domain.ReproIssueAnestrous,
			DetectedAt:         base.AddDate(0, 0, -27),
			DetectedDaysAgo:    27,
			LastCalvingDaysAgo: intPtr(94),
			VWP:                50,
		},
		domain.ReproIssue{
			ID:                 "ri-09-0617",
			TenantID:           TenantID,
			FarmID:             farmID,
			FarmName:           farmName,
			VID:                "0617",
			EID:                makeEIDWithVID(9, "0617"),
			Group:              "Mid Lactation",
			Lactation:          3,
			ReproductiveStatus: domain.ReproNotPregnant,
			IssueType:          domain.ReproIssueIrregularHeats,
			DetectedAt:         base.AddDate(0, 0, -162),
			DetectedDaysAgo:    162,
			LastAIDaysAgo:      intPtr(42),
			LastCalvingDaysAgo: intPtr(215),
			VWP:                50,
		},
	)

	// Health alerts:
	// - 0616: 100% recovering
	// - 0100: 0% 136h 5/5 Abnormal
	// - 0617: 0% 969h decreasing 4/5 Abnormal
	s.healthAlerts = append(s.healthAlerts,
		domain.HealthAlert{
			ID:             "ha-09-0616",
			SchemaVersion:  domain.SchemaVersion,
			TenantID:       TenantID,
			FarmID:         farmID,
			FarmName:       farmName,
			VID:            "0616",
			EID:            makeEIDWithVID(9, "0616"),
			Group:          "Fresh",
			ActiveTagID:    "AT-09-0616",
			StartedAt:      base.Add(-36 * time.Hour),
			DurationHours:  36,
			HealthIndexPct: 100,
			Trend6h:        domain.TrendIncreasing,
			History6h:      []int{72, 80, 88, 94, 98, 100},
			Behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorRecovered},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorRecovered},
				{Name: domain.BehaviorResting, State: domain.BehaviorRecovered},
				{Name: domain.BehaviorStanding, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorActivity, State: domain.BehaviorNoChange},
			},
			SuspectedInjury:  false,
			Severity:         domain.SeverityP3,
			TriageState:      domain.TriageInvestigating,
			ClinicalCategory: domain.ClinicalDigestive,
			VetNote:          "Recovering steadily; rumination and feeding back to 100%",
			UpdatedAt:        base.Add(-30 * time.Minute),
		},
		domain.HealthAlert{
			ID:             "ha-09-0100",
			SchemaVersion:  domain.SchemaVersion,
			TenantID:       TenantID,
			FarmID:         farmID,
			FarmName:       farmName,
			VID:            "0100",
			EID:            makeEIDWithVID(9, "0100"),
			Group:          "High Yield",
			ActiveTagID:    "AT-09-0100",
			StartedAt:      base.Add(-136 * time.Hour),
			DurationHours:  136,
			HealthIndexPct: 0,
			Trend6h:        domain.TrendStable,
			History6h:      []int{10, 6, 4, 2, 0, 0},
			Behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorResting, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorStanding, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorActivity, State: domain.BehaviorAbnormal},
			},
			SuspectedInjury: true,
			InjuryReason:    "5/5 behaviors abnormal including Standing, Activity & Resting",
			Severity:        domain.SeverityP0,
			TriageState:     domain.TriageNew,
			UpdatedAt:       base.Add(-10 * time.Minute),
		},
		domain.HealthAlert{
			ID:             "ha-09-0617",
			SchemaVersion:  domain.SchemaVersion,
			TenantID:       TenantID,
			FarmID:         farmID,
			FarmName:       farmName,
			VID:            "0617",
			EID:            makeEIDWithVID(9, "0617"),
			Group:          "Mid Lactation",
			ActiveTagID:    "AT-09-0617",
			StartedAt:      base.Add(-969 * time.Hour),
			DurationHours:  969,
			HealthIndexPct: 0,
			Trend6h:        domain.TrendDecreasing,
			History6h:      []int{28, 20, 14, 8, 3, 0},
			Behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorResting, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorStanding, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorActivity, State: domain.BehaviorAbnormal},
			},
			SuspectedInjury: false,
			Severity:        domain.SeverityP1,
			TriageState:     domain.TriageNew,
			UpdatedAt:       base.Add(-15 * time.Minute),
		},
	)
}

func (s *Store) seedOtherFarmsEvents(base time.Time) {
	// Active In-Heat events with 1.5h CRITICAL, 5.5h OPTIMAL, 8.0h OPTIMAL, and 1 already inseminated + extras.
	s.heats = append(s.heats,
		domain.HeatEvent{
			ID:                 "ht-01-1102",
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           TenantID,
			FarmID:             "farm-01-pham-hoang-phuc",
			FarmName:           "Phạm Hoàng Phúc",
			VID:                "1102",
			EID:                makeEID(1, 3),
			Group:              "High Yield",
			ReproductiveStatus: domain.ReproOpen,
			HeatIntensity:      92,
			HeatStartAt:        base.Add(-14 * time.Hour),
			AIWindowStartAt:    base.Add(-8 * time.Hour),
			AIWindowEndAt:      base.Add(90 * time.Minute),
			RemainingHours:     1.5,
			Urgency:            domain.HeatUrgencyCritical,
			IsInseminated:      false,
			LastCalvingDaysAgo: intPtr(68),
			EventType:          domain.EventHeat,
		},
		domain.HeatEvent{
			ID:                 "ht-03-1305",
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           TenantID,
			FarmID:             "farm-03-huyenthoai",
			FarmName:           "VN-HuyenThoai Farm",
			VID:                "1305",
			EID:                makeEID(3, 6),
			Group:              "High Yield",
			ReproductiveStatus: domain.ReproOpen,
			HeatIntensity:      86,
			HeatStartAt:        base.Add(-9 * time.Hour),
			AIWindowStartAt:    base.Add(-3 * time.Hour),
			AIWindowEndAt:      base.Add(330 * time.Minute),
			RemainingHours:     5.5,
			Urgency:            domain.HeatUrgencyOptimal,
			IsInseminated:      false,
			LastCalvingDaysAgo: intPtr(74),
			EventType:          domain.EventHeat,
		},
		domain.HeatEvent{
			ID:                 "ht-07-1704",
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           TenantID,
			FarmID:             "farm-07-tan-bao-agtech",
			FarmName:           "VN-TAN BAO AGTECH FARM",
			VID:                "1704",
			EID:                makeEID(7, 5),
			Group:              "Mid Lactation",
			ReproductiveStatus: domain.ReproOpen,
			HeatIntensity:      81,
			HeatStartAt:        base.Add(-6 * time.Hour),
			AIWindowStartAt:    base.Add(-1 * time.Hour),
			AIWindowEndAt:      base.Add(8 * time.Hour),
			RemainingHours:     8.0,
			Urgency:            domain.HeatUrgencyOptimal,
			IsInseminated:      false,
			LastCalvingDaysAgo: intPtr(62),
			EventType:          domain.EventHeat,
		},
		domain.HeatEvent{
			ID:                 "ht-12-2206",
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           TenantID,
			FarmID:             "farm-12-vh-dairyfarm",
			FarmName:           "VN-VH DAIRYFARM",
			VID:                "2206",
			EID:                makeEID(12, 7),
			Group:              "High Yield",
			ReproductiveStatus: domain.ReproInseminated,
			HeatIntensity:      88,
			HeatStartAt:        base.Add(-12 * time.Hour),
			AIWindowStartAt:    base.Add(-6 * time.Hour),
			AIWindowEndAt:      base.Add(4 * time.Hour),
			RemainingHours:     4.0,
			Urgency:            domain.HeatUrgencyInseminated,
			IsInseminated:      true,
			LastCalvingDaysAgo: intPtr(81),
			LastAIDaysAgo:      intPtr(0),
			EventType:          domain.EventInsemination,
		},
		domain.HeatEvent{
			ID:                 "ht-06-1609",
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           TenantID,
			FarmID:             "farm-06-quyet-thang",
			FarmName:           "VN-Quyet Thang Farm",
			VID:                "1609",
			EID:                makeEID(6, 10),
			Group:              "Fresh",
			ReproductiveStatus: domain.ReproOpen,
			HeatIntensity:      79,
			HeatStartAt:        base.Add(-15 * time.Hour),
			AIWindowStartAt:    base.Add(-9 * time.Hour),
			AIWindowEndAt:      base.Add(75 * time.Minute),
			RemainingHours:     1.25,
			Urgency:            domain.HeatUrgencyCritical,
			IsInseminated:      false,
			LastCalvingDaysAgo: intPtr(55),
			EventType:          domain.EventHeat,
		},
		domain.HeatEvent{
			ID:                 "ht-11-2108",
			SchemaVersion:      domain.SchemaVersion,
			TenantID:           TenantID,
			FarmID:             "farm-11-van-uan",
			FarmName:           "VN-Van Uan Farm",
			VID:                "2108",
			EID:                makeEID(11, 9),
			Group:              "Mid Lactation",
			ReproductiveStatus: domain.ReproOpen,
			HeatIntensity:      84,
			HeatStartAt:        base.Add(-7 * time.Hour),
			AIWindowStartAt:    base.Add(-2 * time.Hour),
			AIWindowEndAt:      base.Add(6 * time.Hour),
			RemainingHours:     6.0,
			Urgency:            domain.HeatUrgencyOptimal,
			IsInseminated:      false,
			LastCalvingDaysAgo: intPtr(70),
			EventType:          domain.EventHeat,
		},
	)

	// Suspected injured cows on other farms (Standing + Activity + Resting Abnormal).
	s.healthAlerts = append(s.healthAlerts,
		domain.HealthAlert{
			ID:             "ha-01-1104",
			SchemaVersion:  domain.SchemaVersion,
			TenantID:       TenantID,
			FarmID:         "farm-01-pham-hoang-phuc",
			FarmName:       "Phạm Hoàng Phúc",
			VID:            "1104",
			EID:            makeEID(1, 5),
			Group:          "High Yield",
			ActiveTagID:    "AT-01-0005",
			StartedAt:      base.Add(-18 * time.Hour),
			DurationHours:  18,
			HealthIndexPct: 24,
			Trend6h:        domain.TrendDecreasing,
			History6h:      []int{52, 46, 39, 34, 28, 24},
			Behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorResting, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorStanding, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorActivity, State: domain.BehaviorAbnormal},
			},
			SuspectedInjury:  true,
			InjuryReason:     "Suspected hoof injury / lameness (Standing, Activity & Resting abnormal)",
			Severity:         domain.SeverityP1,
			TriageState:      domain.TriageNew,
			ClinicalCategory: domain.ClinicalInjuryLameness,
			UpdatedAt:        base.Add(-20 * time.Minute),
		},
		domain.HealthAlert{
			ID:             "ha-03-1311",
			SchemaVersion:  domain.SchemaVersion,
			TenantID:       TenantID,
			FarmID:         "farm-03-huyenthoai",
			FarmName:       "VN-HuyenThoai Farm",
			VID:            "1311",
			EID:            makeEID(3, 12),
			Group:          "Fresh",
			ActiveTagID:    "AT-03-0012",
			StartedAt:      base.Add(-28 * time.Hour),
			DurationHours:  28,
			HealthIndexPct: 18,
			Trend6h:        domain.TrendDecreasing,
			History6h:      []int{45, 38, 32, 26, 22, 18},
			Behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorResting, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorStanding, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorActivity, State: domain.BehaviorAbnormal},
			},
			SuspectedInjury:  true,
			InjuryReason:     "Suspected acute lameness / leg injury (Standing, Activity & Resting abnormal)",
			Severity:         domain.SeverityP1,
			TriageState:      domain.TriageInvestigating,
			ClinicalCategory: domain.ClinicalInjuryLameness,
			VetNote:          "Scheduled hoof trim and gait inspection",
			UpdatedAt:        base.Add(-45 * time.Minute),
		},
		domain.HealthAlert{
			ID:             "ha-12-2214",
			SchemaVersion:  domain.SchemaVersion,
			TenantID:       TenantID,
			FarmID:         "farm-12-vh-dairyfarm",
			FarmName:       "VN-VH DAIRYFARM",
			VID:            "2214",
			EID:            makeEID(12, 15),
			Group:          "Mid Lactation",
			ActiveTagID:    "AT-12-0015",
			StartedAt:      base.Add(-12 * time.Hour),
			DurationHours:  12,
			HealthIndexPct: 35,
			Trend6h:        domain.TrendDecreasing,
			History6h:      []int{60, 54, 49, 44, 39, 35},
			Behaviors: []domain.BehaviorStatus{
				{Name: domain.BehaviorRumination, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorFeeding, State: domain.BehaviorAbnormal},
				{Name: domain.BehaviorResting, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorStanding, State: domain.BehaviorNoChange},
				{Name: domain.BehaviorActivity, State: domain.BehaviorNoChange},
			},
			SuspectedInjury:  false,
			Severity:         domain.SeverityP2,
			TriageState:      domain.TriageTreating,
			ClinicalCategory: domain.ClinicalMastitis,
			VetNote:          "Intramammary antibiotic started; 5-day milk withdrawal",
			WithdrawalDays:   5,
			VerifiedBy:       "dr-minh",
			UpdatedAt:        base.Add(-60 * time.Minute),
		},
	)

	// Additional Repro issues across other farms.
	s.reproIssues = append(s.reproIssues,
		domain.ReproIssue{
			ID:                 "ri-02-1208",
			TenantID:           TenantID,
			FarmID:             "farm-02-dinh-van-tan",
			FarmName:           "VN-Dinh Van Tan",
			VID:                "1208",
			EID:                makeEID(2, 9),
			Group:              "High Yield",
			Lactation:          2,
			ReproductiveStatus: domain.ReproOpen,
			IssueType:          domain.ReproIssueAnestrous,
			DetectedAt:         base.AddDate(0, 0, -19),
			DetectedDaysAgo:    19,
			LastCalvingDaysAgo: intPtr(79),
			VWP:                50,
		},
		domain.ReproIssue{
			ID:                 "ri-05-1503",
			TenantID:           TenantID,
			FarmID:             "farm-05-quang-vinh",
			FarmName:           "VN-Quang Vinh Farm",
			VID:                "1503",
			EID:                makeEID(5, 4),
			Group:              "Mid Lactation",
			Lactation:          3,
			ReproductiveStatus: domain.ReproNotPregnant,
			IssueType:          domain.ReproIssuePregnancyLoss,
			DetectedAt:         base.AddDate(0, 0, -6),
			DetectedDaysAgo:    6,
			LastAIDaysAgo:      intPtr(48),
			LastCalvingDaysAgo: intPtr(130),
			VWP:                50,
		},
		domain.ReproIssue{
			ID:                 "ri-10-2007",
			TenantID:           TenantID,
			FarmID:             "farm-10-van-hieu",
			FarmName:           "VN-Van Hieu Farm",
			VID:                "2007",
			EID:                makeEID(10, 8),
			Group:              "Fresh",
			Lactation:          1,
			ReproductiveStatus: domain.ReproOpen,
			IssueType:          domain.ReproIssueIrregularHeats,
			DetectedAt:         base.AddDate(0, 0, -34),
			DetectedDaysAgo:    34,
			LastCalvingDaysAgo: intPtr(95),
			VWP:                50,
		},
	)

	// Recompute heat windows & health/injury flags through internal/engine as single source of truth.
	for i := range s.heats {
		rem := engine.CalculateAIWindowRemainingHours(s.heats[i].AIWindowEndAt, base)
		s.heats[i].RemainingHours = rem
		s.heats[i].Urgency = engine.ClassifyHeatUrgency(rem, s.heats[i].IsInseminated)
	}
	for i := range s.healthAlerts {
		ha := &s.healthAlerts[i]
		ha.Severity = engine.EvaluateHealthSeverity(ha.HealthIndexPct, ha.Trend6h, ha.DurationHours, ha.Behaviors)
		suspected, reason := engine.DetectSuspectedInjury(ha.HealthIndexPct, ha.Trend6h, ha.DurationHours, ha.Behaviors)
		ha.SuspectedInjury = suspected
		if suspected {
			ha.InjuryReason = reason
		} else {
			ha.InjuryReason = ""
		}
	}
}

func (s *Store) seedInitialTicketsAndAlerts(base time.Time) {
	s.ticketSeq = 2
	s.tickets = []domain.MaintenanceTicket{
		{
			ID:         "tkt-000001",
			TenantID:   TenantID,
			FarmID:     "farm-04-loi-tuoi",
			FarmName:   "VN-LOI TUOI FARM",
			DeviceID:   "gw-04",
			DeviceKind: "GATEWAY",
			IssueType:  "GATEWAY_DOWN",
			Status:     domain.TicketOpen,
			AssignedTo: "tech-nam",
			Notes:      "Gateway 10:CE:45:01:64:44 offline > 90m; verify barn power & LTE uplink",
			CreatedAt:  base.Add(-75 * time.Minute),
		},
		{
			ID:         "tkt-000002",
			TenantID:   TenantID,
			FarmID:     "farm-09-van-chuc",
			FarmName:   "VN-Van Chuc FARM",
			DeviceID:   "AT-09-0058",
			DeviceKind: "ACTIVE_TAG",
			IssueType:  "OFF_ANIMAL",
			Status:     domain.TicketInProgress,
			AssignedTo: "tech-linh",
			Notes:      "Locate dropped collar in Freestall Alley B and re-fit",
			CreatedAt:  base.Add(-3 * time.Hour),
		},
	}

	// Build raw alerts including per-tag offline alerts on VN-LOI TUOI FARM,
	// then pass through engine.SuppressByGatewayRootCause so root-cause grouping runs live.
	rawAlerts := []domain.CorrelatedAlert{
		{
			ID:              "al-gw-04",
			TenantID:        TenantID,
			FarmID:          "farm-04-loi-tuoi",
			FarmName:        "VN-LOI TUOI FARM",
			Category:        domain.CategoryGateway,
			Severity:        domain.SeverityP0,
			Title:           "Gateway Offline (10:CE:45:01:64:44)",
			Description:     "Primary barn gateway unreachable for 95m; downstream Active Tag offline alerts collapsed under gateway root cause.",
			EntityID:        "gw-04",
			SuppressedCount: 0,
			Acknowledged:    false,
			CreatedAt:       base.Add(-90 * time.Minute),
		},
		{
			ID:          "al-ha-09-0100",
			TenantID:    TenantID,
			FarmID:      "farm-09-van-chuc",
			FarmName:    "VN-Van Chuc FARM",
			Category:    domain.CategoryHealth,
			Severity:    domain.SeverityP0,
			Title:       "Critical Health & Suspected Injury — Cow 0100",
			Description: "Health Index 0% for 136h with 5/5 Abnormal behaviors (Rumination, Feeding, Resting, Standing, Activity).",
			EntityID:    "ha-09-0100",
			AnimalVID:   "0100",
			CreatedAt:   base.Add(-2 * time.Hour),
		},
		{
			ID:          "al-ht-06-1609",
			TenantID:    TenantID,
			FarmID:      "farm-06-quyet-thang",
			FarmName:    "VN-Quyet Thang Farm",
			Category:    domain.CategoryHeat,
			Severity:    domain.SeverityP1,
			Title:       "CRITICAL AI Window (1.25h left) — Cow 1609",
			Description: "Estrus intensity 79; AI window closing soon.",
			EntityID:    "ht-06-1609",
			AnimalVID:   "1609",
			CreatedAt:   base.Add(-40 * time.Minute),
		},
		{
			ID:          "al-ht-01-1102",
			TenantID:    TenantID,
			FarmID:      "farm-01-pham-hoang-phuc",
			FarmName:    "Phạm Hoàng Phúc",
			Category:    domain.CategoryHeat,
			Severity:    domain.SeverityP1,
			Title:       "CRITICAL AI Window (1.5h left) — Cow 1102",
			Description: "Estrus intensity 92; optimal insemination closing.",
			EntityID:    "ht-01-1102",
			AnimalVID:   "1102",
			CreatedAt:   base.Add(-30 * time.Minute),
		},
		{
			ID:          "al-ha-01-1104",
			TenantID:    TenantID,
			FarmID:      "farm-01-pham-hoang-phuc",
			FarmName:    "Phạm Hoàng Phúc",
			Category:    domain.CategoryHealth,
			Severity:    domain.SeverityP1,
			Title:       "Suspected Lameness Injury — Cow 1104",
			Description: "Standing + Activity + Resting Abnormal; Health Index 24% decreasing.",
			EntityID:    "ha-01-1104",
			AnimalVID:   "1104",
			CreatedAt:   base.Add(-50 * time.Minute),
		},
		{
			ID:          "al-ha-09-0617",
			TenantID:    TenantID,
			FarmID:      "farm-09-van-chuc",
			FarmName:    "VN-Van Chuc FARM",
			Category:    domain.CategoryHealth,
			Severity:    domain.SeverityP1,
			Title:       "Chronic Health Alert (969h) — Cow 0617",
			Description: "Health Index 0% decreasing with 4/5 Abnormal behaviors.",
			EntityID:    "ha-09-0617",
			AnimalVID:   "0617",
			CreatedAt:   base.Add(-4 * time.Hour),
		},
		{
			ID:          "al-ri-05-1503",
			TenantID:    TenantID,
			FarmID:      "farm-05-quang-vinh",
			FarmName:    "VN-Quang Vinh Farm",
			Category:    domain.CategoryRepro,
			Severity:    domain.SeverityP2,
			Title:       "Pregnancy Loss Detected — Cow 1503",
			Description: "Early embryonic / pregnancy loss flagged 48d post-AI.",
			EntityID:    "ri-05-1503",
			AnimalVID:   "1503",
			CreatedAt:   base.Add(-6 * time.Hour),
		},
	}

	for _, tg := range s.tags {
		if tg.FarmID == "farm-04-loi-tuoi" && tg.State == domain.TagStateOffline {
			rawAlerts = append(rawAlerts, domain.CorrelatedAlert{
				ID:          "al-tag-" + tg.ID,
				TenantID:    TenantID,
				FarmID:      tg.FarmID,
				FarmName:    tg.FarmName,
				Category:    domain.CategoryDevice,
				Severity:    domain.SeverityP1,
				Title:       "Active Tag Offline — " + tg.ID,
				Description: "Tag offline due to missed packets",
				EntityID:    tg.ID,
				AnimalVID:   tg.AnimalVID,
				CreatedAt:   base.Add(-90 * time.Minute),
			})
		}
	}

	s.alerts = engine.SuppressByGatewayRootCause(s.gateways, rawAlerts)

	s.eventSeq = 2
	s.events = []domain.AnimalEvent{
		{
			ID:        "evt-000001",
			TenantID:  TenantID,
			FarmID:    "farm-09-van-chuc",
			FarmName:  "VN-Van Chuc FARM",
			VID:       "0100",
			EventType: "TREATMENT",
			Note:      "Ghi nhận giảm nhai lại, kiểm tra móng chân sau phải",
			CreatedBy: "dr-minh",
			CreatedAt: base.Add(-4 * time.Hour),
		},
		{
			ID:        "evt-000002",
			TenantID:  TenantID,
			FarmID:    "farm-01-pham-hoang-phuc",
			FarmName:  "Phạm Hoàng Phúc",
			VID:       "1102",
			EventType: "NOTE",
			Note:      "Bò động dục mạnh, chuẩn bị tinh phối lúc 14:00",
			CreatedBy: "phphuc",
			CreatedAt: base.Add(-45 * time.Minute),
		},
	}
}

func (s *Store) recomputeFarmSummariesLocked() {
	for i := range s.farms {
		f := &s.farms[i]
		f.InHeatCount = 0
		f.HealthAlertCount = 0
		f.SuspectedInjuryCount = 0
		f.ReproIssueCount = 0
		f.TagTotal = 0
		f.TagOK = 0
		f.TagOffAnimal = 0
		f.TagOffline = 0
		f.TagLowBattery = 0
		f.GatewayTotal = 0
		f.GatewayOnline = false
	}

	for _, gw := range s.gateways {
		if idx, ok := s.farmIndex[gw.FarmID]; ok {
			s.farms[idx].GatewayTotal++
			if gw.Online {
				s.farms[idx].GatewayOnline = true
			}
		}
	}

	for _, t := range s.tags {
		idx, ok := s.farmIndex[t.FarmID]
		if !ok {
			continue
		}
		f := &s.farms[idx]
		f.TagTotal++
		switch t.State {
		case domain.TagStateOK:
			f.TagOK++
		case domain.TagStateOffAnimal:
			f.TagOffAnimal++
		case domain.TagStateOffline:
			f.TagOffline++
		case domain.TagStateNotPaired:
			f.TagLowBattery++
		}
		if t.State == domain.TagStateOK && t.BatteryPct < 20.0 {
			f.TagLowBattery++
		}
	}

	for _, h := range s.heats {
		if idx, ok := s.farmIndex[h.FarmID]; ok {
			s.farms[idx].InHeatCount++
		}
	}
	for _, r := range s.reproIssues {
		if idx, ok := s.farmIndex[r.FarmID]; ok {
			s.farms[idx].ReproIssueCount++
		}
	}
	for _, ha := range s.healthAlerts {
		if idx, ok := s.farmIndex[ha.FarmID]; ok {
			if ha.TriageState != domain.TriageRecovered {
				s.farms[idx].HealthAlertCount++
				if ha.SuspectedInjury {
					s.farms[idx].SuspectedInjuryCount++
				}
			}
		}
	}
}

func farmAllowed(allowedFarms map[string]bool, farmID string) bool {
	if allowedFarms == nil {
		return true
	}
	return allowedFarms[farmID]
}

func severityRank(sev domain.AlertSeverity) int {
	switch sev {
	case domain.SeverityP0:
		return 0
	case domain.SeverityP1:
		return 1
	case domain.SeverityP2:
		return 2
	case domain.SeverityP3:
		return 3
	default:
		return 4
	}
}

// FarmExists checks if a farmID exists in the simulator store.
func (s *Store) FarmExists(farmID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.farmIndex[farmID]
	return ok
}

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

// ListHealthAlerts returns health/injury alerts filtered by farmID, suspectedInjury, and triageState.
func (s *Store) ListHealthAlerts(allowedFarms map[string]bool, farmID string, suspectedInjury *bool, triageState string) []domain.HealthAlert {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.HealthAlert, 0, len(s.healthAlerts))
	for _, ha := range s.healthAlerts {
		if !farmAllowed(allowedFarms, ha.FarmID) {
			continue
		}
		if farmID != "" && ha.FarmID != farmID {
			continue
		}
		if suspectedInjury != nil && ha.SuspectedInjury != *suspectedInjury {
			continue
		}
		if triageState != "" && !strings.EqualFold(string(ha.TriageState), triageState) {
			continue
		}
		clone := ha
		clone.History6h = append([]int(nil), ha.History6h...)
		clone.Behaviors = append([]domain.BehaviorStatus(nil), ha.Behaviors...)
		out = append(out, clone)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return out[i].DurationHours > out[j].DurationHours
	})
	return out
}

func isValidTriageState(st domain.TriageState) bool {
	switch st {
	case domain.TriageNew, domain.TriageInvestigating, domain.TriageTreating, domain.TriageRecovered:
		return true
	default:
		return false
	}
}

func isValidClinicalCategory(cat domain.ClinicalCategory) bool {
	switch cat {
	case "", domain.ClinicalInjuryLameness, domain.ClinicalMastitis, domain.ClinicalDigestive, domain.ClinicalOther:
		return true
	default:
		return false
	}
}

// UpdateHealthTriage mutates triage state and clinical fields on a HealthAlert,
// enforcing RBAC and the forward triage FSM via engine.TransitionTriageState.
func (s *Store) UpdateHealthTriage(id, actorID string, actorRole domain.Role, req domain.TriageUpdateRequest, allowedFarms map[string]bool) (domain.HealthAlert, domain.HealthAlert, error) {
	if !isValidTriageState(req.NextState) {
		return domain.HealthAlert{}, domain.HealthAlert{}, fmt.Errorf("%w: invalid triage_state %q", ErrValidation, req.NextState)
	}
	if !isValidClinicalCategory(req.ClinicalCategory) {
		return domain.HealthAlert{}, domain.HealthAlert{}, fmt.Errorf("%w: invalid clinical_category %q", ErrValidation, req.ClinicalCategory)
	}
	if req.WithdrawalDays < 0 || req.WithdrawalDays > 365 {
		return domain.HealthAlert{}, domain.HealthAlert{}, fmt.Errorf("%w: withdrawal_days must be between 0 and 365", ErrValidation)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.healthAlerts {
		if s.healthAlerts[i].ID != id {
			continue
		}
		if !farmAllowed(allowedFarms, s.healthAlerts[i].FarmID) {
			return domain.HealthAlert{}, domain.HealthAlert{}, ErrForbidden
		}
		if err := engine.TransitionTriageState(s.healthAlerts[i].TriageState, req.NextState, actorRole); err != nil {
			if actorRole != domain.RoleSystemOwner && actorRole != domain.RoleFarmManager && actorRole != domain.RoleVetBreeder {
				return domain.HealthAlert{}, domain.HealthAlert{}, fmt.Errorf("%w: %v", ErrForbidden, err)
			}
			return domain.HealthAlert{}, domain.HealthAlert{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		pre := s.healthAlerts[i]
		pre.History6h = append([]int(nil), pre.History6h...)
		pre.Behaviors = append([]domain.BehaviorStatus(nil), pre.Behaviors...)

		s.healthAlerts[i].TriageState = req.NextState
		if req.ClinicalCategory != "" {
			s.healthAlerts[i].ClinicalCategory = req.ClinicalCategory
		}
		if req.VetNote != "" {
			s.healthAlerts[i].VetNote = req.VetNote
		}
		s.healthAlerts[i].WithdrawalDays = req.WithdrawalDays
		s.healthAlerts[i].VerifiedBy = actorID
		s.healthAlerts[i].UpdatedAt = time.Now().UTC()

		post := s.healthAlerts[i]
		post.History6h = append([]int(nil), post.History6h...)
		post.Behaviors = append([]domain.BehaviorStatus(nil), post.Behaviors...)
		s.recomputeFarmSummariesLocked()
		return pre, post, nil
	}

	return domain.HealthAlert{}, domain.HealthAlert{}, fmt.Errorf("%w: health alert %q", ErrNotFound, id)
}

// ListDevices returns gateways, active tags, and readers filtered by farmID, tag state, and device kind.
func (s *Store) ListDevices(allowedFarms map[string]bool, farmID, state, kind string) DevicesResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	resp := DevicesResponse{
		Gateways:   make([]domain.Gateway, 0),
		ActiveTags: make([]domain.ActiveTag, 0),
		Readers:    make([]domain.Reader, 0),
	}

	wantKind := strings.ToUpper(strings.TrimSpace(kind))
	includeGW := wantKind == "" || wantKind == "GATEWAY"
	includeTags := wantKind == "" || wantKind == "ACTIVE_TAG"
	includeReaders := wantKind == "" || wantKind == "READER"

	if includeGW {
		for _, gw := range s.gateways {
			if !farmAllowed(allowedFarms, gw.FarmID) {
				continue
			}
			if farmID != "" && gw.FarmID != farmID {
				continue
			}
			if state != "" && (strings.EqualFold(state, "online") || (strings.EqualFold(state, "offline") && wantKind == "GATEWAY")) {
				onlineStr := "offline"
				if gw.Online {
					onlineStr = "online"
				}
				if !strings.EqualFold(state, onlineStr) {
					continue
				}
			}
			resp.Gateways = append(resp.Gateways, gw)
			resp.Summary.GatewaysTotal++
			if gw.Online {
				resp.Summary.GatewaysOnline++
			}
		}
	}

	var wantStates []string
	if state != "" {
		for _, part := range strings.Split(state, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				wantStates = append(wantStates, trimmed)
			}
		}
	}
	matchesTagState := func(st domain.ActiveTagState) bool {
		if len(wantStates) == 0 {
			return true
		}
		for _, ws := range wantStates {
			if strings.EqualFold(string(st), ws) {
				return true
			}
		}
		return false
	}

	if includeTags {
		for _, t := range s.tags {
			if !farmAllowed(allowedFarms, t.FarmID) {
				continue
			}
			if farmID != "" && t.FarmID != farmID {
				continue
			}
			resp.Summary.TagsTotal++
			switch t.State {
			case domain.TagStateOK:
				resp.Summary.TagsOK++
			case domain.TagStateOffAnimal:
				resp.Summary.TagsOffAnimal++
			case domain.TagStateOffline:
				resp.Summary.TagsOffline++
			case domain.TagStateNotPaired:
				resp.Summary.TagsNotPaired++
			case domain.TagStateWarranty:
				resp.Summary.TagsWarranty++
			}
			if !matchesTagState(t.State) {
				continue
			}
			resp.ActiveTags = append(resp.ActiveTags, t)
		}
	}

	if includeReaders {
		for _, r := range s.readers {
			if !farmAllowed(allowedFarms, r.FarmID) {
				continue
			}
			if farmID != "" && r.FarmID != farmID {
				continue
			}
			resp.Readers = append(resp.Readers, r)
			resp.Summary.ReadersTotal++
		}
	}

	return resp
}

// ListTickets returns maintenance tickets filtered by allowedFarms and farmID.
func (s *Store) ListTickets(allowedFarms map[string]bool, farmID string) []domain.MaintenanceTicket {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.MaintenanceTicket, 0, len(s.tickets))
	for i := len(s.tickets) - 1; i >= 0; i-- {
		tkt := s.tickets[i]
		if !farmAllowed(allowedFarms, tkt.FarmID) {
			continue
		}
		if farmID != "" && tkt.FarmID != farmID {
			continue
		}
		out = append(out, tkt)
	}
	return out
}

// CreateTicket validates and stores a new field maintenance ticket.
func (s *Store) CreateTicket(req domain.CreateTicketRequest, allowedFarms map[string]bool) (domain.MaintenanceTicket, error) {
	if strings.TrimSpace(req.FarmID) == "" || strings.TrimSpace(req.DeviceID) == "" {
		return domain.MaintenanceTicket{}, fmt.Errorf("%w: farm_id and device_id are required", ErrValidation)
	}
	kind := strings.ToUpper(strings.TrimSpace(req.DeviceKind))
	switch kind {
	case "GATEWAY", "ACTIVE_TAG", "READER":
	default:
		return domain.MaintenanceTicket{}, fmt.Errorf("%w: invalid device_kind %q", ErrValidation, req.DeviceKind)
	}
	issue := strings.ToUpper(strings.TrimSpace(req.IssueType))
	switch issue {
	case "OFF_ANIMAL", "OFFLINE", "LOW_BATTERY", "GATEWAY_DOWN", "WARRANTY":
	default:
		return domain.MaintenanceTicket{}, fmt.Errorf("%w: invalid issue_type %q", ErrValidation, req.IssueType)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx, ok := s.farmIndex[req.FarmID]
	if !ok {
		return domain.MaintenanceTicket{}, fmt.Errorf("%w: farm %q", ErrNotFound, req.FarmID)
	}
	if !farmAllowed(allowedFarms, req.FarmID) {
		return domain.MaintenanceTicket{}, ErrForbidden
	}

	s.ticketSeq++
	tkt := domain.MaintenanceTicket{
		ID:         fmt.Sprintf("tkt-%06d", s.ticketSeq),
		TenantID:   TenantID,
		FarmID:     req.FarmID,
		FarmName:   s.farms[idx].Name,
		DeviceID:   strings.TrimSpace(req.DeviceID),
		DeviceKind: kind,
		IssueType:  issue,
		Status:     domain.TicketOpen,
		AssignedTo: strings.TrimSpace(req.AssignedTo),
		Notes:      strings.TrimSpace(req.Notes),
		CreatedAt:  time.Now().UTC(),
	}
	s.tickets = append(s.tickets, tkt)
	return tkt, nil
}

// ListAlerts returns correlated alerts filtered by allowedFarms, farmID, and severity.
func (s *Store) ListAlerts(allowedFarms map[string]bool, farmID, severity string) []domain.CorrelatedAlert {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.CorrelatedAlert, 0, len(s.alerts))
	for _, al := range s.alerts {
		if !farmAllowed(allowedFarms, al.FarmID) {
			continue
		}
		if farmID != "" && al.FarmID != farmID {
			continue
		}
		if severity != "" && !strings.EqualFold(string(al.Severity), severity) {
			continue
		}
		out = append(out, al)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// AcknowledgeAlert marks a correlated alert as acknowledged, returning pre/post snapshots.
func (s *Store) AcknowledgeAlert(id string, allowedFarms map[string]bool) (domain.CorrelatedAlert, domain.CorrelatedAlert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.alerts {
		if s.alerts[i].ID != id {
			continue
		}
		if !farmAllowed(allowedFarms, s.alerts[i].FarmID) {
			return domain.CorrelatedAlert{}, domain.CorrelatedAlert{}, ErrForbidden
		}
		pre := s.alerts[i]
		s.alerts[i].Acknowledged = true
		post := s.alerts[i]
		return pre, post, nil
	}
	return domain.CorrelatedAlert{}, domain.CorrelatedAlert{}, fmt.Errorf("%w: alert %q", ErrNotFound, id)
}

// ValidateTelemetry checks ISO 11784 EID, ISO 8601 UTC timestamp, and SI bounds
// via the shared internal/validation package.
func ValidateTelemetry(p domain.TelemetryIngestPayload) (time.Time, error) {
	if p.SchemaVersion != domain.SchemaVersion {
		return time.Time{}, fmt.Errorf("%w: unsupported schema_version %q", ErrValidation, p.SchemaVersion)
	}
	if p.TenantID != TenantID {
		return time.Time{}, fmt.Errorf("%w: invalid tenant_id %q", ErrValidation, p.TenantID)
	}
	if err := validation.ValidateTelemetryBounds(p); err != nil {
		return time.Time{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	ts, err := validation.ValidateISO8601UTC(p.TimestampUTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	return ts, nil
}

// IngestTelemetry validates and applies an incoming device telemetry packet to the store.
func (s *Store) IngestTelemetry(p domain.TelemetryIngestPayload, allowedFarms map[string]bool) (*domain.ActiveTag, domain.ActiveTag, error) {
	ts, err := ValidateTelemetry(p)
	if err != nil {
		return nil, domain.ActiveTag{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx, ok := s.farmIndex[p.FarmID]
	if !ok {
		return nil, domain.ActiveTag{}, fmt.Errorf("%w: farm %q", ErrNotFound, p.FarmID)
	}
	if !farmAllowed(allowedFarms, p.FarmID) {
		return nil, domain.ActiveTag{}, ErrForbidden
	}

	sev, diag := engine.EvaluateTagHealth(p.TagState, p.BatteryPct, p.RSSIDbm, ts, ts)
	if sev == "" {
		sev = domain.SeverityP3
	}
	issue := ""
	if diag != "OK" {
		issue = diag
	}

	for i := range s.tags {
		if s.tags[i].ID == p.DeviceID && s.tags[i].FarmID == p.FarmID {
			pre := s.tags[i]
			s.tags[i].BatteryPct = p.BatteryPct
			s.tags[i].RSSIDbm = p.RSSIDbm
			s.tags[i].TemperatureC = p.TemperatureC
			s.tags[i].State = p.TagState
			s.tags[i].LastSeenAt = ts
			s.tags[i].HealthSeverity = sev
			s.tags[i].IssueSummary = issue
			if p.AnimalEID != "" {
				s.tags[i].AnimalEID = p.AnimalEID
			}
			s.farms[idx].LastSyncAt = ts
			s.recomputeFarmSummariesLocked()
			return &pre, s.tags[i], nil
		}
	}

	newTag := domain.ActiveTag{
		ID:              p.DeviceID,
		TenantID:        TenantID,
		FarmID:          p.FarmID,
		FarmName:        s.farms[idx].Name,
		Type:            domain.TagTypeCollar,
		AnimalEID:       p.AnimalEID,
		State:           p.TagState,
		BatteryPct:      p.BatteryPct,
		TemperatureC:    p.TemperatureC,
		RSSIDbm:         p.RSSIDbm,
		HardwareVersion: "HW-3.4",
		SoftwareVersion: "FW-2.9.1",
		FirstSeenAt:     ts,
		LastSeenAt:      ts,
		HealthSeverity:  sev,
		IssueSummary:    issue,
	}
	s.tags = append(s.tags, newTag)
	s.farms[idx].LastSyncAt = ts
	s.recomputeFarmSummariesLocked()
	return nil, newTag, nil
}

func intPtr(v int) *int {
	return &v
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

// ListEvents returns manual herd events/notes filtered by allowedFarms and farmID.
func (s *Store) ListEvents(allowedFarms map[string]bool, farmID string) []domain.AnimalEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.AnimalEvent, 0, len(s.events))
	for i := len(s.events) - 1; i >= 0; i-- {
		ev := s.events[i]
		if !farmAllowed(allowedFarms, ev.FarmID) {
			continue
		}
		if farmID != "" && ev.FarmID != farmID {
			continue
		}
		out = append(out, ev)
	}
	return out
}

// CreateAnimalEvent validates and records a manual animal event or note.
func (s *Store) CreateAnimalEvent(actorID string, req domain.CreateEventRequest, allowedFarms map[string]bool) (domain.AnimalEvent, error) {
	if strings.TrimSpace(req.FarmID) == "" || strings.TrimSpace(req.VID) == "" || strings.TrimSpace(req.Note) == "" {
		return domain.AnimalEvent{}, fmt.Errorf("%w: farm_id, vid, and note are required", ErrValidation)
	}
	evType := strings.ToUpper(strings.TrimSpace(req.EventType))
	switch evType {
	case "INSEMINATION", "PREGNANCY_CHECK", "TREATMENT", "HOOF_TRIM", "NOTE":
	default:
		return domain.AnimalEvent{}, fmt.Errorf("%w: invalid event_type %q", ErrValidation, req.EventType)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx, ok := s.farmIndex[req.FarmID]
	if !ok {
		return domain.AnimalEvent{}, fmt.Errorf("%w: farm %q", ErrNotFound, req.FarmID)
	}
	if !farmAllowed(allowedFarms, req.FarmID) {
		return domain.AnimalEvent{}, ErrForbidden
	}

	s.eventSeq++
	ev := domain.AnimalEvent{
		ID:        fmt.Sprintf("evt-%06d", s.eventSeq),
		TenantID:  TenantID,
		FarmID:    req.FarmID,
		FarmName:  s.farms[idx].Name,
		VID:       strings.TrimSpace(req.VID),
		EventType: evType,
		Note:      strings.TrimSpace(req.Note),
		CreatedBy: actorID,
		CreatedAt: time.Now().UTC(),
	}
	s.events = append(s.events, ev)
	return ev, nil
}
