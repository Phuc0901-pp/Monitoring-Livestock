package simulator

import (
	"errors"
	"fmt"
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
	id             string
	name           string
	totalAnimals   int
	gatewayMAC     string
	gwOnline       bool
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
