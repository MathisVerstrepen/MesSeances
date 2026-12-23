package schedulepg

import (
	"context"
	"reflect"
	"testing"
	"time"

	"messeances/api/internal/notrebilletterie"
	"messeances/api/internal/schedule"
)

type notrebilletterieFixtureGetter map[string]string

func (g notrebilletterieFixtureGetter) Catalog(context.Context, string, string) ([]byte, error) {
	return []byte(g["catalog"]), nil
}
func (g notrebilletterieFixtureGetter) FilmPage(_ context.Context, path string) ([]byte, error) {
	return []byte(g[path]), nil
}
func (notrebilletterieFixtureGetter) RequestCount() int { return 3 }

// notrebilletterieTestDataset is Le Méliès on Friday 16 October 2026: a film
// completed by larose.fr, and another without known version or runtime sold at
// the desk.
func notrebilletterieTestDataset(t *testing.T) Dataset {
	t.Helper()
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	if start := time.Unix(1792173600, 0).In(location).Format(time.DateTime); start != "2026-10-16 20:00:00" {
		t.Fatalf("fixture start=%s", start)
	}
	data, _, err := notrebilletterie.Sync(t.Context(), notrebilletterieFixtureGetter{
		"catalog": `{"shows":[{"id":"1606","title":"LADY BIRD","seances":[{"id":4901,"timestamp":1792173600,"hall":{"code":"GEO"},"aff":true,"availability":"V","unavailable_message_code":0}]},
{"id":"1607","title":"LE MECANO DE LA GENERAL","seances":[{"id":4902,"timestamp":1792152000,"hall":{"code":"GEO"},"aff":true,"availability":"R","unavailable_message_code":2}]}]}`,
		"/cinema-le-melies":           `<a href="/cinema-le-melies/lady-bird?show_session=1">x</a>`,
		"/cinema-le-melies/lady-bird": `<h1>Lady Bird</h1><div>de Greta Gerwig</div><a href="https://larose.notre-billetterie.fr/billets?spec=1606">x</a><div>États-Unis / VOSTFR (Anglais) / 1h34</div>`,
	}, notrebilletterie.SyncOptions{From: "2026-10-16", Now: time.Date(2026, 10, 16, 8, 0, 0, 0, time.UTC), Sources: []notrebilletterie.Source{{Cinema: "larose", Name: "Le Méliès", Address: "11 rue Traversière", PostalCode: "59650", City: "Villeneuve-d'Ascq", Calendar: "CINE{season}", FilmPages: notrebilletterie.FilmPagesLaRose}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The Notre-Billetterie provider, registered by migration 119, publishes,
// persists and reloads like the built-in providers.
func TestNotreBilletterieRoundTripIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	d := notrebilletterieTestDataset(t)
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
	if len(loaded.Showtimes) != 2 || len(loaded.Theaters) != 1 || loaded.Theaters[0].ID != "notrebilletterie-larose" || loaded.Theaters[0].Name != "Le Méliès" {
		t.Fatalf("loaded=%+v", loaded)
	}
	for i, s := range loaded.Showtimes {
		want := d.Showtimes[i]
		if s.ID != want.ID || s.BookingURL != want.BookingURL || !s.StartTime.Equal(want.StartTime) || !s.EndTime.Equal(want.EndTime) || s.Language != want.Language || s.ProviderVersion != want.ProviderVersion || s.Movie.ProviderID != want.Movie.ProviderID || s.Movie.PublicMovieID <= 0 {
			t.Fatalf("showtime %d=%+v want=%+v", i, s, want)
		}
	}
	historyCount(t, pool, `SELECT count(*) FROM screening_history_showtimes WHERE provider='notrebilletterie'`, 2)
	again, _, err := store.Load(t.Context())
	if err != nil || !reflect.DeepEqual(loaded, again) {
		t.Fatal("reload changed", err)
	}
}
