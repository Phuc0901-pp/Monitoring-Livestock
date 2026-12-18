package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"livestock-monitor/internal/auth"
	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/simulator"
)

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

	s.recordAudit(r.Context(), domain.AuditLog{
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
	if s.cfg.Supabase != nil && s.cfg.Supabase.Enabled() {
		go s.cfg.Supabase.SyncAnimalEvent(context.Background(), ev)
	}

	writeJSON(w, http.StatusCreated, ev)
}
