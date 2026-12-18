package datamars

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/simulator"
	"livestock-monitor/internal/validation"
)

func TestClientLoginAndFetchSnapshot(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/oauth-login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "livestock.connect.sid", Value: "init-sid", Path: "/"})
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /oauth2/authorize", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.FormValue("loginId") != "op@tbsg.vn" || r.FormValue("password") != "pw-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/en-GB/", http.StatusFound)
	})
	mux.HandleFunc("GET /en-GB/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /api/users/me/farms", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"id":"farm-real-01","name":"VN - Tran Nhu Hoan Farm","timeZone":"Asia/Saigon"}],"last":true,"totalPages":1}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/gateways", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"id":"9c65f95e4fd7","name":"HOAN FARM","online":true}],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/lpmDevices", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/activeTags", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"id":"tag-abc-1","type":"COLLAR","batteryRemaining":98,"rssi":-72,"ambientTemperature":30,"online":true,"state":"OK","animal":{"id":"cow-uuid-1","visualIdentifierTag":{"value":"3239"}}}],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/animals", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"id":"cow-uuid-1","visualIdentifierTag":{"value":"3239"},"electronicIdentifierTag":null,"fateStatus":"CURRENT","group":null,"lactationNumber":0,"reproductiveStatus":"OPEN"}],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/heatObservations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"id":"h1","startedAt":"2026-12-18T03:00:00Z","endedAt":"2026-12-19T05:00:00Z","strength":86,"ongoing":true,"animal":{"id":"cow-uuid-1","visualIdentifierTag":{"value":"3239"}}}],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/healthObservations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"id":"ha1","startedAt":"2026-12-17T08:00:00Z","endedAt":"2026-12-18T09:00:00Z","healthIndex":18,"ongoing":true,"animal":{"id":"cow-uuid-1","visualIdentifierTag":{"value":"3239"}}}],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/anestrousObservations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/irregularHeatsObservations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[],"last":true}`))
	})
	mux.HandleFunc("GET /api/farms/farm-real-01/pregnancyLossObservations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[],"last":true}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(Config{
		Email:    "op@tbsg.vn",
		Password: "pw-secret",
		BaseURL:  srv.URL,
		AuthURL:  srv.URL,
		ClientID: defaultClientID,
		TenantID: defaultTenantID,
		Interval: 180 * time.Second,
	})

	snap, err := client.FetchSnapshot(context.Background())
	if err != nil {
		t.Fatalf("FetchSnapshot failed: %v", err)
	}
	if len(snap.Farms) != 1 || snap.Farms[0].Name != "VN - Tran Nhu Hoan Farm" {
		t.Fatalf("unexpected farms mapped: %+v", snap.Farms)
	}
	if len(snap.Animals) != 1 || snap.Animals[0].VID != "3239" || snap.Animals[0].ActiveTagID != "tag-abc-1" {
		t.Fatalf("unexpected animals mapped: %+v", snap.Animals)
	}
	if err := validation.ValidateISO11784EID(snap.Animals[0].EID); err != nil {
		t.Fatalf("fallback EID %q failed validation: %v", snap.Animals[0].EID, err)
	}
	if len(snap.Heats) != 1 || len(snap.HealthAlerts) != 1 || !snap.HealthAlerts[0].SuspectedInjury {
		t.Fatalf("expected 1 heat and 1 suspected injury, got heats=%d health=%+v", len(snap.Heats), snap.HealthAlerts)
	}

	// Verify ReplaceFromSnapshot preserves local triage edits across sync ticks.
	mem := simulator.NewMultiFarmStore()
	mem.ReplaceFromSnapshot(snap)
	if _, _, err := mem.UpdateHealthTriage(snap.HealthAlerts[0].ID, "dr-vet", domain.RoleVetBreeder, domain.TriageUpdateRequest{
		NextState:        domain.TriageTreating,
		ClinicalCategory: domain.ClinicalInjuryLameness,
		VetNote:          "Hoof wrapped",
		WithdrawalDays:   5,
	}, nil); err != nil {
		t.Fatalf("UpdateHealthTriage failed: %v", err)
	}
	mem.ReplaceFromSnapshot(snap)
	haAfter := mem.ListHealthAlerts(nil, "farm-real-01", nil, "")
	if len(haAfter) != 1 || haAfter[0].TriageState != domain.TriageTreating || haAfter[0].VetNote != "Hoof wrapped" {
		t.Fatalf("expected ReplaceFromSnapshot to preserve triage state, got %+v", haAfter)
	}
}

func TestLiveDatamarsFetchSmoke_Optional(t *testing.T) {
	if os.Getenv("DATAMARS_LIVE_SMOKE") != "1" {
		t.Skip("set DATAMARS_LIVE_SMOKE=1 to verify against live Datamars Cloud")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", ".env"))
	if err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok && (k == "DATAMARS_EMAIL" || k == "DATAMARS_PASSWORD") && os.Getenv(k) == "" {
				_ = os.Setenv(k, strings.TrimSpace(v))
			}
		}
	}
	cfg := ConfigFromEnv()
	if !cfg.Enabled() {
		t.Skip("DATAMARS_EMAIL / DATAMARS_PASSWORD not configured")
	}
	snap, err := NewClient(cfg).FetchSnapshot(context.Background())
	if err != nil {
		t.Fatalf("live FetchSnapshot failed: %v", err)
	}
	if len(snap.Farms) == 0 || len(snap.Animals) == 0 {
		t.Fatalf("expected real farms & animals, got farms=%d animals=%d", len(snap.Farms), len(snap.Animals))
	}
	t.Logf("live snapshot ok: farms=%d gateways=%d tags=%d animals=%d heats=%d health=%d",
		len(snap.Farms), len(snap.Gateways), len(snap.Tags), len(snap.Animals), len(snap.Heats), len(snap.HealthAlerts))
}
