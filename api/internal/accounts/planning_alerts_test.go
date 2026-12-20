package accounts

import (
	"strconv"
	"testing"
	"time"
)

func planningAlertTestItem(id int64, account int64, start time.Time) *planningAlertItem {
	return &planningAlertItem{
		PlanningAlertShowtime: PlanningAlertShowtime{ItemID: itoa(id), MovieTitle: "Film " + itoa(id), MovieSlug: "film", TheaterName: "UGC Lille", ServiceDate: start.Format(time.DateOnly), StartTime: start},
		id:                    id, account: account, theaterID: "ugc-1", showtime: "ugc-showing-" + itoa(id),
	}
}

func itoa(value int64) string { return strconv.FormatInt(value, 10) }

func TestPlanningAlertEntries(t *testing.T) {
	paris := parisLocation()
	now := time.Date(2026, 12, 4, 6, 40, 0, 0, time.UTC) // 07:40 in Paris
	soon := planningAlertTestItem(1, 7, now.Add(50*time.Minute))
	later := planningAlertTestItem(2, 7, now.Add(5*time.Hour))
	tomorrow := planningAlertTestItem(3, 7, now.Add(26*time.Hour))
	dropped := planningAlertTestItem(4, 7, now.Add(3*time.Hour))
	dropped.missing = true
	moved := planningAlertTestItem(5, 7, now.Add(30*time.Hour))
	previous := now.Add(28 * time.Hour)
	moved.previous = &previous
	other := planningAlertTestItem(6, 8, now.Add(10*time.Minute))
	rules := []planningAlertRule{
		{id: 1, account: 7, kind: NotificationKindPlanningReminder, lead: 60},
		{id: 2, account: 7, kind: NotificationKindPlanningChange},
		{id: 3, account: 7, kind: NotificationKindPlanningSummary},
		{id: 4, account: 8, kind: NotificationKindPlanningReminder, lead: 1440},
	}
	entries := planningAlertEntries(rules, []*planningAlertItem{soon, later, tomorrow, dropped, moved, other}, now, paris)
	keys := map[string]planningAlertEntry{}
	for _, entry := range entries {
		keys[entry.key] = entry
	}
	reminder, ok := keys["reminder:1:"+itoa(soon.StartTime.Unix())]
	if !ok || reminder.rule != 1 || reminder.payload.LeadMinutes != 60 || len(keys) != 5 {
		t.Fatalf("%+v", keys)
	}
	if _, ok := keys["reminder:2:"+itoa(later.StartTime.Unix())]; ok {
		t.Fatal("reminder before its delay")
	}
	if entry := keys["unlisted:4"]; entry.payload.Change != PlanningChangeUnlisted || entry.rule != 2 {
		t.Fatalf("%+v", entry)
	}
	if entry := keys["moved:5:"+itoa(moved.StartTime.Unix())]; entry.payload.Change != PlanningChangeMoved || entry.payload.Showtimes[0].PreviousStartTime == nil {
		t.Fatalf("%+v", entry)
	}
	// Today's summary lists showtimes still listed: the dropped one is left out.
	summary := keys["summary:2026-12-04"]
	if summary.payload.Total != 2 || summary.payload.Showtimes[0].ItemID != "1" || summary.payload.Date != "2026-12-04" {
		t.Fatalf("%+v", summary)
	}
	if entry := keys["reminder:6:"+itoa(other.StartTime.Unix())]; entry.account != 8 || entry.rule != 4 {
		t.Fatalf("%+v", entry)
	}
	// No summary before 07:30 nor after noon.
	for _, at := range []time.Time{now.Add(-20 * time.Minute), now.Add(5 * time.Hour)} {
		for _, entry := range planningAlertEntries(rules[2:3], []*planningAlertItem{later}, at, paris) {
			t.Fatalf("summary at %s: %+v", at.In(paris), entry)
		}
	}
}

