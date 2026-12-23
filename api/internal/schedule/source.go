package schedule

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"
)

type Source interface{ Snapshot() *SnapshotView }

type PostgresSource struct {
	refreshGate chan struct{}
	reader      SnapshotReader
	view        atomic.Pointer[SnapshotView]
	revision    SnapshotRevision
	logger      *slog.Logger
	observer    RefreshObserver
	prepare     func(context.Context, *SnapshotView)

	// Guarded by refreshGate, like revision.
	reloadedAt          time.Time
	enrichmentInterval  time.Duration
	weekHistory         WeekHistory
	weekHistorySchedule int64
}

// enrichmentReloadInterval spaces polled reloads that only bring enrichment
// changes. Matching after a sync publishes one version per film for minutes,
// and every reload rebuilds the whole schedule. A lone change still loads on
// the next poll, and schedule publications never wait.
const enrichmentReloadInterval = 30 * time.Second

// snapshotLoadTimeout only bounds a stuck read: past it, no newer schedule can
// be served at all, so it stays far above a normal load.
const snapshotLoadTimeout = 10 * time.Second

type RefreshObserver interface {
	ObserveScheduleRefresh(result, stage, reason string, duration time.Duration)
	ObserveScheduleReloadStage(stage string, duration time.Duration)
	SetScheduleLoadLimit(limit time.Duration)
	SetScheduleRevision(schedule, enrichment int64)
	SetScheduleFreshness(generatedAt, windowStart, windowEnd time.Time)
	SetScheduleRefreshLastSuccess(time.Time)
}

type SourceOptions struct {
	Logger   *slog.Logger
	Observer RefreshObserver
}

func NewPostgresSource(ctx context.Context, reader SnapshotReader, option ...SourceOptions) (*PostgresSource, error) {
	options := SourceOptions{}
	if len(option) != 0 {
		options = option[0]
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	source := &PostgresSource{reader: reader, logger: options.Logger, observer: options.Observer, refreshGate: make(chan struct{}, 1), enrichmentInterval: enrichmentReloadInterval}
	if source.observer != nil {
		source.observer.SetScheduleLoadLimit(snapshotLoadTimeout)
	}
	data, revision, err := reader.Load(ctx)
	if err != nil {
		if errors.Is(err, ErrNoCompleteSnapshot) {
			return source, nil
		}
		return nil, fmt.Errorf("load initial schedule snapshot: %w", err)
	}
	if revision.ScheduleVersion < 0 || revision.EnrichmentVersion < 0 || revision.TheaterLocationVersion < 0 || revision.TheaterTechnologyVersion < 0 {
		return nil, fmt.Errorf("invalid initial schedule snapshot revision")
	}
	source.attachWeekHistory(ctx, &data, revision)
	view, err := NewValidatedSnapshotView(data, revision)
	if err != nil {
		return nil, fmt.Errorf("invalid initial schedule snapshot: %w", err)
	}
	source.revision, source.reloadedAt = revision, time.Now()
	source.view.Store(view)
	source.setRevisionMetrics(revision)
	source.setFreshnessMetrics(data)
	if source.observer != nil {
		source.observer.SetScheduleRefreshLastSuccess(time.Now())
	}
	return source, nil
}

func (s *PostgresSource) Snapshot() *SnapshotView { return s.view.Load() }

// BeforePublish makes prepare run on each snapshot before readers get it, while
// the previous one still serves them. Set it before Run or Refresh. Run also
// calls it for the snapshot loaded at startup, which is already published.
func (s *PostgresSource) BeforePublish(prepare func(context.Context, *SnapshotView)) {
	s.prepare = prepare
}

func (s *PostgresSource) Run(ctx context.Context) {
	if view := s.view.Load(); view != nil && s.prepare != nil {
		s.prepare(ctx, view)
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	s.runTicks(ctx, ticker.C)
}

func (s *PostgresSource) runTicks(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			s.refresh(ctx)
		}
	}
}

func (s *PostgresSource) refresh(ctx context.Context) {
	_ = s.refreshSnapshot(ctx, true)
}

// Refresh synchronously publishes the current revision.
func (s *PostgresSource) Refresh(ctx context.Context) error {
	return s.refreshSnapshot(ctx, false)
}

