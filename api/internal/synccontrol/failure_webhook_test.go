package synccontrol

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeFinalFailures struct {
	failures []FinalFailure
	err      error
	since    time.Time
}

func (f *fakeFinalFailures) FinalFailures(_ context.Context, since time.Time) ([]FinalFailure, error) {
	f.since = since
	return f.failures, f.err
}

func TestFailureWebhookSignsAndDeliversEachRunOnce(t *testing.T) {
	const secret = "synthetic-webhook-secret"
	now := time.Date(2026, 12, 22, 3, 40, 0, 0, time.UTC)
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte("1797910800."))
		mac.Write(body)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Webhook-Timestamp") != "1797910800" || r.Header.Get("X-Webhook-Signature-V2") != hex.EncodeToString(mac.Sum(nil)) {
			t.Errorf("method=%s headers=%v", r.Method, r.Header)
		}
		bodies = append(bodies, string(body))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	source := &fakeFinalFailures{failures: []FinalFailure{{
		RunID: 1807, Provider: TargetCGR, ErrorCode: FailureProviderSync,
		ScheduledFor: now.Add(-40 * time.Minute), StartedAt: now.Add(-time.Minute), FinishedAt: now,
	}}}
	webhook := NewFailureWebhook(server.URL, secret, source, slog.New(slog.DiscardHandler))
	webhook.now = func() time.Time { return now }

	for poll := range 2 {
		if !webhook.deliverPending(context.Background()) {
			t.Fatalf("poll %d failed", poll)
		}
	}
	want := `{"event_type":"sync.final_failure","run_id":"1807","provider":"cgr","error_code":"provider_sync_failed","attempts":3,"scheduled_for":"2026-12-22T03:00:00Z","started_at":"2026-12-22T03:39:00Z","finished_at":"2026-12-22T03:40:00Z"}`
	if len(bodies) != 1 || bodies[0] != want {
		t.Fatalf("bodies=%v", bodies)
	}
	if !source.since.Equal(now.Add(-failureWebhookWindow)) {
		t.Fatalf("since=%s", source.since)
	}
}

func TestFailureWebhookRetriesOnlyRejectedRunsWithoutLeaking(t *testing.T) {
	reject := true
	calls := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		run := "1"
		if strings.Contains(string(body), `"run_id":"2"`) {
			run = "2"
		}
		calls[run]++
		if run == "1" && reject {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		}
	}))
	defer server.Close()
	var logs bytes.Buffer
	source := &fakeFinalFailures{failures: []FinalFailure{{RunID: 1, Provider: TargetUGC}, {RunID: 2, Provider: TargetVeo}}}
	webhook := NewFailureWebhook(server.URL+"/private-path", "synthetic-secret", source, slog.New(slog.NewJSONHandler(&logs, nil)))

	if webhook.deliverPending(context.Background()) {
		t.Fatal("redirect accepted as a delivery")
	}
	reject = false
	if !webhook.deliverPending(context.Background()) {
		t.Fatal("retry failed")
	}
	if calls["1"] != 2 || calls["2"] != 1 {
		t.Fatalf("calls=%v", calls)
	}
	server.Close()
	webhook.delivered = map[int64]struct{}{}
	if webhook.deliverPending(context.Background()) {
		t.Fatal("unreachable receiver accepted")
	}
	source.err = errors.New("synthetic database detail")
	if webhook.deliverPending(context.Background()) {
		t.Fatal("source error accepted")
	}
	output := logs.String()
	for _, want := range []string{"http_status_307", "transport_error", "database_error"} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %s in %s", want, output)
		}
	}
	for _, private := range []string{"private-path", "synthetic", server.URL} {
		if strings.Contains(output, private) {
			t.Errorf("logs contain %q", private)
		}
	}
}

func TestFailureWebhookRunStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		NewFailureWebhook("http://127.0.0.1:1", "secret", &fakeFinalFailures{}, slog.New(slog.DiscardHandler)).Run(ctx)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("webhook worker did not stop")
	}
}
