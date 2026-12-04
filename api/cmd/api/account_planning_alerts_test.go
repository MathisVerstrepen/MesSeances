package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/accounts"
	"messeances/api/internal/schedule"
)

type planningAlertSweepFunc func(context.Context, accounts.PlanningListings) (accounts.PlanningAlertResult, error)

func (f planningAlertSweepFunc) SweepPlanningAlerts(ctx context.Context, listings accounts.PlanningListings) (accounts.PlanningAlertResult, error) {
	return f(ctx, listings)
}

func TestAccountPlanningAlertRuntimeSanitizesErrorsAndRunsSerially(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	calls := 0
	probe := planningAlertSweepFunc(func(_ context.Context, listings accounts.PlanningListings) (accounts.PlanningAlertResult, error) {
		if listings == nil {
			t.Error("listings not passed through")
		}
		calls++
		switch calls {
		case 1:
			return accounts.PlanningAlertResult{}, errors.New("private title and account")
		case 2:
			return accounts.PlanningAlertResult{Accounts: 2, Notifications: 3, Refreshed: 1}, nil
		}
		cancel()
		return accounts.PlanningAlertResult{}, nil
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		runAccountPlanningAlertCycles(ctx, probe, func([]schedule.PlanningKey) (map[schedule.PlanningKey]schedule.PlanningShowtime, map[schedule.PlanningKey]bool) {
			return nil, nil
		}, logger, time.Millisecond)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker not drained")
	}
	logs := output.String()
	if strings.Contains(logs, "private") || !strings.Contains(logs, "account_planning_alerts_failed") || !strings.Contains(logs, "notifications=3") {
		t.Fatal(logs)
	}
}
