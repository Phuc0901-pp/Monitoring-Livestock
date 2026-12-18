package datamars

import (
	"context"
	"log/slog"
	"time"

	"livestock-monitor/internal/ratelimit"
	"livestock-monitor/internal/simulator"
	"livestock-monitor/internal/store"
)

// Worker periodically pulls live livestock/device telemetry from Datamars Cloud
// into the in-memory API store and upserts snapshots to Supabase.
type Worker struct {
	client   *Client
	mem      *simulator.Store
	supabase *store.Syncer
	breaker  *ratelimit.CircuitBreaker
	logger   *slog.Logger
	interval time.Duration
}

// NewWorker constructs a periodic Datamars Cloud sync worker.
func NewWorker(
	client *Client,
	mem *simulator.Store,
	supabase *store.Syncer,
	breaker *ratelimit.CircuitBreaker,
	logger *slog.Logger,
	interval time.Duration,
) *Worker {
	if interval < 30*time.Second {
		interval = 180 * time.Second
	}
	return &Worker{
		client:   client,
		mem:      mem,
		supabase: supabase,
		breaker:  breaker,
		logger:   logger,
		interval: interval,
	}
}

// Start runs an immediate initial sync and schedules recurring sync ticks until ctx ends.
func (w *Worker) Start(ctx context.Context) {
	go func() {
		w.SyncOnce(ctx)
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.SyncOnce(ctx)
			}
		}
	}()
}

// SyncOnce executes a single pull from Datamars Cloud -> local store -> Supabase.
func (w *Worker) SyncOnce(ctx context.Context) {
	if w.breaker != nil && !w.breaker.Allow() {
		if w.logger != nil {
			w.logger.Warn("datamars_sync_circuit_open", "state", w.breaker.State())
		}
		return
	}

	if w.logger != nil {
		w.logger.Info("datamars_sync_started")
	}

	started := time.Now()
	syncCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	snap, err := w.client.FetchSnapshot(syncCtx)
	if err != nil {
		if w.breaker != nil {
			w.breaker.RecordFailure()
		}
		if w.logger != nil {
			w.logger.Warn("datamars_sync_failed", "error", err.Error(), "duration_ms", time.Since(started).Milliseconds())
		}
		return
	}
	if w.breaker != nil {
		w.breaker.RecordSuccess()
	}

	w.mem.ReplaceFromSnapshot(snap)

	if w.supabase != nil && w.supabase.Enabled() {
		sbCtx, sbCancel := context.WithTimeout(ctx, 2*time.Minute)
		res, sbErr := w.supabase.SyncSnapshot(sbCtx, store.SeedPayload{
			Farms:        snap.Farms,
			Gateways:     snap.Gateways,
			Readers:      snap.Readers,
			Tags:         snap.Tags,
			Animals:      snap.Animals,
			Heats:        snap.Heats,
			ReproIssues:  snap.ReproIssues,
			HealthAlerts: snap.HealthAlerts,
			Tickets:      snap.Tickets,
			Events:       snap.Events,
			Alerts:       snap.Alerts,
		})
		sbCancel()
		if sbErr != nil && w.logger != nil {
			w.logger.Warn("datamars_supabase_upsert_failed", "error", sbErr.Error())
		} else if w.logger != nil {
			w.logger.Info("datamars_sync_completed",
				"farms", res.Farms,
				"animals", res.Animals,
				"tags", res.Tags,
				"heats", res.HeatAlerts,
				"health_alerts", res.HealthAlerts,
				"duration_ms", time.Since(started).Milliseconds(),
			)
		}
		return
	}

	if w.logger != nil {
		w.logger.Info("datamars_sync_completed",
			"farms", len(snap.Farms),
			"animals", len(snap.Animals),
			"tags", len(snap.Tags),
			"heats", len(snap.Heats),
			"health_alerts", len(snap.HealthAlerts),
			"duration_ms", time.Since(started).Milliseconds(),
		)
	}
}
