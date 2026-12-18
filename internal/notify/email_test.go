package notify

import (
	"errors"
	"testing"
	"time"
)

func TestEmailConfigFromEnvNormalizesAppPassword(t *testing.T) {
	t.Setenv("SMTP_USER", "operator@example.com")
	t.Setenv("SMTP_APP_PASSWORD", "abcd efgh ijkl mnop")
	t.Setenv("ALERT_EMAIL_TO", "owner@example.com")

	cfg := EmailConfigFromEnv()
	if cfg.Host != "smtp.gmail.com" || cfg.Port != "587" {
		t.Fatalf("unexpected default host/port: %+v", cfg)
	}
	if cfg.AppPassword != "abcdefghijklmnop" {
		t.Fatalf("expected spaces stripped from AppPassword, got %q", cfg.AppPassword)
	}
}

func TestEmailDispatcherDedupAndRetry(t *testing.T) {
	d := NewEmailDispatcher(EmailConfig{
		Host:        "smtp.gmail.com",
		Port:        "587",
		User:        "sender@example.com",
		AppPassword: "abcdefghijklmnop",
		To:          "target@example.com",
		FromName:    "Monitor",
	})

	attempts := 0
	d.sendFn = func(to, subject, body string) error {
		attempts++
		if attempts == 1 {
			return errors.New("transient network error")
		}
		return nil
	}

	// 1st SendAlert fails once then succeeds on retry #2.
	if err := d.SendAlert("gw-04-down", "Gateway Down", "VN-LOI TUOI offline"); err != nil {
		t.Fatalf("SendAlert failed after retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 send attempts (1 retry), got %d", attempts)
	}

	// Identical dedupKey within 6h must be skipped.
	if err := d.SendAlert("gw-04-down", "Gateway Down", "repeat"); err != nil {
		t.Fatalf("dedup SendAlert unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected dedup skip without extra send, got %d attempts", attempts)
	}

	// After 6h+ TTL, sending resumes.
	cur := d.nowFn().Add(7 * time.Hour)
	d.nowFn = func() time.Time { return cur }
	if err := d.SendAlert("gw-04-down", "Gateway Down", "after ttl"); err != nil {
		t.Fatalf("post-TTL SendAlert failed: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts after TTL expiry, got %d", attempts)
	}
}

func TestEmailDispatcherDisabled(t *testing.T) {
	d := NewEmailDispatcher(EmailConfig{})
	if d.Enabled() {
		t.Fatalf("expected disabled dispatcher when credentials empty")
	}
	if err := d.SendTest(""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("expected ErrDisabled, got %v", err)
	}
}
