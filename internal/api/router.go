// Package api implements the HTTP/REST router, IETF RateLimit middleware,
// RBAC header extraction, Problem Details error responses, and static
// web UI serving for the livestock monitoring platform.
package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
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
	"livestock-monitor/internal/store"
)

type ctxKey string

const ctxUserKey ctxKey = "auth_user"

// Config wires dependencies and options into NewRouter.
type Config struct {
	Store            FarmRepository
	AuditStore       *auth.AuditStore
	TokenManager     *auth.TokenManager
	Users            *auth.UserStore
	AuthEnforced     bool
	Notifier         *notify.EmailDispatcher
	InboundLimiter   *ratelimit.InboundLimiter
	LoginLimiter     *ratelimit.InboundLimiter
	IngestLimiter    *ratelimit.TokenBucketLimiter
	Deduplicator     *ratelimit.Deduplicator
	SyncBreaker      *ratelimit.CircuitBreaker
	Metrics          *obs.Metrics
	Logger           *slog.Logger
	WebDir           string
	OpenAPIPath      string
	TrustedProxyCIDR string
	Supabase         *store.Syncer
	NowFn            func() time.Time
}

type overviewCacheEntry struct {
	expiresAt time.Time
	value     domain.OverviewResponse
}

type server struct {
	cfg            Config
	mux            *http.ServeMux
	cacheMu        sync.RWMutex
	overviewCache  map[string]overviewCacheEntry
	trustedProxies []*net.IPNet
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
	if cfg.LoginLimiter == nil {
		cfg.LoginLimiter = ratelimit.NewInboundLimiter(10, time.Minute)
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

	proxySpec := strings.TrimSpace(cfg.TrustedProxyCIDR)
	if proxySpec == "" {
		proxySpec = strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS"))
	}
	if proxySpec == "" {
		proxySpec = "127.0.0.1/32,::1/128,172.16.0.0/12,192.168.0.0/16,10.0.0.0/8"
	}

	s := &server{
		cfg:            cfg,
		mux:            http.NewServeMux(),
		overviewCache:  make(map[string]overviewCacheEntry),
		trustedProxies: parseTrustedProxyCIDRs(proxySpec),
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

		clientIP := s.clientIP(r)
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login" && s.cfg.LoginLimiter != nil {
			ldec := s.cfg.LoginLimiter.Allow("login|"+clientIP, s.cfg.NowFn())
			if !ldec.Allowed {
				w.Header().Set("RateLimit-Limit", strconv.Itoa(ldec.Limit))
				w.Header().Set("RateLimit-Remaining", "0")
				w.Header().Set("RateLimit-Reset", strconv.Itoa(ldec.ResetSeconds))
				w.Header().Set("Retry-After", strconv.Itoa(ldec.RetryAfterSeconds))
				writeProblem(w, r, http.StatusTooManyRequests,
					"https://livestock.datamars.vn/problems/rate-limit-exceeded",
					"Too Many Requests",
					fmt.Sprintf("Login rate limit of %d attempts exceeded; retry after %d seconds.", ldec.Limit, ldec.RetryAfterSeconds),
				)
				return
			}
		}

		dec := s.cfg.InboundLimiter.Allow(clientIP, s.cfg.NowFn())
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

func parseTrustedProxyCIDRs(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if _, cidr, err := net.ParseCIDR(p); err == nil {
			nets = append(nets, cidr)
		} else if ip := net.ParseIP(p); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	return nets
}

func (s *server) isTrustedProxy(remoteHost string) bool {
	ip := net.ParseIP(strings.TrimSpace(remoteHost))
	if ip == nil {
		return false
	}
	for _, n := range s.trustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *server) clientIP(r *http.Request) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(remoteHost); err == nil && host != "" {
		remoteHost = host
	}
	if s.isTrustedProxy(remoteHost) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if idx := strings.IndexByte(xff, ','); idx >= 0 {
				xff = strings.TrimSpace(xff[:idx])
			}
			if ip := net.ParseIP(xff); ip != nil {
				return ip.String()
			}
		}
	}
	if remoteHost == "" {
		return "unknown"
	}
	return remoteHost
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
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
