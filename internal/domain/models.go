// Package domain defines the shared international-standard data structures
// (ISO 11784/11785, ICAR ADE, ISO 8601 UTC, SI/UCUM units, RFC 9457)
// for the Multi-Farm Livestock & Device Monitoring Platform.
package domain

import "time"

// SchemaVersion identifies the canonical payload schema version.
const SchemaVersion = "1.0.0"

// Role represents RBAC roles enforced across farms.
type Role string

const (
	RoleSystemOwner Role = "SYSTEM_OWNER"
	RoleFarmManager Role = "FARM_MANAGER"
	RoleVetBreeder  Role = "VET_BREEDER"
	RoleDeviceTech  Role = "DEVICE_TECH"
)

// LifetimeStatus represents an animal's lifecycle state.
type LifetimeStatus string

const (
	LifetimeCurrent LifetimeStatus = "Current"
	LifetimeSold    LifetimeStatus = "Sold"
	LifetimeDied    LifetimeStatus = "Died"
)

// ReproductiveStatus represents ICAR/Datamars reproduction statuses.
type ReproductiveStatus string

const (
	ReproOpen        ReproductiveStatus = "Open"
	ReproInseminated ReproductiveStatus = "Inseminated"
	ReproPregnant    ReproductiveStatus = "Pregnant"
	ReproNotPregnant ReproductiveStatus = "Not pregnant"
	ReproFresh       ReproductiveStatus = "Fresh"
	ReproDoNotBreed  ReproductiveStatus = "Do not breed"
	ReproUnknown     ReproductiveStatus = "Unknown"
)

// ReproIssueType represents Datamars reproduction issue classifications.
type ReproIssueType string

const (
	ReproIssueAnestrous      ReproIssueType = "Anestrous"
	ReproIssueIrregularHeats ReproIssueType = "Irregular heats"
	ReproIssuePregnancyLoss  ReproIssueType = "Pregnancy loss"
)

// HeatUrgency classifies remaining AI window urgency.
type HeatUrgency string

const (
	HeatUrgencyCritical    HeatUrgency = "CRITICAL"
	HeatUrgencyOptimal     HeatUrgency = "OPTIMAL"
	HeatUrgencyExpired     HeatUrgency = "EXPIRED"
	HeatUrgencyInseminated HeatUrgency = "INSEMINATED"
)

// BehaviorName lists the 5 collar-monitored behavioral indicators.
type BehaviorName string

const (
	BehaviorRumination BehaviorName = "Rumination"
	BehaviorFeeding    BehaviorName = "Feeding"
	BehaviorResting    BehaviorName = "Resting"
	BehaviorStanding   BehaviorName = "Standing"
	BehaviorActivity   BehaviorName = "Activity"
)

// BehaviorState represents the status pill for each monitored behavior.
type BehaviorState string

const (
	BehaviorAbnormal  BehaviorState = "Abnormal"
	BehaviorRecovered BehaviorState = "Recovered"
	BehaviorNoChange  BehaviorState = "No change"
)

// HealthTrend represents the 6-hour health index trend direction.
type HealthTrend string

const (
	TrendIncreasing HealthTrend = "Increasing"
	TrendDecreasing HealthTrend = "Decreasing"
	TrendStable     HealthTrend = "Stable"
)

// TriageState represents the veterinary triage workflow state machine.
type TriageState string

const (
	TriageNew           TriageState = "NEW"
	TriageInvestigating TriageState = "INVESTIGATING"
	TriageTreating      TriageState = "TREATING"
	TriageRecovered     TriageState = "RECOVERED"
)

// ClinicalCategory represents standardized veterinary diagnosis tags (VietGAHP aligned).
type ClinicalCategory string

const (
	ClinicalInjuryLameness ClinicalCategory = "INJURY_LAMENESS"
	ClinicalMastitis       ClinicalCategory = "MASTITIS"
	ClinicalDigestive      ClinicalCategory = "DIGESTIVE"
	ClinicalOther          ClinicalCategory = "OTHER"
)

// ActiveTagType represents Datamars tag hardware form factors.
type ActiveTagType string

const (
	TagTypeCollar ActiveTagType = "Collar tag"
	TagTypeEar    ActiveTagType = "Ear Tag"
)

// ActiveTagState represents exact Datamars Active Tag operational states.
type ActiveTagState string

