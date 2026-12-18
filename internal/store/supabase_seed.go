package store

import (
	"context"
	"time"

	"livestock-monitor/internal/domain"
)

const seedChunkSize = 200

// SeedPayload carries an initial multi-farm snapshot to populate an empty Supabase DB.
type SeedPayload struct {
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

// SeedResult summarizes rows seeded on initial startup.
type SeedResult struct {
	Skipped      bool `json:"skipped"`
	Farms        int  `json:"farms"`
	Animals      int  `json:"animals"`
	Tags         int  `json:"tags"`
	HealthAlerts int  `json:"health_alerts"`
	HeatAlerts   int  `json:"heat_alerts"`
}

// SeedIfEmpty populates Supabase in FK order when the `farms` table has zero rows.
func (s *Syncer) SeedIfEmpty(ctx context.Context, data SeedPayload) (SeedResult, error) {
	if !s.Enabled() {
		return SeedResult{Skipped: true}, nil
	}
	var existing []map[string]any
	if err := s.client.Select(ctx, "farms", "select=id&limit=1", &existing); err != nil {
		return SeedResult{}, err
	}
	if len(existing) > 0 {
		return SeedResult{Skipped: true}, nil
	}
	return s.SyncSnapshot(ctx, data)
}

// SyncSnapshot upserts a full multi-farm snapshot into Supabase in strict FK order.
func (s *Syncer) SyncSnapshot(ctx context.Context, data SeedPayload) (SeedResult, error) {
	if !s.Enabled() {
		return SeedResult{Skipped: true}, nil
	}

	if err := s.client.Upsert(ctx, "tenants", "id", []map[string]any{{
		"id":   "tbsg-vn",
		"name": "TBSG Livestock Vietnam",
	}}); err != nil {
		return SeedResult{}, err
	}

	steps := []struct {
		table string
		rows  []map[string]any
	}{
		{"farms", mapFarms(data.Farms)},
		{"gateways", mapGateways(data.Gateways)},
		{"readers", mapReaders(data.Readers)},
		{"active_tags", mapTags(data.Tags)},
		{"animals", mapAnimals(data.Animals)},
		{"heat_alerts", mapHeats(data.Heats)},
		{"repro_issues", mapReproIssues(data.ReproIssues)},
		{"health_alerts", mapHealthAlerts(data.HealthAlerts)},
		{"maintenance_tickets", mapTickets(data.Tickets)},
		{"animal_events", mapEvents(data.Events)},
		{"priority_alerts", mapAlerts(data.Alerts)},
	}

	for _, st := range steps {
		if len(st.rows) == 0 {
			continue
		}
		if err := s.upsertChunked(ctx, st.table, "id", st.rows); err != nil {
			return SeedResult{}, err
		}
	}

	return SeedResult{
		Skipped:      false,
		Farms:        len(data.Farms),
		Animals:      len(data.Animals),
		Tags:         len(data.Tags),
		HealthAlerts: len(data.HealthAlerts),
		HeatAlerts:   len(data.Heats),
	}, nil
}

func (s *Syncer) upsertChunked(ctx context.Context, table, conflictCol string, rows []map[string]any) error {
	for start := 0; start < len(rows); start += seedChunkSize {
		end := start + seedChunkSize
		if end > len(rows) {
			end = len(rows)
		}
		if err := s.client.Upsert(ctx, table, conflictCol, rows[start:end]); err != nil {
			return err
		}
	}
	return nil
}

func mapFarms(in []domain.Farm) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, f := range in {
		out = append(out, map[string]any{
			"id":            f.ID,
			"tenant_id":     f.TenantID,
			"name":          f.Name,
			"timezone":      f.Timezone,
			"total_animals": f.TotalAnimals,
			"gateway_online": f.GatewayOnline,
			"tag_total":     f.TagTotal,
			"last_sync_at":  f.LastSyncAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapGateways(in []domain.Gateway) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, g := range in {
		out = append(out, map[string]any{
			"id":                g.ID,
			"tenant_id":         g.TenantID,
			"farm_id":           g.FarmID,
			"farm_name":         g.FarmName,
			"mac":               g.MAC,
			"serial_number":     g.SerialNumber,
			"name":              g.Name,
			"location":          g.Location,
			"firmware_version":  g.Firmware,
			"battery_voltage_v": g.BatteryVoltage,
			"supply_voltage_v":  g.SupplyVoltage,
			"online":            g.Online,
			"connected_tags":    g.ConnectedTags,
			"last_seen_at":      g.LastSeenAt.UTC().Format(time.RFC3339),
			"uptime_pct_30d":    g.UptimePct30d,
		})
	}
	return out
}

func mapReaders(in []domain.Reader) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, r := range in {
		out = append(out, map[string]any{
			"id":               r.ID,
			"tenant_id":        r.TenantID,
			"farm_id":          r.FarmID,
			"farm_name":        r.FarmName,
			"device_model":     r.DeviceModel,
			"device_category":  r.DeviceCategory,
			"serial_number":    r.SerialNumber,
			"firmware_version": r.FirmwareVersion,
			"last_user":        r.LastUser,
			"sync_stale":       r.SyncStale,
			"last_seen_at":     r.LastSeenAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapTags(in []domain.ActiveTag) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, t := range in {
		out = append(out, map[string]any{
			"id":               t.ID,
			"tenant_id":        t.TenantID,
			"farm_id":          t.FarmID,
			"farm_name":        t.FarmName,
			"type":             string(t.Type),
			"animal_vid":       t.AnimalVID,
			"animal_eid":       t.AnimalEID,
			"state":            string(t.State),
			"battery_pct":      t.BatteryPct,
			"temperature_c":    t.TemperatureC,
			"rssi_dbm":         t.RSSIDbm,
			"last_gateway_mac": t.LastGatewayMAC,
			"last_seen_at":     t.LastSeenAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapAnimals(in []domain.Animal) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, a := range in {
		out = append(out, map[string]any{
			"id":                  a.ID,
			"tenant_id":           a.TenantID,
			"farm_id":             a.FarmID,
			"vid":                 a.VID,
			"eid":                 a.EID,
			"lid":                 a.LID,
			"herd_group":          a.Group,
			"lactation":           a.Lactation,
			"reproductive_status": string(a.ReproductiveStatus),
			"active_tag_id":       a.ActiveTagID,
		})
	}
	return out
}

func mapHeats(in []domain.HeatEvent) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, h := range in {
		out = append(out, map[string]any{
			"id":               h.ID,
			"tenant_id":        h.TenantID,
			"farm_id":          h.FarmID,
			"vid":              h.VID,
			"eid":              h.EID,
			"heat_intensity":   h.HeatIntensity,
			"urgency":          string(h.Urgency),
			"is_inseminated":   h.IsInseminated,
			"heat_start_at":    h.HeatStartAt.UTC().Format(time.RFC3339),
			"ai_window_end_at": h.AIWindowEndAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapReproIssues(in []domain.ReproIssue) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, r := range in {
		out = append(out, map[string]any{
			"id":          r.ID,
			"tenant_id":   r.TenantID,
			"farm_id":     r.FarmID,
			"vid":         r.VID,
			"eid":         r.EID,
			"issue_type":  string(r.IssueType),
			"detected_at": r.DetectedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapHealthAlerts(in []domain.HealthAlert) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, a := range in {
		out = append(out, map[string]any{
			"id":                a.ID,
			"tenant_id":         a.TenantID,
			"farm_id":           a.FarmID,
			"farm_name":         a.FarmName,
			"vid":               a.VID,
			"eid":               a.EID,
			"active_tag_id":     a.ActiveTagID,
			"health_index_pct":  a.HealthIndexPct,
			"suspected_injury":  a.SuspectedInjury,
			"triage_state":      string(a.TriageState),
			"clinical_category": string(a.ClinicalCategory),
			"vet_note":          a.VetNote,
			"withdrawal_days":   a.WithdrawalDays,
			"verified_by":       a.VerifiedBy,
			"updated_at":        a.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapTickets(in []domain.MaintenanceTicket) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, t := range in {
		row := map[string]any{
			"id":          t.ID,
			"tenant_id":   t.TenantID,
			"farm_id":     t.FarmID,
			"farm_name":   t.FarmName,
			"device_id":   t.DeviceID,
			"device_kind": t.DeviceKind,
			"issue_type":  t.IssueType,
			"status":      string(t.Status),
			"assigned_to": t.AssignedTo,
			"notes":       t.Notes,
			"created_at":  t.CreatedAt.UTC().Format(time.RFC3339),
		}
		if t.ResolvedAt != nil {
			row["resolved_at"] = t.ResolvedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, row)
	}
	return out
}

func mapEvents(in []domain.AnimalEvent) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, ev := range in {
		out = append(out, map[string]any{
			"id":         ev.ID,
			"tenant_id":  ev.TenantID,
			"farm_id":    ev.FarmID,
			"farm_name":  ev.FarmName,
			"vid":        ev.VID,
			"event_type": ev.EventType,
			"note":       ev.Note,
			"created_by": ev.CreatedBy,
			"created_at": ev.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func mapAlerts(in []domain.CorrelatedAlert) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, a := range in {
		out = append(out, map[string]any{
			"id":           a.ID,
			"tenant_id":    a.TenantID,
			"farm_id":      a.FarmID,
			"farm_name":    a.FarmName,
			"category":     string(a.Category),
			"severity":     string(a.Severity),
			"title":        a.Title,
			"entity_id":    a.EntityID,
			"acknowledged": a.Acknowledged,
			"created_at":   a.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}
