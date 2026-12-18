package store

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestSupabaseClientAuthAndUpsert(t *testing.T) {
	var gotAPIKey, gotAuth, gotPath, gotPrefer, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIKey = r.Header.Get("apikey")
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.RequestURI()
		gotPrefer = r.Header.Get("Prefer")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	client := NewSupabaseClient(SupabaseConfig{
		URL:       srv.URL,
		SecretKey: "sb_secret_test_only",
	})
	if !client.Enabled() {
		t.Fatal("expected SupabaseClient to be enabled")
	}

	err := client.Upsert(context.Background(), "maintenance_tickets", "id", map[string]any{
		"id":     "tkt-1",
		"status": "OPEN",
	})
	if err != nil {
		t.Fatalf("Upsert returned unexpected error: %v", err)
	}
	if gotAPIKey != "sb_secret_test_only" || gotAuth != "Bearer sb_secret_test_only" {
		t.Fatalf("unexpected auth headers: apikey=%q auth=%q", gotAPIKey, gotAuth)
	}
	if gotPath != "/rest/v1/maintenance_tickets?on_conflict=id" {
		t.Fatalf("unexpected path: %q", gotPath)
	}
	if !strings.Contains(gotPrefer, "resolution=merge-duplicates") {
		t.Fatalf("missing merge-duplicates Prefer header: %q", gotPrefer)
	}
	if !strings.Contains(gotBody, `"tkt-1"`) {
		t.Fatalf("unexpected body: %q", gotBody)
	}
}

func TestSyncerCheckSchemaReadyAndPending(t *testing.T) {
	readySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"farm-09-van-chuc"}]`))
	}))
	defer readySrv.Close()

	readySync := NewSyncer(NewSupabaseClient(SupabaseConfig{
		URL:       readySrv.URL,
		SecretKey: "sb_secret_test",
	}), nil)
	st := readySync.CheckSchema(context.Background())
	if !st.Enabled || !st.SchemaReady || st.Message != "ready" {
		t.Fatalf("expected ready SchemaStatus, got %+v", st)
	}

	pendingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"PGRST205","message":"Could not find the table 'public.farms'"}`))
	}))
	defer pendingSrv.Close()

	pendingSync := NewSyncer(NewSupabaseClient(SupabaseConfig{
		URL:       pendingSrv.URL,
		SecretKey: "sb_secret_test",
	}), nil)
	stPend := pendingSync.CheckSchema(context.Background())
	if !stPend.Enabled || stPend.SchemaReady || !strings.Contains(stPend.Message, "schema_pending") {
		t.Fatalf("expected schema_pending status, got %+v", stPend)
	}
}

func TestSyncerSyncAuditLog(t *testing.T) {
	var decoded map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &decoded)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	syncer := NewSyncer(NewSupabaseClient(SupabaseConfig{
		URL:       srv.URL,
		SecretKey: "sb_secret_test",
	}), nil)

	syncer.SyncAuditLog(context.Background(), domain.AuditLog{
		ID:        "aud-000001",
		TenantID:  "tbsg-vn",
		FarmID:    "farm-09-van-chuc",
		ActorID:   "usr-vet-01",
		ActorRole: domain.RoleVetBreeder,
		Action:    "triage:update",
		TargetID:  "ha-09-0617",
		PreState:  `{"triage_state":"NEW"}`,
		PostState: `{"triage_state":"TREATING"}`,
		CreatedAt: time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC),
	})

	if decoded["id"] != "aud-000001" || decoded["action"] != "triage:update" {
		t.Fatalf("unexpected audit payload synced: %+v", decoded)
	}
}

func TestSyncerSeedIfEmpty_SeedsInFKOrderAndSkipsWhenPopulated(t *testing.T) {
	var postOrder []string
	var animalGroupSeen string
	seeded := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		table := strings.TrimPrefix(r.URL.Path, "/rest/v1/")
		if r.Method == http.MethodGet && table == "farms" {
			w.Header().Set("Content-Type", "application/json")
			if seeded {
				_, _ = w.Write([]byte(`[{"id":"farm-09-van-chuc"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}
			return
		}
		if r.Method == http.MethodPost {
			postOrder = append(postOrder, table)
			raw, _ := io.ReadAll(r.Body)
			if table == "animals" {
				var rows []map[string]any
				if err := json.Unmarshal(raw, &rows); err == nil && len(rows) > 0 {
					if g, ok := rows[0]["herd_group"].(string); ok {
						animalGroupSeen = g
					}
				}
			}
			if table == "farms" {
				seeded = true
			}
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer srv.Close()

	syncer := NewSyncer(NewSupabaseClient(SupabaseConfig{
		URL:       srv.URL,
		SecretKey: "sb_secret_test",
	}), nil)

	now := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)
	res, err := syncer.SeedIfEmpty(context.Background(), SeedPayload{
		Farms: []domain.Farm{{ID: "farm-09-van-chuc", TenantID: "tbsg-vn", Name: "VN-Van Chuc FARM", Timezone: "Asia/Ho_Chi_Minh", LastSyncAt: now}},
		Animals: []domain.Animal{{
			ID: "ani-1", TenantID: "tbsg-vn", FarmID: "farm-09-van-chuc", VID: "0617",
			EID: "7040000900000617"[:15], Group: "Bò Sữa", ReproductiveStatus: domain.ReproOpen, ActiveTagID: "AT-09-0617",
		}},
		Alerts: []domain.CorrelatedAlert{{
			ID: "al-1", TenantID: "tbsg-vn", FarmID: "farm-09-van-chuc", FarmName: "VN-Van Chuc FARM",
			Category: domain.CategoryHealth, Severity: domain.SeverityP1, Title: "Test Alert", EntityID: "0617", CreatedAt: now,
		}},
	})
	if err != nil {
		t.Fatalf("SeedIfEmpty error: %v", err)
	}
	if res.Skipped || res.Farms != 1 || res.Animals != 1 {
		t.Fatalf("unexpected SeedResult: %+v", res)
	}
	if len(postOrder) < 3 || postOrder[0] != "tenants" || postOrder[1] != "farms" {
		t.Fatalf("expected FK seed order tenants -> farms -> ..., got %v", postOrder)
	}
	if animalGroupSeen != "Bò Sữa" {
		t.Fatalf("expected herd_group = %q, got %q", "Bò Sữa", animalGroupSeen)
	}

	// Second run when `farms` already has a row must skip seeding cleanly.
	res2, err := syncer.SeedIfEmpty(context.Background(), SeedPayload{})
	if err != nil {
		t.Fatalf("second SeedIfEmpty error: %v", err)
	}
	if !res2.Skipped {
		t.Fatalf("expected second SeedIfEmpty to be skipped, got %+v", res2)
	}
}