const (
	TagStateOK           ActiveTagState = "OK"
	TagStateOffline      ActiveTagState = "Offline"
	TagStateNotPaired    ActiveTagState = "Not paired"
	TagStateOffAnimal    ActiveTagState = "Active Tag is off animal"
	TagStateWarranty     ActiveTagState = "Returned under warranty"
)

// AlertSeverity represents priority tiers for cross-pillar alerts.
type AlertSeverity string

const (
	SeverityP0 AlertSeverity = "P0"
	SeverityP1 AlertSeverity = "P1"
	SeverityP2 AlertSeverity = "P2"
	SeverityP3 AlertSeverity = "P3"
)

// AlertCategory identifies which domain generated an alert.
type AlertCategory string

const (
	CategoryGateway AlertCategory = "GATEWAY"
	CategoryHeat    AlertCategory = "REPRODUCTION_HEAT"
	CategoryRepro   AlertCategory = "REPRODUCTION_ISSUE"
	CategoryHealth  AlertCategory = "HEALTH_INJURY"
	CategoryDevice  AlertCategory = "DEVICE_TAG"
)

// TicketStatus represents field maintenance ticket lifecycle states.
type TicketStatus string

const (
	TicketOpen       TicketStatus = "OPEN"
	TicketInProgress TicketStatus = "IN_PROGRESS"
	TicketResolved   TicketStatus = "RESOLVED"
)

// ICAREventType standardizes livestock event types per ICAR ADE.
type ICAREventType string

const (
	EventHeat              ICAREventType = "heat_event"
	EventInsemination      ICAREventType = "insemination"
	EventPregnancyCheck    ICAREventType = "pregnancy_check"
	EventCalving           ICAREventType = "calving"
	EventHealthAlert       ICAREventType = "health_alert"
	EventInjuryObservation ICAREventType = "injury_observation"
	EventTreatment         ICAREventType = "treatment"
)

// UserContext holds authenticated caller identity and farm access scope.
type UserContext struct {
	UserID         string `json:"user_id"`
	DisplayName    string `json:"display_name"`
	Role           Role   `json:"role"`
	TenantID       string `json:"tenant_id"`
	AllowedFarmIDs []string `json:"allowed_farm_ids"`
}

// Farm represents a single dairy/livestock farm isolated under a tenant.
type Farm struct {
	ID                   string    `json:"id"`
	TenantID             string    `json:"tenant_id"`
	Name                 string    `json:"name"`
	Timezone             string    `json:"timezone"`
	TotalAnimals         int       `json:"total_animals"`
	InHeatCount          int       `json:"in_heat_count"`
	HealthAlertCount     int       `json:"health_alert_count"`
	SuspectedInjuryCount int       `json:"suspected_injury_count"`
	ReproIssueCount      int       `json:"repro_issue_count"`
	GatewayOnline        bool      `json:"gateway_online"`
	GatewayTotal         int       `json:"gateway_total"`
	TagTotal             int       `json:"tag_total"`
	TagOK                int       `json:"tag_ok"`
	TagOffAnimal         int       `json:"tag_off_animal"`
	TagOffline           int       `json:"tag_offline"`
	TagLowBattery        int       `json:"tag_low_battery"`
	DueCalve7d           int       `json:"due_calve_7d"`
	ForPregnancyScan     int       `json:"for_pregnancy_scan"`
	LastSyncAt           time.Time `json:"last_sync_at"`
}

// Animal represents an individual cow/heifer using ISO 11784 EID + Datamars VID/LID.
type Animal struct {
	ID                 string             `json:"id"`
	TenantID           string             `json:"tenant_id"`
	FarmID             string             `json:"farm_id"`
	FarmName           string             `json:"farm_name"`
	VID                string             `json:"vid"`
	EID                string             `json:"eid"` // 15-digit ISO 11784
	LID                string             `json:"lid"`
	Group              string             `json:"group"`
	Lactation          int                `json:"lactation"`
	LifetimeStatus     LifetimeStatus     `json:"lifetime_status"`
	ReproductiveStatus ReproductiveStatus `json:"reproductive_status"`
	ActiveTagID        string             `json:"active_tag_id"`
	LastCalvingAt      *time.Time         `json:"last_calving_at,omitempty"`
	LastAIAt           *time.Time         `json:"last_ai_at,omitempty"`
	ExpectedCalvingAt  *time.Time         `json:"expected_calving_at,omitempty"`
	VWP                int                `json:"vwp_days"`
}

