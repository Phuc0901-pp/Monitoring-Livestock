// Package api implements the HTTP/REST router, IETF RateLimit middleware,
// RBAC header extraction, RFC 9457 Problem Details error responses, and static
// web UI serving for the livestock monitoring platform.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"livestock-monitor/internal/auth"
	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/notify"
	"livestock-monitor/internal/obs"
	"livestock-monitor/internal/ratelimit"
	"livestock-monitor/internal/simulator"
	"livestock-monitor/internal/validation"
)

type ctxKey string

const ctxUserKey ctxKey = "auth_user"

// Config wires dependencies and options into NewRouter.
type Config struct {
	Store          FarmRepository
	AuditStore     *auth.AuditStore
	TokenManager   *auth.TokenManager
	Users          *auth.UserStore
	AuthEnforced   bool
	Notifier       *notify.EmailDispatcher
	InboundLimiter *ratelimit.InboundLimiter
	IngestLimiter  *ratelimit.TokenBucketLimiter
	Deduplicator   *ratelimit.Deduplicator
	SyncBreaker    *ratelimit.CircuitBreaker
	Metrics        *obs.Metrics
	Logger         *slog.Logger
	WebDir         string
	OpenAPIPath    string
	NowFn          func() time.Time
}

type overviewCacheEntry struct {
	expiresAt time.Time
	value     domain.OverviewResponse
}

type server struct {
	cfg           Config
	mux           *http.ServeMux
	cacheMu       sync.RWMutex
	overviewCache map[string]overviewCacheEntry
}

// NewRouter constructs the platform HTTP handler with all API v1 routes,
// observability (X-Request-ID, slog, RED metrics), security headers,
// IETF RateLimit middleware, RBAC enforcement, and static web serving.
func NewRouter(cfg Config) http.Handler {
	if cfg.Store == nil {
		cfg.Store = simulator.NewMultiFarmStore()
	}
	if cfg.AuditStore == nil {
		cfg.AuditStore = auth.NewAuditStore()
	}
	if cfg.InboundLimiter == nil {
		cfg.InboundLimiter = ratelimit.NewInboundLimiter(120, time.Minute)
	}
	if cfg.IngestLimiter == nil {
		cfg.IngestLimiter = ratelimit.NewTokenBucketLimiter(30, 10, 200, 50)
	}
	if cfg.Deduplicator == nil {
		cfg.Deduplicator = ratelimit.NewDeduplicator(5 * time.Minute)
	}
	if cfg.SyncBreaker == nil {
		cfg.SyncBreaker = ratelimit.NewCircuitBreaker(5, 30*time.Second)
	}
	if cfg.Metrics == nil {
		cfg.Metrics = obs.NewMetrics()
	}
	if cfg.Logger == nil {
		cfg.Logger = obs.NewLogger(io.Discard)
	}
	if cfg.WebDir == "" {
		cfg.WebDir = "web"
	}
	if cfg.NowFn == nil {
		cfg.NowFn = func() time.Time { return time.Now().UTC() }
	}
	if cfg.TokenManager == nil {
		cfg.TokenManager = auth.NewTokenManager(os.Getenv("JWT_SECRET"))
	}
	if cfg.Users == nil {
		cfg.Users = auth.NewUserStoreFromEnv()
	}

	s := &server{
		cfg:           cfg,
		mux:           http.NewServeMux(),
		overviewCache: make(map[string]overviewCacheEntry),
	}
	s.registerRoutes()
	return obs.RequestIDMiddleware(cfg.Logger, cfg.Metrics, cfg.NowFn,
		s.withSecurityHeaders(s.withInboundRateLimit(s.withAuthContext(s.mux))),
	)
}

