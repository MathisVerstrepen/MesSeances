package accounts

import (
	"errors"
	"testing"
)

func directorRule(scope string, ids []string, director int64, name string) NotificationRuleInput {
	return NotificationRuleInput{Kind: NotificationKindDirector, TheaterScope: scope, TheaterIDs: ids, Enabled: true, DirectorID: director, DirectorName: name}
}

func TestDirectorNotificationsIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	seedFollowedActivity(t, f)
	ctx := t.Context()
	followedActivityExec(t, f, `INSERT INTO movie_metadata_cache(provider,provider_movie_id,locale,provider_title,localized_title,runtime_minutes,fetched_at,refresh_after,directors)
 VALUES('tmdb',2,'fr-FR','Original','Localized',100,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,'[{"id":137427,"name":"Denis Villeneuve"}]'),
 ('tmdb',3,'fr-FR','Other','Other',100,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,'[{"id":525,"name":"Christopher Nolan"}]')`)
	if _, err := f.pool.Exec(ctx, `UPDATE movie_metadata_cache SET directors='[{"id":0,"name":"Bad"}]' WHERE provider_movie_id=3`); err == nil {
		t.Fatal("invalid directors accepted by the schema")
	}
	a := f.complete(t, "director@example.com", "director_owner")
	token := a.Cookie.Token

	for name, input := range map[string]NotificationRuleInput{
		"missing director":   directorRule(NotificationScopeCustom, []string{"ugc-1"}, 0, "Denis Villeneuve"),
		"blank name":         directorRule(NotificationScopeCustom, []string{"ugc-1"}, 137427, "  "),
		"control name":       directorRule(NotificationScopeCustom, []string{"ugc-1"}, 137427, "Denis\x00"),
		"returns":            {Kind: NotificationKindDirector, TheaterScope: NotificationScopePreferred, Enabled: true, IncludeReturns: true, DirectorID: 1, DirectorName: "A"},
		"activity director":  {Kind: NotificationKindActivity, TheaterScope: NotificationScopePreferred, Enabled: true, DirectorID: 1, DirectorName: "A"},
		"watchlist director": {Kind: NotificationKindWatchlist, TheaterScope: NotificationScopePreferred, Enabled: true, DirectorID: 1, DirectorName: "A"},
	} {
		if _, err := f.service.CreateNotificationRule(ctx, token, "director_owner", input); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	view, err := f.service.CreateNotificationRule(ctx, token, "director_owner", directorRule(NotificationScopeCustom, []string{"ugc-1"}, 137427, "  Denis   Villeneuve "))
	if err != nil || len(view.Rules) != 1 || view.MaxDirectorRules != 50 || view.Rules[0].Director == nil || *view.Rules[0].Director != (NotificationDirector{ID: "137427", Name: "Denis Villeneuve"}) {
		t.Fatalf("create %+v %v", view, err)
	}
	ruleID := view.Rules[0].ID
	if _, err := f.service.CreateNotificationRule(ctx, token, "director_owner", directorRule(NotificationScopePreferred, nil, 137427, "Denis Villeneuve")); !errors.Is(err, ErrNotificationRuleExists) {
		t.Fatal("duplicate director rule", err)
	}
	if _, err := f.service.UpdateNotificationRule(ctx, token, "director_owner", ruleID, directorRule(NotificationScopeCustom, []string{"ugc-1"}, 525, "Christopher Nolan")); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("director changed", err)
	}
	if view, err = f.service.CreateNotificationRule(ctx, token, "director_owner", directorRule(NotificationScopeCustom, []string{"ugc-1", "ugc-3"}, 42, "Agnès Varda")); err != nil {
		t.Fatal(err)
	}
	// Director alerts do not consume the general alert budget.
	for range maxNotificationRules {
		if _, err := f.service.CreateNotificationRule(ctx, token, "director_owner", notificationRule(NotificationKindActivity, NotificationScopePreferred, nil, false, true)); err != nil {
			t.Fatal(err)
		}
	}

	if r := sweepNotifications(t, f); r.Notifications != 0 {
		t.Fatalf("catch-up %+v", r)
	}
	// Film 2 (directed by Villeneuve) arrives at ugc-1 then returns through its
	// redirected source: one notification. Out-of-scope and other films stay silent.
	notificationEpisode(t, f, 8, "ugc-1", "102", "added_to_program")
	notificationEpisode(t, f, 9, "ugc-1", "101", "return_to_program")
	notificationEpisode(t, f, 10, "ugc-2", "102", "added_to_program")
	sweepNotifications(t, f)
	inbox, err := f.service.Notifications(ctx, token, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	var directed []NotificationView
	for _, item := range inbox.Items {
		if item.Kind == NotificationKindDirector {
			directed = append(directed, item)
		}
	}
	if len(directed) != 1 || *directed[0].RuleID != ruleID || directed[0].Director == nil || directed[0].Director.Name != "Denis Villeneuve" ||
		len(directed[0].Movies) != 1 || directed[0].Movies[0].Slug != "film-2" || directed[0].Theaters[0].ID != "ugc-1" {
		t.Fatalf("director notifications %+v", directed)
	}
	notificationEpisode(t, f, 11, "ugc-1", "102", "return_to_program")
	sweepNotifications(t, f)
	var count int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM account_notifications WHERE kind='director_screening'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("director film notified %d times: %v", count, err)
	}

	// Deleting the rule keeps the delivered entry readable.
	if _, err := f.service.DeleteNotificationRule(ctx, token, "director_owner", ruleID); err != nil {
		t.Fatal(err)
	}
	inbox, err = f.service.Notifications(ctx, token, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range inbox.Items {
		if item.Kind == NotificationKindDirector && (item.RuleID != nil || item.Director == nil || item.Director.ID != "137427") {
			t.Fatalf("orphaned director notification %+v", item)
		}
	}
}