// HeatEvent tracks an active or recent estrus detection from collar telemetry.
type HeatEvent struct {
	ID                 string             `json:"id"`
	SchemaVersion      string             `json:"schema_version"`
	TenantID           string             `json:"tenant_id"`
	FarmID             string             `json:"farm_id"`
	FarmName           string             `json:"farm_name"`
	VID                string             `json:"vid"`
	EID                string             `json:"eid"`
	Group              string             `json:"group"`
	ReproductiveStatus ReproductiveStatus `json:"reproductive_status"`
	HeatIntensity      int                `json:"heat_intensity"` // 0-100
	HeatStartAt        time.Time          `json:"heat_start_at"`
	AIWindowStartAt    time.Time          `json:"ai_window_start_at"`
	AIWindowEndAt      time.Time          `json:"ai_window_end_at"`
	RemainingHours     float64            `json:"remaining_hours"`
	Urgency            HeatUrgency        `json:"urgency"`
	IsInseminated      bool               `json:"is_inseminated"`
	LastCalvingDaysAgo *int               `json:"last_calving_days_ago,omitempty"`
	LastAIDaysAgo      *int               `json:"last_ai_days_ago,omitempty"`
	PregnancyLoss      bool               `json:"pregnancy_loss"`
	EventType          ICAREventType      `json:"event_type"`
}

// ReproIssue tracks reproductive anomalies (Anestrous, Irregular heats, Pregnancy loss).
type ReproIssue struct {
	ID                 string             `json:"id"`
	TenantID           string             `json:"tenant_id"`
	FarmID             string             `json:"farm_id"`
	FarmName           string             `json:"farm_name"`
	VID                string             `json:"vid"`
	EID                string             `json:"eid"`
	Group              string             `json:"group"`
	Lactation          int                `json:"lactation"`
	ReproductiveStatus ReproductiveStatus `json:"reproductive_status"`
	IssueType          ReproIssueType     `json:"issue_type"`
	DetectedAt         time.Time          `json:"detected_at"`
	DetectedDaysAgo    int                `json:"detected_days_ago"`
	LastAIDaysAgo      *int               `json:"last_ai_days_ago,omitempty"`
	LastCalvingDaysAgo *int               `json:"last_calving_days_ago,omitempty"`
	VWP                int                `json:"vwp_days"`
}

// BehaviorStatus pairs one behavioral metric with its collar evaluation state.
type BehaviorStatus struct {
	Name  BehaviorName  `json:"name"`
	State BehaviorState `json:"state"`
}