func (s *server) registerRoutes() {
	s.mux.HandleFunc("GET /api/v1/healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /api/v1/metrics", s.handleMetrics)
	s.mux.HandleFunc("GET /metrics", s.handlePrometheusMetrics)
	s.mux.HandleFunc("GET /api/v1/openapi.yaml", s.handleOpenAPI)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefreshToken)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("POST /api/v1/notify/test-email", s.handleTestEmail)
	s.mux.HandleFunc("GET /api/v1/reports/vietgahp", s.handleExportVietGAHP)
	s.mux.HandleFunc("GET /api/v1/overview", s.handleOverview)
	s.mux.HandleFunc("GET /api/v1/farms/{farm_id}", s.handleGetFarmOverview)
	s.mux.HandleFunc("GET /api/v1/reproduction/heats", s.handleListHeats)
	s.mux.HandleFunc("GET /api/v1/reproduction/issues", s.handleListReproIssues)
	s.mux.HandleFunc("GET /api/v1/health/alerts", s.handleListHealthAlerts)
	s.mux.HandleFunc("POST /api/v1/health/alerts/{id}/triage", s.handleUpdateHealthTriage)
	s.mux.HandleFunc("GET /api/v1/devices", s.handleListDevices)
	s.mux.HandleFunc("GET /api/v1/devices/tickets", s.handleListTickets)
	s.mux.HandleFunc("POST /api/v1/devices/tickets", s.handleCreateTicket)
	s.mux.HandleFunc("GET /api/v1/alerts", s.handleListAlerts)
	s.mux.HandleFunc("POST /api/v1/alerts/{id}/ack", s.handleAckAlert)
	s.mux.HandleFunc("GET /api/v1/activity", s.handleListActivity)
	s.mux.HandleFunc("GET /api/v1/herd", s.handleListHerd)
	s.mux.HandleFunc("GET /api/v1/animals/{vid}", s.handleGetAnimalProfile)
	s.mux.HandleFunc("GET /api/v1/events", s.handleListEvents)
	s.mux.HandleFunc("POST /api/v1/events", s.handleCreateEvent)
	s.mux.HandleFunc("GET /api/v1/audit-logs", s.handleListAuditLogs)
	s.mux.HandleFunc("POST /api/v1/ingest/telemetry", s.handleIngestTelemetry)
	s.mux.HandleFunc("/", s.handleStaticOrNotFound)
}

func (s *server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *server) withInboundRateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}

		clientKey := clientRateLimitKey(r)
		dec := s.cfg.InboundLimiter.Allow(clientKey, s.cfg.NowFn())
		w.Header().Set("RateLimit-Limit", strconv.Itoa(dec.Limit))
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(dec.Remaining))
		w.Header().Set("RateLimit-Reset", strconv.Itoa(dec.ResetSeconds))

		if !dec.Allowed {
			w.Header().Set("Retry-After", strconv.Itoa(dec.RetryAfterSeconds))
			writeProblem(w, r, http.StatusTooManyRequests,
				"https://livestock.datamars.vn/problems/rate-limit-exceeded",
				"Too Many Requests",
				fmt.Sprintf("Inbound rate limit of %d requests exceeded; retry after %d seconds.", dec.Limit, dec.RetryAfterSeconds),
			)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func clientRateLimitKey(r *http.Request) string {
	ip := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if ip != "" {
		if idx := strings.IndexByte(ip, ','); idx >= 0 {
			ip = strings.TrimSpace(ip[:idx])
		}
	} else {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil && host != "" {
			ip = host
		} else {
			ip = r.RemoteAddr
		}
	}
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		userID = "phphuc"
	}
	return ip + "|" + userID
}

