package schedulepg

import (
	"context"
	"reflect"
	"testing"
	"time"

	"messeances/api/internal/cinemasites"
	"messeances/api/internal/schedule"
)

type cinemasitesFixtureGetter map[string]string

func (g cinemasitesFixtureGetter) Page(_ context.Context, url string) ([]byte, error) {
	return []byte(g[url]), nil
}
func (cinemasitesFixtureGetter) RequestCount() int { return 2 }

// cinemasitesTestDataset is Le Palace on Friday 16 October 2026: a film with a
// known version, and a session without one.
func cinemasitesTestDataset(t *testing.T) Dataset {
	t.Helper()
	data, _, err := cinemasites.Sync(t.Context(), cinemasitesFixtureGetter{
		"https://www.cinema-lepalace.com/films": `<a href="https://www.cinema-lepalace.com/films/lady-bird">x</a>`,
		"https://www.cinema-lepalace.com/films/lady-bird": `<meta property="og:title" content="Lady Bird - Cinéma le Palace Martigues"><span><i class="icon-access_time"></i>1h34</span>
<div x-show="selected === '20261016'"><a href="https://www.cinema-lepalace.com/reservation/108569"><div>20:00</div><div>VOST</div></a><a href="https://www.cinema-lepalace.com/reservation/108570"><div>14:00</div><div></div></a></div>`,
	}, cinemasites.SyncOptions{From: "2026-10-16", Now: time.Date(2026, 10, 16, 8, 0, 0, 0, time.UTC), Sources: []cinemasites.Source{{Cinema: schedule.CinemaSiteLePalace, Name: "Le Palace", Address: "Avenue Auguste Baron", PostalCode: "13500", City: "Martigues"}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The cinema sites provider, registered by migration 123, publishes, persists
// and reloads like the built-in providers.
func TestCinemaSitesRoundTripIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	d := cinemasitesTestDataset(t)
	if len(d.Showtimes) != 2 || schedule.ValidateDataset(d, true) != nil {
		t.Fatalf("fixture showtimes=%d", len(d.Showtimes))
	}
	if _, err := store.Replace(t.Context(), []Dataset{d}); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Showtimes) != 2 || len(loaded.Theaters) != 1 || loaded.Theaters[0].ID != "cinemasites-lepalace-martigues" || loaded.Theaters[0].Name != "Le Palace" {
		t.Fatalf("loaded=%+v", loaded)
	}
	for i, s := range loaded.Showtimes {
		want := d.Showtimes[i]
		if s.ID != want.ID || s.BookingURL != want.BookingURL || !s.StartTime.Equal(want.StartTime) || !s.EndTime.Equal(want.EndTime) || s.Language != want.Language || s.ProviderVersion != want.ProviderVersion || s.Movie.ProviderID != want.Movie.ProviderID || s.Movie.PublicMovieID <= 0 {
			t.Fatalf("showtime %d=%+v want=%+v", i, s, want)
		}
	}
	historyCount(t, pool, `SELECT count(*) FROM screening_history_showtimes WHERE provider='cinemasites'`, 2)
	again, _, err := store.Load(t.Context())
	if err != nil || !reflect.DeepEqual(loaded, again) {
		t.Fatal("reload changed", err)
	}
}
