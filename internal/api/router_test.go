package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"livestock-monitor/internal/auth"
	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/obs"
	"livestock-monitor/internal/ratelimit"
	"livestock-monitor/internal/simulator"
)

func newTestRouter(t *testing.T, inboundLimit int, farmIngestCap float64) http.Handler {
	t.Helper()
	now := time.Date(2026, 12, 18, 5, 10, 0, 0, time.UTC)
	return NewRouter(Config{
		Store:          simulator.NewMultiFarmStore(),
		AuditStore:     auth.NewAuditStore(),
		InboundLimiter: ratelimit.NewInboundLimiter(inboundLimit, time.Minute),
		IngestLimiter:  ratelimit.NewTokenBucketLimiter(farmIngestCap, 1, 100, 10),
		Deduplicator:   ratelimit.NewDeduplicator(5 * time.Minute),
		SyncBreaker:    ratelimit.NewCircuitBreaker(5, 30*time.Second),
		Metrics:        obs.NewMetrics(),
		WebDir:         t.TempDir(), // empty dir so FileServer works safely
		NowFn:          func() time.Time { return now },
	})
}

func doReq(t *testing.T, h http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		switch v := body.(type) {
		case string:
			buf.WriteString(v)
		default:
			if err := json.NewEncoder(&buf).Encode(v); err != nil {
				t.Fatalf("encode body: %v", err)
			}
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "192.0.2.10:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func assertProblemDetail(t *testing.T, rr *httptest.ResponseRecorder, wantStatus int) domain.ProblemDetail {
	t.Helper()
	if rr.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, wantStatus, rr.Body.String())
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	var pd domain.ProblemDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &pd); err != nil {
		t.Fatalf("decode ProblemDetail: %v; body=%s", err, rr.Body.String())
	}
	if pd.Status != wantStatus || pd.Type == "" || pd.Title == "" {
		t.Fatalf("incomplete ProblemDetail: %+v", pd)
	}
	return pd
}

func TestHealthzOpenAPIAndStaticFallback(t *testing.T) {
	h := newTestRouter(t, 100, 30)

	rr := doReq(t, h, http.MethodGet, "/api/v1/healthz", nil, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", rr.Code)
	}
	if rr.Header().Get("RateLimit-Limit") != "100" || rr.Header().Get("RateLimit-Remaining") == "" || rr.Header().Get("RateLimit-Reset") == "" {
		t.Fatalf("missing IETF RateLimit headers: %+v", rr.Header())
	}
	if rr.Header().Get("X-Request-ID") == "" {
		t.Fatalf("missing X-Request-ID header")
	}
	if rr.Header().Get("Content-Security-Policy") == "" || rr.Header().Get("X-Content-Type-Options") != "nosniff" || rr.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %+v", rr.Header())
	}

	rrSpec := doReq(t, h, http.MethodGet, "/api/v1/openapi.yaml", nil, nil)
	if rrSpec.Code != http.StatusOK || !strings.Contains(rrSpec.Body.String(), "openapi: 3.1.0") {
		t.Fatalf("openapi.yaml failed: status=%d body=%s", rrSpec.Code, rrSpec.Body.String())
	}

	// Non-existent web dir fallback returns 200 safely without panic.
	hNoWeb := NewRouter(Config{WebDir: "does-not-exist-web-dir"})
	rrRoot := doReq(t, hNoWeb, http.MethodGet, "/", nil, nil)
	if rrRoot.Code != http.StatusOK {
		t.Fatalf("fallback / status = %d", rrRoot.Code)
	}

	// Unknown /api/ path returns RFC 9457 404.
	rr404 := doReq(t, h, http.MethodGet, "/api/v1/nonexistent", nil, nil)
	assertProblemDetail(t, rr404, http.StatusNotFound)
}

