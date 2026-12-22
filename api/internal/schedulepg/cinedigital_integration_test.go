package schedulepg

import (
	"context"
	"reflect"
	"testing"
	"time"

	"messeances/api/internal/cinedigital"
	"messeances/api/internal/schedule"
)

type cinedigitalFixtureGetter map[string]string

func (cinedigitalFixtureGetter) Site(context.Context, string) ([]byte, error) {
	return []byte(`<html><head><meta name="api_token" content="fixture-token"></head></html>`), nil
}
func (g cinedigitalFixtureGetter) Catalog(_ context.Context, _, kind, _ string) ([]byte, error) {
	return []byte(g[kind]), nil
}
func (cinedigitalFixtureGetter) RequestCount() int { return 5 }

// cinedigitalTestDataset is Le CiNey on Friday 16 October 2026: a subtitled
// film and a silent one without known duration.
func cinedigitalTestDataset(t *testing.T) Dataset {
	t.Helper()
	data, _, err := cinedigital.Sync(t.Context(), cinedigitalFixtureGetter{
		"mediaoptions": `[{"id":1,"label":"VERSION_ORIGINAL"},{"id":2,"label":"VERSION_MUET"}]`,
		"screens":      `[{"id":1,"screenlabel":"","screennumber":1},{"id":2,"screenlabel":"","screennumber":2}]`,
		"media":        `[{"id":41,"title":"LADY BIRD","duration":5640,"posterpath":"https://parisleciney.cineoffice.fr/img/1a/1a2b3c4d-1111-2222-3333-444455556666.jpg","storyline":"Une histoire."},{"id":42,"title":"LE MECANO DE LA GENERAL","duration":0,"posterpath":""}]`,
		"shows": `[{"id":90,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":1},"showtime":"2026-10-16T20:00:00.000+0200","showend":"2026-10-16T21:39:00.000+0200","firstpartduration":5,"languagemediaoptionsid":1},
{"id":91,"cinemaid":"parisleciney","mediaid":{"id":42},"screenid":{"id":2},"showtime":"2026-10-16T14:00:00.000+0200","showend":"2026-10-16T14:05:00.000+0200","firstpartduration":5,"languagemediaoptionsid":2}]`,
	}, cinedigital.SyncOptions{From: "2026-10-16", Now: time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC), Sources: []cinedigital.Source{{Cinema: "parisleciney", Name: "Le CiNey", Address: "126 boulevard Ney", PostalCode: "75018", City: "Paris"}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The Ciné Digital provider, registered by migration 113, publishes, persists
// and reloads like the built-in providers.
func TestCinedigitalRoundTripIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	d := cinedigitalTestDataset(t)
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
	if len(loaded.Showtimes) != 2 || len(loaded.Theaters) != 1 || loaded.Theaters[0].ID != "cinedigital-parisleciney" || loaded.Theaters[0].Name != "Le CiNey" {
		t.Fatalf("loaded=%+v", loaded)
	}
	for i, s := range loaded.Showtimes {
		want := d.Showtimes[i]
		if s.ID != want.ID || s.BookingURL != want.BookingURL || !s.StartTime.Equal(want.StartTime) || !s.EndTime.Equal(want.EndTime) || s.Language != want.Language || s.ProviderVersion != want.ProviderVersion || s.Room != want.Room || s.FirstPartDurationMinutes != want.FirstPartDurationMinutes || s.Movie.ProviderID != want.Movie.ProviderID || s.Movie.PublicMovieID <= 0 {
			t.Fatalf("showtime %d=%+v want=%+v", i, s, want)
		}
	}
	historyCount(t, pool, `SELECT count(*) FROM screening_history_showtimes WHERE provider='cinedigital'`, 2)
	again, _, err := store.Load(t.Context())
	if err != nil || !reflect.DeepEqual(loaded, again) {
		t.Fatal("reload changed", err)
	}
}
