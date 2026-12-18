package api

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"livestock-monitor/internal/auth"
	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/ratelimit"
	"livestock-monitor/internal/simulator"
	"livestock-monitor/internal/validation"
)

func (s *server) handleListHealthAlerts(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	triageState := strings.TrimSpace(r.URL.Query().Get("triage_state"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}

	var suspectedPtr *bool
	if raw := strings.TrimSpace(r.URL.Query().Get("suspected_injury")); raw != "" {
		parsed, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			writeProblem(w, r, http.StatusBadRequest,
				"https://livestock.datamars.vn/problems/validation-error",
				"Invalid Query Parameter",
				"suspected_injury must be a boolean (true or false).",
			)
			return
		}
		suspectedPtr = &parsed
	}

	page, pageSize := parsePagination(r)
	all := s.cfg.Store.ListHealthAlerts(allowed, farmID, suspectedPtr, triageState)
	items, meta := paginateSlice(all, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
		"meta":  meta,
	})
}

func (s *server) handleUpdateHealthTriage(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !auth.CanPerformAction(user.Role, "triage:update") {
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			fmt.Sprintf("Role %s is not permitted to perform triage:update.", user.Role),
		)
		return
	}

	var req domain.TriageUpdateRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeProblem(w, r, http.StatusBadRequest,
			"https://livestock.datamars.vn/problems/invalid-json",
			"Bad Request",
			err.Error(),
		)
		return
	}

	id := r.PathValue("id")
	allowed := auth.AllowedFarmSet(user)
	pre, post, err := s.cfg.Store.UpdateHealthTriage(id, user.UserID, user.Role, req, allowed)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	s.invalidateOverviewCache()

	s.recordAudit(r.Context(), domain.AuditLog{
		TenantID:  user.TenantID,
		FarmID:    post.FarmID,
		ActorID:   user.UserID,
		ActorRole: user.Role,
		Action:    "triage:update",
		TargetID:  post.ID,
		PreState:  auth.SnapshotJSON(pre),
		PostState: auth.SnapshotJSON(post),
		CreatedAt: s.cfg.NowFn().UTC(),
	})
	if s.cfg.Supabase != nil && s.cfg.Supabase.Enabled() {
		go s.cfg.Supabase.SyncHealthTriage(context.Background(), post)
	}

	if post.SuspectedInjury && s.cfg.Notifier != nil && s.cfg.Notifier.Enabled() {
		go func(alert domain.HealthAlert) {
			subj := fmt.Sprintf("[Datamars P1] Suspected Injury VID %s (%s)", alert.VID, alert.FarmName)
			body := fmt.Sprintf("Farm: %s\r\nVID: %s\r\nHealth Index: %d%%\r\nTriage: %s\r\nWithdrawal Days: %d\r\nNote: %s\r\n",
				alert.FarmName, alert.VID, alert.HealthIndexPct, alert.TriageState, alert.WithdrawalDays, alert.VetNote)
			_ = s.cfg.Notifier.SendAlert("injury-"+alert.ID, subj, body)
		}(post)
	}

	writeJSON(w, http.StatusOK, post)
}

func (s *server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	res := s.cfg.Store.ListDevices(allowed, farmID, state, kind)
	pagedTags, tagsMeta := paginateSlice(res.ActiveTags, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"summary":     res.Summary,
		"gateways":    res.Gateways,
		"active_tags": pagedTags,
		"tags_meta":   tagsMeta,
		"readers":     res.Readers,
	})
}

func (s *server) handleListTickets(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	all := s.cfg.Store.ListTickets(allowed, farmID)
	items, meta := paginateSlice(all, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
		"meta":  meta,
	})
}