// HealthAlert tracks animal health alerts and suspected injuries with vet triage.
type HealthAlert struct {
	ID               string           `json:"id"`
	SchemaVersion    string           `json:"schema_version"`
	TenantID         string           `json:"tenant_id"`
	FarmID           string           `json:"farm_id"`
	FarmName         string           `json:"farm_name"`
	VID              string           `json:"vid"`
	EID              string           `json:"eid"`
	Group            string           `json:"group"`
	ActiveTagID      string           `json:"active_tag_id"`
	StartedAt        time.Time        `json:"started_at"`
	DurationHours    int              `json:"duration_hours"`
	HealthIndexPct   int              `json:"health_index_pct"` // 0-100
	Trend6h          HealthTrend      `json:"trend_6h"`
	History6h        []int            `json:"history_6h"` // 6 hourly points
	Behaviors        []BehaviorStatus `json:"behaviors"`
	SuspectedInjury  bool             `json:"suspected_injury"`
	InjuryReason     string           `json:"injury_reason,omitempty"`
	Severity         AlertSeverity    `json:"severity"`
	TriageState      TriageState      `json:"triage_state"`
	ClinicalCategory ClinicalCategory `json:"clinical_category,omitempty"`
	VetNote          string           `json:"vet_note,omitempty"`
	WithdrawalDays   int              `json:"withdrawal_days,omitempty"` // VietGAHP drug withdrawal days
	VerifiedBy       string           `json:"verified_by,omitempty"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

// Gateway represents a Farm Network Gateway device.
type Gateway struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	FarmID         string    `json:"farm_id"`
	FarmName       string    `json:"farm_name"`
	MAC            string    `json:"mac"`
	SerialNumber   string    `json:"serial_number"`
	Name           string    `json:"name"`
	Location       string    `json:"location"`
	Firmware       string    `json:"firmware_version"`
	BatteryVoltage float64   `json:"battery_voltage_v"`
	SupplyVoltage  float64   `json:"supply_voltage_v"`
	Online         bool      `json:"online"`
	ConnectedTags  int       `json:"connected_tags"`
	LastSeenAt     time.Time `json:"last_seen_at"`
	InstalledAt    time.Time `json:"installed_at"`
	UptimePct30d   float64   `json:"uptime_pct_30d"`
	Severity       AlertSeverity `json:"severity"`
}

// ActiveTag represents a Datamars Collar Tag or Ear Tag on an animal or in inventory.
type ActiveTag struct {
	ID              string         `json:"id"` // Active Tag ID
	TenantID        string         `json:"tenant_id"`
	FarmID          string         `json:"farm_id"`
	FarmName        string         `json:"farm_name"`
	Type            ActiveTagType  `json:"type"`
	AnimalVID       string         `json:"animal_vid,omitempty"`
	AnimalEID       string         `json:"animal_eid,omitempty"`
	Group           string         `json:"group,omitempty"`
	State           ActiveTagState `json:"state"`
	BatteryPct      float64        `json:"battery_pct"`      // 0-100%
	TemperatureC    float64        `json:"temperature_c"`    // SI °C
	RSSIDbm         float64        `json:"rssi_dbm"`         // dBm (-120..0)
	HardwareVersion string         `json:"hardware_version"`
	SoftwareVersion string         `json:"software_version"`
	LastGatewayMAC  string         `json:"last_gateway_mac"`
	FirstSeenAt     time.Time      `json:"first_seen_at"`
	LastSeenAt      time.Time      `json:"last_seen_at"`
	HealthSeverity  AlertSeverity  `json:"health_severity"`
	IssueSummary    string         `json:"issue_summary,omitempty"`
}

// Reader represents handheld EID readers or weigh scale indicators (e.g., XRS2i, SRS2i, XR5000, ID5000).
type Reader struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	FarmID          string    `json:"farm_id"`
	FarmName        string    `json:"farm_name"`
	DeviceModel     string    `json:"device_model"`
	DeviceCategory  string    `json:"device_category"`
	SerialNumber    string    `json:"serial_number"`
	FirmwareVersion string    `json:"firmware_version"`
	LastSeenAt      time.Time `json:"last_seen_at"`
	LastUser        string    `json:"last_user"`
	SyncStale       bool      `json:"sync_stale"`
}

// CorrelatedAlert represents a prioritized cross-pillar alert (after root-cause suppression).
type CorrelatedAlert struct {
	ID              string        `json:"id"`
	TenantID        string        `json:"tenant_id"`
	FarmID          string        `json:"farm_id"`
	FarmName        string        `json:"farm_name"`
	Category        AlertCategory `json:"category"`
	Severity        AlertSeverity `json:"severity"`
	Title           string        `json:"title"`
	Description     string        `json:"description"`
	EntityID        string        `json:"entity_id"`
	AnimalVID       string        `json:"animal_vid,omitempty"`
	SuppressedCount int           `json:"suppressed_count,omitempty"`
	Acknowledged    bool          `json:"acknowledged"`
	CreatedAt       time.Time     `json:"created_at"`
}

// MaintenanceTicket tracks field hardware/device repair tasks.
type MaintenanceTicket struct {
	ID          string       `json:"id"`
	TenantID    string       `json:"tenant_id"`
	FarmID      string       `json:"farm_id"`
	FarmName    string       `json:"farm_name"`
	DeviceID    string       `json:"device_id"`
	DeviceKind  string       `json:"device_kind"` // GATEWAY | ACTIVE_TAG | READER
	IssueType   string       `json:"issue_type"`  // OFF_ANIMAL | OFFLINE | LOW_BATTERY | GATEWAY_DOWN | WARRANTY
	Status      TicketStatus `json:"status"`
	AssignedTo  string       `json:"assigned_to"`
	Notes       string       `json:"notes"`
	CreatedAt   time.Time    `json:"created_at"`
	ResolvedAt  *time.Time   `json:"resolved_at,omitempty"`
}

// AuditLog stores immutable pre/post state JSON snapshots for compliance (ISO 27001 / NĐ 53).
type AuditLog struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	FarmID    string    `json:"farm_id"`
	ActorID   string    `json:"actor_id"`
	ActorRole Role      `json:"actor_role"`
	Action    string    `json:"action"`
	TargetID  string    `json:"target_id"`
	PreState  string    `json:"pre_state_json"`
	PostState string    `json:"post_state_json"`
	CreatedAt time.Time `json:"created_at"`
}

// TelemetryIngestPayload represents an incoming normalized device telemetry packet.
type TelemetryIngestPayload struct {
	SchemaVersion string         `json:"schema_version"`
	TenantID      string         `json:"tenant_id"`
	FarmID        string         `json:"farm_id"`
	DeviceID      string         `json:"device_id"`
	AnimalEID     string         `json:"animal_eid,omitempty"`
	TimestampUTC  string         `json:"timestamp_utc"` // ISO 8601 UTC
	BatteryPct    float64        `json:"battery_pct"`
	RSSIDbm       float64        `json:"rssi_dbm"`
	TemperatureC  float64        `json:"temperature_c"`
	VoltageV      *float64       `json:"voltage_v,omitempty"`
	TagState      ActiveTagState `json:"tag_state"`
}

// TriageUpdateRequest updates clinical diagnosis and state for a health/injury alert.
type TriageUpdateRequest struct {
	NextState        TriageState      `json:"next_state"`
	ClinicalCategory ClinicalCategory `json:"clinical_category"`
	VetNote          string           `json:"vet_note"`
	WithdrawalDays   int              `json:"withdrawal_days"`
}

// CreateTicketRequest creates a field maintenance ticket for a faulty device.
type CreateTicketRequest struct {
	FarmID     string `json:"farm_id"`
	DeviceID   string `json:"device_id"`
	DeviceKind string `json:"device_kind"`
	IssueType  string `json:"issue_type"`
	AssignedTo string `json:"assigned_to"`
	Notes      string `json:"notes"`
}

// OverviewResponse summarizes all farms and priority alerts for the Command Center.
type OverviewResponse struct {
	GeneratedAt          time.Time         `json:"generated_at"`
	SchemaVersion        string            `json:"schema_version"`
	TotalFarms           int               `json:"total_farms"`
	TotalAnimals         int               `json:"total_animals"`
	TotalInHeat          int               `json:"total_in_heat"`
	TotalHealthAlerts    int               `json:"total_health_alerts"`
	TotalSuspectedInjury int               `json:"total_suspected_injury"`
	TotalReproIssues     int               `json:"total_repro_issues"`
	TotalGatewaysOnline  int               `json:"total_gateways_online"`
	TotalGateways        int               `json:"total_gateways"`
	TotalTags            int               `json:"total_tags"`
	TotalTagsFaulty      int               `json:"total_tags_faulty"`
	Farms                []Farm            `json:"farms"`
	TopAlerts            []CorrelatedAlert `json:"top_alerts"`
}

// ProblemDetail implements RFC 9457 Problem Details for HTTP APIs.
type ProblemDetail struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance,omitempty"`
}

