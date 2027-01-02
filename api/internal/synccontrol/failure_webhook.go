package synccontrol

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"messeances/api/internal/webhook"
)

const (
	// lastScheduledAttempt is the zero-based index of the attempt after which
	// syncschedule gives up on an occurrence.
	lastScheduledAttempt = 2

	failureWebhookEvent       = "sync.final_failure"
	failureWebhookInterval    = time.Minute
	failureWebhookMaxInterval = 15 * time.Minute
	failureWebhookWindow      = 12 * time.Hour
	failureWebhookReadTimeout = 10 * time.Second
)

// FinalFailure is a scheduled provider run whose last attempt failed.
type FinalFailure struct {
	RunID        int64
	Provider     Target
	ErrorCode    FailureCode
	ScheduledFor time.Time
	StartedAt    time.Time
	FinishedAt   time.Time
}

// FinalFailures lists the scheduled runs whose last attempt failed after since,
// oldest first. It leaves out runs interrupted by an API shutdown and providers
// that a later run already synchronized.
func (s *PostgresRunStore) FinalFailures(ctx context.Context, since time.Time) ([]FinalFailure, error) {
	rows, err := s.pool.Query(ctx, `SELECT failed.id,failed.target,COALESCE(failed.providers->failed.target->>'error_code',''),
			failed.scheduled_for,failed.started_at,failed.finished_at
		FROM sync_runs failed
		WHERE failed.trigger_source='scheduled' AND failed.state='failed'
			AND failed.schedule_attempt=$1 AND failed.finished_at>$2
			AND COALESCE(failed.providers->failed.target->>'error_code','')<>$3
			AND NOT EXISTS (
				SELECT 1 FROM sync_runs later
				WHERE later.id>failed.id AND later.providers->failed.target->>'state'=$4
			)
		ORDER BY failed.id`, lastScheduledAttempt, since.UTC(), FailureCanceled, ProviderSucceeded)
	if err != nil {
		return nil, fmt.Errorf("list final sync failures failed")
	}
	defer rows.Close()
	var failures []FinalFailure
	for rows.Next() {
		var failure FinalFailure
		if err := rows.Scan(&failure.RunID, &failure.Provider, &failure.ErrorCode, &failure.ScheduledFor, &failure.StartedAt, &failure.FinishedAt); err != nil {
			return nil, fmt.Errorf("read final sync failure failed")
		}
		failures = append(failures, failure)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("list final sync failures failed")
	}
	return failures, nil
}

type finalFailureSource interface {
	FinalFailures(context.Context, time.Time) ([]FinalFailure, error)
}

// FailureWebhook posts one signed event per final sync failure. Delivery is at
// least once: deliveries are remembered in memory only, so an API restart can
// repeat a recent event and receivers must deduplicate on run_id.
type FailureWebhook struct {
	poster    *webhook.Poster
	source    finalFailureSource
	logger    *slog.Logger
	now       func() time.Time
	delivered map[int64]struct{}
}

func NewFailureWebhook(url, secret string, source finalFailureSource, logger *slog.Logger) *FailureWebhook {
	return &FailureWebhook{
		poster: webhook.NewPoster(url, secret), source: source, logger: logger, now: time.Now,
		delivered: make(map[int64]struct{}),
	}
}

// Run delivers pending events until ctx ends, slowing down while they fail.
func (w *FailureWebhook) Run(ctx context.Context) {
	delay := failureWebhookInterval
	for {
		if w.deliverPending(ctx) {
			delay = failureWebhookInterval
		} else {
			delay = min(2*delay, failureWebhookMaxInterval)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// deliverPending reports whether every pending event was accepted.
func (w *FailureWebhook) deliverPending(ctx context.Context) bool {
	readCtx, cancel := context.WithTimeout(ctx, failureWebhookReadTimeout)
	failures, err := w.source.FinalFailures(readCtx, w.now().Add(-failureWebhookWindow))
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Error("sync_failure_webhook_failed", "component", "sync", "error_code", "database_error")
		}
		return false
	}
	// Keep only listed runs, so the set stays as small as the window.
	delivered := make(map[int64]struct{}, len(failures))
	complete := true
	for _, failure := range failures {
		if _, done := w.delivered[failure.RunID]; !done {
			if code := w.post(ctx, failure); code != "" {
				if ctx.Err() == nil {
					w.logger.Error("sync_failure_webhook_failed", "component", "sync", "provider", failure.Provider, "run_id", failure.RunID, "error_code", code)
				}
				complete = false
				continue
			}
			w.logger.Info("sync_failure_webhook_delivered", "component", "sync", "provider", failure.Provider, "run_id", failure.RunID)
		}
		delivered[failure.RunID] = struct{}{}
	}
	w.delivered = delivered
	return complete
}

type failureWebhookPayload struct {
	EventType    string      `json:"event_type"`
	RunID        string      `json:"run_id"`
	Provider     Target      `json:"provider"`
	ErrorCode    FailureCode `json:"error_code"`
	Attempts     int         `json:"attempts"`
	ScheduledFor time.Time   `json:"scheduled_for"`
	StartedAt    time.Time   `json:"started_at"`
	FinishedAt   time.Time   `json:"finished_at"`
}

// post returns an empty code once the receiver accepted the event. The payload
// carries no provider text: receivers read the run's log from the admin API.
func (w *FailureWebhook) post(ctx context.Context, failure FinalFailure) string {
	w.poster.Now = w.now
	return w.poster.Post(ctx, failureWebhookPayload{
		EventType: failureWebhookEvent, RunID: strconv.FormatInt(failure.RunID, 10),
		Provider: failure.Provider, ErrorCode: failure.ErrorCode, Attempts: lastScheduledAttempt + 1,
		ScheduledFor: failure.ScheduledFor.UTC(), StartedAt: failure.StartedAt.UTC(), FinishedAt: failure.FinishedAt.UTC(),
	})
}