func TestOverviewAndRBACIsolation(t *testing.T) {
	h := newTestRouter(t, 100, 30)

	// SYSTEM_OWNER sees all 12 farms.
	rr := doReq(t, h, http.MethodGet, "/api/v1/overview", nil, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("overview status = %d, body=%s", rr.Code, rr.Body.String())
	}
	var ov domain.OverviewResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &ov); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if ov.TotalFarms != 12 {
		t.Fatalf("TotalFarms = %d, want 12", ov.TotalFarms)
	}

	// Scoped FARM_MANAGER only sees allowed farms in overview.
	mgrHeaders := map[string]string{
		"X-User-Role":     "FARM_MANAGER",
		"X-User-ID":       "mgr-chuc",
		"X-Allowed-Farms": "farm-09-van-chuc",
	}
	rrMgr := doReq(t, h, http.MethodGet, "/api/v1/overview", nil, mgrHeaders)
	if rrMgr.Code != http.StatusOK {
		t.Fatalf("scoped overview status = %d", rrMgr.Code)
	}
	var ovMgr domain.OverviewResponse
	_ = json.Unmarshal(rrMgr.Body.Bytes(), &ovMgr)
	if ovMgr.TotalFarms != 1 || ovMgr.Farms[0].ID != "farm-09-van-chuc" {
		t.Fatalf("expected only farm-09-van-chuc, got %+v", ovMgr.Farms)
	}

	// Cross-farm query returns RFC 9457 403.
	rrCross := doReq(t, h, http.MethodGet, "/api/v1/reproduction/heats?farm_id=farm-04-loi-tuoi", nil, mgrHeaders)
	assertProblemDetail(t, rrCross, http.StatusForbidden)

	// Cross-tenant query returns RFC 9457 403.
	rrTenant := doReq(t, h, http.MethodGet, "/api/v1/overview", nil, map[string]string{
		"X-Tenant-ID": "other-tenant",
	})
	assertProblemDetail(t, rrTenant, http.StatusForbidden)
}

