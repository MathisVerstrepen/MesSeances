package synccontrol

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// CurrentRun follows a run without its history.
type CurrentRun struct {
	Job *Status
	// LatestRunID is the last finished run: a change means new results.
	LatestRunID string
}

func (s *PostgresRunStore) CurrentRun(ctx context.Context) (CurrentRun, error) {
	var current CurrentRun
	job, err := scanStatus(s.pool.QueryRow(ctx, `SELECT `+runColumns+` FROM sync_runs WHERE state='running' ORDER BY started_at DESC,id DESC LIMIT 1`))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return CurrentRun{}, errors.New("read current sync run failed")
	}
	if err == nil {
		sanitized := cloneStatus(job)
		current.Job = &sanitized
	}
	var latest int64
	err = s.pool.QueryRow(ctx, `SELECT id FROM sync_runs WHERE state<>'running' ORDER BY started_at DESC,id DESC LIMIT 1`).Scan(&latest)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return CurrentRun{}, errors.New("read current sync run failed")
	}
	if err == nil {
		current.LatestRunID = strconv.FormatInt(latest, 10)
	}
	return current, nil
}

// SourceOverviews returns the state of every source in canonical order.
func (s *PostgresRunStore) SourceOverviews(ctx context.Context, now time.Time) ([]SourceOverview, error) {
	runs, err := s.sourceRuns(ctx, "", now)
	if err != nil {
		return nil, err
	}
	missing, err := s.missingCinemas(ctx)
	if err != nil {
		return nil, err
	}
	targets := ProviderTargets()
	overviews := make([]SourceOverview, len(targets))
	for i, target := range targets {
		overviews[i] = buildSourceOverview(target, runs[target], missing[target], now)
	}
	markAttention(overviews)
	return overviews, nil
}

// SourceRuns returns the finished runs of one source kept in the journal,
// newest first. Only failed runs carry their log.
func (s *PostgresRunStore) SourceRuns(ctx context.Context, target Target, now time.Time) ([]SourceRun, error) {
	if !isProviderTarget(target) {
		return nil, ErrInvalidTarget
	}
	bySource, err := s.sourceRuns(ctx, target, now)
	if err != nil {
		return nil, err
	}
	runs := bySource[target]
	if runs == nil {
		return []SourceRun{}, nil
	}
	for i := range runs {
		if runs[i].State != ProviderSucceeded {
			continue
		}
		if reference := findReference(runs, runs[i].StartedAt); reference != nil {
			runs[i].ReferenceID = reference.ID
		}
	}
	return runs, nil
}

