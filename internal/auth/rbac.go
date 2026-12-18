// Package auth implements role-based access control (RBAC), farm/tenant
// isolation, and an append-only immutable JSON audit log store.
package auth

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"livestock-monitor/internal/domain"
)

// DefaultTenantID is the default Datamars Vietnam tenant identifier.
const DefaultTenantID = "tbsg-vn"

// ErrForbidden indicates an RBAC, cross-farm, or cross-tenant authorization failure.
var ErrForbidden = errors.New("forbidden")

// ForbiddenError wraps ErrForbidden with contextual detail for RFC 9457 responses.
type ForbiddenError struct {
	Reason string
}

func (e *ForbiddenError) Error() string {
	if e.Reason == "" {
		return ErrForbidden.Error()
	}
	return fmt.Sprintf("%s: %s", ErrForbidden.Error(), e.Reason)
}

func (e *ForbiddenError) Unwrap() error {
	return ErrForbidden
}

func isKnownRole(role domain.Role) bool {
	switch role {
	case domain.RoleSystemOwner, domain.RoleFarmManager, domain.RoleVetBreeder, domain.RoleDeviceTech:
		return true
	default:
		return false
	}
}

// AuthorizeTenantAccess verifies that the caller belongs to targetTenantID.
func AuthorizeTenantAccess(user domain.UserContext, targetTenantID string) error {
	if user.TenantID == "" || targetTenantID == "" || user.TenantID != targetTenantID {
		return &ForbiddenError{Reason: "cross-tenant access denied"}
	}
	return nil
}

// AuthorizeFarmAccess enforces tenant presence and farm-level scope:
// SYSTEM_OWNER has access to all farms within their tenant; all other roles
// are restricted to user.AllowedFarmIDs.
func AuthorizeFarmAccess(user domain.UserContext, farmID string) error {
	if !isKnownRole(user.Role) {
		return &ForbiddenError{Reason: fmt.Sprintf("unknown role %q", user.Role)}
	}
	if user.TenantID == "" {
		return &ForbiddenError{Reason: "missing tenant context"}
	}
	if user.Role == domain.RoleSystemOwner {
		return nil
	}
	if farmID == "" {
		return &ForbiddenError{Reason: "farm_id is required for scoped role"}
	}
	for _, allowed := range user.AllowedFarmIDs {
		if allowed == farmID {
			return nil
		}
	}
	return &ForbiddenError{Reason: fmt.Sprintf("user %q does not have access to farm %q", user.UserID, farmID)}
}

// AllowedFarmSet returns the set of allowed farm IDs for scoped roles, or nil
// when the caller is SYSTEM_OWNER (unrestricted within their tenant).
func AllowedFarmSet(user domain.UserContext) map[string]bool {
	if user.Role == domain.RoleSystemOwner {
		return nil
	}
	set := make(map[string]bool, len(user.AllowedFarmIDs))
	for _, id := range user.AllowedFarmIDs {
		if id != "" {
			set[id] = true
		}
	}
	return set
}

// CanPerformAction evaluates role permissions against canonical platform actions.
func CanPerformAction(role domain.Role, action string) bool {
	switch role {
	case domain.RoleSystemOwner:
		switch action {
		case "triage:update", "ticket:create", "event:create", "ingest:telemetry", "audit:read", "alert:ack", "farms:read":
			return true
		}
	case domain.RoleFarmManager:
		switch action {
		case "triage:update", "ticket:create", "event:create", "audit:read", "alert:ack", "farms:read":
			return true
		}
	case domain.RoleVetBreeder:
		switch action {
		case "triage:update", "event:create", "alert:ack", "farms:read":
			return true
		}
	case domain.RoleDeviceTech:
		switch action {
		case "ticket:create", "ingest:telemetry", "alert:ack", "farms:read":
			return true
		}
	}
	return false
}

