package senscritique

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	runPeriod     = 7 * 24 * time.Hour
	failurePeriod = 6 * time.Hour
	claimPeriod   = time.Hour
	runTimeout    = 10 * time.Minute
	pollInterval  = 10 * time.Minute
)

type resolver interface {
	Resolve(context.Context, []Film) (map[int64]int64, error)
}

// Run refreshes the SensCritique IDs once a week. A failed run keeps the IDs
// already published.
func Run(ctx context.Context, store *Store, source *Source, logger *slog.Logger) {
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		runOnce(ctx, store, source, logger, time.Now)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func runOnce(ctx context.Context, store *Store, source resolver, logger *slog.Logger, now func() time.Time) {
	claimed, err := store.claim(ctx, now().UTC())
	if err != nil || !claimed {
		if err != nil && ctx.Err() == nil {
			logger.Warn("senscritique_sync_failed", "component", "senscritique", "error", err.Error())
		}
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	films, resolved, updated, err := refresh(runCtx, store, source, now)
	if err == nil {
		logger.Info("senscritique_sync_succeeded", "component", "senscritique", "films", films, "resolved", resolved, "updated", updated)
		return
	}
	if ctx.Err() != nil {
		return // The claim expires and a later start runs again.
	}
	// A refusal waits for the next weekly run instead of insisting.
	retry := failurePeriod
	if errors.Is(err, ErrBlocked) {
		retry = runPeriod
	}
	logger.Warn("senscritique_sync_failed", "component", "senscritique", "error", err.Error(), "retry_in", retry.String())
	if err := store.postpone(ctx, now().UTC().Add(retry)); err != nil && ctx.Err() == nil {
		logger.Warn("senscritique_sync_failed", "component", "senscritique", "error", err.Error())
	}
}

func refresh(ctx context.Context, store *Store, source resolver, now func() time.Time) (films, resolved int, updated int64, err error) {
	known, err := store.films(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	ids, err := source.Resolve(ctx, known)
	if err != nil {
		return 0, 0, 0, err
	}
	updated, err = store.publish(ctx, known, ids, now().UTC())
	return len(known), len(ids), updated, err
}