func extractBearerOrCookieToken(r *http.Request) string {
	authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
		return strings.TrimSpace(authHdr[7:])
	}
	if c, err := r.Cookie("datamars_session"); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (s *server) withAuthContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := extractBearerOrCookieToken(r)
		if tok != "" && s.cfg.TokenManager != nil {
			if verified, err := s.cfg.TokenManager.Verify(tok); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxUserKey, verified))
				next.ServeHTTP(w, r)
				return
			}
		}

		isPublic := !strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/api/v1/healthz" ||
			r.URL.Path == "/api/v1/auth/login" ||
			r.URL.Path == "/api/v1/auth/logout"
		if s.cfg.AuthEnforced && !isPublic {
			if s.cfg.Logger != nil {
				s.cfg.Logger.Warn("http_auth_unauthorized", "path", r.URL.Path, "client_ip", r.RemoteAddr)
			}
			writeProblem(w, r, http.StatusUnauthorized,
				"https://livestock.datamars.vn/problems/unauthorized",
				"Unauthorized",
				"Valid Bearer JWT or session cookie required.",
			)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractUserContext(r *http.Request) domain.UserContext {
	if verified, ok := r.Context().Value(ctxUserKey).(domain.UserContext); ok && verified.UserID != "" {
		return verified
	}
	roleStr := strings.TrimSpace(r.Header.Get("X-User-Role"))
	if roleStr == "" {
		roleStr = string(domain.RoleSystemOwner)
	}
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		userID = "phphuc"
	}
	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
	if tenantID == "" {
		tenantID = auth.DefaultTenantID
	}

	var allowed []string
	if raw := strings.TrimSpace(r.Header.Get("X-Allowed-Farms")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				allowed = append(allowed, trimmed)
			}
		}
	}

	return domain.UserContext{
		UserID:         userID,
		DisplayName:    userID,
		Role:           domain.Role(roleStr),
		TenantID:       tenantID,
		AllowedFarmIDs: allowed,
	}
}

func (s *server) authorizeReadScope(user domain.UserContext, farmID string) (map[string]bool, error) {
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		return nil, err
	}
	if !auth.CanPerformAction(user.Role, "farms:read") {
		return nil, &auth.ForbiddenError{Reason: fmt.Sprintf("role %s cannot read farm data", user.Role)}
	}
	if farmID != "" {
		if err := auth.AuthorizeFarmAccess(user, farmID); err != nil {
			return nil, err
		}
	}
	return auth.AllowedFarmSet(user), nil
}

func (s *server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	ov := s.cfg.Store.Overview(nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"schema_version": domain.SchemaVersion,
		"tenant_id":      simulator.TenantID,
		"farms":          ov.TotalFarms,
		"timestamp_utc":  s.cfg.NowFn().UTC().Format(time.RFC3339),
	})
}

func (s *server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if _, err := s.authorizeReadScope(user, ""); err != nil {
		writeAuthError(w, r, err)
		return
	}
	now := s.cfg.NowFn()
	cbState := string(s.cfg.SyncBreaker.StateAt(now))
	writeJSON(w, http.StatusOK, s.cfg.Metrics.Snapshot(cbState, now))
}

func (s *server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	candidates := []string{
		s.cfg.OpenAPIPath,
		filepath.Join("api", "openapi.yaml"),
		filepath.Join("..", "..", "api", "openapi.yaml"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		data, err := os.ReadFile(p)
		if err == nil {
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
	}
	writeProblem(w, r, http.StatusNotFound,
		"https://livestock.datamars.vn/problems/not-found",
		"OpenAPI Specification Not Found",
		"api/openapi.yaml could not be located on disk.",
	)
}

const (
	defaultPageSize = 5
	maxPageSize     = 100
)

// PaginationMeta provides AIP-158 / standard offset pagination metadata.
type PaginationMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalItems int `json:"total_items"`
	TotalPages int `json:"total_pages"`
}

func parsePagination(r *http.Request) (int, int) {
	page := 1
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p >= 1 {
			page = p
		}
	}
	pageSize := defaultPageSize
	if raw := strings.TrimSpace(r.URL.Query().Get("page_size")); raw != "" {
		if ps, err := strconv.Atoi(raw); err == nil && ps >= 1 {
			if ps > maxPageSize {
				ps = maxPageSize
			}
			pageSize = ps
		}
	}
	return page, pageSize
}

