package simulator

import (
	"sort"
	"strings"

	"livestock-monitor/internal/domain"
)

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

// Snapshot holds a consistent read-only copy of all seeded and live multi-farm entities.
type Snapshot struct {
	Farms        []domain.Farm
	Gateways     []domain.Gateway
	Readers      []domain.Reader
	Tags         []domain.ActiveTag
	Animals      []domain.Animal
	Heats        []domain.HeatEvent
	ReproIssues  []domain.ReproIssue
	HealthAlerts []domain.HealthAlert
	Tickets      []domain.MaintenanceTicket
	Events       []domain.AnimalEvent
	Alerts       []domain.CorrelatedAlert
}

// ExportSnapshot returns copied slices of all entities under a read lock.
func (s *Store) ExportSnapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return Snapshot{
		Farms:        append([]domain.Farm(nil), s.farms...),
		Gateways:     append([]domain.Gateway(nil), s.gateways...),
		Readers:      append([]domain.Reader(nil), s.readers...),
		Tags:         append([]domain.ActiveTag(nil), s.tags...),
		Animals:      append([]domain.Animal(nil), s.animals...),
		Heats:        append([]domain.HeatEvent(nil), s.heats...),
		ReproIssues:  append([]domain.ReproIssue(nil), s.reproIssues...),
		HealthAlerts: append([]domain.HealthAlert(nil), s.healthAlerts...),
		Tickets:      append([]domain.MaintenanceTicket(nil), s.tickets...),
		Events:       append([]domain.AnimalEvent(nil), s.events...),
		Alerts:       append([]domain.CorrelatedAlert(nil), s.alerts...),
	}
}
