package schedulepg

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"messeances/api/internal/arinasoft"
	"messeances/api/internal/schedule"
)

type arinasoftFixtureGetter string

func (g arinasoftFixtureGetter) Programme(context.Context, string) ([]byte, error) {
	return []byte(g), nil
}
func (arinasoftFixtureGetter) Week(context.Context, string, string, string) ([]byte, error) {
	return nil, context.Canceled
}
func (arinasoftFixtureGetter) Index(context.Context, string) ([]byte, error) {
	return nil, errors.New("unexpected home page request")
}
func (arinasoftFixtureGetter) Film(context.Context, string, string) ([]byte, error) {
	return nil, errors.New("unexpected film request")
}
func (arinasoftFixtureGetter) RequestCount() int { return 1 }

// arinasoftTestDataset is the Florida on Friday 16 October 2026: a film in
// French, then in original version.
func arinasoftTestDataset(t *testing.T) Dataset {
	t.Helper()
	data, _, err := arinasoft.Sync(t.Context(), arinasoftFixtureGetter(`<h2 class="page-heading">Liste des films</h2><div class="movie"><a href="film_detail.php?id_film=1990" class="movie__title">LADY BIRD</a><p class="movie__time">1h34</p>
<p class="movie__option"><strong>Réalisateur: </strong>Greta Gerwig</p>
<table><tr><th>Vendredi<br>16 Octobre 2026</th></tr><tr><td><a data-seance="31" data-Type3D="0">14:00</a><a data-seance="32" data-Type3D="0">20:00 (Vost)</a></td></tr></table></div></body></html>`),
		arinasoft.SyncOptions{From: "2026-10-16", Now: time.Date(2026, 10, 16, 8, 0, 0, 0, time.UTC), Sources: []arinasoft.Source{{Cinema: "florida", Website: "https://cinemaflorida.fr/", Name: "Florida", Address: "65 quai des Fleurs", PostalCode: "17350", City: "Saint-Savinien"}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The ArinaSoft provider, registered by migration 124, publishes, persists and
// reloads like the built-in providers.
func TestArinasoftRoundTripIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	d := arinasoftTestDataset(t)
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
	if len(loaded.Showtimes) != 2 || len(loaded.Theaters) != 1 || loaded.Theaters[0].ID != "arinasoft-florida" || loaded.Theaters[0].Name != "Florida" {
		t.Fatalf("loaded=%+v", loaded)
	}
	for i, s := range loaded.Showtimes {
		want := d.Showtimes[i]
		if s.ID != want.ID || s.BookingURL != want.BookingURL || !s.StartTime.Equal(want.StartTime) || !s.EndTime.Equal(want.EndTime) || s.Language != want.Language || s.ProviderVersion != want.ProviderVersion || s.Movie.ProviderID != want.Movie.ProviderID || s.Movie.PublicMovieID <= 0 {
			t.Fatalf("showtime %d=%+v want=%+v", i, s, want)
		}
	}
	historyCount(t, pool, `SELECT count(*) FROM screening_history_showtimes WHERE provider='arinasoft'`, 2)
	again, _, err := store.Load(t.Context())
	if err != nil || !reflect.DeepEqual(loaded, again) {
		t.Fatal("reload changed", err)
	}
}
