package simulator

import (
	"fmt"
	"strings"
	"time"

	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/engine"
	"livestock-monitor/internal/validation"
)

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

// ReplaceFromSnapshot atomically swaps live farm, herd, device, and alert data
// from an upstream cloud sync while preserving local triage updates, tickets, and events.
func (s *Store) ReplaceFromSnapshot(snap Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prevTriage := make(map[string]domain.HealthAlert, len(s.healthAlerts))
	for _, ha := range s.healthAlerts {
		if ha.TriageState != domain.TriageNew || ha.VetNote != "" || ha.WithdrawalDays > 0 {
			prevTriage[ha.ID] = ha
		}
	}
	prevAck := make(map[string]bool, len(s.alerts))
	for _, al := range s.alerts {
		if al.Acknowledged {
			prevAck[al.ID] = true
		}
	}

	s.farms = append([]domain.Farm(nil), snap.Farms...)
	s.farmIndex = make(map[string]int, len(s.farms))
	for i, f := range s.farms {
		s.farmIndex[f.ID] = i
	}
	s.gateways = append([]domain.Gateway(nil), snap.Gateways...)
	s.readers = append([]domain.Reader(nil), snap.Readers...)
	s.tags = append([]domain.ActiveTag(nil), snap.Tags...)
	s.animals = append([]domain.Animal(nil), snap.Animals...)
	s.heats = append([]domain.HeatEvent(nil), snap.Heats...)
	s.reproIssues = append([]domain.ReproIssue(nil), snap.ReproIssues...)

	s.healthAlerts = append([]domain.HealthAlert(nil), snap.HealthAlerts...)
	for i := range s.healthAlerts {
		if prev, ok := prevTriage[s.healthAlerts[i].ID]; ok {
			s.healthAlerts[i].TriageState = prev.TriageState
			s.healthAlerts[i].ClinicalCategory = prev.ClinicalCategory
			s.healthAlerts[i].VetNote = prev.VetNote
			s.healthAlerts[i].WithdrawalDays = prev.WithdrawalDays
			s.healthAlerts[i].VerifiedBy = prev.VerifiedBy
		}
	}

	s.alerts = append([]domain.CorrelatedAlert(nil), snap.Alerts...)
	for i := range s.alerts {
		if prevAck[s.alerts[i].ID] {
			s.alerts[i].Acknowledged = true
		}
	}

	if len(snap.Tickets) > 0 {
		s.tickets = append([]domain.MaintenanceTicket(nil), snap.Tickets...)
	}
	if len(snap.Events) > 0 {
		s.events = append([]domain.AnimalEvent(nil), snap.Events...)
	}

	// Ensure animal totals and baseline behavioral activity rows stay populated.
	animalCounts := make(map[string]int, len(s.farms))
	s.activities = make([]domain.AnimalActivity, 0, len(s.animals))
	for i, a := range s.animals {
		animalCounts[a.FarmID]++
		rum := 475 + ((i * 13) % 70)
		feed := 285 + ((i * 7) % 50)
		stand := 390 + ((i * 5) % 60)
		lying := 610 + ((i * 11) % 65)
		rest := 515 + ((i * 9) % 50)
		s.activities = append(s.activities, domain.AnimalActivity{
			FarmID:        a.FarmID,
			FarmName:      a.FarmName,
			VID:           a.VID,
			EID:           a.EID,
			Group:         a.Group,
			Lactation:     a.Lactation,
			RuminationMin: rum,
			FeedingMin:    feed,
			StandingMin:   stand,
			LyingMin:      lying,
			RestingMin:    rest,
		})
	}
	for i := range s.farms {
		if cnt := animalCounts[s.farms[i].ID]; cnt > 0 || s.farms[i].TotalAnimals == 0 {
			s.farms[i].TotalAnimals = cnt
		}
	}

	s.recomputeFarmSummariesLocked()
}
