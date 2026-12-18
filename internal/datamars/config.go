// Package datamars implements an authenticated OAuth2 Cloud Connector that
// periodically syncs real livestock, telemetry, alert, and hardware inventory
// from monitoring.livestock.datamars.com into the local store and Supabase.
package datamars

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL     = "https://monitoring.livestock.datamars.com"
	defaultAuthURL     = "https://account.livestock.datamars.com"
	defaultClientID    = "6320f73b-2794-40f1-8e53-0d163c42987d"
	defaultTenantID    = "d675d0dc-6035-4b20-ae45-50d216e414e4"
	defaultSyncSeconds = 180
)

// Config holds authentication and polling parameters for the Datamars Cloud Connector.
type Config struct {
	Email    string
	Password string
	BaseURL  string
	AuthURL  string
	ClientID string
	TenantID string
	Interval time.Duration
	Pacing   time.Duration
}

// ConfigFromEnv loads Datamars Cloud Connector settings from environment variables.
func ConfigFromEnv() Config {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("DATAMARS_BASE_URL")), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	authURL := strings.TrimRight(strings.TrimSpace(os.Getenv("DATAMARS_AUTH_URL")), "/")
	if authURL == "" {
		authURL = defaultAuthURL
	}
	intervalSec := defaultSyncSeconds
	if raw := strings.TrimSpace(os.Getenv("DATAMARS_SYNC_INTERVAL_SEC")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			if parsed < 60 {
				parsed = 60
			} else if parsed > 300 {
				parsed = 300
			}
			intervalSec = parsed
		}
	}
	return Config{
		Email:    strings.TrimSpace(os.Getenv("DATAMARS_EMAIL")),
		Password: os.Getenv("DATAMARS_PASSWORD"),
		BaseURL:  baseURL,
		AuthURL:  authURL,
		ClientID: defaultClientID,
		TenantID: defaultTenantID,
		Interval: time.Duration(intervalSec) * time.Second,
		Pacing:   25 * time.Millisecond,
	}
}

// Enabled reports whether Datamars Cloud credentials are configured.
func (c Config) Enabled() bool {
	return c.Email != "" && c.Password != "" && c.BaseURL != "" && c.AuthURL != ""
}