func (s *server) handleCreateTicket(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !auth.CanPerformAction(user.Role, "ticket:create") {
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			fmt.Sprintf("Role %s is not permitted to perform ticket:create.", user.Role),
		)
		return
	}

	var req domain.CreateTicketRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeProblem(w, r, http.StatusBadRequest,
			"https://livestock.datamars.vn/problems/invalid-json",
			"Bad Request",
			err.Error(),
		)
		return
	}

	if req.FarmID != "" {
		if err := auth.AuthorizeFarmAccess(user, req.FarmID); err != nil {
			writeAuthError(w, r, err)
			return
		}
	}

	tkt, err := s.cfg.Store.CreateTicket(req, auth.AllowedFarmSet(user))
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	s.invalidateOverviewCache()

	s.recordAudit(r.Context(), domain.AuditLog{
		TenantID:  user.TenantID,
		FarmID:    tkt.FarmID,
		ActorID:   user.UserID,
		ActorRole: user.Role,
		Action:    "ticket:create",
		TargetID:  tkt.ID,
		PreState:  "{}",
		PostState: auth.SnapshotJSON(tkt),
		CreatedAt: s.cfg.NowFn().UTC(),
	})
	if s.cfg.Supabase != nil && s.cfg.Supabase.Enabled() {
		go s.cfg.Supabase.SyncTicket(context.Background(), tkt)
	}

	if tkt.IssueType == "GATEWAY_DOWN" && s.cfg.Notifier != nil && s.cfg.Notifier.Enabled() {
		go func(ticket domain.MaintenanceTicket) {
			subj := fmt.Sprintf("[Datamars P0] Gateway Down - %s", ticket.FarmName)
			body := fmt.Sprintf("Ticket: %s\r\nFarm: %s\r\nDevice: %s\r\nAssigned: %s\r\nNotes: %s\r\n",
				ticket.ID, ticket.FarmName, ticket.DeviceID, ticket.AssignedTo, ticket.Notes)
			_ = s.cfg.Notifier.SendAlert("gw-"+ticket.FarmID+"-"+ticket.DeviceID, subj, body)
		}(tkt)
	}

	writeJSON(w, http.StatusCreated, tkt)
}

func (s *server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	severity := strings.TrimSpace(r.URL.Query().Get("severity"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	items := s.cfg.Store.ListAlerts(allowed, farmID, severity)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
	})
}

