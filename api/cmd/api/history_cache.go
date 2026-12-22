package main

import (
	"context"
	"log/slog"
	"time"

	"messeances/api/internal/httpapi"
	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
)

const (
	historyCacheRefreshInterval = 15 * time.Minute
	historyRevisionTimeout      = 5 * time.Second
)

type historyCacheReader interface {
	HistoryRevision(context.Context) (schedule.HistoryRevision, error)
	BackgroundHistoryStatistics(context.Context, schedule.StatisticsQuery) (schedule.HistoryStatistics, error)
}

// historyCacheKey identifies one preset calculation. The Paris day moves the
// bounds of relative periods, and refreshes every period at least daily.
type historyCacheKey struct {
	revision schedule.HistoryRevision
	day      string
}

func newHistoryCacheKey(revision schedule.HistoryRevision, now time.Time) (historyCacheKey, error) {
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return historyCacheKey{}, err
	}
	return historyCacheKey{revision: revision, day: now.In(location).Format(time.DateOnly)}, nil
}

func runHistoryCache(ctx context.Context, reader historyCacheReader, cache *httpapi.HistoryCache, logger *slog.Logger, updates <-chan time.Time) {
	ticker := time.NewTicker(historyCacheRefreshInterval)
	defer ticker.Stop()
	runHistoryCacheEvents(ctx, reader, cache, logger, ticker.C, updates)
}

func runHistoryCacheTicks(ctx context.Context, reader historyCacheReader, cache *httpapi.HistoryCache, logger *slog.Logger, ticks <-chan time.Time) {
	runHistoryCacheEvents(ctx, reader, cache, logger, ticks, nil)
}

func runHistoryCacheEvents(ctx context.Context, reader historyCacheReader, cache *httpapi.HistoryCache, logger *slog.Logger, ticks, updates <-chan time.Time) {
	cached := make(map[schedule.HistoryPeriod]historyCacheKey)
	for ctx.Err() == nil {
		// Read before calculating: a change published meanwhile leaves an older
		// key behind, so the next event calculates again.
		revisionCtx, cancel := context.WithTimeout(ctx, historyRevisionTimeout)
		revision, revisionErr := reader.HistoryRevision(revisionCtx)
		cancel()
		for _, period := range schedule.HistoryPeriods() {
			now := time.Now()
			key, keyErr := newHistoryCacheKey(revision, now)
			// An unknown revision proves nothing: calculate, as if it had changed.
			known := revisionErr == nil && keyErr == nil
			if previous, ok := cached[period]; known && ok && previous == key {
				continue
			}
			refreshCtx, cancel := context.WithTimeout(ctx, schedulepg.HistoryCacheTimeout)
			err := cache.Refresh(refreshCtx, period, func(ctx context.Context) (schedule.HistoryStatistics, error) {
				query, err := schedule.HistoryPeriodQuery(period, now)
				if err != nil {
					return schedule.HistoryStatistics{}, err
				}
				return reader.BackgroundHistoryStatistics(ctx, query)
			})
			cancel()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logger.Warn("history_cache_refresh_failed", "component", "history", "period", period)
			} else {
				if known {
					cached[period] = key
				}
				logger.Info("history_cache_refreshed", "component", "history", "period", period)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-updates:
		case _, ok := <-ticks:
			if !ok {
				return
			}
		}
	}
}
