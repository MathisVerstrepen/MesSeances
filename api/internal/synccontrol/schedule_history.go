package synccontrol

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// ScheduleHistoryRuns bounds the recent runs returned for one schedule.
const ScheduleHistoryRuns = 14

// ScheduleHistory summarizes the runs of one schedule. A run belongs to a
// schedule through sync_runs.schedule_id, which survives edits: every revision
// counts. Manual runs and runs of deleted schedules never do.
type ScheduleHistory struct {
	// MedianDuration and MaxDuration cover successful attempts scheduled since
	// the requested date. Both are nil without one.
	MedianDuration *time.Duration
	MaxDuration    *time.Duration
	// Runs lists the most recent occurrences, newest first.
	Runs []ScheduleRun
}

// ScheduleRun is one planned occurrence with its automatic retries.
type ScheduleRun struct {
	ScheduledFor time.Time
	Attempts     []ScheduleAttempt
}

// ScheduleAttempt is one execution of an occurrence.
type ScheduleAttempt struct {
	Attempt    int
	State      ProviderState
	StartedAt  time.Time
	FinishedAt *time.Time
	ErrorCode  FailureCode
	// ErrorDetail is the diagnostic of the sanitized provider journal.
	ErrorDetail string
}

// ScheduleHistories reads the history of the given schedules. Durations cover
// occurrences planned at or after since.
func (s *PostgresRunStore) ScheduleHistories(ctx context.Context, scheduleIDs []int64, since time.Time) (map[int64]ScheduleHistory, error) {
	histories := make(map[int64]ScheduleHistory, len(scheduleIDs))
	if len(scheduleIDs) == 0 {
		return histories, nil
	}
	if err := s.scheduleDurations(ctx, scheduleIDs, since, histories); err != nil {
		return nil, err
	}
	if err := s.scheduleRuns(ctx, scheduleIDs, histories); err != nil {
		return nil, err
	}
	return histories, nil
}

func (s *PostgresRunStore) scheduleDurations(ctx context.Context, scheduleIDs []int64, since time.Time, histories map[int64]ScheduleHistory) error {
	// A provider without enabled source succeeds without running: its state is
	// "skipped" and its duration would hide the real ones.
	rows, err := s.pool.Query(ctx, `SELECT schedule_id,
			percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM finished_at-started_at)::float8),
			max(extract(epoch FROM finished_at-started_at)::float8)
		FROM sync_runs
		WHERE trigger_source='scheduled' AND schedule_id=ANY($1) AND scheduled_for>=$2
			AND providers->target->>'state'='succeeded'
			AND finished_at IS NOT NULL
		GROUP BY schedule_id`, scheduleIDs, since.UTC())
	if err != nil {
		return errors.New("read schedule durations failed")
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var median, longest float64
		if err := rows.Scan(&id, &median, &longest); err != nil {
			return errors.New("read schedule durations failed")
		}
		history := histories[id]
		history.MedianDuration, history.MaxDuration = secondsDuration(median), secondsDuration(longest)
		histories[id] = history
	}
	if rows.Err() != nil {
		return errors.New("read schedule durations failed")
	}
	return nil
}

func (s *PostgresRunStore) scheduleRuns(ctx context.Context, scheduleIDs []int64, histories map[int64]ScheduleHistory) error {
	rows, err := s.pool.Query(ctx, `SELECT r.schedule_id,r.schedule_revision,r.scheduled_for,r.schedule_attempt,r.target,
			r.started_at,r.finished_at,r.providers->r.target
		FROM unnest($1::bigint[]) AS s(id)
		CROSS JOIN LATERAL (
			SELECT DISTINCT scheduled_for,schedule_revision FROM sync_runs
			WHERE trigger_source='scheduled' AND schedule_id=s.id
			ORDER BY scheduled_for DESC,schedule_revision DESC LIMIT $2
		) AS o
		JOIN sync_runs r ON r.trigger_source='scheduled' AND r.schedule_id=s.id
			AND r.schedule_revision=o.schedule_revision AND r.scheduled_for=o.scheduled_for
		ORDER BY r.schedule_id,r.scheduled_for DESC,r.schedule_revision DESC,r.schedule_attempt`, scheduleIDs, ScheduleHistoryRuns)
	if err != nil {
		return errors.New("read schedule runs failed")
	}
	defer rows.Close()
	var previousID, previousRevision int64
	for rows.Next() {
		var id, revision int64
		var target Target
		var scheduledFor time.Time
		var encoded []byte
		var attempt ScheduleAttempt
		if err := rows.Scan(&id, &revision, &scheduledFor, &attempt.Attempt, &target, &attempt.StartedAt, &attempt.FinishedAt, &encoded); err != nil {
			return errors.New("read schedule runs failed")
		}
		var status ProviderStatus
		if err := json.Unmarshal(encoded, &status); err != nil {
			return errors.New("decode schedule run failed")
		}
		attempt.State = status.State
		if status.State == ProviderFailed {
			attempt.ErrorCode = status.ErrorCode
			attempt.ErrorDetail = lastFailureDetail(target, status.Log, attempt.StartedAt, attempt.FinishedAt)
		}
		history := histories[id]
		last := len(history.Runs) - 1
		if last < 0 || id != previousID || revision != previousRevision || !history.Runs[last].ScheduledFor.Equal(scheduledFor) {
			history.Runs = append(history.Runs, ScheduleRun{ScheduledFor: scheduledFor.UTC()})
			last++
		}
		history.Runs[last].Attempts = append(history.Runs[last].Attempts, attempt)
		histories[id] = history
		previousID, previousRevision = id, revision
	}
	if rows.Err() != nil {
		return errors.New("read schedule runs failed")
	}
	return nil
}

// lastFailureDetail reads the journal through the same validation as the other
// admin outputs: a line it rejects never reaches a client.
func lastFailureDetail(provider Target, lines []string, startedAt time.Time, finishedAt *time.Time) string {
	for _, line := range slices.Backward(normalizeProviderLog(provider, lines, startedAt, finishedAt)) {
		if parsed, ok := parseLogLine(line, provider, startedAt, finishedAt); ok && parsed.detail != "" {
			return parsed.detail
		}
	}
	return ""
}

func secondsDuration(seconds float64) *time.Duration {
	duration := time.Duration(seconds * float64(time.Second))
	return &duration
}
