package main

import (
	"context"
	"log/slog"
	"time"

	"messeances/api/internal/accounts"
)

type accountPlanningAlertSweeper interface {
	SweepPlanningAlerts(context.Context, accounts.PlanningListings) (accounts.PlanningAlertResult, error)
}

// runAccountPlanningAlerts delivers planning reminders, change alerts and
// morning summaries. Reminders are due to the minute, so it runs every
// minute; the schedule held in memory tells which showtimes moved.
func runAccountPlanningAlerts(ctx context.Context, service accountPlanningAlertSweeper, listings accounts.PlanningListings, logger *slog.Logger) {
	runAccountPlanningAlertCycles(ctx, service, listings, logger, time.Minute)
}

func runAccountPlanningAlertCycles(ctx context.Context, service accountPlanningAlertSweeper, listings accounts.PlanningListings, logger *slog.Logger, interval time.Duration) {
	for ctx.Err() == nil {
		result, err := service.SweepPlanningAlerts(ctx, listings)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			logger.Warn("account_planning_alerts_failed", "component", "accounts")
		} else if result.Notifications > 0 || result.Refreshed > 0 {
			logger.Info("account_planning_alerts_completed", "component", "accounts", "accounts", result.Accounts, "notifications", result.Notifications, "refreshed", result.Refreshed)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
