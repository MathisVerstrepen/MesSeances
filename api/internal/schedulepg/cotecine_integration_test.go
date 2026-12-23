package schedulepg

import (
	"context"
	"reflect"
	"testing"
	"time"

	"messeances/api/internal/cotecine"
	"messeances/api/internal/schedule"
)

// cotecineFixtureGetter serves a programme page; ticketing calls panic.
type cotecineFixtureGetter struct {
	cotecine.Getter
	page string
}

func (g cotecineFixtureGetter) Programme(context.Context, string) ([]byte, error) {
	return []byte(g.page), nil
}
func (cotecineFixtureGetter) RequestCount() int { return 1 }

// cotecineProgramme is a Cinegroup programme for Friday 16 and Saturday 17
// October 2026: a national film with a bookable session and a repertory film
// listed by slug.
const cotecineProgramme = `<!DOCTYPE html><html><head><script>dataLayer.push({"theaterID":"1824","theaterName":"Cinéma Confluences Varennes"});</script></head><body><div class="cadre-in"><div><div class="seances_print"></div>` +
	`<div class="hr_film"><h2><a href="https://www.cinema-confluences.com/varennes/film/628177/" title="Voir la fiche du film Moulin">Moulin</a></h2><img src="https://fr.web.img5.acsta.net/c_180_240_50_50/img/0b/e9/a.jpg" class="hr_aff"/><p class="hr_p hr_dur">Durée : <strong>1h47</strong></p>` +
	`<div class="hr_tablehor"><a class="hr_jour"><span class="nom_jour">Ven.</span> 16</a><a class="hr_jour"><span class="nom_jour">Sam.</span> 17</a>` +
	`<div class="tab_seances jour1"><div class="frow"><div class="fcel celtags"><img src="https://static.cotecine.fr/img/tags/tag_vost_new.png"/></div><a href="https://www.cinema-confluences.com/varennes/reserver/F628177/D1792175400/VO/188300/" class="seance hr_seance"><span class="hor">20h30</span></a></div></div>` +
	`<div class="tab_seances jour2"></div></div></div>` +
	`<div class="hr_film"><h2><a href="https://www.cinema-confluences.com/varennes/film/lady-bird-0000/" title="Voir la fiche du film Lady Bird">Lady Bird</a></h2>` +
	`<div class="hr_tablehor"><a class="hr_jour"><span class="nom_jour">Ven.</span> 16</a><a class="hr_jour"><span class="nom_jour">Sam.</span> 17</a>` +
	`<div class="tab_seances jour1"></div><div class="tab_seances jour2"><div class="frow"><div class="fcel celtags"><img src="https://static.cotecine.fr/img/tags/tag_vf_new.png"/></div><div class="seance hr_seance"><span class="hor">14h00</span></div></div></div></div></div>` +
	`</div></div></body></html>`

func cotecineTestDataset(t *testing.T) Dataset {
	t.Helper()
	data, _, err := cotecine.Sync(t.Context(), cotecineFixtureGetter{page: cotecineProgramme}, cotecine.SyncOptions{From: "2026-10-16", Now: time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC), Sources: []cotecine.Source{{TheaterID: "1824", Website: "https://www.cinema-confluences.com/varennes/", Address: "Espace commercial du Bréau - RD606", PostalCode: "77130", City: "Varennes-sur-Seine"}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The Cotecine provider, registered by migration 088, publishes, persists and
// reloads like the built-in providers.
func TestCotecineRoundTripIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	d := cotecineTestDataset(t)
	if len(d.Showtimes) != 2 {
		t.Fatalf("fixture showtimes=%d", len(d.Showtimes))
	}
	if _, err := store.Replace(t.Context(), []Dataset{d}); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Showtimes) != 2 || len(loaded.Theaters) != 1 || loaded.Theaters[0].ID != "cotecine-1824" || loaded.Theaters[0].PostalCode != "77130" {
		t.Fatalf("loaded=%+v", loaded)
	}
	for i, s := range loaded.Showtimes {
		want := d.Showtimes[i]
		if s.ID != want.ID || s.BookingURL != want.BookingURL || !s.StartTime.Equal(want.StartTime) || !s.EndTime.Equal(want.EndTime) || s.Language != want.Language || s.Movie.ProviderID != want.Movie.ProviderID || s.Movie.PublicMovieID <= 0 {
			t.Fatalf("showtime %d=%+v want=%+v", i, s, want)
		}
	}
	posters, err := store.MoviePosters(t.Context(), schedule.ProviderCotecine)
	if want := map[string]string{"628177": "https://fr.web.img5.acsta.net/img/0b/e9/a.jpg"}; err != nil || !reflect.DeepEqual(posters, want) {
		t.Fatalf("posters=%v err=%v", posters, err)
	}
	if posters, err := store.MoviePosters(t.Context(), schedule.ProviderUGC); err != nil || len(posters) != 0 {
		t.Fatalf("other provider posters=%v err=%v", posters, err)
	}
	for _, statement := range []string{
		`INSERT INTO movie_metadata_cache(provider,provider_movie_id,locale,provider_title,localized_title,runtime_minutes,fetched_at,refresh_after) VALUES('tmdb',42,'fr-FR','Film','Film',90,now(),now())`,
		`INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,candidates,evaluated_at,retry_after,updated_at) VALUES('cotecine','4','tmdb','matched',42,1,'film',0,'[]',now(),now(),now())`,
		`INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,normalized_source_title,source_runtime_minutes,candidates,evaluated_at,retry_after,updated_at) VALUES('cotecine','628177','tmdb','unmatched','moulin',0,'[]',now(),now(),now()),('cotecine','1','tmdb','review_required','gone',98,'[]',now(),now(),now()),('cotecine','2','tmdb','rejected','gone',0,'[]',now(),now(),now()),('scare','3','tmdb','unmatched','other',90,'[]',now(),now(),now())`,
	} {
		if _, err := pool.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	runtimes, err := store.KnownRuntimes(t.Context(), schedule.ProviderCotecine)
	want := map[string]schedule.KnownRuntime{"628177": {Source: 107}, "1": {Source: 98}, "2": {Settled: true}, "4": {Reference: 90, Settled: true}, "1824-lady-bird-0000": {}}
	if err != nil || !reflect.DeepEqual(runtimes, want) {
		t.Fatalf("runtimes=%v err=%v", runtimes, err)
	}
	historyCount(t, pool, `SELECT count(*) FROM screening_history_showtimes WHERE provider='cotecine'`, 2)
	again, _, err := store.Load(t.Context())
	if err != nil || !reflect.DeepEqual(loaded, again) {
		t.Fatal("reload changed", err)
	}
	if schedule.ValidateDataset(d, true) != nil {
		t.Fatal("fixture invalid")
	}
}
