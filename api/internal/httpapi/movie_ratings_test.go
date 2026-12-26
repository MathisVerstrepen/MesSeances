package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/ratings"
	"messeances/api/internal/schedule"
)

type fakeRatingReader struct {
	film int64
	err  error

	index ratings.Index
}

func (f *fakeRatingReader) Movie(_ context.Context, tmdbID int64) ([]ratings.Published, error) {
	f.film = tmdbID
	return []ratings.Published{{Key: "allocine_press", Kind: ratings.Press, Score: 3.3, Scale: 5, Count: 35, URL: "https://www.allocine.fr/film/fichefilm_gen_cfilm=1.html",
		ObservedAt: time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC), Reviews: []ratings.Review{{Outlet: "Le Monde", Score: 3}}}}, f.err
}

func (f *fakeRatingReader) Examples(context.Context, time.Time) ([]ratings.Example, error) {
	return []ratings.Example{{TMDBID: 99}, {TMDBID: 42, Ratings: []ratings.Published{}}}, f.err
}

func (f *fakeRatingReader) Index(context.Context, time.Time) (ratings.Index, error) {
	return f.index, f.err
}

func TestMovieRatingsHTTP(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	data := schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Timezone: schedule.Timezone, GeneratedAt: now, CatalogPublishedAt: now, PublicMovies: []schedule.PublicMovieRecord{
		{ID: 1, IdentityAnchorTMDBID: 42, TMDBID: 42, Title: "Dune", UpdatedAt: now},
		{ID: 2, IdentityAnchorProvider: schedule.ProviderUGC, IdentityAnchorSourceID: "7", Title: "Sans fiche", UpdatedAt: now},
	}}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	reader := &fakeRatingReader{}
	h := NewHandlerWithOptions(service, "https://messeances.fr", HandlerOptions{Ratings: reader})
	const rated = `{"ratings":[{"key":"allocine_press","kind":"press","score":3.3,"scale":5,"count":35,"url":"https://www.allocine.fr/film/fichefilm_gen_cfilm=1.html","observed_at":"2026-12-26T03:00:00Z","reviews":[{"outlet":"Le Monde","score":3}]}]}`
	const example = `{"movies":[{"slug":"film-1","title":"Dune","poster_url":null,"ratings":[]}]}`
	check := func(path string, status int, body string) {
		t.Helper()
		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		h.ServeHTTP(response, request)
		if response.Code != status || body != "" && response.Body.String() != body+"\n" {
			t.Fatalf("%s: %d %s", path, response.Code, response.Body.String())
		}
	}
	check("/api/v1/movies/film-1/ratings", 200, rated)
	if reader.film != 42 {
		t.Fatalf("film=%d", reader.film)
	}
	check("/api/v1/movies/film-2/ratings", 200, `{"ratings":[]}`)
	check("/api/v1/movies/film-9/ratings", 404, "")
	check("/api/v1/ratings/examples", 200, example)
	check("/api/v1/ratings/averages?movies=film-1,film-2,film-9", 200, `{"movies":{}}`)
	reader.index = ratings.Index{}
	reader.index.Add(42, "imdb", ratings.Audience, 8.4, 10, 1_000_000)
	reader.index.Add(42, "ugc", ratings.Audience, 4.8, 5, 1_000_000)
	const averages = "/api/v1/ratings/averages?movies=film-1,film-2"
	check(averages, 200, `{"movies":{"film-1":{"average":9,"rank":7.914}}}`)
	check(averages+"&ignored=ugc", 200, `{"movies":{"film-1":{"average":8.4,"rank":7.555}}}`)
	check("/api/v1/ratings/averages", 400, "")
	check("/api/v1/ratings/averages?movies=film-1"+strings.Repeat(",film-1", 100), 400, "")
	check("/api/v1/ratings/averages?movies=film-1&double=metacritic", 400, "")
	check("/api/v1/ratings/movies?sort=rating&include_ended=true&minimum_rating=7.5&half=ugc", 200, "")
	check("/api/v1/ratings/movies?minimum_rating=NaN", 400, "")
	check("/api/v1/ratings/movies?minimum_rating=11", 400, "")
	check("/api/v1/ratings/movies?ignored=ugc,ugc", 400, "")
	check("/api/v1/ratings/cities/lille/programme?sort=rating", 404, "")
	check("/api/v1/cities/lille/programme?sort=rating", 400, "")
	reader.err = errors.New("unavailable")
	check("/api/v1/ratings/averages?movies=film-1", 503, "")
	check("/api/v1/ratings/movies", 503, "")
	check("/api/v1/movies/film-1/ratings", 503, "")
	check("/api/v1/ratings/examples", 503, "")
}

func TestRatingRoutesServeOnlySitePages(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	data := schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Timezone: schedule.Timezone, GeneratedAt: now, CatalogPublishedAt: now, PublicMovies: []schedule.PublicMovieRecord{
		{ID: 1, IdentityAnchorTMDBID: 42, TMDBID: 42, Title: "Dune", UpdatedAt: now},
	}}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandlerWithOptions(service, "https://messeances.fr", HandlerOptions{Ratings: &fakeRatingReader{}})
	status := func(path string, header http.Header) int {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		request.Header = header
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		return response.Code
	}
	for _, path := range []string{"/api/v1/movies/film-1/ratings", "/api/v1/ratings/examples", "/api/v1/ratings/averages?movies=film-1", "/api/v1/ratings/movies", "/api/v1/ratings/cities/lille/programme"} {
		if got := status(path, http.Header{}); got != http.StatusForbidden {
			t.Errorf("%s without headers: %d", path, got)
		}
		if got := status(path, http.Header{"Sec-Fetch-Site": {"same-origin"}}); got == http.StatusForbidden {
			t.Errorf("%s from a page: %d", path, got)
		}
	}
	for name, test := range map[string]struct {
		header http.Header
		status int
	}{
		"typed address":              {http.Header{"Sec-Fetch-Site": {"none"}}, 403},
		"other site":                 {http.Header{"Sec-Fetch-Site": {"cross-site"}}, 403},
		"subdomain":                  {http.Header{"Sec-Fetch-Site": {"same-site"}}, 403},
		"site page, API subdomain":   {http.Header{"Origin": {"https://messeances.fr"}, "Sec-Fetch-Site": {"same-site"}}, 200},
		"other subdomain page":       {http.Header{"Origin": {"https://stats.messeances.fr"}, "Sec-Fetch-Site": {"same-site"}}, 403},
		"other site page":            {http.Header{"Origin": {"https://exemple.fr"}, "Sec-Fetch-Site": {"cross-site"}}, 403},
		"hidden origin":              {http.Header{"Origin": {"null"}, "Sec-Fetch-Site": {"cross-site"}}, 403},
		"old browser, API subdomain": {http.Header{"Origin": {"https://messeances.fr"}}, 200},
		"doubled header":             {http.Header{"Sec-Fetch-Site": {"same-origin", "same-origin"}}, 403},
		"other site, copied referer": {http.Header{"Sec-Fetch-Site": {"cross-site"}, "Referer": {"https://messeances.fr/"}}, 403},
		"old browser":                {http.Header{"Referer": {"https://messeances.fr/"}}, 200},
		"old browser elsewhere":      {http.Header{"Referer": {"https://messeances.fr.example/"}}, 403},
	} {
		if got := status("/api/v1/ratings/averages?movies=film-1", test.header); got != test.status {
			t.Errorf("%s: %d, want %d", name, got, test.status)
		}
	}
	// The film list itself stays public.
	if got := status("/api/v1/movies", http.Header{}); got != http.StatusOK {
		t.Errorf("public films: %d", got)
	}
}
