package accounts

import (
	"errors"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

func TestPlanningAlertsIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "alerts@example.com", "planning_alerts")
	t0 := f.now()
	starts := map[string]time.Time{
		"ugc-showing-a": t0.Add(40 * time.Minute),
		"ugc-showing-b": t0.Add(3 * time.Hour),
		"ugc-showing-c": t0.Add(5 * time.Hour),
		"ugc-showing-d": time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC),
	}
	for id, start := range starts {
		if _, err := f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_alerts", planningTestShowtime("ugc-1", id, start)); err != nil {
			t.Fatal(id, err)
		}
	}
	rule := func(kind string, lead int) NotificationRuleInput {
		return NotificationRuleInput{Kind: kind, TheaterScope: NotificationScopeNone, Enabled: true, Push: true, Email: true, LeadMinutes: lead}
	}
	for _, input := range []NotificationRuleInput{rule(NotificationKindPlanningReminder, 60), rule(NotificationKindPlanningChange, 0), rule(NotificationKindPlanningSummary, 0)} {
		if _, err := f.service.CreateNotificationRule(ctx, one.Cookie.Token, "planning_alerts", input); err != nil {
			t.Fatal(input.Kind, err)
		}
	}
	for _, duplicate := range []NotificationRuleInput{rule(NotificationKindPlanningReminder, 60), rule(NotificationKindPlanningChange, 0), rule(NotificationKindPlanningSummary, 0)} {
		if _, err := f.service.CreateNotificationRule(ctx, one.Cookie.Token, "planning_alerts", duplicate); !errors.Is(err, ErrNotificationRuleExists) {
			t.Fatal("duplicate", duplicate.Kind, err)
		}
	}
	rules, err := f.service.CreateNotificationRule(ctx, one.Cookie.Token, "planning_alerts", rule(NotificationKindPlanningReminder, 1440))
	if err != nil || len(rules.Rules) != 4 || rules.Rules[0].LeadMinutes == nil || *rules.Rules[0].LeadMinutes != 60 || rules.Rules[1].LeadMinutes != nil || rules.Rules[0].TheaterScope != NotificationScopeNone {
		t.Fatalf("%+v %v", rules, err)
	}
	// Keep the day-before reminder out of the counts below.
	if _, err := f.service.DeleteNotificationRule(ctx, one.Cookie.Token, "planning_alerts", rules.Rules[3].ID); err != nil {
		t.Fatal(err)
	}

	listings := func(keys []schedule.PlanningKey) (map[schedule.PlanningKey]schedule.PlanningShowtime, map[schedule.PlanningKey]bool) {
		listed, missing := map[schedule.PlanningKey]schedule.PlanningShowtime{}, map[schedule.PlanningKey]bool{}
		for _, key := range keys {
			switch key.ShowtimeID {
			case "ugc-showing-b":
				missing[key] = true
			case "ugc-showing-c":
				listed[key] = planningTestShowtime("ugc-1", key.ShowtimeID, starts[key.ShowtimeID].Add(time.Hour))
			default:
				listed[key] = planningTestShowtime("ugc-1", key.ShowtimeID, starts[key.ShowtimeID])
			}
		}
		return listed, missing
	}
	result, err := f.service.SweepPlanningAlerts(ctx, listings)
	if err != nil || result.Notifications != 3 || result.Refreshed != 1 || result.Accounts != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	inbox, err := f.service.Notifications(ctx, one.Cookie.Token, 20, "")
	if err != nil || len(inbox.Items) != 3 || inbox.UnreadCount != 3 {
		t.Fatalf("%+v %v", inbox, err)
	}
	byChange := map[string]NotificationView{}
	for _, item := range inbox.Items {
		if item.Planning == nil || len(item.Planning.Showtimes) != 1 || item.MovieCount != 0 || item.TheaterCount != 0 {
			t.Fatalf("%+v", item)
		}
		byChange[item.Kind+":"+item.Planning.Change] = item
	}
	reminder := byChange[NotificationKindPlanningReminder+":"]
	if reminder.Planning.LeadMinutes != 60 || !reminder.Planning.Showtimes[0].StartTime.Equal(starts["ugc-showing-a"]) || reminder.Planning.Showtimes[0].MovieTitle != "Film A" {
		t.Fatalf("%+v", reminder.Planning)
	}
	if dropped := byChange[NotificationKindPlanningChange+":"+PlanningChangeUnlisted]; !dropped.Planning.Showtimes[0].StartTime.Equal(starts["ugc-showing-b"]) {
		t.Fatalf("%+v", dropped.Planning)
	}
	moved := byChange[NotificationKindPlanningChange+":"+PlanningChangeMoved].Planning.Showtimes[0]
	if moved.PreviousStartTime == nil || !moved.PreviousStartTime.Equal(starts["ugc-showing-c"]) || !moved.StartTime.Equal(starts["ugc-showing-c"].Add(time.Hour)) {
		t.Fatalf("%+v", moved)
	}
	planning, err := f.service.Planning(ctx, one.Cookie.Token)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range planning.Items {
		if item.ShowtimeID == "ugc-showing-c" && !item.StartTime.Equal(starts["ugc-showing-c"].Add(time.Hour)) {
			t.Fatal("moved showtime not refreshed", item.StartTime)
		}
	}
	// Alerts are once-only.
	if result, err = f.service.SweepPlanningAlerts(ctx, listings); err != nil || result.Notifications != 0 || result.Refreshed != 0 {
		t.Fatalf("repeat %+v %v", result, err)
	}
	// Next morning, 08:00 in Paris: the summary lists the day's showtime.
	f.advance(18 * time.Hour)
	if result, err = f.service.SweepPlanningAlerts(ctx, listings); err != nil || result.Notifications != 1 {
		t.Fatalf("summary %+v %v", result, err)
	}
	inbox, err = f.service.Notifications(ctx, one.Cookie.Token, 1, "")
	if err != nil || len(inbox.Items) != 1 || inbox.Items[0].Kind != NotificationKindPlanningSummary || inbox.Items[0].Planning.Date != "2026-09-23" || inbox.Items[0].Planning.Total != 1 {
		t.Fatalf("%+v %v", inbox.Items, err)
	}
	if result, err = f.service.SweepPlanningAlerts(ctx, listings); err != nil || result.Notifications != 0 {
		t.Fatalf("repeat summary %+v %v", result, err)
	}
	// Disabled rules are silent.
	var ids []int64
	rows, err := f.pool.Query(ctx, `UPDATE account_notification_rules SET enabled=false RETURNING id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) != 3 {
		t.Fatal(ids)
	}
	if result, err = f.service.SweepPlanningAlerts(ctx, listings); err != nil || result.Accounts != 0 {
		t.Fatalf("disabled %+v %v", result, err)
	}
}