func TestReproductionHealthTriageTicketsAlertsAndAudit(t *testing.T) {
	h := newTestRouter(t, 100, 30)

	// Heats filter by urgency=CRITICAL.
	rrHeats := doReq(t, h, http.MethodGet, "/api/v1/reproduction/heats?urgency=CRITICAL", nil, nil)
	if rrHeats.Code != http.StatusOK || !strings.Contains(rrHeats.Body.String(), `"1102"`) {
		t.Fatalf("expected CRITICAL heat cow 1102, got %d %s", rrHeats.Code, rrHeats.Body.String())
	}

	// Repro issues on VN-Van Chuc FARM.
	rrIssues := doReq(t, h, http.MethodGet, "/api/v1/reproduction/issues?farm_id=farm-09-van-chuc", nil, nil)
	if rrIssues.Code != http.StatusOK || !strings.Contains(rrIssues.Body.String(), `"809932"`) {
		t.Fatalf("expected cow 809932 in repro issues, got %d %s", rrIssues.Code, rrIssues.Body.String())
	}

	// Health alerts suspected_injury=true.
	rrHealth := doReq(t, h, http.MethodGet, "/api/v1/health/alerts?suspected_injury=true", nil, nil)
	if rrHealth.Code != http.StatusOK || !strings.Contains(rrHealth.Body.String(), `"ha-09-0100"`) {
		t.Fatalf("expected suspected injury ha-09-0100, got %d %s", rrHealth.Code, rrHealth.Body.String())
	}

	// DEVICE_TECH cannot update triage (403).
	rrTechTriage := doReq(t, h, http.MethodPost, "/api/v1/health/alerts/ha-09-0100/triage",
		domain.TriageUpdateRequest{NextState: domain.TriageTreating},
		map[string]string{"X-User-Role": "DEVICE_TECH", "X-User-ID": "tech-1", "X-Allowed-Farms": "farm-09-van-chuc"},
	)
	assertProblemDetail(t, rrTechTriage, http.StatusForbidden)

	// VET_BREEDER scoped to farm-09 updates triage on ha-09-0100 (200) + records audit log.
	vetHeaders := map[string]string{
		"X-User-Role":     "VET_BREEDER",
		"X-User-ID":       "dr-minh",
		"X-Allowed-Farms": "farm-09-van-chuc",
	}
	rrTriage := doReq(t, h, http.MethodPost, "/api/v1/health/alerts/ha-09-0100/triage",
		domain.TriageUpdateRequest{
			NextState:        domain.TriageTreating,
			ClinicalCategory: domain.ClinicalInjuryLameness,
			VetNote:          "Hoof abscess drained; meloxicam administered",
			WithdrawalDays:   4,
		},
		vetHeaders,
	)
	if rrTriage.Code != http.StatusOK {
		t.Fatalf("triage update status = %d, body=%s", rrTriage.Code, rrTriage.Body.String())
	}

	// Devices inventory on VN-Van Chuc FARM.
	rrDevs := doReq(t, h, http.MethodGet, "/api/v1/devices?farm_id=farm-09-van-chuc", nil, nil)
	if rrDevs.Code != http.StatusOK || !strings.Contains(rrDevs.Body.String(), "10:CE:45:01:64:87") {
		t.Fatalf("expected VN-Van Chuc gateway MAC, got %d %s", rrDevs.Code, rrDevs.Body.String())
	}

	// DEVICE_TECH creates ticket (201) and lists tickets (200).
	techHeaders := map[string]string{
		"X-User-Role":     "DEVICE_TECH",
		"X-User-ID":       "tech-nam",
		"X-Allowed-Farms": "farm-09-van-chuc",
	}
	rrTkt := doReq(t, h, http.MethodPost, "/api/v1/devices/tickets",
		domain.CreateTicketRequest{
			FarmID:     "farm-09-van-chuc",
			DeviceID:   "AT-09-0060",
			DeviceKind: "ACTIVE_TAG",
			IssueType:  "LOW_BATTERY",
			AssignedTo: "tech-nam",
			Notes:      "Replace collar battery",
		},
		techHeaders,
	)
	if rrTkt.Code != http.StatusCreated {
		t.Fatalf("create ticket status = %d, body=%s", rrTkt.Code, rrTkt.Body.String())
	}
	rrListTkt := doReq(t, h, http.MethodGet, "/api/v1/devices/tickets?farm_id=farm-09-van-chuc", nil, techHeaders)
	if rrListTkt.Code != http.StatusOK || !strings.Contains(rrListTkt.Body.String(), "AT-09-0060") {
		t.Fatalf("list tickets failed: %d %s", rrListTkt.Code, rrListTkt.Body.String())
	}

	// Alerts + Ack.
	rrAlerts := doReq(t, h, http.MethodGet, "/api/v1/alerts?severity=P0", nil, nil)
	if rrAlerts.Code != http.StatusOK || !strings.Contains(rrAlerts.Body.String(), "al-gw-04") {
		t.Fatalf("expected P0 gateway alert, got %d %s", rrAlerts.Code, rrAlerts.Body.String())
	}
	rrAck := doReq(t, h, http.MethodPost, "/api/v1/alerts/al-gw-04/ack", nil, nil)
	if rrAck.Code != http.StatusOK || !strings.Contains(rrAck.Body.String(), `"acknowledged":true`) {
		t.Fatalf("expected acknowledged=true, got %d %s", rrAck.Code, rrAck.Body.String())
	}

	// Audit logs: VET_BREEDER forbidden (403), SYSTEM_OWNER sees triage + ticket + ack entries.
	rrAuditVet := doReq(t, h, http.MethodGet, "/api/v1/audit-logs?farm_id=farm-09-van-chuc", nil, vetHeaders)
	assertProblemDetail(t, rrAuditVet, http.StatusForbidden)

	rrAuditOwner := doReq(t, h, http.MethodGet, "/api/v1/audit-logs", nil, nil)
	if rrAuditOwner.Code != http.StatusOK {
		t.Fatalf("audit logs status = %d", rrAuditOwner.Code)
	}
	var auditResp struct {
		Items []domain.AuditLog `json:"items"`
		Count int               `json:"count"`
	}
	_ = json.Unmarshal(rrAuditOwner.Body.Bytes(), &auditResp)
	if auditResp.Count != 3 {
		t.Fatalf("expected 3 audit log entries, got %d", auditResp.Count)
	}
}