func paginateSlice[T any](items []T, page, pageSize int) ([]T, PaginationMeta) {
	total := len(items)
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	meta := PaginationMeta{
		Page:       page,
		PageSize:   pageSize,
		TotalItems: total,
		TotalPages: totalPages,
	}
	if total == 0 {
		return []T{}, meta
	}
	start := (page - 1) * pageSize
	if start >= total {
		return []T{}, meta
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return items[start:end], meta
}

func overviewCacheKey(allowed map[string]bool) string {
	if allowed == nil {
		return "ALL"
	}
	ids := make([]string, 0, len(allowed))
	for k, ok := range allowed {
		if ok {
			ids = append(ids, k)
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func (s *server) invalidateOverviewCache() {
	s.cacheMu.Lock()
	clear(s.overviewCache)
	s.cacheMu.Unlock()
}

func (s *server) handleOverview(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	if farmID != "" {
		allowed = map[string]bool{farmID: true}
	}

	now := s.cfg.NowFn()
	cKey := overviewCacheKey(allowed)
	s.cacheMu.RLock()
	if ent, ok := s.overviewCache[cKey]; ok && now.Before(ent.expiresAt) {
		s.cacheMu.RUnlock()
		writeJSON(w, http.StatusOK, ent.value)
		return
	}
	s.cacheMu.RUnlock()

	ov := s.cfg.Store.Overview(allowed)
	s.cacheMu.Lock()
	s.overviewCache[cKey] = overviewCacheEntry{expiresAt: now.Add(5 * time.Second), value: ov}
	s.cacheMu.Unlock()

	writeJSON(w, http.StatusOK, ov)
}

func (s *server) handleGetFarmOverview(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.PathValue("farm_id"))
	if _, err := s.authorizeReadScope(user, farmID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !s.cfg.Store.FarmExists(farmID) {
		writeProblem(w, r, http.StatusNotFound,
			"https://livestock.datamars.vn/problems/not-found",
			"Not Found",
			fmt.Sprintf("Farm %q not found.", farmID),
		)
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Store.Overview(map[string]bool{farmID: true}))
}

func (s *server) handleListHeats(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	urgency := strings.TrimSpace(r.URL.Query().Get("urgency"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	all := s.cfg.Store.ListHeats(allowed, farmID, urgency)
	items, meta := paginateSlice(all, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
		"meta":  meta,
	})
}

func (s *server) handleListReproIssues(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	issueType := strings.TrimSpace(r.URL.Query().Get("type"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	all := s.cfg.Store.ListReproIssues(allowed, farmID, issueType)
	items, meta := paginateSlice(all, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
		"meta":  meta,
	})
}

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

	s.cfg.AuditStore.Record(domain.AuditLog{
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

	s.cfg.AuditStore.Record(domain.AuditLog{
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

	s.cfg.AuditStore.Record(domain.AuditLog{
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

	writeJSON(w, http.StatusOK, post)
}

func (s *server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	page, pageSize := parsePagination(r)
	allLogs, err := s.cfg.AuditStore.List(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	logs, meta := paginateSlice(allLogs, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": logs,
		"count": len(logs),
		"meta":  meta,
	})
}

func (s *server) handleListActivity(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	allAnimals, groups := s.cfg.Store.ListActivity(allowed, farmID, query)
	animals, meta := paginateSlice(allAnimals, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       animals,
		"count":       len(animals),
		"total_count": meta.TotalItems,
		"meta":        meta,
		"groups":      groups,
	})
}

func (s *server) handleListHerd(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	reproStatus := strings.TrimSpace(r.URL.Query().Get("repro_status"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	allAnimals, summary := s.cfg.Store.ListHerd(allowed, farmID, query, reproStatus)
	animals, meta := paginateSlice(allAnimals, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       animals,
		"count":       len(animals),
		"total_count": meta.TotalItems,
		"meta":        meta,
		"summary":     summary,
	})
}

func (s *server) handleGetAnimalProfile(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	allowed, err := s.authorizeReadScope(user, "")
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	vid := strings.TrimSpace(r.PathValue("vid"))
	days, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("days")))
	var endDate time.Time
	if rawDate := strings.TrimSpace(r.URL.Query().Get("end_date")); rawDate != "" {
		if parsed, parseErr := time.Parse("2006-01-02", rawDate); parseErr == nil {
			endDate = parsed
		}
	}
	prof, err := s.cfg.Store.GetAnimalProfileWithWindow(allowed, vid, days, endDate)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, prof)
}

func (s *server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	farmID := strings.TrimSpace(r.URL.Query().Get("farm_id"))
	allowed, err := s.authorizeReadScope(user, farmID)
	if err != nil {
		writeAuthError(w, r, err)
		return
	}
	page, pageSize := parsePagination(r)
	all := s.cfg.Store.ListEvents(allowed, farmID)
	items, meta := paginateSlice(all, page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
		"meta":  meta,
	})
}

func (s *server) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if !auth.CanPerformAction(user.Role, "event:create") {
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			fmt.Sprintf("Role %s is not permitted to perform event:create.", user.Role),
		)
		return
	}

	var req domain.CreateEventRequest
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

	ev, err := s.cfg.Store.CreateAnimalEvent(user.UserID, req, auth.AllowedFarmSet(user))
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	s.invalidateOverviewCache()

	s.cfg.AuditStore.Record(domain.AuditLog{
		TenantID:  user.TenantID,
		FarmID:    ev.FarmID,
		ActorID:   user.UserID,
		ActorRole: user.Role,
		Action:    "event:create",
		TargetID:  ev.ID,
		PreState:  "{}",
		PostState: auth.SnapshotJSON(ev),
		CreatedAt: s.cfg.NowFn().UTC(),
	})

	writeJSON(w, http.StatusCreated, ev)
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
	s.cfg.AuditStore.Record(domain.AuditLog{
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

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":          "accepted",
		"idempotency_key": idempKey,
		"tag":             postTag,
	})
}

func (s *server) handleStaticOrNotFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeProblem(w, r, http.StatusNotFound,
			"https://livestock.datamars.vn/problems/not-found",
			"Not Found",
			fmt.Sprintf("API route %s %s not found.", r.Method, r.URL.Path),
		)
		return
	}

	info, err := os.Stat(s.cfg.WebDir)
	if err != nil || !info.IsDir() {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>Datamars Livestock Command Center API</h1><p>Static web assets directory not mounted.</p></body></html>"))
		return
	}

	rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if rel == "login" {
		rel = "login.html"
	}
	if rel != "" && rel != "." {
		candidate := filepath.Join(s.cfg.WebDir, filepath.FromSlash(rel))
		if st, statErr := os.Stat(candidate); statErr == nil && !st.IsDir() {
			if strings.HasPrefix(rel, "img/") {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			http.ServeFile(w, r, candidate)
			return
		}
		ext := strings.ToLower(filepath.Ext(rel))
		if ext == ".css" || ext == ".js" || ext == ".png" || ext == ".svg" || ext == ".ico" || ext == ".map" {
			http.NotFound(w, r)
			return
		}
	}

	http.ServeFile(w, r, filepath.Join(s.cfg.WebDir, "index.html"))
}

func (s *server) handlePrometheusMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(s.cfg.Metrics.PrometheusText(string(s.cfg.SyncBreaker.State()), s.cfg.NowFn())))
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "https://livestock.datamars.vn/problems/invalid-json", "Bad Request", err.Error())
		return
	}
	user, err := s.cfg.Users.Authenticate(req.Email, req.Password)
	if err != nil {
		if s.cfg.Logger != nil {
			s.cfg.Logger.Warn("auth_login_failed", "email", req.Email, "client_ip", r.RemoteAddr)
		}
		s.cfg.AuditStore.Record(domain.AuditLog{
			TenantID:  simulator.TenantID,
			FarmID:    "*",
			ActorID:   strings.TrimSpace(req.Email),
			ActorRole: domain.RoleFarmManager,
			Action:    "auth:login_failed",
			TargetID:  r.RemoteAddr,
			PreState:  "{}",
			PostState: auth.SnapshotJSON(map[string]any{"email": req.Email, "ip": r.RemoteAddr}),
			CreatedAt: s.cfg.NowFn().UTC(),
		})
		writeProblem(w, r, http.StatusUnauthorized, "https://livestock.datamars.vn/problems/unauthorized", "Unauthorized", "Invalid email or password.")
		return
	}
	const accessTTL = 15 * time.Minute
	tok, err := s.cfg.TokenManager.Sign(user, accessTTL)
	if err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "https://livestock.datamars.vn/problems/internal-error", "Internal Server Error", "Failed to issue session token.")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "datamars_session",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(accessTTL.Seconds()),
	})
	s.cfg.AuditStore.Record(domain.AuditLog{
		TenantID:  user.TenantID,
		FarmID:    "*",
		ActorID:   user.UserID,
		ActorRole: user.Role,
		Action:    "auth:login",
		TargetID:  user.UserID,
		PreState:  "{}",
		PostState: auth.SnapshotJSON(map[string]any{"role": user.Role, "ttl_min": 15}),
		CreatedAt: s.cfg.NowFn().UTC(),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_in": int(accessTTL.Seconds()),
		"user":       user,
	})
}

