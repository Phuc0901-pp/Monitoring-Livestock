package auth

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"livestock-monitor/internal/domain"
)

func TestAuthorizeFarmAccess(t *testing.T) {
	owner := domain.UserContext{
		UserID:   "phphuc",
		Role:     domain.RoleSystemOwner,
		TenantID: DefaultTenantID,
	}
	if err := AuthorizeFarmAccess(owner, "farm-09-van-chuc"); err != nil {
		t.Fatalf("SYSTEM_OWNER should access any farm in tenant: %v", err)
	}
	if err := AuthorizeFarmAccess(owner, ""); err != nil {
		t.Fatalf("SYSTEM_OWNER should access tenant-wide view: %v", err)
	}

	// Missing tenant is forbidden.
	noTenant := owner
	noTenant.TenantID = ""
	if err := AuthorizeFarmAccess(noTenant, "farm-09-van-chuc"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for missing tenant, got %v", err)
	}

	// Cross-tenant check.
	if err := AuthorizeTenantAccess(owner, "other-tenant"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for cross-tenant access, got %v", err)
	}

	// Scoped role allowed & denied farms.
	vet := domain.UserContext{
		UserID:         "vet-1",
		Role:           domain.RoleVetBreeder,
		TenantID:       DefaultTenantID,
		AllowedFarmIDs: []string{"farm-09-van-chuc", "farm-01-pham-hoang-phuc"},
	}
	if err := AuthorizeFarmAccess(vet, "farm-09-van-chuc"); err != nil {
		t.Fatalf("expected allowed farm access, got %v", err)
	}
	if err := AuthorizeFarmAccess(vet, "farm-04-loi-tuoi"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on cross-farm access, got %v", err)
	}
	if err := AuthorizeFarmAccess(vet, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when scoped role omits farm_id, got %v", err)
	}

	// Unknown role.
	badRole := owner
	badRole.Role = "GUEST"
	if err := AuthorizeFarmAccess(badRole, "farm-09-van-chuc"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for unknown role, got %v", err)
	}
}

func TestCanPerformAction(t *testing.T) {
	matrix := []struct {
		role   domain.Role
		action string
		want   bool
	}{
		{domain.RoleSystemOwner, "triage:update", true},
		{domain.RoleSystemOwner, "ticket:create", true},
		{domain.RoleSystemOwner, "ingest:telemetry", true},
		{domain.RoleSystemOwner, "audit:read", true},

		{domain.RoleFarmManager, "triage:update", true},
		{domain.RoleFarmManager, "ticket:create", true},
		{domain.RoleFarmManager, "audit:read", true},
		{domain.RoleFarmManager, "ingest:telemetry", false},

		{domain.RoleVetBreeder, "triage:update", true},
		{domain.RoleVetBreeder, "ticket:create", false},
		{domain.RoleVetBreeder, "ingest:telemetry", false},
		{domain.RoleVetBreeder, "audit:read", false},

		{domain.RoleDeviceTech, "ticket:create", true},
		{domain.RoleDeviceTech, "ingest:telemetry", true},
		{domain.RoleDeviceTech, "triage:update", false},
		{domain.RoleDeviceTech, "audit:read", false},

		{domain.Role("UNKNOWN"), "audit:read", false},
	}

	for _, tc := range matrix {
		if got := CanPerformAction(tc.role, tc.action); got != tc.want {
			t.Errorf("CanPerformAction(%s, %s) = %v, want %v", tc.role, tc.action, got, tc.want)
		}
	}
}

func TestAuditStore_ImmutableSnapshotsAndIsolation(t *testing.T) {
	store := NewAuditStore()

	pre := SnapshotJSON(map[string]any{"triage_state": "NEW"})
	post := SnapshotJSON(map[string]any{"triage_state": "INVESTIGATING"})

	rec1 := store.Record(domain.AuditLog{
		TenantID:  DefaultTenantID,
		FarmID:    "farm-09-van-chuc",
		ActorID:   "vet-1",
		ActorRole: domain.RoleVetBreeder,
		Action:    "triage:update",
		TargetID:  "ha-0100",
		PreState:  pre,
		PostState: post,
	})
	rec2 := store.Record(domain.AuditLog{
		TenantID:  DefaultTenantID,
		FarmID:    "farm-04-loi-tuoi",
		ActorID:   "tech-1",
		ActorRole: domain.RoleDeviceTech,
		Action:    "ticket:create",
		TargetID:  "tkt-1",
		PreState:  "",
		PostState: `{ "status" : "OPEN" }`,
	})
	_ = store.Record(domain.AuditLog{
		TenantID:  "other-tenant",
		FarmID:    "farm-99",
		ActorID:   "other",
		ActorRole: domain.RoleSystemOwner,
		Action:    "triage:update",
		TargetID:  "x",
	})

	if rec1.ID == "" || rec1.CreatedAt.IsZero() {
		t.Fatalf("expected generated ID and CreatedAt")
	}
	if !json.Valid([]byte(rec2.PreState)) || !json.Valid([]byte(rec2.PostState)) {
		t.Fatalf("expected valid JSON snapshots, got pre=%q post=%q", rec2.PreState, rec2.PostState)
	}

	owner := domain.UserContext{UserID: "phphuc", Role: domain.RoleSystemOwner, TenantID: DefaultTenantID}
	allOwner, err := store.List(owner, "")
	if err != nil {
		t.Fatalf("owner list failed: %v", err)
	}
	if len(allOwner) != 2 {
		t.Fatalf("expected 2 entries in tenant tbsg-vn, got %d", len(allOwner))
	}
	// Newest-first ordering.
	if allOwner[0].ID != rec2.ID {
		t.Fatalf("expected newest-first order, got %s first", allOwner[0].ID)
	}

	// FarmManager scoped to farm-09 only sees farm-09 logs.
	mgr := domain.UserContext{
		UserID:         "mgr-1",
		Role:           domain.RoleFarmManager,
		TenantID:       DefaultTenantID,
		AllowedFarmIDs: []string{"farm-09-van-chuc"},
	}
	mgrLogs, err := store.List(mgr, "")
	if err != nil {
		t.Fatalf("manager list failed: %v", err)
	}
	if len(mgrLogs) != 1 || mgrLogs[0].FarmID != "farm-09-van-chuc" {
		t.Fatalf("expected only farm-09 log, got %+v", mgrLogs)
	}

	// Cross-farm query returns ErrForbidden.
	if _, err := store.List(mgr, "farm-04-loi-tuoi"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for manager cross-farm query, got %v", err)
	}

	// Vet cannot read audit logs.
	vet := domain.UserContext{UserID: "vet-1", Role: domain.RoleVetBreeder, TenantID: DefaultTenantID, AllowedFarmIDs: []string{"farm-09-van-chuc"}}
	if _, err := store.List(vet, "farm-09-van-chuc"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for vet audit:read, got %v", err)
	}

	// Concurrent writes/reads.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			store.Record(domain.AuditLog{
				TenantID:  DefaultTenantID,
				FarmID:    "farm-09-van-chuc",
				ActorID:   "phphuc",
				ActorRole: domain.RoleSystemOwner,
				Action:    "ticket:create",
				TargetID:  "tkt-concurrent",
			})
			_, _ = store.List(owner, "")
		}()
	}
	wg.Wait()
}
