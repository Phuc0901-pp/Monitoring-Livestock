package store

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"livestock-monitor/internal/domain"
)

// SchemaStatus describes startup connectivity against Supabase PostgREST.
type SchemaStatus struct {
	Enabled     bool   `json:"enabled"`
	SchemaReady bool   `json:"schema_ready"`
	Message     string `json:"message"`
}

// Syncer performs bounded write-through persistence to Supabase tables.
type Syncer struct {
	client *SupabaseClient
	logger *slog.Logger
}

// NewSyncer builds a Syncer backed by client and optional logger.
func NewSyncer(client *SupabaseClient, logger *slog.Logger) *Syncer {
	return &Syncer{
		client: client,
		logger: logger,
	}
}

// Enabled reports whether Supabase syncing is active.
func (s *Syncer) Enabled() bool {
	return s != nil && s.client != nil && s.client.Enabled()
}

// CheckSchema checks reachability and whether migrations/001_supabase_init.sql has been applied.
func (s *Syncer) CheckSchema(ctx context.Context) SchemaStatus {
	if !s.Enabled() {
		return SchemaStatus{Enabled: false, SchemaReady: false, Message: "disabled"}
	}
	err := s.client.Ping(ctx)
	if err == nil {
		return SchemaStatus{Enabled: true, SchemaReady: true, Message: "ready"}
	}
	if errors.Is(err, ErrSchemaMissing) {
		return SchemaStatus{
			Enabled:     true,
			SchemaReady: false,
			Message:     "schema_pending: run migrations/001_supabase_init.sql in Supabase SQL Editor",
		}
	}
	return SchemaStatus{Enabled: true, SchemaReady: false, Message: err.Error()}
}

func (s *Syncer) warn(op string, err error) {
	if err != nil && s.logger != nil {
		s.logger.Warn("supabase_sync_failed", "op", op, "error", err.Error())
	}
}

func (s *Syncer) ensureFarmRow(ctx context.Context, tenantID, farmID, farmName string) error {
	if farmID == "" || farmID == "*" {
		return nil
	}
	return s.client.Upsert(ctx, "farms", "id", map[string]any{
		"id":           farmID,
		"tenant_id":    tenantID,
		"name":         farmName,
		"timezone":     "Asia/Ho_Chi_Minh",
		"last_sync_at": time.Now().UTC().Format(time.RFC3339),
	})
}

// SyncHealthTriage upserts a clinical triage update into Supabase `health_alerts`.
func (s *Syncer) SyncHealthTriage(ctx context.Context, a domain.HealthAlert) {
	if !s.Enabled() {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	if err := s.ensureFarmRow(cctx, a.TenantID, a.FarmID, a.FarmName); err != nil {
		s.warn("ensure_farm_triage", err)
		return
	}
	err := s.client.Upsert(cctx, "health_alerts", "id", map[string]any{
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
	s.warn("health_triage", err)
}

// SyncTicket upserts a field maintenance ticket into Supabase `maintenance_tickets`.
func (s *Syncer) SyncTicket(ctx context.Context, t domain.MaintenanceTicket) {
	if !s.Enabled() {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	if err := s.ensureFarmRow(cctx, t.TenantID, t.FarmID, t.FarmName); err != nil {
		s.warn("ensure_farm_ticket", err)
		return
	}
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
	s.warn("maintenance_ticket", s.client.Upsert(cctx, "maintenance_tickets", "id", row))
}

// SyncAlertAck upserts an acknowledged priority alert into Supabase `priority_alerts`.
func (s *Syncer) SyncAlertAck(ctx context.Context, a domain.CorrelatedAlert) {
	if !s.Enabled() {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	if err := s.ensureFarmRow(cctx, a.TenantID, a.FarmID, a.FarmName); err != nil {
		s.warn("ensure_farm_alert", err)
		return
	}
	s.warn("priority_alert", s.client.Upsert(cctx, "priority_alerts", "id", map[string]any{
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
	}))
}

// SyncAnimalEvent upserts a recorded herd event into Supabase `animal_events`.
func (s *Syncer) SyncAnimalEvent(ctx context.Context, ev domain.AnimalEvent) {
	if !s.Enabled() {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	if err := s.ensureFarmRow(cctx, ev.TenantID, ev.FarmID, ev.FarmName); err != nil {
		s.warn("ensure_farm_event", err)
		return
	}
	s.warn("animal_event", s.client.Upsert(cctx, "animal_events", "id", map[string]any{
		"id":         ev.ID,
		"tenant_id":  ev.TenantID,
		"farm_id":    ev.FarmID,
		"farm_name":  ev.FarmName,
		"vid":        ev.VID,
		"event_type": ev.EventType,
		"note":       ev.Note,
		"created_by": ev.CreatedBy,
		"created_at": ev.CreatedAt.UTC().Format(time.RFC3339),
	}))
}

// SyncTelemetry upserts the updated ActiveTag state into Supabase `active_tags`.
func (s *Syncer) SyncTelemetry(ctx context.Context, tag domain.ActiveTag) {
	if !s.Enabled() {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	if err := s.ensureFarmRow(cctx, tag.TenantID, tag.FarmID, tag.FarmName); err != nil {
		s.warn("ensure_farm_telemetry", err)
		return
	}
	s.warn("active_tag", s.client.Upsert(cctx, "active_tags", "id", map[string]any{
		"id":               tag.ID,
		"tenant_id":        tag.TenantID,
		"farm_id":          tag.FarmID,
		"farm_name":        tag.FarmName,
		"type":             string(tag.Type),
		"animal_vid":       tag.AnimalVID,
		"animal_eid":       tag.AnimalEID,
		"state":            string(tag.State),
		"battery_pct":      tag.BatteryPct,
		"temperature_c":    tag.TemperatureC,
		"rssi_dbm":         tag.RSSIDbm,
		"last_gateway_mac": tag.LastGatewayMAC,
		"last_seen_at":     tag.LastSeenAt.UTC().Format(time.RFC3339),
	}))
}

// SyncAuditLog appends an immutable audit log entry into Supabase `audit_logs`.
func (s *Syncer) SyncAuditLog(ctx context.Context, log domain.AuditLog) {
	if !s.Enabled() {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	var preAny any = map[string]any{}
	var postAny any = map[string]any{}
	_ = json.Unmarshal([]byte(log.PreState), &preAny)
	_ = json.Unmarshal([]byte(log.PostState), &postAny)

	s.warn("audit_log", s.client.Insert(cctx, "audit_logs", map[string]any{
		"id":              log.ID,
		"tenant_id":       log.TenantID,
		"farm_id":         log.FarmID,
		"actor_id":        log.ActorID,
		"actor_role":      string(log.ActorRole),
		"action":          log.Action,
		"target_id":       log.TargetID,
		"pre_state_json":  preAny,
		"post_state_json": postAny,
		"created_at":      log.CreatedAt.UTC().Format(time.RFC3339),
	}))
}
