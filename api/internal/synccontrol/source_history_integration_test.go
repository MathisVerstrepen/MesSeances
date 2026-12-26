package synccontrol

import (
	"context"
	"testing"
	"time"
)

func TestConnectorHistoriesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store := NewPostgresRunStore(newRunStorePool(t, ctx))
	day := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)

	record := func(target Target, startedAt time.Time, duration time.Duration, providers map[string]ProviderStatus) {
		t.Helper()
		created, err := store.Create(ctx, Status{Target: target, State: StateRunning, Trigger: TriggerManual, StartedAt: startedAt, From: "2026-12-24", Through: "2026-12-31", Providers: map[string]ProviderStatus{}})
		if err != nil {
			t.Fatal(err)
		}
		finished := startedAt.Add(duration)
		created.State, created.FinishedAt, created.Providers = StateSucceeded, &finished, providers
		if err := store.Update(ctx, created); err != nil {
			t.Fatal(err)
		}
	}
	only := func(target Target, status ProviderStatus) map[string]ProviderStatus {
		return map[string]ProviderStatus{string(target): status}
	}
	failed := func(at time.Time, source string) ProviderStatus {
		return ProviderStatus{State: ProviderFailed, ErrorCode: FailureProviderSync, FailedSource: source, Log: []string{
			failureLog(at, TargetUGC, StageProviderFetch, logFailure{Operation: operationCinemas, Category: categoryHTTPStatus, HTTPStatus: 404}),
		}}
	}
	succeeded := ProviderStatus{State: ProviderSucceeded}

	record(TargetUGC, day.AddDate(0, 0, -20), 9*time.Minute, only(TargetUGC, succeeded))
	record(TargetUGC, day.AddDate(0, 0, -4), time.Minute, only(TargetUGC, failed(day.AddDate(0, 0, -4), "OLD01")))
	record(TargetUGC, day.AddDate(0, 0, -3), 2*time.Minute, only(TargetUGC, succeeded))
	record(TargetUGC, day.AddDate(0, 0, -2), 4*time.Minute, only(TargetUGC, succeeded))
	// A run of every provider counts, but not for the duration of one connector.
	record(TargetAll, day.AddDate(0, 0, -1), time.Hour, map[string]ProviderStatus{string(TargetUGC): succeeded, string(TargetKinepolis): succeeded, string(TargetPathe): {State: ProviderSkipped}})
	record(TargetUGC, day, time.Minute, only(TargetUGC, failed(day, "P3757")))
	record(TargetUGC, day.Add(15*time.Minute), time.Minute, only(TargetUGC, failed(day.Add(15*time.Minute), "P3757")))

	histories, err := store.ConnectorHistories(ctx, []Target{TargetUGC, TargetKinepolis, TargetPathe}, day.AddDate(0, 0, -14))
	if err != nil {
		t.Fatal(err)
	}
	ugc := histories[TargetUGC]
	if ugc.LastRunAt == nil || !ugc.LastRunAt.Equal(day.Add(15*time.Minute)) || ugc.LastSuccessAt == nil || !ugc.LastSuccessAt.Equal(day.AddDate(0, 0, -1)) || ugc.MedianDuration == nil || *ugc.MedianDuration != 3*time.Minute {
		t.Fatalf("ugc=%+v", ugc)
	}
	if len(ugc.Failures) != 2 || !ugc.Failures[0].StartedAt.Equal(day.Add(15*time.Minute)) || !ugc.Failures[1].StartedAt.Equal(day) {
		t.Fatalf("failures=%+v", ugc.Failures)
	}
	if last := ugc.Failures[0]; last.SourceKey != "P3757" || last.ErrorCode != FailureProviderSync || last.Operation != "cinemas" || last.Category != "http_status" || last.HTTPStatus != 404 {
		t.Fatalf("last failure=%+v", last)
	}
	if kinepolis := histories[TargetKinepolis]; kinepolis.LastSuccessAt == nil || kinepolis.MedianDuration != nil || len(kinepolis.Failures) != 0 {
		t.Fatalf("kinepolis=%+v", kinepolis)
	}
	if _, found := histories[TargetPathe]; found {
		t.Fatal("a skipped connector has a history")
	}
}
