package syncschedule

import (
	"context"
	"errors"
	"testing"
	"time"
)

func queueTargets(entries []QueueEntry) []Target {
	targets := make([]Target, len(entries))
	for i, entry := range entries {
		targets[i] = entry.Target
	}
	return targets
}

func assertQueue(t *testing.T, service *Service, want ...Target) {
	t.Helper()
	got := queueTargets(service.Queue())
	if len(got) != len(want) {
		t.Fatalf("queue=%v want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("queue=%v want=%v", got, want)
		}
	}
}

// newQueueService never starts the dispatcher: tests drive it step by step.
func newQueueService(t *testing.T, starter Starter, now *time.Time) *Service {
	t.Helper()
	service := newTestService(t, newMemoryScheduleStore(), starter, newTestScheduler())
	service.deps.now = func() time.Time { return *now }
	service.ctx = context.Background()
	service.started = true
	return service
}

func TestEnqueueManualAddsEachWaitingTargetOnce(t *testing.T) {
	now := time.Date(2026, 12, 22, 11, 21, 0, 0, time.UTC)
	service := newQueueService(t, &testStarter{available: []Target{TargetUGC, TargetPathe, TargetMetadataRefresh}}, &now)
	scheduledFor := now.Add(-time.Minute)
	service.enqueueLocked(queueItem{key: occurrenceKey{scheduleID: 3, target: TargetPathe, revision: 1, scheduledFor: scheduledFor}, enqueuedAt: now, readyAt: now})
	for _, target := range []Target{TargetUGC, TargetPathe, TargetUGC, TargetAll, TargetAll} {
		if err := service.EnqueueManual(target); err != nil {
			t.Fatalf("enqueue %s: %v", target, err)
		}
	}
	assertQueue(t, service, TargetPathe, TargetUGC, TargetAll)
	entries := service.Queue()
	if entries[0].Trigger != QueueScheduled || entries[0].ScheduledFor == nil || !entries[0].ScheduledFor.Equal(scheduledFor) {
		t.Fatalf("scheduled entry=%+v", entries[0])
	}
	if entries[1].Trigger != QueueManual || entries[1].ScheduledFor != nil || !entries[1].EnqueuedAt.Equal(now) {
		t.Fatalf("manual entry=%+v", entries[1])
	}
	for _, target := range []Target{TargetCGR, TargetMetadataRefresh, "bad"} {
		if err := service.EnqueueManual(target); !errors.Is(err, ErrTargetUnavailable) {
			t.Fatalf("enqueue %s=%v", target, err)
		}
	}
	service.closed = true
	if err := service.EnqueueManual(TargetUGC); err == nil {
		t.Fatal("closed service accepted a launch")
	}
}

func TestQueueLeavesOutRetriesUntilDue(t *testing.T) {
	now := time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
	service := newQueueService(t, &testStarter{available: []Target{TargetUGC}}, &now)
	service.retryOrFinish(queueItem{key: occurrenceKey{scheduleID: 1, target: TargetUGC, revision: 1, scheduledFor: now}, enqueuedAt: now})
	assertQueue(t, service)
	if retries := service.Retries(); len(retries) != 1 || retries[0] != (RetryEntry{Target: TargetUGC, Attempt: 1, At: now.Add(RetryDelay)}) {
		t.Fatalf("retries=%+v", retries)
	}
	// The retry comes later: launching the source now is a different run.
	if err := service.EnqueueManual(TargetUGC); err != nil {
		t.Fatal(err)
	}
	assertQueue(t, service, TargetUGC)
	now = now.Add(RetryDelay)
	assertQueue(t, service, TargetUGC, TargetUGC)
	if retries := service.Retries(); len(retries) != 0 {
		t.Fatalf("due retries=%+v", retries)
	}
}

func TestContentionKeepsQueueOrder(t *testing.T) {
	now := time.Date(2026, 12, 22, 11, 21, 0, 0, time.UTC)
	starter := &testStarter{available: []Target{TargetUGC, TargetPathe, TargetMK2}, calls: make(chan Occurrence, 8), err: ErrInProgress}
	service := newQueueService(t, starter, &now)
	for _, target := range []Target{TargetUGC, TargetPathe} {
		if err := service.EnqueueManual(target); err != nil {
			t.Fatal(err)
		}
	}
	item, _, ok := service.nextReady()
	if !ok || item.key.target != TargetUGC {
		t.Fatalf("first item=%+v ok=%t", item, ok)
	}
	// The item being offered to the starter is still waiting.
	assertQueue(t, service, TargetUGC, TargetPathe)
	if err := service.EnqueueManual(TargetUGC); err != nil {
		t.Fatal(err)
	}
	service.dispatchItem(context.Background(), item)
	assertQueue(t, service, TargetUGC, TargetPathe)

	// Nothing overtakes the postponed launch, not even a new one.
	now = now.Add(contentionDelay / 2)
	if err := service.EnqueueManual(TargetMK2); err != nil {
		t.Fatal(err)
	}
	if item, readyAt, ok := service.nextReady(); ok || !readyAt.Equal(now.Add(contentionDelay/2)) {
		t.Fatalf("item=%+v readyAt=%v ok=%t", item, readyAt, ok)
	}
	now = now.Add(contentionDelay / 2)
	starter.err = nil
	for _, want := range []Target{TargetUGC, TargetPathe, TargetMK2} {
		item, _, ok := service.nextReady()
		if !ok || item.key.target != want {
			t.Fatalf("item=%+v ok=%t want=%s", item, ok, want)
		}
		service.dispatchItem(context.Background(), item)
	}
	assertQueue(t, service)
}

func TestManualLaunchIsNotRetriedAfterFailedRun(t *testing.T) {
	now := time.Date(2026, 12, 22, 11, 21, 0, 0, time.UTC)
	starter := &testStarter{available: []Target{TargetUGC}, calls: make(chan Occurrence, 4), result: Completion{FinalizationError: errors.New("failed")}}
	service := newQueueService(t, starter, &now)
	run := func() {
		t.Helper()
		if err := service.EnqueueManual(TargetUGC); err != nil {
			t.Fatal(err)
		}
		item, _, ok := service.nextReady()
		if !ok || !service.dispatchItem(context.Background(), item) {
			t.Fatalf("dispatch item=%+v ok=%t", item, ok)
		}
	}
	run()
	if len(service.queue) != 0 || service.starting != nil {
		t.Fatalf("queue=%+v starting=%+v", service.queue, service.starting)
	}
	// A launch that never became a run would otherwise vanish without trace.
	starter.err = errors.New("database unavailable")
	run()
	if len(service.queue) != 1 || !service.queue[0].manual || !service.queue[0].readyAt.Equal(now.Add(RetryDelay)) {
		t.Fatalf("queue=%+v", service.queue)
	}
}

func TestRunningServiceDispatchesQueuedManualLaunch(t *testing.T) {
	starter := &testStarter{available: []Target{TargetUGC}, calls: make(chan Occurrence, 4)}
	service := newTestService(t, newMemoryScheduleStore(), starter, newTestScheduler())
	defer service.Close()
	if err := service.EnqueueManual(TargetUGC); err == nil {
		t.Fatal("service accepted a launch before Start")
	}
	if err := service.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := service.EnqueueManual(TargetUGC); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-starter.calls:
		if call.Target != TargetUGC || call.ScheduleID != 0 {
			t.Fatalf("call=%+v", call)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued launch not dispatched")
	}
}
