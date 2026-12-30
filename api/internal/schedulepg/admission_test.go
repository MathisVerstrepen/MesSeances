package schedulepg

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"messeances/api/internal/schedule"
)

func fullAdmission(t *testing.T, limit int, wait time.Duration) admission {
	t.Helper()
	a := newAdmission(limit, wait)
	for range limit {
		if err := a.enter(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func TestAdmissionWaitsForAFreeSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := fullAdmission(t, 2, 2*time.Second)
		start := time.Now()
		go func() {
			time.Sleep(time.Second)
			a.leave()
		}()
		if err := a.enter(t.Context()); err != nil || time.Since(start) != time.Second {
			t.Fatalf("err=%v after %s", err, time.Since(start))
		}
		if len(a.slots) != 2 {
			t.Fatalf("slots taken=%d", len(a.slots))
		}
	})
}

func TestAdmissionRefusesAfterTheWait(t *testing.T) {
	for _, wait := range []time.Duration{0, 2 * time.Second} {
		synctest.Test(t, func(t *testing.T) {
			a := fullAdmission(t, 2, wait)
			start := time.Now()
			if err := a.enter(t.Context()); !errors.Is(err, schedule.ErrHistoryBusy) || time.Since(start) != wait {
				t.Fatalf("err=%v after %s, want busy after %s", err, time.Since(start), wait)
			}
			if len(a.slots) != 2 {
				t.Fatalf("slots taken=%d", len(a.slots))
			}
		})
	}
}

func TestAdmissionStopsWaitingWithTheRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := fullAdmission(t, 1, 2*time.Second)
		canceled, cancel := context.WithCancel(t.Context())
		go func() {
			time.Sleep(time.Second)
			cancel()
		}()
		start := time.Now()
		if err := a.enter(canceled); !errors.Is(err, context.Canceled) || time.Since(start) != time.Second {
			t.Fatalf("err=%v after %s", err, time.Since(start))
		}
		expired, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		if err := a.enter(expired); !errors.Is(err, schedule.ErrHistoryQueryTimeout) {
			t.Fatalf("err=%v", err)
		}
	})
}