// sourceRuns reads the results of one source, or of all of them. A run of every
// source counts for each source as soon as that source is done; the sources it
// never reached are left out.
func (s *PostgresRunStore) sourceRuns(ctx context.Context, only Target, now time.Time) (map[Target][]SourceRun, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id,r.target,r.trigger_source,r.schedule_id,r.schedule_revision,r.scheduled_for,r.schedule_attempt,
			r.started_at,r.finished_at,p.key,CASE WHEN p.value->>'state'='failed' THEN p.value ELSE p.value-'log' END
		FROM sync_runs r CROSS JOIN LATERAL jsonb_each(r.providers) p
		WHERE r.started_at>=$1 AND ($2='' OR r.target IN ($2,'all') AND p.key=$2)
			AND (p.value->>'state' IN ('succeeded','failed') OR p.value->>'state'='skipped' AND r.target=p.key)
		ORDER BY r.started_at DESC,r.id DESC`, now.UTC().Add(-TerminalRunRetentionPeriod), string(only))
	if err != nil {
		return nil, errors.New("read source runs failed")
	}
	defer rows.Close()
	runs := make(map[Target][]SourceRun)
	for rows.Next() {
		source, run, err := scanSourceRun(rows)
		if err != nil {
			return nil, err
		}
		runs[source] = append(runs[source], run)
	}
	if rows.Err() != nil {
		return nil, errors.New("read source runs failed")
	}
	return runs, nil
}

func scanSourceRun(row rowScanner) (Target, SourceRun, error) {
	var source Target
	var run SourceRun
	var id int64
	var scheduleID, revision *int64
	var scheduledFor *time.Time
	var attempt *int
	var encoded []byte
	if err := row.Scan(&id, &run.Target, &run.Trigger, &scheduleID, &revision, &scheduledFor, &attempt, &run.StartedAt, &run.FinishedAt, &source, &encoded); err != nil {
		return "", SourceRun{}, errors.New("read source run failed")
	}
	var status ProviderStatus
	if err := json.Unmarshal(encoded, &status); err != nil {
		return "", SourceRun{}, errors.New("decode source run failed")
	}
	run.ID, run.State, run.Outcome = strconv.FormatInt(id, 10), status.State, status.Outcome
	if scheduleID != nil && revision != nil && scheduledFor != nil && attempt != nil {
		run.Occurrence = &Occurrence{ScheduleID: *scheduleID, Provider: run.Target, Revision: *revision, ScheduledFor: scheduledFor.UTC(), Attempt: *attempt}
	}
	if status.State == ProviderFailed {
		run.ErrorCode = status.ErrorCode
		run.Log = normalizeProviderLog(source, status.Log, run.StartedAt, run.FinishedAt)
		run.Detail = lastFailureDetail(source, status.Log, run.StartedAt, run.FinishedAt)
	}
	if run.Target == TargetAll {
		run.StartedAt, run.FinishedAt = providerBounds(run.StartedAt, status)
	}
	run.StartedAt = run.StartedAt.UTC()
	if run.FinishedAt != nil {
		finished := run.FinishedAt.UTC()
		run.FinishedAt = &finished
	}
	return source, run, nil
}

// providerBounds locates one provider inside a run of all of them. Older runs
// only tell when its programme was read, and never when it ended.
func providerBounds(runStartedAt time.Time, status ProviderStatus) (time.Time, *time.Time) {
	switch {
	case status.StartedAt != nil:
		return *status.StartedAt, status.FinishedAt
	case status.Outcome != nil && !status.Outcome.Sync.GeneratedAt.IsZero():
		return status.Outcome.Sync.GeneratedAt, nil
	default:
		return runStartedAt, nil
	}
}

// missingCinemas lists the cinemas absent from the last programme of their
// source although an earlier one had them. Where cinemas are configured one by
// one, those removed or disabled by the administrator are expected to be absent.
func (s *PostgresRunStore) missingCinemas(ctx context.Context) (map[Target][]MissingCinema, error) {
	rows, err := s.pool.Query(ctx, `SELECT t.provider,t.name,t.city,t.last_observed_at
		FROM screening_history_providers p
		JOIN screening_history_theaters t ON t.provider=p.provider AND t.last_observed_at<p.last_publication_at
			AND t.last_observed_at>=p.last_publication_at-$1::interval
		WHERE NOT EXISTS (SELECT 1 FROM sync_sources s WHERE s.provider=t.provider)
			OR EXISTS (SELECT 1 FROM sync_sources s WHERE s.provider=t.provider AND s.source_key=t.provider_id AND s.enabled)
		ORDER BY t.last_observed_at DESC,t.name,t.id`, referenceDistance+2*referenceTolerance)
	if err != nil {
		return nil, errors.New("read missing cinemas failed")
	}
	defer rows.Close()
	missing := make(map[Target][]MissingCinema)
	for rows.Next() {
		var source Target
		var cinema MissingCinema
		if err := rows.Scan(&source, &cinema.Name, &cinema.City, &cinema.LastSeenAt); err != nil {
			return nil, errors.New("read missing cinemas failed")
		}
		cinema.LastSeenAt = cinema.LastSeenAt.UTC()
		missing[source] = append(missing[source], cinema)
	}
	if rows.Err() != nil {
		return nil, errors.New("read missing cinemas failed")
	}
	return missing, nil
}
