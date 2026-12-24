package synccontrol

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestScheduleHistoriesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store := NewPostgresRunStore(newRunStorePool(t, ctx))
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

	record := func(occurrence *Occurrence, target Target, startedAt time.Time, duration time.Duration, state ProviderState) {
		t.Helper()
		run := Status{Target: target, State: StateRunning, Trigger: TriggerManual, Occurrence: occurrence, StartedAt: startedAt, From: "2026-12-24", Through: "2026-12-31", Providers: map[string]ProviderStatus{string(target): {State: ProviderRunning}}}
		if occurrence != nil {
			run.Trigger = TriggerScheduled
		}
		created, err := store.Create(ctx, run)
		if err != nil {
			t.Fatal(err)
		}
		if state == ProviderRunning {
			return
		}
		finished := startedAt.Add(duration)
		created.State, created.FinishedAt = StateSucceeded, &finished
		status := ProviderStatus{State: state}
		if state == ProviderFailed {
			created.State = StateFailed
			status.ErrorCode = FailureProviderSync
			status.Log = []string{
				failureLog(finished, target, StageProviderFetch, logFailure{Operation: operationShowings, Category: categoryUnknown, Cause: errors.New("showtime language is unknown")}),
				"https://user:proxy-password@proxy.example/",
			}
		}
		created.Providers[string(target)] = status
		if err := store.Update(ctx, created); err != nil {
			t.Fatal(err)
		}
	}
	planned := func(scheduleID, revision int64, target Target, scheduledFor time.Time, attempt int) *Occurrence {
		return &Occurrence{ScheduleID: scheduleID, Provider: target, Revision: revision, ScheduledFor: scheduledFor, Attempt: attempt}
	}

	// Schedule 1: 16 daily runs of 1 to 16 minutes, edited halfway.
	for i := range 16 {
		revision := int64(1)
		if i < 8 {
			revision = 2
		}
		at := day.AddDate(0, 0, -i)
		record(planned(1, revision, TargetUGC, at, 0), TargetUGC, at.Add(3*time.Second), time.Duration(i+1)*time.Minute, ProviderSucceeded)
	}
	// A source without cinema is skipped at once and must not count as a duration.
	record(planned(1, 2, TargetUGC, day.Add(time.Hour), 0), TargetUGC, day.Add(time.Hour), time.Millisecond, ProviderSkipped)
	// Schedule 2, same source: three failed attempts.
	for attempt := range 3 {
		record(planned(2, 1, TargetUGC, day, attempt), TargetUGC, day.Add(time.Duration(attempt)*15*time.Minute), 7*time.Second, ProviderFailed)
	}
	// Schedule 3 is running. Manual runs and unknown schedules belong to nobody.
	record(planned(3, 1, TargetKinepolis, day, 0), TargetKinepolis, day.Add(time.Minute), 0, ProviderRunning)
	record(nil, TargetUGC, day.Add(2*time.Hour), time.Hour, ProviderSucceeded)
	record(planned(9, 1, TargetUGC, day.Add(3*time.Hour), 0), TargetUGC, day.Add(3*time.Hour), time.Hour, ProviderSucceeded)

	histories, err := store.ScheduleHistories(ctx, []int64{1, 2, 3, 4}, day.AddDate(0, 0, -13))
	if err != nil {
		t.Fatal(err)
	}
	if _, found := histories[9]; found || len(histories) != 3 {
		t.Fatalf("histories=%+v", histories)
	}
	first := histories[1]
	if len(first.Runs) != ScheduleHistoryRuns || first.Runs[0].Attempts[0].State != ProviderSkipped || !first.Runs[1].ScheduledFor.Equal(day) || !first.Runs[13].ScheduledFor.Equal(day.AddDate(0, 0, -12)) {
		t.Fatalf("recent runs=%+v", first.Runs)
	}
	// 14 days of durations: 1 to 14 minutes.
	if first.MedianDuration == nil || *first.MedianDuration != 7*time.Minute+30*time.Second || first.MaxDuration == nil || *first.MaxDuration != 14*time.Minute {
		t.Fatalf("durations median=%v max=%v", first.MedianDuration, first.MaxDuration)
	}
	failed := histories[2]
	if failed.MedianDuration != nil || failed.MaxDuration != nil || len(failed.Runs) != 1 || len(failed.Runs[0].Attempts) != 3 {
		t.Fatalf("failed history=%+v", failed)
	}
	last := failed.Runs[0].Attempts[2]
	if last.Attempt != 2 || last.State != ProviderFailed || last.ErrorCode != FailureProviderSync || last.ErrorDetail != "showtime language is unknown" {
		t.Fatalf("last attempt=%+v", last)
	}
	running := histories[3]
	if len(running.Runs) != 1 || running.Runs[0].Attempts[0].State != ProviderRunning || running.Runs[0].Attempts[0].FinishedAt != nil {
		t.Fatalf("running history=%+v", running)
	}

	none, err := store.ScheduleHistories(ctx, nil, day)
	if err != nil || len(none) != 0 {
		t.Fatalf("none=%+v err=%v", none, err)
	}
}
