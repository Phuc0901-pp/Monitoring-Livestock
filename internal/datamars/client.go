package datamars

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"livestock-monitor/internal/simulator"
)

var errUnauthorized = errors.New("datamars session unauthorized")

// Client maintains an authenticated HTTP cookie session against Datamars Livestock Cloud.
type Client struct {
	cfg        Config
	httpClient *http.Client
	mu         sync.Mutex
	loggedIn   bool
}

// NewClient creates a Datamars Cloud client with cookie persistence and 20s request timeout.
func NewClient(cfg Config) *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
			Jar:     jar,
		},
	}
}

// Login authenticates against FusionAuth OAuth2 and completes the Datamars session redirect.
func (c *Client) Login(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loginLocked(ctx)
}

func (c *Client) loginLocked(ctx context.Context) error {
	jar, _ := cookiejar.New(nil)
	c.httpClient.Jar = jar
	c.loggedIn = false

	reqInit, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BaseURL+"/auth/oauth-login", nil)
	if err != nil {
		return err
	}
	respInit, err := c.httpClient.Do(reqInit)
	if err != nil {
		return fmt.Errorf("datamars oauth init: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(respInit.Body, 1<<18))
	_ = respInit.Body.Close()

	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	form.Set("tenantId", c.cfg.TenantID)
	form.Set("redirect_uri", c.cfg.BaseURL+"/auth/outh-redirect")
	form.Set("response_type", "code")
	form.Set("scope", "offline_access")
	form.Set("showPasswordField", "true")
	form.Set("metaData.device.type", "UNKNOWN")
	form.Set("loginId", c.cfg.Email)
	form.Set("password", c.cfg.Password)

	reqLogin, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.AuthURL+"/oauth2/authorize", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	reqLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	respLogin, err := c.httpClient.Do(reqLogin)
	if err != nil {
		return fmt.Errorf("datamars oauth login: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(respLogin.Body, 1<<18))
	_ = respLogin.Body.Close()

	finalURL := ""
	if respLogin.Request != nil && respLogin.Request.URL != nil {
		finalURL = respLogin.Request.URL.String()
	}
	if respLogin.StatusCode >= 400 || strings.Contains(finalURL, "/oauth2/authorize") {
		return fmt.Errorf("datamars login rejected (status=%d final_url=%s)", respLogin.StatusCode, finalURL)
	}
	c.loggedIn = true
	return nil
}

func (c *Client) ensureSession(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loggedIn {
		return nil
	}
	return c.loginLocked(ctx)
}

func (c *Client) getJSON(ctx context.Context, relPath string, dst any) error {
	if err := c.ensureSession(ctx); err != nil {
		return err
	}
	err := c.doGetJSON(ctx, relPath, dst)
	if errors.Is(err, errUnauthorized) {
		if loginErr := c.Login(ctx); loginErr != nil {
			return loginErr
		}
		return c.doGetJSON(ctx, relPath, dst)
	}
	return err
}

func (c *Client) doGetJSON(ctx context.Context, relPath string, dst any) error {
	endpoint := c.cfg.BaseURL + relPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("datamars GET %s: %w", relPath, err)
	}
	defer resp.Body.Close()

	if resp.Request != nil && resp.Request.URL != nil && strings.Contains(resp.Request.URL.Path, "/oauth2/") {
		return errUnauthorized
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errUnauthorized
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("read datamars response %s: %w", relPath, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("datamars HTTP %d on %s", resp.StatusCode, relPath)
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode datamars JSON %s: %w", relPath, err)
	}
	return nil
}

func getPaged[T any](ctx context.Context, c *Client, basePath string, pageSize int) ([]T, error) {
	var all []T
	sep := "?"
	if strings.Contains(basePath, "?") {
		sep = "&"
	}
	for page := 0; page < 20; page++ {
		var res dmPage[T]
		path := fmt.Sprintf("%s%spage=%d&size=%d", basePath, sep, page, pageSize)
		if err := c.getJSON(ctx, path, &res); err != nil {
			return nil, err
		}
		all = append(all, res.Content...)
		if res.Last || len(res.Content) == 0 || (res.TotalPages > 0 && page+1 >= res.TotalPages) {
			break
		}
		if c.cfg.Pacing > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.cfg.Pacing):
			}
		}
	}
	return all, nil
}

// FetchSnapshot pulls all accessible farms and their live herds, devices, and alerts.
func (c *Client) FetchSnapshot(ctx context.Context) (simulator.Snapshot, error) {
	if err := c.ensureSession(ctx); err != nil {
		return simulator.Snapshot{}, err
	}
	farms, err := getPaged[dmFarm](ctx, c, "/api/users/me/farms", 100)
	if err != nil {
		return simulator.Snapshot{}, err
	}

	var b snapshotBuilder
	b.now = time.Now().UTC()
	b.usedEIDs = make(map[string]bool)
	b.usedVIDs = make(map[string]bool)

	for _, f := range farms {
		if f.Deleted {
			continue
		}
		gws, err := getPaged[dmGateway](ctx, c, "/api/farms/"+f.ID+"/gateways", 100)
		if err != nil {
			return simulator.Snapshot{}, err
		}
		lpms, _ := getPaged[dmLPMDevice](ctx, c, "/api/farms/"+f.ID+"/lpmDevices", 100)
		tags, err := getPaged[dmActiveTag](ctx, c, "/api/farms/"+f.ID+"/activeTags", 200)
		if err != nil {
			return simulator.Snapshot{}, err
		}
		animals, err := getPaged[dmAnimal](ctx, c, "/api/farms/"+f.ID+"/animals", 200)
		if err != nil {
			return simulator.Snapshot{}, err
		}
		heats, _ := getPaged[dmHeatObs](ctx, c, "/api/farms/"+f.ID+"/heatObservations", 100)
		healths, _ := getPaged[dmHealthObs](ctx, c, "/api/farms/"+f.ID+"/healthObservations", 100)
		anestrous, _ := getPaged[dmReproObs](ctx, c, "/api/farms/"+f.ID+"/anestrousObservations", 100)
		irreg, _ := getPaged[dmReproObs](ctx, c, "/api/farms/"+f.ID+"/irregularHeatsObservations", 100)
		pregLoss, _ := getPaged[dmReproObs](ctx, c, "/api/farms/"+f.ID+"/pregnancyLossObservations", 100)

		b.addFarmData(f, gws, lpms, tags, animals, heats, healths, anestrous, irreg, pregLoss)
	}

	return b.build(), nil
}
