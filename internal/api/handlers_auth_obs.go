package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"livestock-monitor/internal/auth"
	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/notify"
	"livestock-monitor/internal/simulator"
)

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
		s.recordAudit(r.Context(), domain.AuditLog{
			TenantID:  simulator.TenantID,
			FarmID:    "*",
			ActorID:   strings.TrimSpace(req.Email),
			ActorRole: domain.RoleFarmManager,
			Action:    "auth:login_failed",
			TargetID:  s.clientIP(r),
			PreState:  "{}",
			PostState: auth.SnapshotJSON(map[string]any{"email": req.Email, "ip": s.clientIP(r)}),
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
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(accessTTL.Seconds()),
	})
	s.recordAudit(r.Context(), domain.AuditLog{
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
		Secure:   isHTTPS(r),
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
		Secure:   isHTTPS(r),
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
func (s *server) recordAudit(_ context.Context, entry domain.AuditLog) {
	saved := s.cfg.AuditStore.Record(entry)
	if s.cfg.Supabase != nil && s.cfg.Supabase.Enabled() {
		go s.cfg.Supabase.SyncAuditLog(context.Background(), saved)
	}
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