func TestPlanningAlertWording(t *testing.T) {
	paris := parisLocation()
	now := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)
	start := time.Date(2026, 12, 4, 19, 15, 0, 0, time.UTC)
	showtime := PlanningAlertShowtime{MovieTitle: "Paper Tiger", TheaterName: "UGC Lille", ServiceDate: "2026-12-04", StartTime: start}
	reminder := planningAlertWording(NotificationKindPlanningReminder, &PlanningAlert{LeadMinutes: 60, Showtimes: []PlanningAlertShowtime{showtime}, Total: 1}, now, paris)
	if reminder.Title != "Paper Tiger" || reminder.Body != "Séance aujourd’hui à 20h15 · UGC Lille" {
		t.Fatalf("%+v", reminder)
	}
	previous := start.Add(-26 * time.Hour)
	moved := showtime
	moved.PreviousStartTime = &previous
	change := planningAlertWording(NotificationKindPlanningChange, &PlanningAlert{Change: PlanningChangeMoved, Showtimes: []PlanningAlertShowtime{moved}, Total: 1}, now, paris)
	if change.Tag != "Horaire modifié" || change.Body != "Séance déplacée : jeudi 3 décembre à 18h15 → aujourd’hui à 20h15 · UGC Lille" {
		t.Fatalf("%+v", change)
	}
	dropped := planningAlertWording(NotificationKindPlanningChange, &PlanningAlert{Change: PlanningChangeUnlisted, Showtimes: []PlanningAlertShowtime{showtime}, Total: 1}, now.Add(-24*time.Hour), paris)
	if dropped.Body != "La séance prévue demain à 20h15 n’est plus programmée à UGC Lille" {
		t.Fatalf("%+v", dropped)
	}
	sameDay := showtime
	earlier := start.Add(-time.Hour)
	sameDay.PreviousStartTime = &earlier
	shifted := planningAlertWording(NotificationKindPlanningChange, &PlanningAlert{Change: PlanningChangeMoved, Showtimes: []PlanningAlertShowtime{sameDay}, Total: 1}, now, paris)
	if shifted.Body != "Séance déplacée : aujourd’hui, 19h15 → 20h15 · UGC Lille" {
		t.Fatalf("%+v", shifted)
	}
	second := showtime
	second.MovieTitle, second.StartTime = "Gabin", start.Add(2*time.Hour)
	summary := planningAlertWording(NotificationKindPlanningSummary, &PlanningAlert{Date: "2026-12-04", Showtimes: []PlanningAlertShowtime{showtime, second}, Total: 3}, now, paris)
	if summary.Title != "Vos 3 séances aujourd’hui" || summary.Body != "20h15 Paper Tiger et 22h15 Gabin et 1 autre" {
		t.Fatalf("%+v", summary)
	}
	push := renderPlanningPush(NotificationView{Kind: NotificationKindPlanningReminder, Planning: &PlanningAlert{Showtimes: []PlanningAlertShowtime{showtime}, Total: 1}}, 42, now, paris)
	if push.Title != "Rappel de séance · Paper Tiger" || push.URL != "/compte/planning?date=2026-12-04" || push.Tag != "notification-42" {
		t.Fatalf("%+v", push)
	}
	mail := planningDigestLayout("https://messeances.fr", NotificationView{Kind: NotificationKindPlanningReminder, Planning: &PlanningAlert{Showtimes: []PlanningAlertShowtime{showtime}, Total: 1}}, time.Time{}, paris)
	if mail.Detail != "Séance vendredi 4 décembre à 20h15 · UGC Lille" || mail.Featured == nil || mail.ActionURL != "https://messeances.fr/compte/planning?date=2026-12-04" {
		t.Fatalf("%+v", mail)
	}
}

func TestNormalizePlanningRules(t *testing.T) {
	valid := []NotificationRuleInput{
		{Kind: NotificationKindPlanningReminder, TheaterScope: NotificationScopeNone, LeadMinutes: 60},
		{Kind: NotificationKindPlanningReminder, TheaterScope: NotificationScopeNone, LeadMinutes: 1440},
		{Kind: NotificationKindPlanningChange, TheaterScope: NotificationScopeNone},
		{Kind: NotificationKindPlanningSummary, TheaterScope: NotificationScopeNone},
	}
	for _, input := range valid {
		if _, err := normalizeNotificationRule(input); err != nil {
			t.Fatalf("%+v: %v", input, err)
		}
	}
	invalid := []NotificationRuleInput{
		{Kind: NotificationKindPlanningReminder, TheaterScope: NotificationScopeNone},
		{Kind: NotificationKindPlanningReminder, TheaterScope: NotificationScopeNone, LeadMinutes: 45},
		{Kind: NotificationKindPlanningChange, TheaterScope: NotificationScopeNone, LeadMinutes: 60},
		{Kind: NotificationKindPlanningSummary, TheaterScope: NotificationScopePreferred},
		{Kind: NotificationKindPlanningChange, TheaterScope: NotificationScopeNone, TheaterIDs: []string{"ugc-1"}},
		{Kind: NotificationKindPlanningChange, TheaterScope: NotificationScopeNone, IncludeReturns: true},
		{Kind: NotificationKindActivity, TheaterScope: NotificationScopeNone},
		{Kind: NotificationKindActivity, TheaterScope: NotificationScopePreferred, LeadMinutes: 60},
	}
	for _, input := range invalid {
		if _, err := normalizeNotificationRule(input); err == nil {
			t.Fatalf("accepted %+v", input)
		}
	}
}