func TestIngestTelemetryIdempotencyValidationAndRateLimits(t *testing.T) {
	h := newTestRouter(t, 20, 3)

	validPayload := domain.TelemetryIngestPayload{
		SchemaVersion: domain.SchemaVersion,
		TenantID:      simulator.TenantID,
		FarmID:        "farm-09-van-chuc",
		DeviceID:      "AT-09-0100",
		AnimalEID:     "704000900000100",
		TimestampUTC:  "2026-12-18T05:12:00Z",
		BatteryPct:    84.0,
		RSSIDbm:       -67.5,
		TemperatureC:  38.7,
		TagState:      domain.TagStateOK,
	}

	// 1st valid packet -> 202 Accepted (token 1/3).
	rr1 := doReq(t, h, http.MethodPost, "/api/v1/ingest/telemetry", validPayload, nil)
	if rr1.Code != http.StatusAccepted {
		t.Fatalf("ingest status = %d, want 202; body=%s", rr1.Code, rr1.Body.String())
	}

	// Exact replay -> 409 Conflict RFC 9457 (token 2/3).
	rrDup := doReq(t, h, http.MethodPost, "/api/v1/ingest/telemetry", validPayload, nil)
	assertProblemDetail(t, rrDup, http.StatusConflict)

	// Invalid ISO 11784 EID -> 422 Unprocessable Entity RFC 9457 (rejected to DLQ before token bucket).
	badPayload := validPayload
	badPayload.AnimalEID = "12345"
	rrBad := doReq(t, h, http.MethodPost, "/api/v1/ingest/telemetry", badPayload, nil)
	assertProblemDetail(t, rrBad, http.StatusUnprocessableEntity)

	// Verify RED metrics & DLQ counter via /api/v1/metrics.
	rrMetrics := doReq(t, h, http.MethodGet, "/api/v1/metrics", nil, nil)
	if rrMetrics.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", rrMetrics.Code)
	}
	var snap obs.MetricsSnapshot
	if err := json.Unmarshal(rrMetrics.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode metrics: %v", err)
	}
	if snap.DLQRejectedTotal != 1 || snap.CircuitBreakerState != "CLOSED" || snap.TotalRequests < 3 {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}

	// Next valid unique packet -> 202 Accepted (token 3/3).
	p2 := validPayload
	p2.TimestampUTC = "2026-12-18T05:13:00Z"
	rr2 := doReq(t, h, http.MethodPost, "/api/v1/ingest/telemetry", p2, nil)
	if rr2.Code != http.StatusAccepted {
		t.Fatalf("2nd unique ingest status = %d, want 202; body=%s", rr2.Code, rr2.Body.String())
	}

	// 4th request hits farm TokenBucketLimiter cap=3 -> 429 Too Many Requests.
	p3 := validPayload
	p3.TimestampUTC = "2026-12-18T05:14:00Z"
	rr3 := doReq(t, h, http.MethodPost, "/api/v1/ingest/telemetry", p3, nil)
	assertProblemDetail(t, rr3, http.StatusTooManyRequests)
	if rr3.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429")
	}

	// InboundLimiter 429 test.
	tight := newTestRouter(t, 2, 10)
	_ = doReq(t, tight, http.MethodGet, "/api/v1/healthz", nil, nil)
	_ = doReq(t, tight, http.MethodGet, "/api/v1/healthz", nil, nil)
	rr429 := doReq(t, tight, http.MethodGet, "/api/v1/healthz", nil, nil)
	assertProblemDetail(t, rr429, http.StatusTooManyRequests)
	if rr429.Header().Get("Retry-After") == "" || rr429.Header().Get("RateLimit-Remaining") != "0" {
		t.Fatalf("expected Retry-After and RateLimit-Remaining=0 on inbound 429, got %+v", rr429.Header())
	}
}