func (s *server) handleAckAlert(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !auth.CanPerformAction(user.Role, "alert:ack") {
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			fmt.Sprintf("Role %s is not permitted to perform alert:ack.", user.Role),
		)
		return
	}

	id := r.PathValue("id")
	pre, post, err := s.cfg.Store.AcknowledgeAlert(id, auth.AllowedFarmSet(user))
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	s.invalidateOverviewCache()

	s.recordAudit(r.Context(), domain.AuditLog{
		TenantID:  user.TenantID,
		FarmID:    post.FarmID,
		ActorID:   user.UserID,
		ActorRole: user.Role,
		Action:    "alert:ack",
		TargetID:  post.ID,
		PreState:  auth.SnapshotJSON(pre),
		PostState: auth.SnapshotJSON(post),
		CreatedAt: s.cfg.NowFn().UTC(),
	})
	if s.cfg.Supabase != nil && s.cfg.Supabase.Enabled() {
		go s.cfg.Supabase.SyncAlertAck(context.Background(), post)
	}

	writeJSON(w, http.StatusOK, post)
}
func (s *server) handleIngestTelemetry(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !auth.CanPerformAction(user.Role, "ingest:telemetry") {
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			fmt.Sprintf("Role %s is not permitted to perform ingest:telemetry.", user.Role),
		)
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest,
			"https://livestock.datamars.vn/problems/invalid-body",
			"Bad Request",
			"Failed to read request body.",
		)
		return
	}

	var payload domain.TelemetryIngestPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		writeProblem(w, r, http.StatusBadRequest,
			"https://livestock.datamars.vn/problems/invalid-json",
			"Bad Request",
			"Malformed JSON telemetry payload: "+err.Error(),
		)
		return
	}

	if payload.SchemaVersion != domain.SchemaVersion {
		s.cfg.Metrics.RecordDLQ()
		writeProblem(w, r, http.StatusUnprocessableEntity,
			"https://livestock.datamars.vn/problems/validation-error",
			"Unprocessable Entity",
			fmt.Sprintf("Unsupported schema_version %q; expected %q.", payload.SchemaVersion, domain.SchemaVersion),
		)
		return
	}
	if payload.TenantID != simulator.TenantID {
		s.cfg.Metrics.RecordDLQ()
		writeProblem(w, r, http.StatusUnprocessableEntity,
			"https://livestock.datamars.vn/problems/validation-error",
			"Unprocessable Entity",
			fmt.Sprintf("Invalid tenant_id %q.", payload.TenantID),
		)
		return
	}
	if err := validation.ValidateTelemetryBounds(payload); err != nil {
		s.cfg.Metrics.RecordDLQ()
		writeProblem(w, r, http.StatusUnprocessableEntity,
			"https://livestock.datamars.vn/problems/validation-error",
			"Unprocessable Entity",
			err.Error(),
		)
		return
	}
	if err := auth.AuthorizeFarmAccess(user, payload.FarmID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !s.cfg.Store.FarmExists(payload.FarmID) {
		writeProblem(w, r, http.StatusNotFound,
			"https://livestock.datamars.vn/problems/not-found",
			"Not Found",
			fmt.Sprintf("Farm %q not found.", payload.FarmID),
		)
		return
	}

	now := s.cfg.NowFn()
	if allowed, _, resetAfter := s.cfg.IngestLimiter.Allow(payload.FarmID, now); !allowed {
		retrySec := int(resetAfter.Seconds())
		if retrySec < 1 {
			retrySec = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		writeProblem(w, r, http.StatusTooManyRequests,
			"https://livestock.datamars.vn/problems/farm-ingest-rate-limit",
			"Too Many Requests",
			fmt.Sprintf("Telemetry ingestion rate limit exceeded for farm %q.", payload.FarmID),
		)
		return
	}

	sum := sha256.Sum256(rawBody)
	payloadHash := hex.EncodeToString(sum[:])
	idempKey := ratelimit.BuildIdempotencyKey(payload.FarmID, payload.DeviceID, payload.TimestampUTC, payloadHash)
	if s.cfg.Deduplicator.CheckAndMark(idempKey, now) {
		writeProblem(w, r, http.StatusConflict,
			"https://livestock.datamars.vn/problems/duplicate-telemetry",
			"Conflict",
			fmt.Sprintf("Duplicate telemetry packet detected (idempotency_key=%s).", idempKey),
		)
		return
	}

	preTag, postTag, err := s.cfg.Store.IngestTelemetry(payload, auth.AllowedFarmSet(user))
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	s.invalidateOverviewCache()

	preJSON := "{}"
	if preTag != nil {
		preJSON = auth.SnapshotJSON(preTag)
	}
	s.recordAudit(r.Context(), domain.AuditLog{
		TenantID:  user.TenantID,
		FarmID:    postTag.FarmID,
		ActorID:   user.UserID,
		ActorRole: user.Role,
		Action:    "ingest:telemetry",
		TargetID:  postTag.ID,
		PreState:  preJSON,
		PostState: auth.SnapshotJSON(postTag),
		CreatedAt: now.UTC(),
	})
	if s.cfg.Supabase != nil && s.cfg.Supabase.Enabled() {
		go s.cfg.Supabase.SyncTelemetry(context.Background(), postTag)
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":          "accepted",
		"idempotency_key": idempKey,
		"tag":             postTag,
	})
}
func (s *server) handleExportVietGAHP(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	alerts := s.cfg.Store.ListHealthAlerts(allowed, farmID, nil, "")

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="veterinary-treatment-log.csv"`)
	w.WriteHeader(http.StatusOK)
	// UTF-8 BOM ensures Excel opens Vietnamese characters cleanly.
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"AlertID", "Farm", "VID", "EID", "ClinicalCategory", "TriageState", "WithdrawalDays", "VetNote", "UpdatedAt"})
	for _, a := range alerts {
		_ = cw.Write([]string{
			a.ID,
			a.FarmName,
			a.VID,
			a.EID,
			string(a.ClinicalCategory),
			string(a.TriageState),
			strconv.Itoa(a.WithdrawalDays),
			a.VetNote,
			a.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	cw.Flush()
}
