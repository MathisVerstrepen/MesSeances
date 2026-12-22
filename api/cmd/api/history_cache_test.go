package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"messeances/api/internal/httpapi"
	"messeances/api/internal/observability"
	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
)

type testHistoryCacheReader func(context.Context, schedule.StatisticsQuery) (schedule.HistoryStatistics, error)

func (read testHistoryCacheReader) BackgroundHistoryStatistics(ctx context.Context, query schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
	return read(ctx, query)
}

// An unknown revision makes the worker calculate on every event.
func (testHistoryCacheReader) HistoryRevision(context.Context) (schedule.HistoryRevision, error) {
	return schedule.HistoryRevision{}, errors.New("unknown revision")
}

func historyCacheResponse(t *testing.T, cache *httpapi.HistoryCache, period schedule.HistoryPeriod) *httptest.ResponseRecorder {
	t.Helper()
	handler := httpapi.NewHandlerWithOptions(nil, "", httpapi.HandlerOptions{HistoryCache: cache})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/statistics/history?period="+string(period), nil))
	return response
}

func TestHistoryCacheWorkerImmediatePeriodicAndFailure(t *testing.T) {
	if historyCacheRefreshInterval != 15*time.Minute || schedulepg.HistoryCacheTimeout != 2*time.Minute {
		t.Fatal("cache cadence or budget changed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cache := &httpapi.HistoryCache{}
	calls := make(chan int, 1)
	release := make(chan struct{})
	count := 0
	var previous context.Context
	reader := testHistoryCacheReader(func(ctx context.Context, query schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
		count++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) < schedulepg.HistoryCacheTimeout-time.Second || time.Until(deadline) > schedulepg.HistoryCacheTimeout {
			t.Error("worker did not bound refresh")
		}
		if previous != nil && !errors.Is(previous.Err(), context.Canceled) {
			t.Error("previous attempt context not released")
		}
		previous = ctx
		periods := schedule.HistoryPeriods()
		want, err := schedule.HistoryPeriodQuery(periods[(count-1)%4], time.Now())
		if err != nil || query.Date != want.Date || query.DateTo != want.DateTo {
			t.Error("wrong preset bounds", query, want, err)
		}
		calls <- count
		select {
		case <-release:
		case <-ctx.Done():
			return schedule.HistoryStatistics{}, ctx.Err()
		}
		if count == 1 || count == 6 || count == 9 {
			return schedule.HistoryStatistics{}, errors.New("secret database detail")
		}
		return schedule.HistoryStatistics{Mode: "history", GeneratedAt: time.Date(2026, 10, 2, 0, count, 0, 0, time.UTC), Range: &schedule.Window{From: query.Date, Through: query.DateTo}}, nil
	})
	var logs bytes.Buffer
	ticks := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runHistoryCacheTicks(ctx, reader, cache, observability.NewLogger(&logs), ticks)
	}()
	waitCall := func(want int) {
		t.Helper()
		select {
		case got := <-calls:
			if got != want {
				t.Fatalf("call=%d want=%d", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("refresh did not start")
		}
	}
	finish := func() {
		t.Helper()
		select {
		case release <- struct{}{}:
		case <-time.After(3 * time.Second):
			t.Fatal("refresh did not finish")
		}
	}
	previousBodies := make(map[schedule.HistoryPeriod]string)
	for round := range 3 {
		for i, period := range schedule.HistoryPeriods() {
			waitCall(round*4 + i + 1) // First cycle starts without a tick.
			got := historyCacheResponse(t, cache, period)
			if round == 0 && got.Code != http.StatusServiceUnavailable {
				t.Fatal("preset not independently cold while warming", period)
			}
			// Reads during refresh retain the preceding response, never block.
			if old, ok := previousBodies[period]; ok && got.Body.String() != old {
				t.Fatal("in-progress refresh changed previous snapshot", period)
			}
			select {
			case ticks <- time.Now():
				t.Fatal("worker accepted overlapping cycle")
			default:
			}
			finish()
		}
		// Tick handshake proves the entire previous cycle finished.
		select {
		case ticks <- time.Now():
		case <-time.After(3 * time.Second):
			t.Fatal("worker did not finish all presets")
		}
		// Next cycle blocks in its first loader, so snapshots are stable here.
		for _, period := range schedule.HistoryPeriods() {
			got := historyCacheResponse(t, cache, period)
			if round == 0 && period == schedule.HistoryNext7 {
				if got.Code != http.StatusServiceUnavailable {
					t.Fatal("failed preset did not stay cold")
				}
				continue
			}
			if got.Code != http.StatusOK {
				t.Fatal("one failure skipped another preset", period)
			}
			if round == 1 && period == schedule.HistoryNext30 || round == 2 && period == schedule.HistoryNext7 {
				if got.Body.String() != previousBodies[period] {
					t.Fatal("failed refresh replaced last successful bytes", period)
				}
			}
			previousBodies[period] = got.Body.String()
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
	if strings.Contains(logs.String(), "secret") || strings.Count(logs.String(), "history_cache_refresh_failed") != 3 || !strings.Contains(logs.String(), "history_cache_refreshed") {
		t.Fatal("refresh events missing or unsafe")
	}
}

func TestHistoryCacheWorkerCancellationAndShutdownJoin(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cache := &httpapi.HistoryCache{}
	entered := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	reader := testHistoryCacheReader(func(ctx context.Context, _ schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
		close(entered)
		<-ctx.Done()
		close(canceled)
		<-release // Simulate database cleanup after cancellation.
		return schedule.HistoryStatistics{Mode: "must-not-publish"}, nil
	})
	var polling sync.WaitGroup
	polling.Add(1)
	go func() {
		defer polling.Done()
		runHistoryCacheTicks(ctx, reader, cache, observability.NewLogger(&bytes.Buffer{}), nil)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}
	done := make(chan struct{})
	go func() {
		shutdownWorkers(cancel, nil, nil, nil, nil, nil, &polling)
		close(done)
	}()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel database calculation")
	}
	select {
	case <-done:
		t.Fatal("shutdown returned before database calculation joined")
	default:
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not join cache worker")
	}
	if historyCacheResponse(t, cache, schedule.HistoryNext7).Code != http.StatusServiceUnavailable {
		t.Fatal("canceled calculation published response")
	}
}

func TestHistoryCacheWorkerCanceledStartupAndClosedTicks(t *testing.T) {
	calls := 0
	reader := testHistoryCacheReader(func(ctx context.Context, _ schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) < schedulepg.HistoryCacheTimeout-time.Second || time.Until(deadline) > schedulepg.HistoryCacheTimeout {
			t.Error("worker refresh budget must be two minutes")
		}
		return schedule.HistoryStatistics{}, nil
	})
	logger := observability.NewLogger(&bytes.Buffer{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runHistoryCacheTicks(ctx, reader, &httpapi.HistoryCache{}, logger, nil)
	if calls != 0 {
		t.Fatal("canceled startup computed history")
	}
	ticks := make(chan time.Time)
	close(ticks)
	runHistoryCacheTicks(t.Context(), reader, &httpapi.HistoryCache{}, logger, ticks)
	if calls != 4 {
		t.Fatal("closed ticks spun worker")
	}
}

type historyCacheCycle struct {
	name        string
	revision    schedule.HistoryRevision
	revisionErr error
	failAllTime bool
	want        []schedule.HistoryPeriod
}

// scriptedHistoryCacheReader starts one cycle per revision read.
type scriptedHistoryCacheReader struct {
	t      *testing.T
	cycles []historyCacheCycle
	calls  [][]string
}

func (r *scriptedHistoryCacheReader) HistoryRevision(ctx context.Context) (schedule.HistoryRevision, error) {
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > historyRevisionTimeout {
		r.t.Error("revision read is not bounded")
	}
	r.calls = append(r.calls, nil)
	cycle := r.cycles[len(r.calls)-1]
	return cycle.revision, cycle.revisionErr
}

func (r *scriptedHistoryCacheReader) BackgroundHistoryStatistics(_ context.Context, query schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
	current := len(r.calls) - 1
	r.calls[current] = append(r.calls[current], query.Date+"/"+query.DateTo)
	if r.cycles[current].failAllTime && query.Date == "" {
		return schedule.HistoryStatistics{}, errors.New("all-time calculation failed")
	}
	return schedule.HistoryStatistics{Mode: "history", StatisticsRevision: int64(current)}, nil
}

func TestHistoryCacheWorkerSkipsUnchangedRevision(t *testing.T) {
	presets := schedule.HistoryPeriods()
	all, allTime := presets[:], []schedule.HistoryPeriod{schedule.HistoryAll}
	processed := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	one := schedule.HistoryRevision{Statistics: 1, ProcessedAt: processed, Schedule: 1, Enrichment: 1}
	statistics, rebuilt, published, enriched := one, one, one, one
	statistics.Statistics = 2
	rebuilt.Statistics, rebuilt.ProcessedAt = 2, processed.Add(time.Hour)
	published.Statistics, published.ProcessedAt, published.Schedule = 2, rebuilt.ProcessedAt, 2
	enriched.Statistics, enriched.ProcessedAt, enriched.Schedule, enriched.Enrichment = 2, rebuilt.ProcessedAt, 2, 2
	cycles := []historyCacheCycle{
		{name: "cold", revision: one, want: all},
		{name: "unchanged", revision: one},
		{name: "new counters", revision: statistics, want: all},
		{name: "rebuilt counters", revision: rebuilt, want: all},
		{name: "new schedule", revision: published, want: all},
		{name: "new movie metadata", revision: enriched, failAllTime: true, want: all},
		{name: "retries the failed period only", revision: enriched, want: allTime},
		{name: "unchanged after retry", revision: enriched},
		{name: "unknown revision", revisionErr: errors.New("read failed"), want: all},
		{name: "known again", revision: enriched},
	}
	reader := &scriptedHistoryCacheReader{t: t, cycles: cycles}
	cache := &httpapi.HistoryCache{}
	// The first cycle needs no tick; the closed channel ends the worker.
	ticks := make(chan time.Time, len(cycles)-1)
	for range len(cycles) - 1 {
		ticks <- time.Now()
	}
	close(ticks)
	runHistoryCacheTicks(t.Context(), reader, cache, observability.NewLogger(&bytes.Buffer{}), ticks)
	if len(reader.calls) != len(cycles) {
		t.Fatalf("cycles=%d want=%d", len(reader.calls), len(cycles))
	}
	for i, cycle := range cycles {
		var want []string
		for _, period := range cycle.want {
			query, err := schedule.HistoryPeriodQuery(period, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, query.Date+"/"+query.DateTo)
		}
		if !slices.Equal(reader.calls[i], want) {
			t.Errorf("%s: calculated %v want %v", cycle.name, reader.calls[i], want)
		}
	}
	// Skipped cycles keep serving the last calculation.
	for _, period := range presets {
		if got := historyCacheResponse(t, cache, period); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"statistics_revision":8`) {
			t.Fatal(period, got.Code, got.Body.String())
		}
	}
}

func TestHistoryCacheKeyFollowsParisDay(t *testing.T) {
	revision := schedule.HistoryRevision{Statistics: 1, Schedule: 1, Enrichment: 1}
	key := func(value string) historyCacheKey {
		t.Helper()
		now, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		got, err := newHistoryCacheKey(revision, now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if key("2026-12-22T00:00:00Z") != key("2026-12-22T22:59:59Z") {
		t.Fatal("key changed within one Paris day")
	}
	if key("2026-12-22T22:59:59Z") == key("2026-12-22T23:00:00Z") {
		t.Fatal("key survived Paris midnight")
	}
}
