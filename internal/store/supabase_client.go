// Package store provides a zero-dependency Supabase PostgREST client and
// write-through persistence syncer for operational livestock records and audit logs.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ErrSchemaMissing indicates the target Supabase table has not been migrated yet.
var ErrSchemaMissing = errors.New("supabase schema not initialized")

// SupabaseConfig configures access to a Supabase project's PostgREST endpoint.
type SupabaseConfig struct {
	URL            string
	PublishableKey string
	SecretKey      string
	JWKSURL        string
}

// SupabaseConfigFromEnv loads Supabase configuration from process environment variables.
func SupabaseConfigFromEnv() SupabaseConfig {
	return SupabaseConfig{
		URL:            strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		PublishableKey: strings.TrimSpace(os.Getenv("SUPABASE_PUBLISHABLE_KEY")),
		SecretKey:      strings.TrimSpace(os.Getenv("SUPABASE_SECRET_KEY")),
		JWKSURL:        strings.TrimSpace(os.Getenv("SUPABASE_JWKS_URL")),
	}
}

// SupabaseClient executes bounded HTTPS calls against Supabase PostgREST (/rest/v1).
type SupabaseClient struct {
	cfg        SupabaseConfig
	httpClient *http.Client
}

// NewSupabaseClient constructs a SupabaseClient with an 8s network timeout.
func NewSupabaseClient(cfg SupabaseConfig) *SupabaseClient {
	return &SupabaseClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
		},
	}
}

// Enabled reports whether both SUPABASE_URL and a privileged key are configured.
func (c *SupabaseClient) Enabled() bool {
	if c == nil {
		return false
	}
	return c.cfg.URL != "" && c.cfg.SecretKey != ""
}

func (c *SupabaseClient) apiKeyHeader() string {
	if c.cfg.SecretKey != "" {
		return c.cfg.SecretKey
	}
	return c.cfg.PublishableKey
}

func (c *SupabaseClient) doRequest(ctx context.Context, method, relPath string, body any, prefer string, out any) (int, []byte, error) {
	if !c.Enabled() {
		return 0, nil, errors.New("supabase client is not configured")
	}

	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("marshal supabase payload: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	endpoint := c.cfg.URL + "/rest/v1/" + strings.TrimLeft(relPath, "/")
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return 0, nil, fmt.Errorf("build supabase request: %w", err)
	}

	key := c.apiKeyHeader()
	req.Header.Set("apikey", key)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if prefer != "" {
		req.Header.Set("Prefer", prefer)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("supabase request %s %s: %w", method, relPath, err)
	}
	defer resp.Body.Close()

	respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if readErr != nil {
		return resp.StatusCode, nil, fmt.Errorf("read supabase response: %w", readErr)
	}
	if resp.StatusCode == http.StatusNotFound || strings.Contains(string(respBytes), "PGRST205") {
		return resp.StatusCode, respBytes, fmt.Errorf("%w (HTTP %d on %s)", ErrSchemaMissing, resp.StatusCode, relPath)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, respBytes, fmt.Errorf("supabase HTTP %d on %s: %s", resp.StatusCode, relPath, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(bytes.TrimSpace(respBytes)) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return resp.StatusCode, respBytes, fmt.Errorf("decode supabase JSON: %w", err)
		}
	}
	return resp.StatusCode, respBytes, nil
}

// Ping verifies connectivity and whether the core `farms` table has been migrated.
func (c *SupabaseClient) Ping(ctx context.Context) error {
	var rows []map[string]any
	_, _, err := c.doRequest(ctx, http.MethodGet, "farms?select=id&limit=1", nil, "", &rows)
	return err
}

// Upsert inserts or updates row(s) in table using PostgREST merge-duplicates resolution.
func (c *SupabaseClient) Upsert(ctx context.Context, table, conflictCol string, payload any) error {
	q := url.PathEscape(table)
	if conflictCol != "" {
		q += "?on_conflict=" + url.QueryEscape(conflictCol)
	}
	_, _, err := c.doRequest(ctx, http.MethodPost, q, payload, "resolution=merge-duplicates,return=minimal", nil)
	return err
}

// Insert appends new row(s) into table.
func (c *SupabaseClient) Insert(ctx context.Context, table string, payload any) error {
	q := url.PathEscape(table)
	_, _, err := c.doRequest(ctx, http.MethodPost, q, payload, "return=minimal", nil)
	return err
}

// Select executes a GET query on table and decodes the JSON array into dst.
func (c *SupabaseClient) Select(ctx context.Context, table, query string, dst any) error {
	q := url.PathEscape(table)
	if query != "" {
		q += "?" + strings.TrimLeft(query, "?")
	}
	_, _, err := c.doRequest(ctx, http.MethodGet, q, nil, "", dst)
	return err
}
