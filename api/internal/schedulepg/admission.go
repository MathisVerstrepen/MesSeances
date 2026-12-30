package schedulepg

import (
	"context"
	"time"

	"messeances/api/internal/schedule"
)

// admission bounds how many reads run at once. A read that finds no free slot
// waits up to `wait` for one, in arrival order, without a database connection.
type admission struct {
	slots chan struct{}
	wait  time.Duration
}

func newAdmission(limit int, wait time.Duration) admission {
	return admission{slots: make(chan struct{}, limit), wait: wait}
}

// enter takes a slot, that the caller must give back with leave. It returns
// schedule.ErrHistoryBusy when none frees up in time.
func (a admission) enter(ctx context.Context) error {
	select {
	case a.slots <- struct{}{}:
		return nil
	default:
	}
	if a.wait <= 0 {
		return schedule.ErrHistoryBusy
	}
	timer := time.NewTimer(a.wait)
	defer timer.Stop()
	select {
	case a.slots <- struct{}{}:
		return nil
	case <-timer.C:
		return schedule.ErrHistoryBusy
	case <-ctx.Done():
		return historyReadError(ctx.Err())
	}
}

func (a admission) leave() { <-a.slots }
