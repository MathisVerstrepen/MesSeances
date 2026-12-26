package synccontrol

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"messeances/api/internal/schedule"
)

// maxConnectorFailures bounds the failures listed since the last success.
const maxConnectorFailures = 10

// ConnectorHistory summarizes the finished runs of one connector.
type ConnectorHistory struct {
	// LastRunAt is nil for a connector that never ran, or whose runs are older
	// than the retention period.
	LastRunAt     *time.Time
	LastSuccessAt *time.Time
	// MedianDuration covers the successful runs of this connector alone since
	// the requested date.
	MedianDuration *time.Duration
	// Failures lists the failed runs since the last success, newest first.
	// It is empty when the last run succeeded.
	Failures []ConnectorFailure
}

// ConnectorFailure is one failed run, read from its sanitized journal.
type ConnectorFailure struct {
	StartedAt time.Time
	ErrorCode FailureCode
	// SourceKey names the cinema that made the connector fail, if any.
	SourceKey  string
	Operation  string
	Category   string
	HTTPStatus int
	Detail     string
}

// ConnectorHistories reads the finished runs of the given connectors, alone or
// within a run of every provider. Runs that skipped a connector do not count.
func (s *PostgresRunStore) ConnectorHistories(ctx context.Context, targets []Target, since time.Time) (map[Target]ConnectorHistory, error) {
	names := make([]string, len(targets))
	for i, target := range targets {
		names[i] = string(target)
	}
	rows, err := s.pool.Query(ctx, `SELECT c.target,r.target=c.target,r.started_at,r.finished_at,
			CASE WHEN r.providers->c.target->>'state'='failed' THEN r.providers->c.target END
		FROM unnest($1::text[]) AS c(target)
		JOIN sync_runs r ON r.target IN (c.target,'all') AND r.state<>'running'
			AND r.providers->c.target->>'state' IN ('succeeded','failed')
		ORDER BY c.target,r.started_at DESC,r.id DESC`, names)
	if err != nil {
		return nil, errors.New("read connector runs failed")
	}
	defer rows.Close()
	histories := make(map[Target]ConnectorHistory, len(targets))
	durations := make(map[Target][]time.Duration, len(targets))
	for rows.Next() {
		var target Target
		var alone bool
		var startedAt, finishedAt time.Time
		var failed []byte
		if err := rows.Scan(&target, &alone, &startedAt, &finishedAt, &failed); err != nil {
			return nil, errors.New("read connector runs failed")
		}
		startedAt = startedAt.UTC()
		history := histories[target]
		if history.LastRunAt == nil {
			history.LastRunAt = &startedAt
		}
		switch {
		case failed == nil:
			if history.LastSuccessAt == nil {
				history.LastSuccessAt = &startedAt
			}
			if alone && !startedAt.Before(since) {
				durations[target] = append(durations[target], finishedAt.Sub(startedAt))
			}
		case history.LastSuccessAt == nil && len(history.Failures) < maxConnectorFailures:
			failure, err := connectorFailure(target, failed, startedAt, finishedAt)
			if err != nil {
				return nil, err
			}
			history.Failures = append(history.Failures, failure)
		}
		histories[target] = history
	}
	if rows.Err() != nil {
		return nil, errors.New("read connector runs failed")
	}
	for target, values := range durations {
		history := histories[target]
		history.MedianDuration = medianDuration(values)
		histories[target] = history
	}
	return histories, nil
}

func connectorFailure(target Target, encoded []byte, startedAt, finishedAt time.Time) (ConnectorFailure, error) {
	var status ProviderStatus
	if err := json.Unmarshal(encoded, &status); err != nil {
		return ConnectorFailure{}, errors.New("decode connector run failed")
	}
	failure := ConnectorFailure{StartedAt: startedAt, ErrorCode: status.ErrorCode, SourceKey: status.FailedSource}
	for _, line := range slices.Backward(normalizeProviderLog(target, status.Log, startedAt, &finishedAt)) {
		if parsed, ok := parseLogLine(line, target, startedAt, &finishedAt); ok && parsed.event == eventProviderFailed {
			failure.Operation, failure.Category = string(parsed.record.Operation), string(parsed.record.Category)
			failure.HTTPStatus, failure.Detail = parsed.record.HTTPStatus, parsed.detail
			break
		}
	}
	return failure, nil
}

func medianDuration(values []time.Duration) *time.Duration {
	slices.Sort(values)
	middle := len(values) / 2
	median := values[middle]
	if len(values)%2 == 0 {
		median = (values[middle-1] + median) / 2
	}
	return &median
}

// failedSource names the cinema a failure is about. An interruption or a
// request no proxy could send says nothing about the cinema it happened on.
func failedSource(provider Target, stage FailureStage, err error) string {
	var source *schedule.SourceError
	if !errors.As(err, &source) {
		return ""
	}
	switch failureDetails(provider, stage, err, SyncOutcome{}).Category {
	case categoryCanceled, categoryTransportUnavailable:
		return ""
	}
	var request interface{ ProxyRefused() bool }
	if errors.As(err, &request) && request.ProxyRefused() {
		return ""
	}
	return source.Key
}
