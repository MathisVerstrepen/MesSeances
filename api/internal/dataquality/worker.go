package dataquality

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"messeances/api/internal/webhook"
)

const (
	pollInterval      = time.Minute
	evaluationTimeout = time.Minute
	// Publications come in waves of almost two hours, a few minutes apart: one
	// evaluation after each wave is enough.
	quietPeriod = 20 * time.Minute
	// maximumDelay bounds the wait during uninterrupted publications, and
	// maximumAge the age of the alerts without any: time passes too.
	maximumDelay = 3 * time.Hour
	maximumAge   = 6 * time.Hour
	// retryDelay doubles up to maximumRetryDelay.
	retryDelay        = 2 * time.Minute
	maximumRetryDelay = time.Hour

	// notificationEvent is the event_type receivers filter on.
	notificationEvent = "data_quality.new_alerts"
	// maximumMessage leaves room under the 2,000 characters of Discord.
	maximumMessage = 1700
)

// Worker evaluates the published programme in the background and sends the new
// alerts to the webhook, when there is one.
type Worker struct {
	Store   *Store
	Webhook *webhook.Poster
	// PageURL is the address of the admin page, at the end of each message.
	PageURL string
	Logger  *slog.Logger
}

// due tells whether the alerts must be evaluated again.
func due(p progress, now time.Time) bool {
	if p.version == 0 {
		return false
	}
	if p.evaluatedAt == nil {
		return true
	}
	age := now.Sub(*p.evaluatedAt)
	if p.version == p.evaluatedVersion {
		return age >= maximumAge
	}
	return age >= maximumDelay || p.publishedAt == nil || now.Sub(*p.publishedAt) >= quietPeriod
}

// retry spaces the attempts of a step that fails.
type retry struct {
	delay time.Duration
	next  time.Time
}

func (r *retry) ready(now time.Time) bool { return !now.Before(r.next) }

func (r *retry) record(succeeded bool, now time.Time) {
	if succeeded {
		*r = retry{}
		return
	}
	r.delay = min(max(2*r.delay, retryDelay), maximumRetryDelay)
	r.next = now.Add(r.delay)
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	var evaluation, delivery retry
	for {
		if now := time.Now(); evaluation.ready(now) {
			evaluation.record(w.evaluateWhenDue(ctx, now), now)
		}
		if now := time.Now(); w.Webhook != nil && delivery.ready(now) {
			delivery.record(w.deliver(ctx, now), now)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) evaluateWhenDue(ctx context.Context, now time.Time) bool {
	ctx, cancel := context.WithTimeout(ctx, evaluationTimeout)
	defer cancel()
	progress, err := w.Store.progress(ctx)
	if err == nil && !due(progress, now) {
		return true
	}
	var result Result
	if err == nil {
		result, err = w.Store.Evaluate(ctx, now)
	}
	if err != nil {
		w.failed(ctx, "data_quality_evaluation_failed", "database_error")
		return false
	}
	if result.Evaluated {
		w.Logger.Info("data_quality_evaluated", "component", "data_quality", "schedule_version", result.Version, "cinemas", result.Cinemas,
			"open", result.Open, "opened", result.Opened, "closed", result.Closed, "undetermined", result.Undetermined, "duration_ms", time.Since(now).Milliseconds())
	}
	return true
}

func (w *Worker) failed(ctx context.Context, event, code string) {
	// The process stops: nothing failed.
	if ctx.Err() == context.Canceled {
		return
	}
	w.Logger.Error(event, "component", "data_quality", "error_code", code)
}

type notificationPayload struct {
	EventType string `json:"event_type"`
	// ID changes with each message, for receivers that ignore repeated ones.
	ID      string `json:"id"`
	Message string `json:"message"`
	Count   int    `json:"count"`
}

// deliver sends every new alert in one message. An accepted message that could
// not be recorded is sent again.
func (w *Worker) deliver(ctx context.Context, now time.Time) bool {
	ctx, cancel := context.WithTimeout(ctx, evaluationTimeout)
	defer cancel()
	alerts, err := w.Store.pendingNotifications(ctx, now)
	if err != nil {
		w.failed(ctx, "data_quality_notification_failed", "database_error")
		return false
	}
	if len(alerts) == 0 {
		return true
	}
	code := w.Webhook.Post(ctx, notificationPayload{
		EventType: notificationEvent, ID: strconv.FormatInt(now.UnixNano(), 10), Message: notificationMessage(alerts, w.PageURL), Count: len(alerts),
	})
	if code == "" && w.Store.markNotified(ctx, alerts, now) != nil {
		code = "database_error"
	}
	if code != "" {
		w.failed(ctx, "data_quality_notification_failed", code)
		return false
	}
	w.Logger.Info("data_quality_notification_delivered", "component", "data_quality", "alerts", len(alerts))
	return true
}

// plainText keeps names of cinemas and films from mentioning or formatting
// anything in Discord.
var plainText = strings.NewReplacer("@", "@\u200b", "*", "\\*", "_", "\\_", "~", "\\~", "`", "'", "|", "\\|", "\n", " ")

// notificationMessage groups the alerts by check, and says how many are left out
// when they do not all fit.
func notificationMessage(alerts []Alert, pageURL string) string {
	header := fmt.Sprintf("**Qualité des données** : %s\n", plural(len(alerts), "nouvelle alerte", "nouvelles alertes"))
	footer := "\n<" + pageURL + ">"
	budget := maximumMessage - utf8.RuneCountInString(header+footer)
	var body strings.Builder
	title := ""
	for i, alert := range alerts {
		line := ""
		if check := checks[rank(alert.Check)]; check.Title != title {
			title = check.Title
			line = "\n**" + title + "**\n"
		}
		name := alert.Name
		if alert.City != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(alert.City)) {
			name += " (" + alert.City + ")"
		}
		line += "- " + plainText.Replace(name+" : "+alert.Message) + "\n"
		if budget -= utf8.RuneCountInString(line); budget < 0 {
			fmt.Fprintf(&body, "\nEt %s.\n", plural(len(alerts)-i, "autre", "autres"))
			break
		}
		body.WriteString(line)
	}
	return header + body.String() + footer
}