// AnimalActivity represents daily behavioral telemetry minutes per cow (Datamars Activity).
type AnimalActivity struct {
	FarmID        string `json:"farm_id"`
	FarmName      string `json:"farm_name"`
	VID           string `json:"vid"`
	EID           string `json:"eid"`
	Group         string `json:"group"`
	Lactation     int    `json:"lactation"`
	RuminationMin int    `json:"daily_rumination_min"`
	FeedingMin    int    `json:"daily_feeding_min"`
	StandingMin   int    `json:"daily_standing_min"`
	LyingMin      int    `json:"daily_lying_min"`
	RestingMin    int    `json:"daily_resting_min"`
}

// GroupActivitySummary aggregates daily activity averages per herd group.
type GroupActivitySummary struct {
	Group            string  `json:"group"`
	AnimalCount      int     `json:"animal_count"`
	AvgRuminationMin float64 `json:"avg_rumination_min"`
	AvgFeedingMin    float64 `json:"avg_feeding_min"`
	AvgStandingMin   float64 `json:"avg_standing_min"`
	AvgLyingMin      float64 `json:"avg_lying_min"`
	AvgRestingMin    float64 `json:"avg_resting_min"`
}

// AnimalEvent records a manual herd event or veterinary/operator note (Datamars Home + Events).
type AnimalEvent struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	FarmID    string    `json:"farm_id"`
	FarmName  string    `json:"farm_name"`
	VID       string    `json:"vid"`
	EventType string    `json:"event_type"` // INSEMINATION | PREGNANCY_CHECK | TREATMENT | HOOF_TRIM | NOTE
	Note      string    `json:"note"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateEventRequest creates a new AnimalEvent or note.
type CreateEventRequest struct {
	FarmID    string `json:"farm_id"`
	VID       string `json:"vid"`
	EventType string `json:"event_type"`
	Note      string `json:"note"`
}

// TelemetryPoint7d represents one daily collar telemetry sample over the past 7 days.
type TelemetryPoint7d struct {
	DayLabel     string  `json:"day_label"`
	BatteryPct   float64 `json:"battery_pct"`
	RSSIDbm      float64 `json:"rssi_dbm"`
	TemperatureC float64 `json:"temperature_c"`
}

// BehaviorPoint6h represents one 6-hour interval of the 8 Datamars animal metrics.
type BehaviorPoint6h struct {
	Label         string    `json:"label"`
	TimestampUTC  time.Time `json:"timestamp_utc"`
	HeatIntensity int       `json:"heat_intensity"`
	HealthIndex   int       `json:"health_index"`
	RuminationMin int       `json:"rumination_min"`
	FeedingMin    int       `json:"feeding_min"`
	RestingMin    int       `json:"resting_min"`
	OtherMin      int       `json:"other_min"`
	StandingMin   int       `json:"standing_min"`
	LyingMin      int       `json:"lying_min"`
}

// AIWindowDiagram models Datamars dual-track Optimal AI Window (Conventional vs Sexed semen).
type AIWindowDiagram struct {
	StartedAt              time.Time `json:"started_at"`
	CurrentAt              time.Time `json:"current_at"`
	EndsAt                 time.Time `json:"ends_at"`
	ConvStartAt            time.Time `json:"conv_start_at"`
	ConvOptStartAt         time.Time `json:"conv_opt_start_at"`
	ConvOptEndAt           time.Time `json:"conv_opt_end_at"`
	ConvEndAt              time.Time `json:"conv_end_at"`
	ConvOptRemainingHours  float64   `json:"conv_opt_remaining_hours"`
	SexedStartAt           time.Time `json:"sexed_start_at"`
	SexedOptStartAt        time.Time `json:"sexed_opt_start_at"`
	SexedOptEndAt          time.Time `json:"sexed_opt_end_at"`
	SexedEndAt             time.Time `json:"sexed_end_at"`
	SexedOptRemainingHours float64   `json:"sexed_opt_remaining_hours"`
	HeatIntensity          int       `json:"heat_intensity"`
	IsInseminated          bool      `json:"is_inseminated"`
	PregnancyLossWatch     bool      `json:"pregnancy_loss_watch"`
}

// AnimalReproSummary summarizes lifetime & current lactation reproduction metrics.
type AnimalReproSummary struct {
	PreviousHeatDaysAgo int `json:"previous_heat_days_ago"`
	HeatsCount          int `json:"heats_count"`
	LastAIDaysAgo       int `json:"last_ai_days_ago"`
	AIsLifetime         int `json:"ais_lifetime"`
	AIsLactation        int `json:"ais_lactation"`
	LastCalvingDaysAgo  int `json:"last_calving_days_ago"`
	LastHealthDaysAgo   int `json:"last_health_days_ago"`
}

// AnimalHistoryItem represents one chronological event in the cow's History timeline.
type AnimalHistoryItem struct {
	ID         string    `json:"id"`
	DateUTC    time.Time `json:"date_utc"`
	MonthLabel string    `json:"month_label"`
	Kind       string    `json:"kind"` // HEAT | INSEMINATION | HEALTH | PREGNANCY_LOSS | CALVING | NOTE
	Title      string    `json:"title"`
	Detail     string    `json:"detail"`
}

// AnimalProfileResponse bundles a 360-degree view of one animal and its collar telemetry.
type AnimalProfileResponse struct {
	Animal          Animal             `json:"animal"`
	ActiveTag       *ActiveTag         `json:"active_tag,omitempty"`
	Telemetry7d     []TelemetryPoint7d `json:"telemetry_7d"`
	Series6h        []BehaviorPoint6h  `json:"series_6h"`
	GroupBaseline6h []BehaviorPoint6h  `json:"group_baseline_6h"`
	AIWindow        *AIWindowDiagram   `json:"ai_window,omitempty"`
	ReproSummary    AnimalReproSummary `json:"repro_summary"`
	History         []AnimalHistoryItem `json:"history"`
	Activity        *AnimalActivity    `json:"activity,omitempty"`
	HealthAlert     *HealthAlert       `json:"health_alert,omitempty"`
	HeatEvent       *HeatEvent         `json:"heat_event,omitempty"`
	ReproIssue      *ReproIssue        `json:"repro_issue,omitempty"`
	Events          []AnimalEvent      `json:"events"`
}