func TestActivityHerdAnimalProfileAndEventsEndpoints(t *testing.T) {
	h := newTestRouter(t, 100, 30)

	rrAct := doReq(t, h, http.MethodGet, "/api/v1/activity?farm_id=farm-09-van-chuc", nil, nil)
	if rrAct.Code != http.StatusOK || !strings.Contains(rrAct.Body.String(), `"groups"`) {
		t.Fatalf("activity failed: %d %s", rrAct.Code, rrAct.Body.String())
	}

	rrHerd := doReq(t, h, http.MethodGet, "/api/v1/herd?farm_id=farm-09-van-chuc&q=0100", nil, nil)
	if rrHerd.Code != http.StatusOK || !strings.Contains(rrHerd.Body.String(), `"0100"`) {
		t.Fatalf("herd failed: %d %s", rrHerd.Code, rrHerd.Body.String())
	}

	rrProf := doReq(t, h, http.MethodGet, "/api/v1/animals/0100", nil, nil)
	if rrProf.Code != http.StatusOK || !strings.Contains(rrProf.Body.String(), `"telemetry_7d"`) {
		t.Fatalf("animal profile failed: %d %s", rrProf.Code, rrProf.Body.String())
	}

	rrProfForbidden := doReq(t, h, http.MethodGet, "/api/v1/animals/0100", nil, map[string]string{
		"X-User-Role":     "FARM_MANAGER",
		"X-Allowed-Farms": "farm-01-pham-hoang-phuc",
	})
	assertProblemDetail(t, rrProfForbidden, http.StatusForbidden)

	rrEvt := doReq(t, h, http.MethodPost, "/api/v1/events", domain.CreateEventRequest{
		FarmID:    "farm-09-van-chuc",
		VID:       "0100",
		EventType: "NOTE",
		Note:      "Checked in morning round",
	}, nil)
	if rrEvt.Code != http.StatusCreated {
		t.Fatalf("create event status = %d, body=%s", rrEvt.Code, rrEvt.Body.String())
	}
	rrListEv := doReq(t, h, http.MethodGet, "/api/v1/events?farm_id=farm-09-van-chuc", nil, nil)
	if rrListEv.Code != http.StatusOK || !strings.Contains(rrListEv.Body.String(), "Checked in morning round") {
		t.Fatalf("list events failed: %d %s", rrListEv.Code, rrListEv.Body.String())
	}

	// Verify strict 5-record default pagination + page=2 slicing on herd, activity, and devices.
	rrHerdP1 := doReq(t, h, http.MethodGet, "/api/v1/herd?farm_id=farm-09-van-chuc&page=1&page_size=5", nil, nil)
	var herdPage struct {
		Items []domain.Animal `json:"items"`
		Count int             `json:"count"`
		Meta  PaginationMeta  `json:"meta"`
	}
	if err := json.Unmarshal(rrHerdP1.Body.Bytes(), &herdPage); err != nil {
		t.Fatalf("decode herdPage: %v", err)
	}
	if len(herdPage.Items) != 5 || herdPage.Count != 5 || herdPage.Meta.TotalItems != 64 || herdPage.Meta.TotalPages != 13 {
		t.Fatalf("unexpected herd page 1: len=%d count=%d meta=%+v", len(herdPage.Items), herdPage.Count, herdPage.Meta)
	}

	rrDevP2 := doReq(t, h, http.MethodGet, "/api/v1/devices?farm_id=farm-09-van-chuc&page=2&page_size=5", nil, nil)
	var devPage struct {
		ActiveTags []domain.ActiveTag `json:"active_tags"`
		TagsMeta   PaginationMeta     `json:"tags_meta"`
	}
	if err := json.Unmarshal(rrDevP2.Body.Bytes(), &devPage); err != nil {
		t.Fatalf("decode devPage: %v", err)
	}
	if len(devPage.ActiveTags) != 5 || devPage.TagsMeta.Page != 2 || devPage.TagsMeta.TotalItems != 66 || devPage.TagsMeta.TotalPages != 14 {
		t.Fatalf("unexpected devices page 2: len=%d meta=%+v", len(devPage.ActiveTags), devPage.TagsMeta)
	}

	// Canonical single-farm endpoint + RBAC check.
	rrFarmOK := doReq(t, h, http.MethodGet, "/api/v1/farms/farm-09-van-chuc", nil, nil)
	if rrFarmOK.Code != http.StatusOK || !strings.Contains(rrFarmOK.Body.String(), "VN-Van Chuc FARM") {
		t.Fatalf("GET /api/v1/farms/farm-09-van-chuc failed: %d %s", rrFarmOK.Code, rrFarmOK.Body.String())
	}
	rrFarm403 := doReq(t, h, http.MethodGet, "/api/v1/farms/farm-04-loi-tuoi", nil, map[string]string{
		"X-User-Role":     "FARM_MANAGER",
		"X-Allowed-Farms": "farm-09-van-chuc",
	})
	assertProblemDetail(t, rrFarm403, http.StatusForbidden)
}

