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
}

type RefreshObserver interface {
	ObserveScheduleRefresh(result, stage, reason string, duration time.Duration)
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
	source := &PostgresSource{reader: reader, logger: options.Logger, observer: options.Observer, refreshGate: make(chan struct{}, 1)}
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
	if err := ValidateSnapshotDataset(data, revision); err != nil {
		return nil, fmt.Errorf("invalid initial schedule snapshot: %w", err)
	}
	source.revision = revision
	source.view.Store(NewSnapshotView(data, revision))
	source.setRevisionMetrics(revision)
	source.setFreshnessMetrics(data)
	if source.observer != nil {
		source.observer.SetScheduleRefreshLastSuccess(time.Now())
	}
	return source, nil
}

func (s *PostgresSource) Snapshot() *SnapshotView { return s.view.Load() }

func (s *PostgresSource) Run(ctx context.Context) {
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
	_ = s.Refresh(ctx)
}

// Refresh serializes polling and synchronous publication reads. Waiting is
// cancellable, and a stale concurrent load can never replace a newer snapshot.
func (s *PostgresSource) Refresh(ctx context.Context) error {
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
			if result == "unchanged" || result == "reloaded" {
				s.observer.SetScheduleRefreshLastSuccess(time.Now())
			}
		}
		if result != "unchanged" && result != "pending" {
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
	loadCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	data, loadedRevision, err := s.reader.Load(loadCtx)
	cancel()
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
	if ValidateSnapshotDataset(data, loadedRevision) != nil {
		result = "invalid_dataset"
		stage, reason = "dataset_validation", "invalid_dataset"
		return fmt.Errorf("invalid snapshot dataset")
	}
	view := NewSnapshotView(data, loadedRevision)
	s.view.Store(view)
	s.revision = loadedRevision
	s.setRevisionMetrics(loadedRevision)
	s.setFreshnessMetrics(data)
	result = "reloaded"
	return nil
}

// weekHistoryTimeout bounds the week history read separately from the
// snapshot load budget.
const weekHistoryTimeout = 3 * time.Second

// attachWeekHistory adds retained cinema-week counts to a loaded schedule. A
// failed or invalid read keeps the previous counts and never blocks the
// snapshot: stale counts only move the history/snapshot day boundary (see
// catalogWeek).
func (s *PostgresSource) attachWeekHistory(ctx context.Context, data *Dataset, revision SnapshotRevision) {
	reader, ok := s.reader.(WeekHistoryReader)
	if !ok || revision.ScheduleVersion == 0 {
		return
	}
	historyCtx, cancel := context.WithTimeout(ctx, weekHistoryTimeout)
	history, err := reader.LoadWeekHistory(historyCtx)
	cancel()
	if err == nil {
		err = ValidateWeekHistory(Dataset{WeekHistory: history.Counts, WeekHistoryFrom: history.From, WeekHistoryThrough: history.Through})
	}
	if err == nil {
		data.WeekHistory, data.WeekHistoryFrom, data.WeekHistoryThrough = history.Counts, history.From, history.Through
		return
	}
	if previous := s.view.Load(); previous != nil {
		data.WeekHistory, data.WeekHistoryFrom, data.WeekHistoryThrough = previous.data.WeekHistory, previous.data.WeekHistoryFrom, previous.data.WeekHistoryThrough
	}
	if ctx.Err() == nil {
		s.logger.Warn("schedule_week_history_unavailable", "component", "schedule")
	}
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
