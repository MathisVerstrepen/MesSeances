package synccontrol

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/dbtest"
)

func TestFinalFailuresIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, dbtest.Config(t))
	if err != nil {
		t.Fatal("create integration pool failed")
	}
	t.Cleanup(pool.Close)
	store := NewPostgresRunStore(pool)
	base := time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC)
	schedule := int64(0)
	create := func(target Target, attempt int, finished time.Time, state JobState, providers map[string]ProviderStatus) string {
		t.Helper()
		status := Status{Target: target, State: state, StartedAt: finished.Add(-time.Minute), FinishedAt: &finished, From: "2026-12-22", Through: "2026-12-23", Providers: providers}
		if attempt >= 0 {
			schedule++
			status.Trigger = TriggerScheduled
			status.Occurrence = &Occurrence{ScheduleID: schedule, Provider: target, Revision: 1, ScheduledFor: base, Attempt: attempt}
		}
		created, err := store.Create(ctx, status)
		if err != nil {
			t.Fatal(err)
		}
		return created.ID
	}
	outcome := func(target Target, state ProviderState, code FailureCode) map[string]ProviderStatus {
		return map[string]ProviderStatus{string(target): {State: state, ErrorCode: code}}
	}
	failed := func(target Target) map[string]ProviderStatus {
		return outcome(target, ProviderFailed, FailureProviderSync)
	}

	create(TargetPathe, 2, base.Add(-time.Hour), StateFailed, failed(TargetPathe))                                // Outside the window.
	create(TargetUGC, 1, base.Add(time.Minute), StateFailed, failed(TargetUGC))                                   // Another attempt follows.
	create(TargetMK2, -1, base.Add(time.Minute), StateFailed, failed(TargetMK2))                                  // Manual run.
	create(TargetCGR, 2, base.Add(time.Minute), StateFailed, outcome(TargetCGR, ProviderFailed, FailureCanceled)) // API shutdown.
	create(TargetVeo, 2, base.Add(time.Minute), StateFailed, failed(TargetVeo))                                   // Fixed by the failed "all" run below.
	want := create(TargetMajestic, 2, base.Add(time.Minute), StateFailed, failed(TargetMajestic))
	create(TargetAll, -1, base.Add(2*time.Minute), StateFailed, map[string]ProviderStatus{
		string(TargetVeo):      {State: ProviderSucceeded},
		string(TargetMajestic): {State: ProviderFailed, ErrorCode: FailureProviderSync},
	})

	failures, err := store.FinalFailures(ctx, base)
	if err != nil || len(failures) != 1 {
		t.Fatalf("failures=%+v err=%v", failures, err)
	}
	got := failures[0]
	if strconv.FormatInt(got.RunID, 10) != want || got.Provider != TargetMajestic || got.ErrorCode != FailureProviderSync || !got.ScheduledFor.Equal(base) || !got.FinishedAt.Equal(base.Add(time.Minute)) || !got.StartedAt.Equal(base) {
		t.Fatalf("failure=%+v want run %s", got, want)
	}
}