func TestAuthEnforcedReportAndPrometheus(t *testing.T) {
	tm := auth.NewTokenManager("unit-test-signing-key-2026")
	us := auth.NewUserStoreFromEnv()
	us.AddUser(auth.UserRecord{
		ID:           "usr-enforced-01",
		Email:        "owner@test.local",
		PasswordHash: auth.HashPassword("strong-pass"),
		Context: domain.UserContext{
			UserID:   "usr-enforced-01",
			Role:     domain.RoleSystemOwner,
			TenantID: simulator.TenantID,
		},
	})

	auditStore := auth.NewAuditStore()
	h := NewRouter(Config{
		Store:          simulator.NewMultiFarmStore(),
		AuditStore:     auditStore,
		TokenManager:   tm,
		Users:          us,
		AuthEnforced:   true,
		InboundLimiter: ratelimit.NewInboundLimiter(100, time.Minute),
		IngestLimiter:  ratelimit.NewTokenBucketLimiter(30, 1, 100, 10),
		Deduplicator:   ratelimit.NewDeduplicator(5 * time.Minute),
		SyncBreaker:    ratelimit.NewCircuitBreaker(5, 30*time.Second),
		Metrics:        obs.NewMetrics(),
		WebDir:         t.TempDir(),
	})

	// Unauthenticated request with spoofed headers must be rejected with 401.
	rrUnauth := doReq(t, h, http.MethodGet, "/api/v1/overview", nil, map[string]string{
		"X-User-Role": "SYSTEM_OWNER",
	})
	assertProblemDetail(t, rrUnauth, http.StatusUnauthorized)

	// Wrong password must return 401 AND record auth:login_failed in AuditStore.
	rrBadLogin := doReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "owner@test.local",
		"password": "wrong-password",
	}, nil)
	assertProblemDetail(t, rrBadLogin, http.StatusUnauthorized)
	logs, err := auditStore.List(domain.UserContext{UserID: "usr-enforced-01", Role: domain.RoleSystemOwner, TenantID: simulator.TenantID}, "")
	if err != nil || len(logs) == 0 || logs[0].Action != "auth:login_failed" {
		t.Fatalf("expected auth:login_failed audit record, got err=%v logs=%+v", err, logs)
	}

	// Login issues short-lived (900s / 15m) JWT token.
	rrLogin := doReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "owner@test.local",
		"password": "strong-pass",
	}, nil)
	if rrLogin.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", rrLogin.Code, rrLogin.Body.String())
	}
	var loginResp struct {
		Token     string `json:"token"`
		ExpiresIn int    `json:"expires_in"`
	}
	if err := json.Unmarshal(rrLogin.Body.Bytes(), &loginResp); err != nil || loginResp.Token == "" || loginResp.ExpiresIn != 900 {
		t.Fatalf("decode loginResp: err=%v resp=%+v body=%s", err, loginResp, rrLogin.Body.String())
	}

	// Token refresh endpoint issues a valid short-lived JWT.
	rrRefresh := doReq(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, map[string]string{
		"Authorization": "Bearer " + loginResp.Token,
	})
	if rrRefresh.Code != http.StatusOK || !strings.Contains(rrRefresh.Body.String(), `"expires_in":900`) {
		t.Fatalf("refresh token failed: status=%d body=%s", rrRefresh.Code, rrRefresh.Body.String())
	}

	// Authenticated request with Bearer JWT succeeds and exports VietGAHP CSV.
	rrRep := doReq(t, h, http.MethodGet, "/api/v1/reports/vietgahp?farm_id=farm-09-van-chuc", nil, map[string]string{
		"Authorization": "Bearer " + loginResp.Token,
	})
	if rrRep.Code != http.StatusOK || !strings.Contains(rrRep.Body.String(), "AlertID,Farm,VID,EID") {
		t.Fatalf("vietgahp csv export failed: status=%d body=%s", rrRep.Code, rrRep.Body.String())
	}

	// Prometheus metrics endpoint.
	rrProm := doReq(t, h, http.MethodGet, "/metrics", nil, nil)
	if rrProm.Code != http.StatusOK || !strings.Contains(rrProm.Body.String(), "livestock_http_requests_total") {
		t.Fatalf("/metrics failed: status=%d body=%s", rrProm.Code, rrProm.Body.String())
	}
}

