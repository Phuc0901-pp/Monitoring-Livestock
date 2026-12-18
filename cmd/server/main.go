// Command server runs the Datamars Multi-Farm Livestock & Device Monitoring API
// and serves the Command Center web UI with structured logging and graceful shutdown.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"livestock-monitor/internal/api"
	"livestock-monitor/internal/auth"
	"livestock-monitor/internal/notify"
	"livestock-monitor/internal/obs"
	"livestock-monitor/internal/ratelimit"
	"livestock-monitor/internal/simulator"
)

// loadDotEnv loads KEY=VALUE pairs from path into the process environment
// without overriding variables that are already set.
func loadDotEnv(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}

func main() {
	loadDotEnv(".env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	logger := obs.NewLogger(os.Stdout)
	metrics := obs.NewMetrics()
	breaker := ratelimit.NewCircuitBreaker(5, 30*time.Second)

	auditStore := auth.NewAuditStore()
	if dataDir := strings.TrimSpace(os.Getenv("DATA_DIR")); dataDir != "" {
		auditPath := filepath.Join(dataDir, "audit", "audit.jsonl")
		if fsAudit, err := auth.NewAuditStoreWithFile(auditPath); err != nil {
			logger.Warn("audit_file_init_failed", "path", auditPath, "error", err.Error())
		} else {
			auditStore = fsAudit
			logger.Info("audit_file_ready", "path", auditPath)
		}
	}

	authEnforced := strings.EqualFold(strings.TrimSpace(os.Getenv("AUTH_MODE")), "enforced")
	notifier := notify.NewEmailDispatcher(notify.EmailConfigFromEnv())
	logger.Info("notifier_initialized", "email_enabled", notifier.Enabled(), "auth_enforced", authEnforced)

	handler := api.NewRouter(api.Config{
		Store:          simulator.NewMultiFarmStore(),
		AuditStore:     auditStore,
		TokenManager:   auth.NewTokenManager(os.Getenv("JWT_SECRET")),
		Users:          auth.NewUserStoreFromEnv(),
		AuthEnforced:   authEnforced,
		Notifier:       notifier,
		InboundLimiter: ratelimit.NewInboundLimiter(240, time.Minute),
		IngestLimiter:  ratelimit.NewTokenBucketLimiter(60, 15, 300, 75),
		Deduplicator:   ratelimit.NewDeduplicator(5 * time.Minute),
		SyncBreaker:    breaker,
		Metrics:        metrics,
		Logger:         logger,
		WebDir:         "web",
		OpenAPIPath:    "api/openapi.yaml",
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("server_starting", "entryPoint", "cli", "addr", "http://localhost:"+port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_failed", "entryPoint", "cli", "error", err.Error())
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("server_shutting_down", "entryPoint", "cli")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("server_shutdown_error", "entryPoint", "cli", "error", err.Error())
		os.Exit(1)
	}
	logger.Info("server_stopped", "entryPoint", "cli")
}
