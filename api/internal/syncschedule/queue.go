package syncschedule

import (
	"errors"
	"slices"
	"time"

	"messeances/api/internal/schedule"
)

type QueueTrigger string

const (
	QueueManual    QueueTrigger = "manual"
	QueueScheduled QueueTrigger = "scheduled"
)

// QueueEntry is one launch waiting for the running sync to end.
type QueueEntry struct {
	Target  Target       `json:"target"`
	Trigger QueueTrigger `json:"trigger"`
	// ScheduledFor is only set for scheduled launches.
	ScheduledFor *time.Time `json:"scheduled_for,omitempty"`
	EnqueuedAt   time.Time  `json:"enqueued_at"`
}

// RetryEntry is one failed launch that starts again once its delay has passed.
type RetryEntry struct {
	Target Target `json:"target"`
	// Attempt counts from 0: the first retry is attempt 1.
	Attempt int       `json:"attempt"`
	At      time.Time `json:"at"`
}

// EnqueueManual adds a manual launch at the end of the queue. A target already
// waiting, whatever its trigger, keeps its place and is not added twice.
func (s *Service) EnqueueManual(target Target) error {
	if !runsProviders(target) || !s.manualTargetAvailable(target) {
		return ErrTargetUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started || s.closed || s.ctx.Err() != nil {
		return errors.New("sync schedule service not running")
	}
	now := s.deps.now()
	for _, item := range s.waitingLocked(now) {
		if item.key.target == target {
			return nil
		}
	}
	s.enqueueLocked(queueItem{key: occurrenceKey{target: target}, manual: true, enqueuedAt: now, readyAt: now})
	return nil
}

// Queue lists the waiting launches in execution order. An automatic retry only
// counts once its delay has passed.
func (s *Service) Queue() []QueueEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.waitingLocked(s.deps.now())
	entries := make([]QueueEntry, len(items))
	for i, item := range items {
		entries[i] = QueueEntry{Target: item.key.target, Trigger: QueueManual, EnqueuedAt: item.enqueuedAt.UTC()}
		if !item.manual {
			scheduledFor := item.key.scheduledFor.UTC()
			entries[i].Trigger, entries[i].ScheduledFor = QueueScheduled, &scheduledFor
		}
	}
	return entries
}

// Retries lists the automatic retries still waiting for their delay, soonest
// first.
func (s *Service) Retries() []RetryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	due := s.deps.now().Add(contentionDelay)
	entries := []RetryEntry{}
	for _, item := range s.queue {
		if item.readyAt.After(due) {
			entries = append(entries, RetryEntry{Target: item.key.target, Attempt: item.attempt, At: item.readyAt.UTC()})
		}
	}
	slices.SortStableFunc(entries, func(left, right RetryEntry) int { return left.At.Compare(right.At) })
	return entries
}

func (s *Service) waitingLocked(now time.Time) []queueItem {
	items := make([]queueItem, 0, len(s.queue)+1)
	if s.starting != nil {
		items = append(items, *s.starting)
	}
	for _, item := range s.queue {
		// A postponed item waits for the running sync, not for a retry delay.
		if !item.readyAt.After(now.Add(contentionDelay)) {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(left, right queueItem) int {
		if left.sequence < right.sequence {
			return -1
		}
		return 1
	})
	return items
}

func (s *Service) manualTargetAvailable(target Target) bool {
	if target != TargetAll {
		return s.targetAvailable(target)
	}
	return slices.ContainsFunc(ProviderTargets(), s.targetAvailable)
}

// runsProviders tells whether a target needs the single provider sync slot.
func runsProviders(target Target) bool {
	return target == TargetAll || schedule.IsSourceProvider(schedule.Provider(target))
}