func TestLoginPageRoute(t *testing.T) {
	now := time.Date(2026, 12, 18, 5, 10, 0, 0, time.UTC)
	h := NewRouter(Config{
		Store:          simulator.NewMultiFarmStore(),
		AuditStore:     auth.NewAuditStore(),
		InboundLimiter: ratelimit.NewInboundLimiter(60, time.Minute),
		IngestLimiter:  ratelimit.NewTokenBucketLimiter(60, 1, 100, 10),
		Deduplicator:   ratelimit.NewDeduplicator(5 * time.Minute),
		SyncBreaker:    ratelimit.NewCircuitBreaker(5, 30*time.Second),
		Metrics:        obs.NewMetrics(),
		WebDir:         filepath.Join("..", "..", "web"),
		AuthEnforced:   true,
		NowFn:          func() time.Time { return now },
	})

	rr := doReq(t, h, http.MethodGet, "/login", nil, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /login status = %d, want 200", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "u062") || !strings.Contains(body, "u226") || !strings.Contains(body, "tanbao-agtech-logo.png") {
		t.Fatalf("GET /login missing expected login markup or TANBAO logo")
	}
	if csp := rr.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("GET /login missing strict CSP header, got %q", csp)
	}

	rrLogo := doReq(t, h, http.MethodGet, "/img/tanbao-agtech-logo.png", nil, nil)
	if rrLogo.Code != http.StatusOK {
		t.Fatalf("GET /img/tanbao-agtech-logo.png status = %d, want 200", rrLogo.Code)
	}
}

