package auth

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestTokenManagerSignVerifyAndSecurity(t *testing.T) {
	mgr := NewTokenManager("super-secret-signing-key-2026-vn")
	user := domain.UserContext{
		UserID:         "usr-01",
		DisplayName:    "Farm Operator",
		Role:           domain.RoleFarmManager,
		TenantID:       DefaultTenantID,
		AllowedFarmIDs: []string{"farm-09-van-chuc"},
	}

	tok, err := mgr.Sign(user, time.Hour)
	if err != nil || strings.Count(tok, ".") != 2 {
		t.Fatalf("Sign failed: err=%v tok=%q", err, tok)
	}

	got, err := mgr.Verify(tok)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if got.UserID != user.UserID || got.Role != user.Role || len(got.AllowedFarmIDs) != 1 || got.AllowedFarmIDs[0] != "farm-09-van-chuc" {
		t.Fatalf("decoded user mismatch: %+v", got)
	}

	// Tampered signature must fail.
	badTok := tok[:len(tok)-2] + "xx"
	if _, err := mgr.Verify(badTok); err == nil {
		t.Fatalf("expected Verify to reject tampered token")
	}

	// Expired token must fail.
	base := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return base }
	expTok, _ := mgr.Sign(user, time.Minute)
	mgr.nowFn = func() time.Time { return base.Add(2 * time.Minute) }
	if _, err := mgr.Verify(expTok); err == nil {
		t.Fatalf("expected Verify to reject expired token")
	}
}

func TestPasswordHashAndUserStore(t *testing.T) {
	hash := HashPassword("my-test-pass-123")
	if !strings.HasPrefix(hash, "pbkdf2-sha256:210000:") {
		t.Fatalf("expected OWASP PBKDF2-HMAC-SHA256 format, got %q", hash)
	}
	if !VerifyPassword("my-test-pass-123", hash) {
		t.Fatalf("expected VerifyPassword to match")
	}
	if VerifyPassword("wrong-pass", hash) {
		t.Fatalf("expected VerifyPassword to reject wrong password")
	}

	us := NewUserStoreFromEnv()
	us.AddUser(UserRecord{
		ID:           "usr-op-01",
		Email:        "op@farm.vn",
		PasswordHash: HashPassword("secret-vn"),
		Context: domain.UserContext{
			UserID:   "usr-op-01",
			Role:     domain.RoleSystemOwner,
			TenantID: DefaultTenantID,
		},
	})

	u, err := us.Authenticate("OP@farm.vn", "secret-vn")
	if err != nil || u.UserID != "usr-op-01" {
		t.Fatalf("Authenticate failed: err=%v user=%+v", err, u)
	}
	if _, err := us.Authenticate("op@farm.vn", "wrong"); err == nil {
		t.Fatalf("expected error on bad password")
	}
}

func TestAuditStoreFilePersistence(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "audit", "audit.jsonl")
	st, err := NewAuditStoreWithFile(auditPath)
	if err != nil {
		t.Fatalf("NewAuditStoreWithFile failed: %v", err)
	}

	st.Record(domain.AuditLog{
		TenantID:  DefaultTenantID,
		FarmID:    "farm-09-van-chuc",
		ActorID:   "usr-01",
		ActorRole: domain.RoleSystemOwner,
		Action:    "TRIAGE_UPDATE",
		TargetID:  "ha-01",
		PreState:  `{"state":"NEW"}`,
		PostState: `{"state":"TREATING"}`,
	})

	reloaded, err := NewAuditStoreWithFile(auditPath)
	if err != nil {
		t.Fatalf("reload NewAuditStoreWithFile failed: %v", err)
	}
	list, err := reloaded.List(domain.UserContext{
		UserID:   "usr-01",
		Role:     domain.RoleSystemOwner,
		TenantID: DefaultTenantID,
	}, "")
	if err != nil || len(list) != 1 || list[0].TargetID != "ha-01" {
		t.Fatalf("reloaded audit log mismatch: err=%v list=%+v", err, list)
	}
}