// refreshSnapshot serializes polling and synchronous publication reads. Waiting
// is cancellable, and a stale concurrent load can never replace a newer
// snapshot. Only polls may defer enrichment changes.
func (s *PostgresSource) refreshSnapshot(ctx context.Context, polled bool) error {
	select {
	case s.refreshGate <- struct{}{}:
		defer func() { <-s.refreshGate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	started := time.Now()
	result := "unchanged"
	stage, reason := "none", "none"
	defer func() {
		if s.observer != nil {
			s.observer.ObserveScheduleRefresh(result, stage, reason, time.Since(started))
			if result == "unchanged" || result == "deferred" || result == "reloaded" {
				s.observer.SetScheduleRefreshLastSuccess(time.Now())
			}
		}
		if result != "unchanged" && result != "deferred" && result != "pending" {
			level := slog.LevelWarn
			if result == "reloaded" {
				level = slog.LevelInfo
			}
			s.logger.Log(ctx, level, "schedule_refresh_completed", "component", "schedule", "result", result, "stage", stage, "reason", reason, "duration", time.Since(started).Seconds())
		}
	}()
	checkCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	currentRevision, err := s.reader.CurrentRevision(checkCtx)
	cancel()
	if err != nil {
		stage = "revision_check"
		if errors.Is(err, ErrNoCompleteSnapshot) {
			result = "pending"
			reason = "no_complete_snapshot"
		} else if ctx.Err() != nil {
			result = "canceled"
			reason = "canceled"
		} else {
			result = "check_failed"
			reason = "read_failed"
		}
		return err
	}
	if currentRevision.ScheduleVersion < 0 || currentRevision.EnrichmentVersion < 0 || currentRevision.TheaterLocationVersion < 0 || currentRevision.TheaterTechnologyVersion < 0 || currentRevision.ScheduleVersion == 0 && currentRevision.EnrichmentVersion == 0 {
		result = "invalid_revision"
		stage, reason = "revision_check", "invalid_revision"
		return fmt.Errorf("invalid snapshot revision")
	}
	if currentRevision == s.revision {
		return nil
	}
	if polled && s.defersReload(currentRevision) {
		result = "deferred"
		return nil
	}
	stageStarted := time.Now()
	observeStage := func(name string) {
		if s.observer != nil {
			s.observer.ObserveScheduleReloadStage(name, time.Since(stageStarted))
		}
		stageStarted = time.Now()
	}
	loadCtx, cancel := context.WithTimeout(ctx, snapshotLoadTimeout)
	data, loadedRevision, err := s.reader.Load(loadCtx)
	cancel()
	observeStage("load")
	if err != nil {
		stage = "snapshot_load"
		if ctx.Err() != nil {
			result = "canceled"
			reason = "canceled"
		} else {
			result = "load_failed"
			reason = "read_failed"
		}
		return err
	}
	if loadedRevision.ScheduleVersion < 0 || loadedRevision.EnrichmentVersion < 0 || loadedRevision.TheaterLocationVersion < 0 || loadedRevision.TheaterTechnologyVersion < 0 || loadedRevision.ScheduleVersion == 0 && loadedRevision.EnrichmentVersion == 0 {
		result = "invalid_revision"
		stage, reason = "snapshot_load", "invalid_revision"
		return fmt.Errorf("invalid snapshot revision")
	}
	s.attachWeekHistory(ctx, &data, loadedRevision)
	observeStage("week_history")
	view, err := NewValidatedSnapshotView(data, loadedRevision)
	observeStage("view")
	if err != nil {
		result = "invalid_dataset"
		stage, reason = "dataset_validation", "invalid_dataset"
		return fmt.Errorf("invalid snapshot dataset")
	}
	if s.prepare != nil {
		s.prepare(ctx, view)
		observeStage("prepare")
	}
	s.view.Store(view)
	s.revision, s.reloadedAt = loadedRevision, time.Now()
	s.setRevisionMetrics(loadedRevision)
	s.setFreshnessMetrics(data)
	result = "reloaded"
	return nil
}

// defersReload reports whether current only brings enrichment changes too soon
// after the last reload.
func (s *PostgresSource) defersReload(current SnapshotRevision) bool {
	current.EnrichmentVersion = s.revision.EnrichmentVersion
	return current == s.revision && time.Since(s.reloadedAt) < s.enrichmentInterval
}

// weekHistoryTimeout bounds the week history read separately from the
// snapshot load budget.
const weekHistoryTimeout = 3 * time.Second

// attachWeekHistory adds retained cinema-week counts to a loaded schedule.
// Only schedule publications change retained counts, so an enrichment reload
// of the same Paris day reuses them. A failed or invalid read keeps the
// previous counts and never blocks the snapshot: stale counts only move the
// history/snapshot day boundary (see catalogWeek).
func (s *PostgresSource) attachWeekHistory(ctx context.Context, data *Dataset, revision SnapshotRevision) {
	reader, ok := s.reader.(WeekHistoryReader)
	if !ok || revision.ScheduleVersion == 0 {
		return
	}
	if s.weekHistorySchedule == revision.ScheduleVersion && s.weekHistory.Through == parisServiceDate(time.Now()) && s.weekHistory.attach(data) == nil {
		return
	}
	historyCtx, cancel := context.WithTimeout(ctx, weekHistoryTimeout)
	history, err := reader.LoadWeekHistory(historyCtx)
	cancel()
	if err == nil {
		err = history.attach(data)
	}
	if err == nil {
		s.weekHistory, s.weekHistorySchedule = history, revision.ScheduleVersion
		return
	}
	if s.weekHistorySchedule != 0 {
		_ = s.weekHistory.attach(data)
	}
	if ctx.Err() == nil {
		s.logger.Warn("schedule_week_history_unavailable", "component", "schedule")
	}
}

func parisServiceDate(now time.Time) string {
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		return ""
	}
	return FormatServiceDate(now.In(location))
}

func (s *PostgresSource) setFreshnessMetrics(data Dataset) {
	if s.observer == nil {
		return
	}
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		return
	}
	from, fromErr := time.ParseInLocation(dateLayout, data.Window.From, location)
	through, throughErr := time.ParseInLocation(dateLayout, data.Window.Through, location)
	if fromErr == nil && throughErr == nil {
		s.observer.SetScheduleFreshness(data.GeneratedAt, from, through.AddDate(0, 0, 1))
	}
}

func (s *PostgresSource) setRevisionMetrics(revision SnapshotRevision) {
	if s.observer != nil {
		s.observer.SetScheduleRevision(revision.ScheduleVersion, revision.EnrichmentVersion)
	}
}
