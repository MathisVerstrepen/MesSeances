package accounts

import (
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
)

func TestActivityVisitsPersistenceIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "visits-one@example.com", "visits_one")
	two := f.complete(t, "visits-two@example.com", "visits_two")
	visit := func(raw, username, scope, latest, previous string) {
		t.Helper()
		v, err := f.service.VisitActivity(ctx, raw, username, scope, latest)
		if err != nil || v.Username != username || v.Scope != scope || v.PreviousLastEventID != previous {
			t.Fatalf("visit %+v: %v; expected previous %s", v, err, previous)
		}
	}
	visit(one.Cookie.Token, "visits_one", "followed", "9007199254740993", "0")
	device, err := f.service.Login(ctx, "visits-one@example.com", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	// An independent session observes the saved marker without browser state.
	visit(device.Cookie.Token, "visits_one", "followed", "9007199254740994", "9007199254740993")
	visit(one.Cookie.Token, "visits_one", "followed", "10", "9007199254740994")
	visit(one.Cookie.Token, "visits_one", "followed", "0", "9007199254740994")
	visit(one.Cookie.Token, "visits_one", "theater:ugc-1", "42", "0")
	visit(one.Cookie.Token, "visits_one", "theater:ugc-2", "43", "0")
	visit(two.Cookie.Token, "visits_two", "followed", "1", "0")
	if _, err = f.service.VisitActivity(ctx, two.Cookie.Token, "visits_one", "followed", "100"); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("wrong owner accepted", err)
	}
	if err = f.service.Logout(ctx, one.Cookie.Token, false); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.VisitActivity(ctx, one.Cookie.Token, "visits_one", "followed", "100"); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked session accepted", err)
	}
	visit(device.Cookie.Token, "visits_one", "theater:ugc-1", "42", "42")
	for _, sql := range []string{
		`UPDATE account_activity_visits SET last_event_id=-1`,
		`UPDATE account_activity_visits SET scope='theater:'`,
		`UPDATE account_activity_visits SET scope='unexpected'`,
	} {
		if _, err = f.pool.Exec(ctx, sql); err == nil {
			t.Fatal("schema accepted invalid visit")
		}
	}
	if _, err = f.pool.Exec(ctx, `DELETE FROM accounts WHERE email='visits-one@example.com'`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = f.pool.QueryRow(ctx, `SELECT count(*) FROM account_activity_visits`).Scan(&count); err != nil || count != 1 {
		t.Fatal("visit deletion did not cascade or affected another owner", err)
	}
}

func TestActivityVisitsConcurrentIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	a := f.complete(t, "visits-race@example.com", "visits_race")
	var wg sync.WaitGroup
	for _, id := range []string{"90", "10", "100", "20"} {
		wg.Go(func() {
			if _, err := f.service.VisitActivity(t.Context(), a.Cookie.Token, "visits_race", "followed", id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	v, err := f.service.VisitActivity(t.Context(), a.Cookie.Token, "visits_race", "followed", "0")
	if err != nil || v.PreviousLastEventID != "100" {
		t.Fatal("concurrent writes lost newest visit", err)
	}
}

func TestFollowedCinemaActivityVisitsShareReadingIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	seedFollowedActivity(t, f)
	ctx := t.Context()
	raw := f.complete(t, "shared-visits@example.com", "shared_visits").Cookie.Token
	// ugc-3 is selected but its activity is hidden: it is not followed.
	if _, err := f.service.SaveTheaterPreferences(ctx, raw, "shared_visits", "0", []string{"ugc-1", "ugc-2", "ugc-3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SaveTheaterFollows(ctx, raw, "shared_visits", "1", []string{"ugc-3"}, false); err != nil {
		t.Fatal(err)
	}
	visit := func(scope, latest, previous string, theaters map[string]string) {
		t.Helper()
		v, err := f.service.VisitActivity(ctx, raw, "shared_visits", scope, latest)
		if err != nil || v.Scope != scope || v.PreviousLastEventID != previous || !maps.Equal(v.PreviousTheaterLastEventIDs, theaters) {
			t.Fatalf("visit %s at %s: %+v, %v; want previous %s and %v", scope, latest, v, err, previous, theaters)
		}
	}
	consulted := func(want map[string]bool) {
		t.Helper()
		ids := slices.Sorted(maps.Keys(want))
		v, err := f.service.ActivityReading(ctx, raw, ids)
		if err != nil || len(v.Items) != len(ids) {
			t.Fatalf("reading %+v: %v", v, err)
		}
		for _, item := range v.Items {
			if item.Consulted != want[item.EventID] {
				t.Fatalf("event %s consulted=%t, want %t", item.EventID, item.Consulted, want[item.EventID])
			}
		}
	}
	notifies := func(want bool) {
		t.Helper()
		v, err := f.service.ActivityNotification(ctx, raw)
		if err != nil || v.HasNewActivity != want {
			t.Fatalf("notification %+v: %v; want new=%t", v, err, want)
		}
	}
	read := func(id string, value bool) {
		t.Helper()
		if _, err := f.service.SaveActivityRead(ctx, raw, "shared_visits", id, value); err != nil {
			t.Fatal(err)
		}
	}
	manual := func(value bool) {
		t.Helper()
		if _, err := f.service.SaveActivityReading(ctx, raw, "shared_visits", value); err != nil {
			t.Fatal(err)
		}
	}
	// Followed ugc-1 shows 2, 4 and 5, followed ugc-2 shows 3, hidden ugc-3 shows 7.
	// A followed cinema's page consults its own activity in the followed feed.
	visit("theater:ugc-1", "4", "0", nil)
	consulted(map[string]bool{"2": true, "3": false, "4": true, "5": false})
	notifies(true)
	// The feed reports cinema visits reaching past its own previous visit.
	visit("followed", "3", "0", map[string]string{"ugc-1": "4"})
	consulted(map[string]bool{"2": true, "3": true, "4": true, "5": false})
	// A cinema page starts from whichever visit reaches further.
	visit("theater:ugc-1", "5", "4", nil)
	notifies(false)
	visit("theater:ugc-2", "3", "3", nil)
	// A hidden cinema keeps its own visit, and never reaches the feed.
	visit("theater:ugc-3", "7", "0", nil)
	visit("followed", "5", "3", map[string]string{"ugc-1": "5"})
	visit("followed", "5", "5", nil)
	visit("theater:ugc-2", "3", "5", nil)
	visit("theater:ugc-3", "7", "7", nil)

	// Manual reading: visiting a followed cinema's page consults nothing.
	manual(true)
	followedActivityExec(t, f, `INSERT INTO cinema_activity_episodes(id,theater_id,anchor_provider,anchor_source_movie_id,kind,detected_at,first_screening_date,observed_from,observed_through,detecting_generation)
 OVERRIDING SYSTEM VALUE VALUES(8,'ugc-1','ugc','101','added_to_program',CURRENT_TIMESTAMP,CURRENT_DATE,CURRENT_DATE,CURRENT_DATE,1)`)
	visit("theater:ugc-1", "8", "5", nil)
	visit("theater:ugc-1", "8", "5", nil)
	consulted(map[string]bool{"8": false})
	notifies(true)
	read("8", true)
	consulted(map[string]bool{"8": true})
	notifies(false)
	read("8", false)
	read("3", false)
	// Back in automatic mode, a cinema visit replaces only its own manual states.
	manual(false)
	visit("theater:ugc-1", "8", "5", nil)
	consulted(map[string]bool{"3": false, "8": true})
	notifies(true)
	var count int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM account_activity_reads WHERE event_id=8`).Scan(&count); err != nil || count != 0 {
		t.Fatal("automatic cinema visit kept a manual state it covers", err)
	}
}
