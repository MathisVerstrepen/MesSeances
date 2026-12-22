package accounts

import (
	"slices"
	"testing"

	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
)

// Special screenings the account hides or reduces leave its followed feed, the
// new activity dot and cinema activity alerts. A film it saved still notifies.
func TestSpecialScreeningActivityPreferencesIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	seedFollowedActivity(t, f)
	ctx := t.Context()
	followedActivityExec(t, f, `INSERT INTO public_movie_sources(source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes)
 VALUES('ugc','103',3,'ugc-film-103','Film surprise',90)`)
	followedActivityExec(t, f, `UPDATE public_movies SET non_film_category='screening',non_film_kind='surprise' WHERE id=3`)
	a := f.complete(t, "special@example.com", "special_owner")
	token := a.Cookie.Token
	if _, err := f.service.SaveTheaterPreferences(ctx, token, "special_owner", "0", []string{"ugc-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SaveWatchlist(ctx, token, "special_owner", "0", "film-3", true); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{NotificationKindActivity, NotificationKindWatchlist} {
		if _, err := f.service.CreateNotificationRule(ctx, token, "special_owner", notificationRule(kind, NotificationScopePreferred, nil, false, true)); err != nil {
			t.Fatal(err)
		}
	}
	sweepNotifications(t, f)
	if _, err := f.service.VisitActivity(ctx, token, "special_owner", "followed", "7"); err != nil {
		t.Fatal(err)
	}
	display := func(hidden, reduced []string) {
		t.Helper()
		if _, err := f.service.SaveDisplayPreferences(ctx, token, "special_owner", hidden, reduced); err != nil {
			t.Fatal(err)
		}
	}
	assertFeed := func(name string, dot bool, want ...string) {
		t.Helper()
		feed, err := f.service.FollowedActivity(ctx, token, FollowedActivityQuery{})
		if err != nil {
			t.Fatal(name, err)
		}
		ids := []string{}
		for _, item := range feed.Items {
			ids = append(ids, item.EventID)
		}
		status, err := f.service.ActivityNotification(ctx, token)
		if err != nil || status.HasNewActivity != dot || !slices.Equal(ids, want) {
			t.Fatalf("%s: dot=%t feed=%v err=%v", name, status.HasNewActivity, ids, err)
		}
	}
	notificationEpisode(t, f, 8, "ugc-1", "103", "added_to_program")
	assertFeed("default", true, "8", "5", "4", "2")
	display(nil, []string{"activity", "surprise"})
	assertFeed("reduced", false, "5", "4", "2")
	display([]string{"surprise"}, nil)
	assertFeed("hidden", false, "5", "4", "2")
	display([]string{"film_lecture", "activity", "talk", "stage"}, nil)
	assertFeed("other types", true, "8", "5", "4", "2")

	// Alerts read the choice when events are processed.
	display([]string{"surprise"}, nil)
	if r := sweepNotifications(t, f); r.Events != 1 || r.Notifications != 1 {
		t.Fatalf("hidden sweep %+v", r)
	}
	inbox, err := f.service.Notifications(ctx, token, 0, "")
	if err != nil || len(inbox.Items) != 1 || inbox.Items[0].Kind != NotificationKindWatchlist {
		t.Fatalf("hidden inbox %+v %v", inbox, err)
	}
	display(nil, nil)
	notificationEpisode(t, f, 9, "ugc-1", "103", "added_to_program")
	if r := sweepNotifications(t, f); r.Notifications != 1 {
		t.Fatalf("shown sweep %+v", r)
	}
	// An administrator's class wins over the automatic one.
	display([]string{"surprise"}, nil)
	followedActivityExec(t, f, `INSERT INTO public_movie_metadata_overrides(public_movie_id,non_film_overridden) VALUES(3,true)`)
	assertFeed("corrected to a film", true, "9", "8", "5", "4", "2")
	followedActivityExec(t, f, `DELETE FROM public_movie_metadata_overrides WHERE public_movie_id=3`)

	// Public reads take the excluded kinds from the request.
	store := schedulepg.NewStore(f.pool)
	for _, test := range []struct {
		excluded []string
		want     []string
	}{{nil, []string{"9", "8", "5", "4"}}, {[]string{"film_lecture"}, []string{"9", "8", "5", "4"}}, {[]string{"surprise"}, []string{"5", "4", "2"}}} {
		activity, err := store.TheaterActivity(ctx, schedule.TheaterActivityQuery{Slug: "ugc-1", Limit: 4, ExcludedScreenings: test.excluded})
		ids := []string{}
		for _, item := range activity.Items {
			ids = append(ids, item.EventID)
		}
		if err != nil || !slices.Equal(ids, test.want) {
			t.Fatal("cinema activity", test.excluded, ids, err)
		}
		preview, err := store.ActivityPreview(ctx, []string{"ugc-1"}, test.excluded)
		ids = []string{}
		for _, item := range preview {
			ids = append(ids, item.EventID)
		}
		if err != nil || !slices.Equal(ids, test.want) {
			t.Fatal("preview", test.excluded, ids, err)
		}
	}
}