// SnapshotJSON serializes v into a compact immutable JSON string.
func SnapshotJSON(v any) string {
	if v == nil {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func normalizeJSONSnapshot(raw string) string {
	if raw == "" {
		return "{}"
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(raw)); err == nil {
		return buf.String()
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(b)
}

const maxAuditMemoryLogs = 5000

// AuditStore is a thread-safe, append-only audit log repository with optional JSONL persistence.
type AuditStore struct {
	mu          sync.RWMutex
	seq         uint64
	logs        []domain.AuditLog
	filePath    string
	writeErrLog func(error)
}

// SetWriteErrorLogger registers a callback invoked when audit file persistence fails.
func (s *AuditStore) SetWriteErrorLogger(fn func(error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeErrLog = fn
}

// NewAuditStore constructs an empty in-memory AuditStore.
func NewAuditStore() *AuditStore {
	return &AuditStore{
		logs: make([]domain.AuditLog, 0, 64),
	}
}

// NewAuditStoreWithFile constructs an AuditStore backed by an append-only JSONL file
// suitable for durable NAS volumes (/data/audit/audit.jsonl).
func NewAuditStoreWithFile(path string) (*AuditStore, error) {
	clean := filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(clean), 0o700); err != nil {
		return nil, fmt.Errorf("create audit log dir: %w", err)
	}
	st := &AuditStore{
		logs:     make([]domain.AuditLog, 0, 64),
		filePath: clean,
	}
	f, err := os.Open(clean)
	if err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var entry domain.AuditLog
			if jsonErr := json.Unmarshal(line, &entry); jsonErr == nil {
				st.logs = append(st.logs, entry)
				st.seq++
			}
		}
		if scanErr := scanner.Err(); scanErr != nil {
			return nil, fmt.Errorf("read audit log file: %w", scanErr)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("open audit log file: %w", err)
	}
	return st, nil
}

// Record appends an immutable AuditLog entry with compacted JSON pre/post snapshots.
func (s *AuditStore) Record(log domain.AuditLog) domain.AuditLog {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.seq++
	if log.ID == "" {
		log.ID = fmt.Sprintf("aud-%06d", s.seq)
	}
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now().UTC()
	} else {
		log.CreatedAt = log.CreatedAt.UTC()
	}
	log.PreState = normalizeJSONSnapshot(log.PreState)
	log.PostState = normalizeJSONSnapshot(log.PostState)

	s.logs = append(s.logs, log)
	if len(s.logs) > maxAuditMemoryLogs {
		trim := len(s.logs) - maxAuditMemoryLogs
		s.logs = append([]domain.AuditLog(nil), s.logs[trim:]...)
	}
	if s.filePath != "" {
		b, err := json.Marshal(log)
		if err != nil {
			if s.writeErrLog != nil {
				s.writeErrLog(fmt.Errorf("marshal audit entry: %w", err))
			}
		} else if f, openErr := os.OpenFile(s.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); openErr != nil {
			if s.writeErrLog != nil {
				s.writeErrLog(fmt.Errorf("open audit file %s: %w", s.filePath, openErr))
			}
		} else {
			if _, wErr := f.Write(append(b, '\n')); wErr != nil && s.writeErrLog != nil {
				s.writeErrLog(fmt.Errorf("write audit file %s: %w", s.filePath, wErr))
			}
			_ = f.Close()
		}
	}
	return log
}

// List returns audit logs visible to user, optionally filtered by farmID,
// ordered newest-first. Returns ErrForbidden if the caller lacks audit:read or
// requests a farm outside their scope.
func (s *AuditStore) List(user domain.UserContext, farmID string) ([]domain.AuditLog, error) {
	if !CanPerformAction(user.Role, "audit:read") {
		return nil, &ForbiddenError{Reason: fmt.Sprintf("role %s cannot read audit logs", user.Role)}
	}
	if user.TenantID == "" {
		return nil, &ForbiddenError{Reason: "missing tenant context"}
	}
	if farmID != "" {
		if err := AuthorizeFarmAccess(user, farmID); err != nil {
			return nil, err
		}
	}

	allowed := AllowedFarmSet(user)

	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.AuditLog, 0, len(s.logs))
	for i := len(s.logs) - 1; i >= 0; i-- {
		entry := s.logs[i]
		if entry.TenantID != user.TenantID {
			continue
		}
		if farmID != "" && entry.FarmID != farmID {
			continue
		}
		if allowed != nil && !allowed[entry.FarmID] {
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}
