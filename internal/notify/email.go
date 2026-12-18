// Package notify implements alert notification dispatchers (Gmail SMTP TLS)
// with 6-hour per-key deduplication and bounded retry backoff.
package notify

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strings"
	"sync"
	"time"
)

// ErrDisabled indicates SMTP configuration is incomplete in environment variables.
var ErrDisabled = errors.New("email alerting is disabled (SMTP_USER / SMTP_APP_PASSWORD not set)")

// EmailConfig configures Gmail SMTP STARTTLS delivery.
type EmailConfig struct {
	Host        string
	Port        string
	User        string
	AppPassword string
	To          string
	FromName    string
}

// EmailConfigFromEnv loads SMTP settings from environment variables and normalizes
// grouped Gmail App Passwords by removing spaces.
func EmailConfigFromEnv() EmailConfig {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		host = "smtp.gmail.com"
	}
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	user := strings.TrimSpace(os.Getenv("SMTP_USER"))
	pass := strings.ReplaceAll(strings.TrimSpace(os.Getenv("SMTP_APP_PASSWORD")), " ", "")
	to := strings.TrimSpace(os.Getenv("ALERT_EMAIL_TO"))
	if to == "" {
		to = user
	}
	fromName := strings.TrimSpace(os.Getenv("ALERT_FROM_NAME"))
	if fromName == "" {
		fromName = "Datamars Livestock Monitor"
	}
	return EmailConfig{
		Host:        host,
		Port:        port,
		User:        user,
		AppPassword: pass,
		To:          to,
		FromName:    fromName,
	}
}

// EmailDispatcher sends P0/P1 livestock/IoT alert emails with deduplication and retries.
type EmailDispatcher struct {
	cfg      EmailConfig
	mu       sync.Mutex
	sentAt   map[string]time.Time
	dedupTTL time.Duration
	nowFn    func() time.Time
	sendFn   func(to, subject, body string) error
}

// NewEmailDispatcher initializes a dispatcher using EmailConfig.
func NewEmailDispatcher(cfg EmailConfig) *EmailDispatcher {
	d := &EmailDispatcher{
		cfg:      cfg,
		sentAt:   make(map[string]time.Time),
		dedupTTL: 6 * time.Hour,
		nowFn:    func() time.Time { return time.Now().UTC() },
	}
	d.sendFn = d.sendSMTP
	return d
}

// Enabled reports whether SMTP credentials and recipient are configured.
func (d *EmailDispatcher) Enabled() bool {
	if d == nil {
		return false
	}
	return d.cfg.Host != "" && d.cfg.User != "" && d.cfg.AppPassword != "" && d.cfg.To != ""
}

// SendTest dispatches an immediate test alert email bypassing deduplication.
func (d *EmailDispatcher) SendTest(to string) error {
	if !d.Enabled() {
		return ErrDisabled
	}
	target := strings.TrimSpace(to)
	if target == "" {
		target = d.cfg.To
	}
	subj := "[Datamars Monitor] Test Alert Email (Synology NAS)"
	body := fmt.Sprintf(
		"Datamars Livestock Multi-Farm Command Center\r\n"+
			"SMTP Alerting Check: OK\r\n"+
			"Timestamp (UTC): %s\r\n",
		d.nowFn().Format(time.RFC3339),
	)
	return d.sendWithRetry(target, subj, body)
}

// SendAlert dispatches a deduplicated P0/P1 alert email (at most once per dedupKey every 6h).
func (d *EmailDispatcher) SendAlert(dedupKey, subject, body string) error {
	if !d.Enabled() {
		return ErrDisabled
	}
	now := d.nowFn()
	if dedupKey != "" {
		d.mu.Lock()
		if prev, ok := d.sentAt[dedupKey]; ok && now.Sub(prev) < d.dedupTTL {
			d.mu.Unlock()
			return nil
		}
		d.mu.Unlock()
	}

	if err := d.sendWithRetry(d.cfg.To, subject, body); err != nil {
		return err
	}

	if dedupKey != "" {
		d.mu.Lock()
		if len(d.sentAt) > 256 {
			for k, ts := range d.sentAt {
				if now.Sub(ts) >= d.dedupTTL {
					delete(d.sentAt, k)
				}
			}
		}
		d.sentAt[dedupKey] = now
		d.mu.Unlock()
	}
	return nil
}

func (d *EmailDispatcher) sendWithRetry(to, subject, body string) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := d.sendFn(to, subject, body); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 25 * time.Millisecond)
		}
	}
	return lastErr
}

func (d *EmailDispatcher) sendSMTP(to, subject, body string) error {
	addr := d.cfg.Host + ":" + d.cfg.Port
	conn, err := net.DialTimeout("tcp", addr, 8*time.Second)
	if err != nil {
		return fmt.Errorf("smtp dial %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	client, err := smtp.NewClient(conn, d.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client %s: %w", addr, err)
	}
	defer client.Close()

	tlsCfg := &tls.Config{
		ServerName: d.cfg.Host,
		MinVersion: tls.VersionTLS12,
	}
	if err := client.StartTLS(tlsCfg); err != nil {
		return fmt.Errorf("smtp starttls: %w", err)
	}

	auth := smtp.PlainAuth("", d.cfg.User, d.cfg.AppPassword, d.cfg.Host)
	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}
	if err := client.Mail(d.cfg.User); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	msg := fmt.Sprintf(
		"From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		d.cfg.FromName, d.cfg.User, to, subject, body,
	)
	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