func TestSecurityHardening_ProxySpoofingLoginLimitAndSecureCookie(t *testing.T) {
	now := time.Date(2026, 12, 18, 5, 10, 0, 0, time.UTC)
	users := auth.NewUserStoreFromEnv()
	users.AddUser(auth.UserRecord{
		ID:           "usr-sec-01",
		Email:        "sec@tbsg.vn",
		PasswordHash: auth.HashPassword("sec-pass-123"),
		Context: domain.UserContext{
			UserID:   "usr-sec-01",
			Role:     domain.RoleSystemOwner,
			TenantID: simulator.TenantID,
		},
	})
	h := NewRouter(Config{
		Store:            simulator.NewMultiFarmStore(),
		AuditStore:       auth.NewAuditStore(),
		Users:            users,
		InboundLimiter:   ratelimit.NewInboundLimiter(2, time.Minute),
		LoginLimiter:     ratelimit.NewInboundLimiter(3, time.Minute),
		IngestLimiter:    ratelimit.NewTokenBucketLimiter(60, 1, 100, 10),
		Deduplicator:     ratelimit.NewDeduplicator(5 * time.Minute),
		SyncBreaker:      ratelimit.NewCircuitBreaker(5, 30*time.Second),
		Metrics:          obs.NewMetrics(),
		WebDir:           t.TempDir(),
		TrustedProxyCIDR: "10.0.0.0/8",
		NowFn:            func() time.Time { return now },
	})

	// 1. Untrusted direct RemoteAddr cannot spoof X-Forwarded-For to bypass InboundLimiter.
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
		req.RemoteAddr = "198.51.100.42:12345"
		req.Header.Set("X-Forwarded-For", "203.0.113."+string(rune('1'+i)))
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("req %d unexpected status=%d", i, rr.Code)
		}
	}
	spoofed := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
	spoofed.RemoteAddr = "198.51.100.42:12346"
	spoofed.Header.Set("X-Forwarded-For", "203.0.113.99")
	rrSpoof := httptest.NewRecorder()
	h.ServeHTTP(rrSpoof, spoofed)
	if rrSpoof.Code != http.StatusTooManyRequests {
		t.Fatalf("expected X-Forwarded-For spoof from untrusted IP to hit 429, got %d", rrSpoof.Code)
	}

	// 2. Trusted proxy sets X-Forwarded-Proto=https -> session cookie has Secure=true,
	//    and LoginLimiter enforces dedicated rate limit after 3 attempts.
	hLogin := NewRouter(Config{
		Store:            simulator.NewMultiFarmStore(),
		AuditStore:       auth.NewAuditStore(),
		Users:            users,
		InboundLimiter:   ratelimit.NewInboundLimiter(20, time.Minute),
		LoginLimiter:     ratelimit.NewInboundLimiter(3, time.Minute),
		IngestLimiter:    ratelimit.NewTokenBucketLimiter(60, 1, 100, 10),
		Deduplicator:     ratelimit.NewDeduplicator(5 * time.Minute),
		SyncBreaker:      ratelimit.NewCircuitBreaker(5, 30*time.Second),
		Metrics:          obs.NewMetrics(),
		WebDir:           t.TempDir(),
		TrustedProxyCIDR: "10.0.0.0/8",
		NowFn:            func() time.Time { return now },
	})
	var sawSecureCookie bool
	for attempt := 0; attempt < 4; attempt++ {
		body, _ := json.Marshal(map[string]string{"email": "sec@tbsg.vn", "password": "sec-pass-123"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.RemoteAddr = "10.0.0.5:50000"
		req.Header.Set("X-Forwarded-For", "203.0.113.77")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		hLogin.ServeHTTP(rr, req)
		if attempt < 3 {
			if rr.Code != http.StatusOK {
				t.Fatalf("login attempt %d status=%d, want 200", attempt, rr.Code)
			}
			for _, c := range rr.Result().Cookies() {
				if c.Name == "datamars_session" && c.Secure {
					sawSecureCookie = true
				}
			}
		} else if rr.Code != http.StatusTooManyRequests {
			t.Fatalf("4th login attempt expected 429 from LoginLimiter, got %d", rr.Code)
		}
	}
	if !sawSecureCookie {
		t.Fatal("expected Secure flag on datamars_session cookie when X-Forwarded-Proto=https")
	}
}