func (s *server) handleRefreshToken(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(ctxUserKey).(domain.UserContext)
	if !ok || user.UserID == "" {
		writeProblem(w, r, http.StatusUnauthorized, "https://livestock.datamars.vn/problems/unauthorized", "Unauthorized", "Valid Bearer JWT or session cookie required to refresh.")
		return
	}
	const accessTTL = 15 * time.Minute
	tok, err := s.cfg.TokenManager.Sign(user, accessTTL)
	if err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "https://livestock.datamars.vn/problems/internal-error", "Internal Server Error", "Failed to refresh token.")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "datamars_session",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(accessTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_in": int(accessTTL.Seconds()),
		"user":       user,
	})
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "datamars_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "logged_out"})
}

func (s *server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"auth_enforced": s.cfg.AuthEnforced,
		"user":          user,
	})
}

func (s *server) handleTestEmail(w http.ResponseWriter, r *http.Request) {
	user := extractUserContext(r)
	if err := auth.AuthorizeTenantAccess(user, simulator.TenantID); err != nil {
		writeAuthError(w, r, err)
		return
	}
	if user.Role != domain.RoleSystemOwner {
		writeProblem(w, r, http.StatusForbidden, "https://livestock.datamars.vn/problems/forbidden", "Forbidden", "Only SYSTEM_OWNER can dispatch test alert emails.")
		return
	}
	if s.cfg.Notifier == nil || !s.cfg.Notifier.Enabled() {
		writeProblem(w, r, http.StatusServiceUnavailable, "https://livestock.datamars.vn/problems/smtp-disabled", "Service Unavailable", notify.ErrDisabled.Error())
		return
	}
	if err := s.cfg.Notifier.SendTest(""); err != nil {
		writeProblem(w, r, http.StatusBadGateway, "https://livestock.datamars.vn/problems/smtp-error", "Bad Gateway", fmt.Sprintf("Failed to send SMTP alert: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent"})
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

func decodeJSONBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON payload: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, errType, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(domain.ProblemDetail{
		Type:     errType,
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: r.URL.Path,
	})
}

func writeAuthError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, auth.ErrForbidden) {
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			err.Error(),
		)
		return
	}
	writeProblem(w, r, http.StatusInternalServerError,
		"https://livestock.datamars.vn/problems/internal-error",
		"Internal Server Error",
		err.Error(),
	)
}

func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, simulator.ErrForbidden):
		writeProblem(w, r, http.StatusForbidden,
			"https://livestock.datamars.vn/problems/forbidden",
			"Forbidden",
			err.Error(),
		)
	case errors.Is(err, simulator.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound,
			"https://livestock.datamars.vn/problems/not-found",
			"Not Found",
			err.Error(),
		)
	case errors.Is(err, simulator.ErrValidation):
		writeProblem(w, r, http.StatusUnprocessableEntity,
			"https://livestock.datamars.vn/problems/validation-error",
			"Unprocessable Entity",
			err.Error(),
		)
	default:
		writeProblem(w, r, http.StatusInternalServerError,
			"https://livestock.datamars.vn/problems/internal-error",
			"Internal Server Error",
			err.Error(),
		)
	}
}
