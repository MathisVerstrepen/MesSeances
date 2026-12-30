package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/observability"
	"messeances/api/internal/schedule"
)

type fixtureSource struct {
	view *schedule.SnapshotView
}

func (s fixtureSource) Snapshot() *schedule.SnapshotView { return s.view }

type mutableFixtureSource struct {
	view *schedule.SnapshotView
}

func (s *mutableFixtureSource) Snapshot() *schedule.SnapshotView { return s.view }

type readinessDependencies struct {
	ping            func(context.Context) error
	currentRevision func(context.Context) (schedule.SnapshotRevision, error)
}

func (d *readinessDependencies) Ping(ctx context.Context) error {
	if d.ping != nil {
		return d.ping(ctx)
	}
	return nil
}

func (d *readinessDependencies) CurrentRevision(ctx context.Context) (schedule.SnapshotRevision, error) {
	if d.currentRevision != nil {
		return d.currentRevision(ctx)
	}
	return schedule.SnapshotRevision{ScheduleVersion: 1}, nil
}

func testHandler(t *testing.T) http.Handler {
	return testHandlerWithAdmin(t, AdminOptions{})
}

func testHandlerWithAdmin(t *testing.T, options AdminOptions) http.Handler {
	return testHandlerWithOptions(t, HandlerOptions{Admin: options})
}

func testHandlerWithOptions(t *testing.T, options HandlerOptions) http.Handler {
	t.Helper()
	data := fixtureDataset(t)
	source := fixtureSource{view: schedule.NewSnapshotView(data)}
	service, err := schedule.NewService(source, schedule.ServiceOptions{
		DefaultCity: "Lille",
		CityAliases: map[string][]string{"Lille": {"Lille", "Villeneuve d'Ascq"}},
		Now:         func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	dependencies := &readinessDependencies{}
	readinessSource := fixtureSource{view: schedule.NewSnapshotView(readinessFixtureDataset(t))}
	options.Readiness = ReadinessOptions{
		Schedule:  readinessSource,
		Database:  dependencies,
		Revisions: dependencies,
		Now: func() time.Time {
			return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC)
		},
	}
	return NewHandlerWithOptions(service, "http://localhost:3000", options)
}

func fixtureDataset(t *testing.T) schedule.Dataset {
	t.Helper()
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	showtime := func(id, theaterID, movieID, title, poster, clock string) schedule.ShowtimeRecord {
		start, err := time.ParseInLocation("2006-01-02 15:04", "2026-08-15 "+clock, location)
		if err != nil {
			t.Fatal(err)
		}
		record := schedule.ShowtimeRecord{
			ID:                "ugc-showing-" + id,
			ProviderShowingID: id,
			ServiceDate:       "2026-08-15",
			TheaterID:         theaterID,
			Movie: schedule.MovieRecord{
				ProviderID:     movieID,
				Slug:           "ugc-film-" + movieID,
				Title:          title,
				RuntimeMinutes: 100,
				PosterURL:      poster,
			},
			StartTime:       start,
			EndTime:         start.Add(100 * time.Minute),
			Language:        schedule.LanguageVOSTFR,
			ProviderVersion: string(schedule.LanguageVOSTFR),
			Format:          "2D",
			Room:            "Salle 1",
			BookingURL:      "https://www.ugc.fr/reservationSeances.html?id=" + id,
		}
		if movieID == "200" {
			record.Movie.Enrichment = &schedule.MovieEnrichment{TMDBID: 42, IMDBID: "tt1234567", Overview: "Résumé", ReleaseDate: "2026-01-02", Genres: []string{"Drame"}, PosterURL: "https://image.tmdb.org/t/p/w500/a.jpg", BackdropURL: "https://image.tmdb.org/t/p/w780/a.jpg", TrailerVFYouTubeKey: "FRoff123456", TrailerVOYouTubeKey: "ENoff123456"}
			record.Movie.Enrichment.MetacriticID = "movie/film-a"
		}
		switch id {
		case "100":
			record.Format = schedule.FormatScreenX
		case "101":
			record.Format = schedule.FormatLaserUltra
		case "102":
			record.Format = schedule.Format4DX
		}
		return record
	}
	data := schedule.Dataset{
		SchemaVersion: schedule.SchemaVersion,
		Provider:      schedule.ProviderUGC,
		Scope:         schedule.ScopeAll,
		GeneratedAt:   time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC),
		Timezone:      schedule.Timezone,
		Window:        schedule.Window{From: "2026-08-15", Through: "2026-08-15"},
		Theaters: []schedule.TheaterRecord{
			{ID: "ugc-25", ProviderID: "25", Slug: "ugc-lille", Name: "UGC Lille", Address: "1 rue de Lille", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}},
			{ID: "ugc-26", ProviderID: "26", Slug: "ugc-villeneuve", Name: "UGC Villeneuve", Address: "2 rue de Villeneuve", City: "Villeneuve d'Ascq", PostalCode: "59650", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}},
			{ID: "ugc-99", ProviderID: "99", Slug: "ugc-lyon", Name: "UGC Lyon", Address: "3 rue de Lyon", City: "Lyon", PostalCode: "69000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}},
		},
		Showtimes: []schedule.ShowtimeRecord{
			showtime("100", "ugc-25", "200", "Film A", "https://static.ugc.fr/posters/200.jpg", "12:00"),
			showtime("101", "ugc-26", "200", "Film A", "https://static.ugc.fr/posters/200.jpg", "18:00"),
			showtime("102", "ugc-99", "201", "Film B", "", "12:30"),
		},
	}
	latitude, longitude := 50.6321, 3.0612
	data.Theaters[0].Latitude, data.Theaters[0].Longitude = &latitude, &longitude
	return data
}

func readinessFixtureDataset(t *testing.T) schedule.Dataset {
	t.Helper()
	data := fixtureDataset(t)
	for index := range data.Theaters {
		data.Theaters[index].Slug = data.Theaters[index].ID
	}
	return data
}

func performRequest(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type=%q", got)
	}
	return response
}

func TestProbeContracts(t *testing.T) {
	handler := testHandler(t)
	for _, test := range []struct {
		name   string
		target string
		body   string
	}{
		{name: "liveness", target: "/healthz", body: "{\"status\":\"ok\"}\n"},
		{name: "readiness", target: "/readyz", body: "{\"status\":\"ready\"}\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := performRequest(t, handler, test.target)
			if response.Code != http.StatusOK || response.Body.String() != test.body {
				t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
			}
		})
	}
}

func originalLanguageHandler(t *testing.T, original string, canonical bool) http.Handler {
	t.Helper()
	data := readinessFixtureDataset(t)
	data.Showtimes = data.Showtimes[:1]
	record := &data.Showtimes[0]
	record.Language, record.ProviderVersion = schedule.LanguageVF, "internal-provider-version"
	record.Movie.Enrichment = &schedule.MovieEnrichment{TMDBID: 42, OriginalLanguage: original}
	if canonical {
		record.Movie.PublicMovieID = 1
		data.PublicMovies = []schedule.PublicMovieRecord{{ID: 1, IdentityAnchorProvider: schedule.ProviderUGC, IdentityAnchorSourceID: "200", TMDBID: 42, Title: "Film A", RuntimeMinutes: 100, OriginalLanguage: original, UpdatedAt: data.GeneratedAt}}
		data.MovieSources = []schedule.PublicMovieSourceRecord{{Provider: schedule.ProviderUGC, SourceMovieID: "200", SourceSlug: record.Movie.Slug, PublicMovieID: 1, Title: "Film A", RuntimeMinutes: 100}}
		record.Movie.Enrichment = &schedule.MovieEnrichment{TMDBID: 99, OriginalLanguage: "fr"}
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(service, "http://localhost:3000")
}

func TestOriginalLanguageQueryTransport(t *testing.T) {
	for _, path := range []string{
		"/api/v1/timeline?date=2026-08-15&theaters=ugc-25",
		"/api/v1/search/slot?date=2026-08-15&theaters=ugc-25&start_after=08:00&finish_before=02:00",
	} {
		for _, query := range []struct {
			suffix  string
			status  int
			present bool
		}{
			{"&language=ORIGINAL", 200, true}, {"", 200, true}, {"&language=ALL", 200, true},
			{"&language=VF", 200, true}, {"&language=VOSTFR", 200, false},
			{"&language=original", 400, false}, {"&language=", 400, false},
			{"&language=VOF", 200, true}, {"&language=VO", 400, false}, {"&language=invalid", 400, false},
			{"&language=vof", 400, false}, {"&language=%20VOF%20", 400, false}, {"&language=VOF,VOSTFR", 400, false},
		} {
			response := performRequest(t, originalLanguageHandler(t, "fr", true), path+query.suffix)
			if response.Code != query.status || strings.Contains(response.Body.String(), `"id":"ugc-showing-100"`) != query.present {
				t.Fatalf("%s%s: %d %s", path, query.suffix, response.Code, response.Body)
			}
			if query.status == 400 && !strings.Contains(response.Body.String(), `"code":"invalid_query"`) {
				t.Fatalf("invalid query contract: %s", response.Body)
			}
		}
		for _, original := range []string{"en", ""} {
			for _, language := range []string{"ORIGINAL", "VOF"} {
				response := performRequest(t, originalLanguageHandler(t, original, true), path+"&language="+language)
				if response.Code != 200 || strings.Contains(response.Body.String(), `"id":"ugc-showing-100"`) {
					t.Fatalf("canonical %q query %s should exclude VF: %d %s", original, language, response.Code, response.Body)
				}
			}
		}
	}
}

func TestOriginalLanguageMovieWireContract(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		for _, original := range []string{"fr", "en", ""} {
			vofMovies := 0
			if original == "fr" {
				vofMovies = 1
			}
			slug := "tmdb-film-42"
			if canonical {
				slug = "film-1"
			}
			for _, route := range []struct {
				path   string
				movies int
			}{
				{"/api/v1/movies", 1},
				{"/api/v1/movies/" + slug + "/showtimes?date=2026-08-15", 2},
				{"/api/v1/theaters/ugc-25/showtimes?date=2026-08-15", 2},
				{"/api/v1/timeline?date=2026-08-15&theaters=ugc-25", 1},
				{"/api/v1/search/slot?date=2026-08-15&theaters=ugc-25&start_after=08:00&finish_before=02:00", 1},
				{"/api/v1/timeline?date=2026-08-15&theaters=ugc-25&language=VOF", vofMovies},
				{"/api/v1/search/slot?date=2026-08-15&theaters=ugc-25&start_after=08:00&finish_before=02:00&language=VOF", vofMovies},
			} {
				response := performRequest(t, originalLanguageHandler(t, original, canonical), route.path)
				if response.Code != 200 {
					t.Fatalf("%s: %d %s", route.path, response.Code, response.Body)
				}
				assertOriginalLanguageWire(t, response.Body.Bytes(), original, route.movies)
				if strings.Contains(response.Body.String(), `"showtimes":[{`) || strings.Contains(response.Body.String(), `"showtime":{`) {
					if !strings.Contains(response.Body.String(), `"language":"VF"`) {
						t.Fatalf("canonical language changed: %s", response.Body)
					}
				}
			}
		}
	}
}

func TestMetacriticMovieWireContract(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		for _, id := range []string{"", "movie/film-a"} {
			data := fixtureDataset(t)
			for i := range data.Showtimes {
				if data.Showtimes[i].Movie.ProviderID == "200" {
					data.Showtimes[i].Movie.Enrichment.MetacriticID = id
					if canonical {
						data.Showtimes[i].Movie.PublicMovieID = 1
					}
				}
			}
			slug := "tmdb-film-42"
			if canonical {
				slug = "film-1"
				data.PublicMovies = []schedule.PublicMovieRecord{{ID: 1, IdentityAnchorProvider: schedule.ProviderUGC, IdentityAnchorSourceID: "200", Title: "Film A", RuntimeMinutes: 100, TMDBID: 42, MetacriticID: id, UpdatedAt: data.GeneratedAt}}
				data.MovieSources = []schedule.PublicMovieSourceRecord{{Provider: schedule.ProviderUGC, SourceMovieID: "200", SourceSlug: "ugc-film-200", PublicMovieID: 1, Title: "Film A", RuntimeMinutes: 100}}
			}
			service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
			if err != nil {
				t.Fatal(err)
			}
			handler := NewHandlerWithOptions(service, "http://localhost:3000", HandlerOptions{InternalSharedSecret: strings.Repeat("a", 64)})
			for _, path := range []string{"/api/v1/movies", "/api/v1/movies/" + slug + "/showtimes?date=2026-08-15", "/api/v1/internal/movies/" + slug + "/showtimes-bundle?date=2026-08-15", "/api/v1/internal/movies/" + slug + "/showtimes-bundle?date=2026-08-15&city=Lille"} {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
				req.Header.Set("X-Messeances-Internal-Token", strings.Repeat("a", 64))
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, req)
				if response.Code != 200 {
					t.Fatalf("%s: %d %s", path, response.Code, response.Body)
				}
				var body any
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				catalogCount := 0
				var visit func(any)
				visit = func(value any) {
					switch node := value.(type) {
					case map[string]any:
						if _, movie := node["runtime_minutes"]; movie {
							value, present := node["metacritic_id"]
							if _, catalog := node["imdb_id"]; catalog {
								catalogCount++
								want := any(nil)
								if node["tmdb_id"] == float64(42) && id != "" {
									want = id
								}
								if !present || value != want {
									t.Fatalf("wrong Metacritic field: %v", node)
								}
							} else if present {
								t.Fatal("lightweight Movie expanded")
							}
						}
						for _, child := range node {
							visit(child)
						}
					case []any:
						for _, child := range node {
							visit(child)
						}
					}
				}
				visit(body)
				if catalogCount == 0 {
					t.Fatal("no catalog movies selected")
				}
			}
		}
	}
}

func assertOriginalLanguageWire(t *testing.T, body []byte, original string, wantMovies int) {
	t.Helper()
	if strings.Contains(string(body), "provider_version") || strings.Contains(string(body), "internal-provider-version") {
		t.Fatalf("provider version leaked: %s", body)
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	count := 0
	var visit func(any)
	visit = func(value any) {
		switch node := value.(type) {
		case map[string]any:
			if _, movie := node["runtime_minutes"]; movie {
				count++
				language, exists := node["original_language"]
				if !exists || original == "" && language != nil || original != "" && language != original {
					t.Fatalf("missing/wrong nullable original_language: want=%q movie=%v", original, node)
				}
			}
			for _, child := range node {
				visit(child)
			}
		case []any:
			for _, child := range node {
				visit(child)
			}
		}
	}
	visit(decoded)
	if count != wantMovies {
		t.Fatalf("movie count=%d want=%d body=%s", count, wantMovies, body)
	}
}

func TestRequestIDValidationGenerationAndResponsePropagation(t *testing.T) {
	handler := testHandler(t)
	valid := strings.Repeat("0123456789abcdef", 2)
	tests := []struct {
		name    string
		values  []string
		want    string
		replace bool
	}{
		{name: "valid", values: []string{valid}, want: valid},
		{name: "missing", replace: true},
		{name: "short", values: []string{"abc"}, replace: true},
		{name: "uppercase", values: []string{strings.ToUpper(valid)}, replace: true},
		{name: "whitespace", values: []string{" " + valid}, replace: true},
		{name: "duplicate", values: []string{valid, valid}, replace: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
			for _, value := range test.values {
				request.Header.Add(requestIDHeader, value)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			got := response.Header().Get(requestIDHeader)
			if response.Code != http.StatusOK || !lowerHexString(got, 32) || (!test.replace && got != test.want) || (test.replace && got == test.want && test.want != "") {
				t.Fatalf("status=%d request ID=%q", response.Code, got)
			}
		})
	}
}

func TestRequestMetadataFlowsToBoundedCompletionLogs(t *testing.T) {
	requestID := "0123456789abcdef0123456789abcdef"
	clientAddress := "198.51.100.44"
	var logs bytes.Buffer
	handler := testHandlerWithOptions(t, HandlerOptions{
		Admin:             AdminOptions{Logger: observability.NewLogger(&logs)},
		TrustedProxyCIDRs: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
	})
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	headers.Set("X-Forwarded-For", clientAddress)
	headers.Set("Authorization", "Bearer synthetic-authorization")
	headers.Set("X-Synthetic-Secret", "synthetic-header-value")
	response := requestFrom(t, handler, http.MethodGet, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15", "127.0.0.1:4000", headers)
	output := logs.String()
	if response.Code != http.StatusOK || response.Header().Get(requestIDHeader) != requestID || !strings.Contains(output, `"request_id":"`+requestID+`"`) || !strings.Contains(output, `"rate_limit_key_class":"forwarded_client"`) {
		t.Fatalf("status=%d response ID=%q logs=%q", response.Code, response.Header().Get(requestIDHeader), output)
	}
	for _, forbidden := range []string{clientAddress, "synthetic-authorization", "synthetic-header-value", "tmdb-film-42", "2026-08-15"} {
		if strings.Contains(output, forbidden) {
			t.Fatalf("logs contain forbidden marker %q: %q", forbidden, output)
		}
	}
}

func TestInternalServiceHeaderIsNotBrowserCORSAllowed(t *testing.T) {
	handler := testHandlerWithOptions(t, HandlerOptions{InternalSharedSecret: strings.Repeat("a", 64)})
	request := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/api/v1/movies", nil)
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	request.Header.Set("Access-Control-Request-Headers", internalServiceTokenHeader)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if strings.Contains(strings.ToLower(response.Header().Get("Access-Control-Allow-Headers")), strings.ToLower(internalServiceTokenHeader)) || response.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("status=%d allowed headers=%q", response.Code, response.Header().Get("Access-Control-Allow-Headers"))
	}
}

func TestInternalMovieShowtimesBundleAuthenticationAndTransport(t *testing.T) {
	secret := strings.Repeat("a", 64)
	target := "/api/v1/internal/movies/tmdb-film-42/showtimes-bundle?date=2026-08-15&city=Lille"
	configured := testHandlerWithOptions(t, HandlerOptions{InternalSharedSecret: secret})

	unauthorized := requestFrom(t, configured, http.MethodGet, target, "192.0.2.10:1234", nil)
	assertAPIError(t, unauthorized, http.StatusUnauthorized, "unauthorized", "Non autorisé.")

	unconfigured := requestFrom(t, testHandler(t), http.MethodGet, target, "192.0.2.10:1234", http.Header{internalServiceTokenHeader: {secret}})
	assertAPIError(t, unconfigured, http.StatusServiceUnavailable, "internal_service_unavailable", "Service interne indisponible.")

	response := requestFrom(t, configured, http.MethodGet, target, "192.0.2.10:1234", http.Header{internalServiceTokenHeader: {secret}})
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
	}
	var payload movieShowtimesBundle
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Scoped.Movie.Slug != "tmdb-film-42" || payload.Nationwide.Movie.Slug != "tmdb-film-42" || len(payload.Scoped.Theaters) != 2 || len(payload.Nationwide.Theaters) != 2 {
		t.Fatalf("payload=%+v", payload)
	}

	fallback := requestFrom(t, configured, http.MethodGet, "/api/v1/internal/movies/tmdb-film-42/showtimes-bundle?date=2027-01-01&city=Lille&fallback=next", "192.0.2.10:1234", http.Header{internalServiceTokenHeader: {secret}})
	if fallback.Code != http.StatusOK || fallback.Body.String() != response.Body.String() {
		t.Fatalf("fallback status=%d body=%q", fallback.Code, fallback.Body.String())
	}
	public := performRequest(t, configured, "/api/v1/movies/tmdb-film-42/showtimes?date=2027-01-01&fallback=next")
	if public.Code != http.StatusOK || !strings.Contains(public.Body.String(), `"date":"2026-08-15"`) {
		t.Fatalf("public fallback status=%d body=%q", public.Code, public.Body.String())
	}
	invalidFallback := performRequest(t, configured, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&fallback=previous")
	if invalidFallback.Code != http.StatusBadRequest || !strings.Contains(invalidFallback.Body.String(), `"code":"invalid_query"`) {
		t.Fatalf("invalid fallback status=%d body=%q", invalidFallback.Code, invalidFallback.Body.String())
	}

	invalidDate := requestFrom(t, configured, http.MethodGet, "/api/v1/internal/movies/tmdb-film-42/showtimes-bundle?date=invalid&city=Lille", "192.0.2.10:1234", http.Header{internalServiceTokenHeader: {secret}})
	if invalidDate.Code != http.StatusBadRequest || !strings.Contains(invalidDate.Body.String(), `"code":"invalid_query"`) {
		t.Fatalf("invalid date status=%d body=%q", invalidDate.Code, invalidDate.Body.String())
	}
}

func TestPublicScheduleReadsRequireSnapshot(t *testing.T) {
	source := &mutableFixtureSource{}
	service, err := schedule.NewService(source, schedule.ServiceOptions{Now: func() time.Time {
		return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC)
	}})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service, "http://localhost:3000")
	wantBody := "{\"error\":{\"code\":\"schedule_unavailable\",\"message\":\"Les horaires ne sont pas encore disponibles.\"}}\n"
	for _, target := range []string{
		"/api/v1/timeline?date=invalid",
		"/api/v1/theaters",
		"/api/v1/theaters/unknown/showtimes?date=invalid",
		"/api/v1/cities",
		"/api/v1/cities/unknown",
		"/api/v1/movies?page=invalid",
		"/api/v1/movies/unknown/showtimes?date=invalid",
		"/api/v1/search/slot?date=invalid",
	} {
		t.Run(target, func(t *testing.T) {
			response := performRequest(t, handler, target)
			if response.Code != http.StatusServiceUnavailable || response.Body.String() != wantBody || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d cache=%q body=%q", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
		})
	}
	health := performRequest(t, handler, "/healthz")
	if health.Code != http.StatusOK || health.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("health status=%d body=%q", health.Code, health.Body.String())
	}
}

func TestScheduleAvailabilityPrecedesRateLimitAndTransitionsInProcess(t *testing.T) {
	now := time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC)
	source := &mutableFixtureSource{}
	service, err := schedule.NewService(source, schedule.ServiceOptions{
		DefaultCity: "Lille",
		CityAliases: map[string][]string{"Lille": {"Lille", "Villeneuve d'Ascq"}},
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandlerWithOptions(service, "http://localhost:3000", HandlerOptions{RateLimitClock: func() time.Time { return now }})
	for request := 0; request < expensiveReadBurst+1; request++ {
		response := requestFrom(t, handler, http.MethodGet, "/api/v1/timeline?date=2026-08-15", "192.0.2.1:1234", nil)
		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf("pending request=%d status=%d body=%q", request, response.Code, response.Body.String())
		}
	}
	source.view = schedule.NewSnapshotView(fixtureDataset(t))
	response := requestFrom(t, handler, http.MethodGet, "/api/v1/timeline?date=2026-08-15", "192.0.2.1:1234", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("post-publication status=%d body=%q", response.Code, response.Body.String())
	}
}

func TestPendingSnapshotReadinessSkipsDatabaseChecks(t *testing.T) {
	source := &mutableFixtureSource{}
	checks := 0
	dependencies := &readinessDependencies{
		ping: func(context.Context) error {
			checks++
			return nil
		},
		currentRevision: func(context.Context) (schedule.SnapshotRevision, error) {
			checks++
			return schedule.SnapshotRevision{ScheduleVersion: 1}, nil
		},
	}
	handler := NewHandlerWithOptions(nil, "http://localhost:3000", HandlerOptions{Readiness: ReadinessOptions{
		Schedule: source, Database: dependencies, Revisions: dependencies, Now: time.Now,
	}})
	response := performRequest(t, handler, "/readyz")
	if response.Code != http.StatusServiceUnavailable || response.Body.String() != "{\"status\":\"not_ready\"}\n" || checks != 0 {
		t.Fatalf("status=%d checks=%d body=%q", response.Code, checks, response.Body.String())
	}
}

func TestReadinessRejectsUnusableOrUnfreshMemory(t *testing.T) {
	now := time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		source schedule.Source
		mutate func(*schedule.Dataset)
		now    time.Time
	}{
		{name: "missing source"},
		{name: "nil snapshot", source: fixtureSource{}},
		{name: "incomplete snapshot", mutate: func(data *schedule.Dataset) { data.Showtimes = nil }},
		{name: "stale snapshot", mutate: func(data *schedule.Dataset) { data.GeneratedAt = now.Add(-24*time.Hour - time.Nanosecond) }},
		{name: "future snapshot", mutate: func(data *schedule.Dataset) { data.GeneratedAt = now.Add(time.Nanosecond) }},
		{name: "before Paris window", now: time.Date(2026, 8, 14, 21, 0, 0, 0, time.UTC)},
		{name: "after Paris window", now: time.Date(2026, 8, 15, 22, 0, 0, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testNow := test.now
			if testNow.IsZero() {
				testNow = now
			}
			source := test.source
			if source == nil && test.name != "missing source" {
				data := readinessFixtureDataset(t)
				data.GeneratedAt = testNow.Add(-time.Hour)
				if test.mutate != nil {
					test.mutate(&data)
				}
				source = fixtureSource{view: schedule.NewSnapshotView(data)}
			}
			dependencies := &readinessDependencies{}
			handler := NewHandlerWithOptions(nil, "http://localhost:3000", HandlerOptions{Readiness: ReadinessOptions{
				Schedule: source, Database: dependencies, Revisions: dependencies, Now: func() time.Time { return testNow },
			}})
			response := performRequest(t, handler, "/readyz")
			if response.Code != http.StatusServiceUnavailable || response.Body.String() != "{\"status\":\"not_ready\"}\n" {
				t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
			}
		})
	}
}

func TestReadinessRejectsDatabaseFailuresAndInvalidRevisions(t *testing.T) {
	secret := "sensitive-database-detail"
	tests := []struct {
		name         string
		ping         func(context.Context) error
		revision     schedule.SnapshotRevision
		revisionErr  error
		wantStatus   int
		wantResponse string
	}{
		{name: "ping failure", ping: func(context.Context) error { return errors.New(secret) }, wantStatus: http.StatusServiceUnavailable, wantResponse: "not_ready"},
		{name: "revision failure", revisionErr: errors.New(secret), wantStatus: http.StatusServiceUnavailable, wantResponse: "not_ready"},
		{name: "missing schedule revision", revision: schedule.SnapshotRevision{}, wantStatus: http.StatusServiceUnavailable, wantResponse: "not_ready"},
		{name: "negative enrichment revision", revision: schedule.SnapshotRevision{ScheduleVersion: 1, EnrichmentVersion: -1}, wantStatus: http.StatusServiceUnavailable, wantResponse: "not_ready"},
		{name: "negative location revision", revision: schedule.SnapshotRevision{ScheduleVersion: 1, TheaterLocationVersion: -1}, wantStatus: http.StatusServiceUnavailable, wantResponse: "not_ready"},
		{name: "database revision may differ", revision: schedule.SnapshotRevision{ScheduleVersion: 99, EnrichmentVersion: 2, TheaterLocationVersion: 3}, wantStatus: http.StatusOK, wantResponse: "ready"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := readinessFixtureDataset(t)
			source := fixtureSource{view: schedule.NewSnapshotView(data, schedule.SnapshotRevision{ScheduleVersion: 7})}
			dependencies := &readinessDependencies{
				ping: test.ping,
				currentRevision: func(context.Context) (schedule.SnapshotRevision, error) {
					return test.revision, test.revisionErr
				},
			}
			handler := NewHandlerWithOptions(nil, "http://localhost:3000", HandlerOptions{Readiness: ReadinessOptions{
				Schedule: source, Database: dependencies, Revisions: dependencies,
				Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) },
			}})
			response := performRequest(t, handler, "/readyz")
			if response.Code != test.wantStatus || response.Body.String() != "{\"status\":\""+test.wantResponse+"\"}\n" || strings.Contains(response.Body.String(), secret) {
				t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
			}
		})
	}
}

func TestReadinessBoundsDatabaseChecksAndHonorsCancellation(t *testing.T) {
	data := readinessFixtureDataset(t)
	source := fixtureSource{view: schedule.NewSnapshotView(data)}
	checks := 0
	checkContext := func(ctx context.Context) error {
		checks++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > readinessDatabaseTimeout {
			t.Errorf("database context deadline=%v ok=%t", deadline, ok)
		}
		return nil
	}
	dependencies := &readinessDependencies{
		ping: checkContext,
		currentRevision: func(ctx context.Context) (schedule.SnapshotRevision, error) {
			if err := checkContext(ctx); err != nil {
				return schedule.SnapshotRevision{}, err
			}
			return schedule.SnapshotRevision{ScheduleVersion: 1}, nil
		},
	}
	handler := NewHandlerWithOptions(nil, "http://localhost:3000", HandlerOptions{Readiness: ReadinessOptions{
		Schedule: source, Database: dependencies, Revisions: dependencies,
		Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) },
	}})
	response := performRequest(t, handler, "/readyz")
	if response.Code != http.StatusOK || checks != 2 {
		t.Fatalf("status=%d checks=%d body=%q", response.Code, checks, response.Body.String())
	}

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	canceledChecks := 0
	dependencies.ping = func(ctx context.Context) error {
		canceledChecks++
		return ctx.Err()
	}
	request := httptest.NewRequestWithContext(canceledCtx, http.MethodGet, "/readyz", nil)
	canceledResponse := httptest.NewRecorder()
	handler.ServeHTTP(canceledResponse, request)
	if canceledResponse.Code != http.StatusServiceUnavailable || canceledChecks != 1 || canceledResponse.Body.String() != "{\"status\":\"not_ready\"}\n" {
		t.Fatalf("status=%d checks=%d body=%q", canceledResponse.Code, canceledChecks, canceledResponse.Body.String())
	}
}

func TestHealthzIgnoresReadinessDependencies(t *testing.T) {
	calls := 0
	dependencies := &readinessDependencies{ping: func(context.Context) error {
		calls++
		return errors.New("database unavailable")
	}}
	handler := NewHandlerWithOptions(nil, "http://localhost:3000", HandlerOptions{Readiness: ReadinessOptions{Database: dependencies, Revisions: dependencies}})
	response := performRequest(t, handler, "/healthz")
	if response.Code != http.StatusOK || response.Body.String() != "{\"status\":\"ok\"}\n" || calls != 0 {
		t.Fatalf("status=%d calls=%d body=%q", response.Code, calls, response.Body.String())
	}
}

func TestMetricsIsPublicAndGETOnly(t *testing.T) {
	handler := testHandler(t)
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	if get.Code != http.StatusOK || !strings.HasPrefix(get.Header().Get("Content-Type"), "text/plain") || !strings.Contains(get.Body.String(), "go_info") {
		t.Fatalf("GET status=%d content-type=%q body=%q", get.Code, get.Header().Get("Content-Type"), get.Body.String())
	}
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), method, "/metrics", nil))
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("method=%s status=%d body=%q", method, response.Code, response.Body.String())
		}
	}
}

func TestPanicRecoveryRedactsPanicRequestAndHeaders(t *testing.T) {
	secret := "synthetic-secret"
	var logs bytes.Buffer
	logger := observability.NewLogger(&logs)
	handler := recoverJSON(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(secret) }))
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/anything?token="+secret, nil)
	request.Header.Set("Authorization", "Bearer "+secret)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	combined := response.Body.String() + logs.String()
	if response.Code != http.StatusInternalServerError || strings.Contains(combined, secret) || !strings.Contains(logs.String(), `"error_code":"internal_failure"`) {
		t.Fatalf("status=%d body=%q logs=%q", response.Code, response.Body.String(), logs.String())
	}
}

func TestTheatersTransport(t *testing.T) {
	handler := testHandler(t)
	response := performRequest(t, handler, "/api/v1/theaters?city=lille")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var theaters []schedule.TheaterCatalogItem
	if err := json.Unmarshal(response.Body.Bytes(), &theaters); err != nil {
		t.Fatal(err)
	}
	if len(theaters) == 0 || !reflect.DeepEqual(theaters[0].AvailableFormats, []schedule.Format{schedule.FormatScreenX}) {
		t.Fatalf("directory formats missing: %+v", theaters)
	}
	if len(theaters) != 2 || theaters[0].ID != "ugc-25" || theaters[1].ID != "ugc-26" || theaters[0].PostalCode != "59000" || theaters[0].Provider != schedule.ProviderUGC || theaters[0].CitySlug != "lille" || theaters[1].CitySlug != "villeneuve-d-ascq" || theaters[0].Latitude == nil || *theaters[0].Latitude != 50.6321 || theaters[0].Longitude == nil || *theaters[0].Longitude != 3.0612 || theaters[1].Latitude != nil || theaters[1].Longitude != nil || !strings.Contains(response.Body.String(), `"latitude":null,"longitude":null`) {
		t.Fatalf("theaters=%+v", theaters)
	}

	empty := performRequest(t, handler, "/api/v1/theaters?chain=pathe")
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatalf("non-UGC status=%d body=%s", empty.Code, empty.Body.String())
	}
}

func TestCitiesTransportContracts(t *testing.T) {
	handler := testHandler(t)
	inventory := performRequest(t, handler, "/api/v1/cities")
	wantInventory := "{\"generated_at\":\"2026-08-14T12:00:00Z\",\"items\":[{\"name\":\"Lille\",\"slug\":\"lille\",\"theaters\":[{\"provider\":\"ugc\",\"id\":\"ugc-25\",\"slug\":\"ugc-lille\",\"name\":\"UGC Lille\"}]},{\"name\":\"Lyon\",\"slug\":\"lyon\",\"theaters\":[{\"provider\":\"ugc\",\"id\":\"ugc-99\",\"slug\":\"ugc-lyon\",\"name\":\"UGC Lyon\"}]},{\"name\":\"Villeneuve d'Ascq\",\"slug\":\"villeneuve-d-ascq\",\"theaters\":[{\"provider\":\"ugc\",\"id\":\"ugc-26\",\"slug\":\"ugc-villeneuve\",\"name\":\"UGC Villeneuve\"}]}]}\n"
	if inventory.Code != http.StatusOK || inventory.Body.String() != wantInventory {
		t.Fatalf("inventory status=%d body=%s", inventory.Code, inventory.Body.String())
	}

	detail := performRequest(t, handler, "/api/v1/cities/lille")
	if detail.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(detail.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sortedKeys(payload), []string{"city", "discovery", "generated_at", "movies", "theaters"}) || payload["generated_at"] != "2026-08-14T12:00:00Z" {
		t.Fatalf("detail root=%+v", payload)
	}
	city := payload["city"].(map[string]any)
	theaters := payload["theaters"].([]any)
	movies := payload["movies"].([]any)
	if !reflect.DeepEqual(city, map[string]any{"name": "Lille", "slug": "lille"}) || len(theaters) != 1 || theaters[0].(map[string]any)["city_slug"] != "lille" || len(movies) != 1 || movies[0].(map[string]any)["slug"] != "tmdb-film-42" {
		t.Fatalf("detail=%+v", payload)
	}
	if _, exists := theaters[0].(map[string]any)["latitude"]; exists {
		t.Fatal("city detail unexpectedly exposes theater coordinates")
	}
	assertAPIError(t, performRequest(t, handler, "/api/v1/cities/Lille"), http.StatusNotFound, "not_found", "Ville introuvable.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/cities/inconnue"), http.StatusNotFound, "not_found", "Ville introuvable.")
}

func TestCityProgrammeTransportContracts(t *testing.T) {
	handler := testHandler(t)
	response := performRequest(t, handler, "/api/v1/cities/lille/programme?date=2026-08-15&days=2&selection=all&theaters=ugc-25&language=VOSTFR&start_after=12:00&start_before=02:00&exclude_types=activity&sort=title&limit=5")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var programme schedule.CityProgramme
	if err := json.Unmarshal(response.Body.Bytes(), &programme); err != nil {
		t.Fatal(err)
	}
	if programme.City.Slug != "lille" || programme.Through != "2026-08-16" || programme.Total != 1 || len(programme.Items) != 1 || programme.Items[0].Movie.Slug != "tmdb-film-42" || len(programme.Items[0].Theaters[0].Showtimes) != 1 {
		t.Fatalf("programme=%+v", programme)
	}
	if !strings.Contains(response.Body.String(), "\"cycles\":[]") || !strings.Contains(response.Body.String(), "\"other_movies\":[]") {
		t.Fatalf("empty lists must be arrays: %s", response.Body.String())
	}
	assertAPIError(t, performRequest(t, handler, "/api/v1/cities/inconnue/programme"), http.StatusNotFound, "not_found", "Ville introuvable.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/cities/lille/programme?days=semaine"), http.StatusBadRequest, "invalid_query", "Le paramètre days doit être un entier positif.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/cities/lille/programme?sort=random"), http.StatusBadRequest, "invalid_query", "Le paramètre sort doit être showtimes, next, title ou cycles.")
}

func TestTheaterShowtimesTransportContracts(t *testing.T) {
	handler := testHandler(t)
	response := performRequest(t, handler, "/api/v1/theaters/ugc-lille/showtimes")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sortedKeys(payload), []string{"available_formats", "date", "discovery", "generated_at", "showtimes", "technologies", "theater", "timezone"}) || payload["generated_at"] != "2026-08-14T12:00:00Z" || payload["timezone"] != schedule.Timezone || payload["date"] != "2026-08-15" {
		t.Fatalf("payload=%+v", payload)
	}
	if !reflect.DeepEqual(payload["available_formats"], []any{"SCREENX"}) {
		t.Fatalf("available_formats=%v", payload["available_formats"])
	}
	theater := payload["theater"].(map[string]any)
	showtimes := payload["showtimes"].([]any)
	if theater["slug"] != "ugc-lille" || theater["city_slug"] != "lille" || len(showtimes) != 1 || showtimes[0].(map[string]any)["id"] != "ugc-showing-100" {
		t.Fatalf("payload=%+v", payload)
	}
	if _, exists := theater["latitude"]; exists {
		t.Fatal("theater showtimes unexpectedly exposes coordinates")
	}
	empty := performRequest(t, handler, "/api/v1/theaters/ugc-lille/showtimes?date=2027-01-01")
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"date":"2027-01-01","showtimes":[]`) {
		t.Fatalf("empty status=%d body=%s", empty.Code, empty.Body.String())
	}
	assertAPIError(t, performRequest(t, handler, "/api/v1/theaters/ugc-lille/showtimes?date=15-08-2026"), http.StatusBadRequest, "invalid_query", "Le paramètre date doit respecter le format YYYY-MM-DD.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/theaters/ugc-lille/showtimes?date="), http.StatusBadRequest, "invalid_query", "Le paramètre date est requis.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/theaters/UGC-lille/showtimes"), http.StatusNotFound, "not_found", "Cinéma introuvable.")
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func TestTheatersKinepolisChainAndCombinedProviderDTOs(t *testing.T) {
	location, _ := time.LoadLocation(schedule.Timezone)
	start := time.Date(2026, 8, 15, 20, 0, 0, 0, location)
	ugc := schedule.TheaterRecord{Provider: schedule.ProviderUGC, ID: "ugc-25", ProviderID: "25", Slug: "ugc-25", Name: "UGC Lille", Address: "Lille", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}}
	kine := schedule.TheaterRecord{Provider: schedule.ProviderKinepolis, ID: "kinepolis-LOM", ProviderID: "LOM", Slug: "kinepolis-LOM", Name: "Kinepolis Lomme", City: "Lomme", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{}}
	data := schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Provider: schedule.ProviderCombined, Scope: schedule.ScopeAll, GeneratedAt: time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC), Timezone: schedule.Timezone, Window: schedule.Window{From: "2026-08-15", Through: "2026-08-15"}, Theaters: []schedule.TheaterRecord{ugc, kine}, Showtimes: []schedule.ShowtimeRecord{{Provider: schedule.ProviderUGC, ID: "ugc-showing-1", ProviderShowingID: "1", ServiceDate: "2026-08-15", TheaterID: "ugc-25", Movie: schedule.MovieRecord{Provider: schedule.ProviderUGC, ProviderID: "1", Slug: "ugc-film-1", Title: "Film partagé", RuntimeMinutes: 90, Enrichment: &schedule.MovieEnrichment{TMDBID: 42}}, StartTime: start, EndTime: start.Add(90 * time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: "2D", BookingURL: "https://www.ugc.fr/reservationSeances.html?id=1"}, {Provider: schedule.ProviderKinepolis, ID: "kinepolis-showing-VS1", ProviderShowingID: "VS1", ServiceDate: "2026-08-15", TheaterID: "kinepolis-LOM", Movie: schedule.MovieRecord{Provider: schedule.ProviderKinepolis, ProviderID: "HO1", Slug: "kinepolis-film-HO1", Title: "Film partagé", RuntimeMinutes: 100, Enrichment: &schedule.MovieEnrichment{TMDBID: 42}}, StartTime: start, EndTime: start.Add(100 * time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: "IMAX", BookingURL: "https://kinepolis.fr/direct-vista-redirect/VS1/0/LOM/0"}}}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service, "http://localhost:3000")
	response := performRequest(t, handler, "/api/v1/theaters?chain=kinepolis")
	var theaters []schedule.TheaterCatalogItem
	if err := json.Unmarshal(response.Body.Bytes(), &theaters); err != nil {
		t.Fatal(err)
	}
	if len(theaters) != 1 || theaters[0].Provider != schedule.ProviderKinepolis {
		t.Fatalf("theaters=%+v", theaters)
	}
	combined := performRequest(t, handler, "/api/v1/theaters")
	if !strings.Contains(combined.Body.String(), `"provider":"ugc"`) || !strings.Contains(combined.Body.String(), `"provider":"kinepolis"`) {
		t.Fatalf("combined=%s", combined.Body.String())
	}
	timeline := performRequest(t, handler, "/api/v1/timeline?date=2026-08-15&theaters=kinepolis-LOM")
	if !strings.Contains(timeline.Body.String(), `"provider":"kinepolis"`) || !strings.Contains(timeline.Body.String(), `"slug":"tmdb-film-42"`) {
		t.Fatalf("timeline=%s", timeline.Body.String())
	}
	catalog := performRequest(t, handler, "/api/v1/movies?page_size=1")
	var movies schedule.MovieCatalog
	if err := json.Unmarshal(catalog.Body.Bytes(), &movies); err != nil {
		t.Fatal(err)
	}
	if catalog.Code != http.StatusOK || movies.Total != 1 || len(movies.Items) != 1 || movies.Items[0].Slug != "tmdb-film-42" {
		t.Fatalf("catalog status=%d payload=%+v", catalog.Code, movies)
	}
	detail := performRequest(t, handler, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15")
	var movieSchedule schedule.MovieSchedule
	if err := json.Unmarshal(detail.Body.Bytes(), &movieSchedule); err != nil {
		t.Fatal(err)
	}
	if detail.Code != http.StatusOK || len(movieSchedule.Theaters) != 2 {
		t.Fatalf("detail status=%d payload=%+v", detail.Code, movieSchedule)
	}
	want := map[string]struct {
		provider schedule.Provider
		booking  string
	}{"ugc-showing-1": {schedule.ProviderUGC, "https://www.ugc.fr/reservationSeances.html?id=1"}, "kinepolis-showing-VS1": {schedule.ProviderKinepolis, "https://kinepolis.fr/direct-vista-redirect/VS1/0/LOM/0"}}
	for _, theater := range movieSchedule.Theaters {
		for _, showtime := range theater.Showtimes {
			expected, exists := want[showtime.ID]
			if !exists || showtime.Provider != expected.provider || showtime.Movie.Slug != "tmdb-film-42" || showtime.BookingURL == nil || *showtime.BookingURL != expected.booking {
				t.Fatalf("showtime=%+v", showtime)
			}
			delete(want, showtime.ID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing showtimes=%+v", want)
	}
	for _, slug := range []string{"ugc-film-1", "kinepolis-film-HO1"} {
		obsolete := performRequest(t, handler, "/api/v1/movies/"+slug+"/showtimes?date=2026-08-15")
		assertAPIError(t, obsolete, http.StatusNotFound, "not_found", "Film introuvable.")
	}
}

func TestTimelineMediaTransportAndContractIsolation(t *testing.T) {
	handler := testHandler(t)
	response := performRequest(t, handler, "/api/v1/timeline?date=2026-08-15&theaters=ugc-25,ugc-26,ugc-99")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	theaters := payload["theaters"].([]any)
	matched := theaters[0].(map[string]any)["showtimes"].([]any)[0].(map[string]any)
	repeated := theaters[1].(map[string]any)["showtimes"].([]any)[0].(map[string]any)
	unmatched := theaters[2].(map[string]any)["showtimes"].([]any)[0].(map[string]any)
	if matched["backdrop_url"] != "https://image.tmdb.org/t/p/w780/a.jpg" || unmatched["backdrop_url"] != nil {
		t.Fatalf("matched=%+v unmatched=%+v", matched, unmatched)
	}
	if matched["poster_url"] != "https://image.tmdb.org/t/p/w500/a.jpg" || repeated["poster_url"] != "https://image.tmdb.org/t/p/w500/a.jpg" || unmatched["poster_url"] != nil {
		t.Fatalf("matched=%+v repeated=%+v unmatched=%+v", matched, repeated, unmatched)
	}
	if _, exists := unmatched["poster_url"]; !exists {
		t.Fatalf("nullable poster field omitted: %+v", unmatched)
	}
	if movie := matched["movie"].(map[string]any); hasAnyKey(movie, "backdrop_url", "poster_url") {
		t.Fatalf("nested movie gained timeline media: %+v", movie)
	}
	if matched["start_offset_minutes"] != float64(240) || matched["duration_minutes"] != float64(100) {
		t.Fatalf("timeline timing changed: %+v", matched)
	}
	slotResponse := performRequest(t, handler, "/api/v1/search/slot?theaters=ugc-25,ugc-99&date=2026-08-15&start_after=12:00&finish_before=15:00&buffer_ads=0")
	if slotResponse.Code != http.StatusOK {
		t.Fatalf("slot status=%d body=%s", slotResponse.Code, slotResponse.Body.String())
	}
	var slots []map[string]any
	if err := json.Unmarshal(slotResponse.Body.Bytes(), &slots); err != nil {
		t.Fatal(err)
	}
	if len(slots) != 2 || slots[0]["poster_url"] != "https://image.tmdb.org/t/p/w500/a.jpg" || slots[0]["backdrop_url"] != "https://image.tmdb.org/t/p/w780/a.jpg" {
		t.Fatalf("matched slot media=%+v", slots)
	}
	if poster, exists := slots[1]["poster_url"]; !exists || poster != nil {
		t.Fatalf("missing slot poster must serialize as explicit null: %+v", slots[1])
	}
	if backdrop, exists := slots[1]["backdrop_url"]; !exists || backdrop != nil {
		t.Fatalf("missing slot backdrop must serialize as explicit null: %+v", slots[1])
	}
	if showtime := slots[0]["showtime"].(map[string]any); hasAnyKey(showtime, "poster_url", "backdrop_url") || hasAnyKey(showtime["movie"].(map[string]any), "poster_url", "backdrop_url") {
		t.Fatalf("slot media leaked into nested showtime: %+v", showtime)
	}
	movieResponse := performRequest(t, handler, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15")
	if movieResponse.Code != http.StatusOK {
		t.Fatalf("movie showtimes status=%d body=%s", movieResponse.Code, movieResponse.Body.String())
	}
	var moviePayload map[string]any
	if err := json.Unmarshal(movieResponse.Body.Bytes(), &moviePayload); err != nil {
		t.Fatal(err)
	}
	movieShowtime := moviePayload["theaters"].([]any)[0].(map[string]any)["showtimes"].([]any)[0].(map[string]any)
	if moviePayload["backdrop_url"] != "https://image.tmdb.org/t/p/w780/a.jpg" {
		t.Fatalf("movie showtimes root backdrop=%+v", moviePayload)
	}
	if hasAnyKey(movieShowtime, "poster_url", "backdrop_url", "start_offset_minutes", "duration_minutes") {
		t.Fatalf("timeline fields leaked to movie showtime: %+v", movieShowtime)
	}
	if hasAnyKey(moviePayload["movie"].(map[string]any), "backdrop_url") {
		t.Fatalf("backdrop leaked to movie catalog item: %+v", moviePayload["movie"])
	}
	catalogResponse := performRequest(t, handler, "/api/v1/movies?page_size=2")
	if catalogResponse.Code != http.StatusOK || strings.Contains(catalogResponse.Body.String(), "backdrop_url") {
		t.Fatalf("backdrop leaked to catalog: status=%d body=%s", catalogResponse.Code, catalogResponse.Body.String())
	}
}

func hasAnyKey(values map[string]any, keys ...string) bool {
	for _, key := range keys {
		if _, exists := values[key]; exists {
			return true
		}
	}
	return false
}

func TestMoviesTransport(t *testing.T) {
	handler := testHandler(t)
	wantGeneratedAt := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	response := performRequest(t, handler, "/api/v1/movies?search=film&page=1&page_size=1")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var catalog schedule.MovieCatalog
	if err := json.Unmarshal(response.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if !catalog.GeneratedAt.Equal(wantGeneratedAt) || catalog.Page != 1 || catalog.PageSize != 1 || catalog.Total != 2 || len(catalog.Items) != 1 || catalog.Items[0].Slug != "tmdb-film-42" || catalog.Items[0].ShowtimeCount != 2 || catalog.Items[0].PosterURL == nil || catalog.Items[0].TMDBID == nil || *catalog.Items[0].TMDBID != 42 || catalog.Items[0].IMDBID == nil || *catalog.Items[0].IMDBID != "tt1234567" || catalog.Items[0].TrailerVFYouTubeKey == nil || *catalog.Items[0].TrailerVFYouTubeKey != "FRoff123456" || catalog.Items[0].TrailerVOYouTubeKey == nil || *catalog.Items[0].TrailerVOYouTubeKey != "ENoff123456" || len(catalog.Items[0].Genres) != 1 {
		t.Fatalf("catalog=%+v", catalog)
	}
	if catalog.Items[0].Trailer == nil || catalog.Items[0].Trailer.Source != "tmdb" || catalog.Items[0].Trailer.Type != "youtube" {
		t.Fatal("resolved TMDB trailer absent")
	}
	if !strings.Contains(response.Body.String(), `"generated_at":"2026-08-14T12:00:00Z"`) {
		t.Fatalf("snapshot timestamp missing from catalog transport: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), `"movie":{"slug":"tmdb-film-42","tmdb_id"`) {
		t.Fatal("nested movie contract unexpectedly enriched")
	}
	all := performRequest(t, handler, "/api/v1/movies?page_size=2")
	if !strings.Contains(all.Body.String(), `"tmdb_id":null,"imdb_id":null,"metacritic_id":null,"senscritique_id":null,"trailer":null,"trailer_vf_youtube_key":null,"trailer_vo_youtube_key":null,"overview":null,"release_date":null,"genres":[]`) {
		t.Fatalf("unmatched null/empty contract missing: %s", all.Body.String())
	}
	if !strings.Contains(all.Body.String(), `"available_genres":["Drame"]`) {
		t.Fatalf("available genres missing from catalog: %s", all.Body.String())
	}
	filtered := performRequest(t, handler, "/api/v1/movies?genres=drame&duration=medium&date=today&page_size=1")
	if err := json.Unmarshal(filtered.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if filtered.Code != http.StatusOK || catalog.Total != 1 || len(catalog.Items) != 1 || catalog.Items[0].Slug != "tmdb-film-42" || catalog.Items[0].ShowtimeCount != 2 || !reflect.DeepEqual(catalog.AvailableGenres, []string{"Drame"}) {
		t.Fatalf("advanced filtered status=%d payload=%+v", filtered.Code, catalog)
	}
	selected := performRequest(t, handler, "/api/v1/movies?theaters=ugc-26&page_size=1")
	if err := json.Unmarshal(selected.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if selected.Code != http.StatusOK || catalog.Total != 1 || len(catalog.Items) != 1 || catalog.Items[0].Slug != "tmdb-film-42" || catalog.Items[0].ShowtimeCount != 1 {
		t.Fatalf("selected catalog status=%d payload=%+v", selected.Code, catalog)
	}
	secondSelectedPage := performRequest(t, handler, "/api/v1/movies?theaters=ugc-25,ugc-99&page=2&page_size=1")
	if err := json.Unmarshal(secondSelectedPage.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if secondSelectedPage.Code != http.StatusOK || catalog.Total != 2 || len(catalog.Items) != 1 || catalog.Items[0].Slug != "ugc-film-201" || catalog.Items[0].ShowtimeCount != 1 {
		t.Fatalf("selected page status=%d payload=%+v", secondSelectedPage.Code, catalog)
	}

	empty := performRequest(t, handler, "/api/v1/movies?currently_screened=false")
	if empty.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", empty.Code, empty.Body.String())
	}
	if err := json.Unmarshal(empty.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if !catalog.GeneratedAt.Equal(wantGeneratedAt) || catalog.Total != 0 || catalog.Page != 1 || catalog.PageSize != 24 || len(catalog.Items) != 0 {
		t.Fatalf("empty catalog=%+v", catalog)
	}
	if !strings.Contains(empty.Body.String(), `"generated_at":"2026-08-14T12:00:00Z"`) {
		t.Fatalf("snapshot timestamp missing from empty catalog transport: %s", empty.Body.String())
	}
	if !strings.Contains(empty.Body.String(), `"items":[],"available_genres":[]`) {
		t.Fatalf("empty arrays missing from catalog transport: %s", empty.Body.String())
	}

	for _, test := range []struct {
		name      string
		target    string
		want      string
		wantCount int
	}{
		{name: "explicit sort", target: "/api/v1/movies?sort=title_desc&page_size=1", want: "ugc-film-201", wantCount: 1},
		{name: "missing sort defaults", target: "/api/v1/movies?page_size=1", want: "tmdb-film-42", wantCount: 2},
		{name: "invalid sort defaults", target: "/api/v1/movies?sort=invalid&page_size=1", want: "tmdb-film-42", wantCount: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := performRequest(t, handler, test.target)
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var sorted schedule.MovieCatalog
			if err := json.Unmarshal(response.Body.Bytes(), &sorted); err != nil {
				t.Fatal(err)
			}
			if len(sorted.Items) != 1 || sorted.Items[0].Slug != test.want || sorted.Items[0].ShowtimeCount != test.wantCount {
				t.Fatalf("catalog=%+v", sorted)
			}
			if strings.Contains(response.Body.String(), "showtimes_count") {
				t.Fatalf("incorrect count field leaked: %s", response.Body.String())
			}
		})
	}
}

func TestMoviesTransportFacetsSelection(t *testing.T) {
	handler := testHandler(t)
	for _, test := range []struct {
		target, want string
	}{
		{target: "/api/v1/movies?page_size=2", want: `"available_genres":["Drame"]`},
		{target: "/api/v1/movies?page_size=2&facets=genres,directors", want: `"available_genres":["Drame"]`},
		{target: "/api/v1/movies?page_size=2&facets=genres", want: `"available_genres":["Drame"],"available_directors":[]`},
		{target: "/api/v1/movies?page_size=2&facets=directors", want: `"available_genres":[]`},
		{target: "/api/v1/movies?page_size=2&facets=none", want: `"available_genres":[],"available_directors":[]`},
	} {
		response := performRequest(t, handler, test.target)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), test.want) || !strings.Contains(response.Body.String(), `"total":2`) {
			t.Fatalf("%s status=%d body=%s", test.target, response.Code, response.Body.String())
		}
	}
	for _, value := range []string{"", "activity", "surprise,"} {
		assertAPIError(t, performRequest(t, handler, "/api/v1/movies?exclude_special_screenings="+value), http.StatusBadRequest, "invalid_query", "Le paramètre exclude_special_screenings doit être une liste parmi film_lecture et surprise.")
	}
	if response := performRequest(t, handler, "/api/v1/movies?special=film_team"); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"items":[]`) {
		t.Fatalf("special status=%d body=%s", response.Code, response.Body.String())
	}
	for _, value := range []string{"ALL", "talk", "any,debate"} {
		assertAPIError(t, performRequest(t, handler, "/api/v1/movies?special="+value), http.StatusBadRequest, "invalid_query", "Le paramètre special doit être any, advance_screening, film_team, debate, cine_club, relaxed, cine_concert, film_lecture, surprise, classics ou young_audience.")
	}
	for _, value := range []string{"", "none,genres", "actors", "genres,"} {
		assertAPIError(t, performRequest(t, handler, "/api/v1/movies?facets="+value), http.StatusBadRequest, "invalid_query", "Le paramètre facets doit valoir none ou une liste parmi genres et directors.")
	}
}

func TestCanonicalMoviesTransportEndedAliasesAndValidation(t *testing.T) {
	location, _ := time.LoadLocation(schedule.Timezone)
	start := time.Date(2026, 8, 15, 12, 0, 0, 0, location)
	updated := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	data := schedule.Dataset{
		SchemaVersion: schedule.SchemaVersion, Provider: schedule.ProviderUGC, Scope: schedule.ScopeAll,
		GeneratedAt: updated, Timezone: schedule.Timezone, Window: schedule.Window{From: "2026-08-15", Through: "2026-08-15"},
		Theaters: []schedule.TheaterRecord{
			{ID: "ugc-25", ProviderID: "25", Slug: "ugc-25", Name: "UGC Lille", Address: "Lille", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}},
			{ID: "ugc-99", ProviderID: "99", Slug: "ugc-99", Name: "UGC Lyon", Address: "Lyon", City: "Lyon", PostalCode: "69000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}},
		},
		Showtimes:    []schedule.ShowtimeRecord{{ID: "ugc-showing-1", ProviderShowingID: "1", ServiceDate: "2026-08-15", TheaterID: "ugc-25", Movie: schedule.MovieRecord{ProviderID: "10", Slug: "ugc-film-10", Title: "Source", RuntimeMinutes: 90, PublicMovieID: 1}, StartTime: start, EndTime: start.Add(90 * time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: schedule.Format2D, BookingURL: "https://www.ugc.fr/reservationSeances.html?id=1"}},
		PublicMovies: []schedule.PublicMovieRecord{{ID: 1, IdentityAnchorProvider: schedule.ProviderUGC, IdentityAnchorSourceID: "10", Title: "Canonique", RuntimeMinutes: 100, UpdatedAt: updated}, {ID: 2, RedirectToID: 1, IdentityAnchorProvider: schedule.ProviderUGC, IdentityAnchorSourceID: "11", Title: "Tombstone", RuntimeMinutes: 100, UpdatedAt: updated}, {ID: 3, IdentityAnchorProvider: schedule.ProviderUGC, IdentityAnchorSourceID: "30", Title: "Terminé", RuntimeMinutes: 80, UpdatedAt: updated.Add(time.Hour)}},
		MovieSources: []schedule.PublicMovieSourceRecord{{Provider: schedule.ProviderUGC, SourceMovieID: "10", PublicMovieID: 1, SourceSlug: "ugc-film-10", Title: "Source", RuntimeMinutes: 90}, {Provider: schedule.ProviderUGC, SourceMovieID: "30", PublicMovieID: 3, SourceSlug: "ugc-film-30", Title: "Terminé", RuntimeMinutes: 80}},
		MovieAliases: []schedule.MovieSlugAliasRecord{{Slug: "ugc-film-10", PublicMovieID: 1, Kind: "source", Provider: schedule.ProviderUGC, SourceMovieID: "10"}},
	}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data, schedule.SnapshotRevision{ScheduleVersion: 4, EnrichmentVersion: 2})}, schedule.ServiceOptions{Now: func() time.Time { return start.Add(-time.Hour) }})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service, "http://localhost:3000")
	response := performRequest(t, handler, "/api/v1/movies?include_ended=true&page_size=10")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"catalog_revision":"schedule:4;enrichment:2"`) || strings.Contains(response.Body.String(), `"provider"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var catalog schedule.MovieCatalog
	if err := json.Unmarshal(response.Body.Bytes(), &catalog); err != nil || catalog.Total != 2 || catalog.Items[1].Slug != "film-3" {
		t.Fatalf("catalog=%+v err=%v", catalog, err)
	}
	for _, slug := range []string{"ugc-film-10", "film-2"} {
		detail := performRequest(t, handler, "/api/v1/movies/"+slug+"/showtimes?date=2026-08-15&theaters=ugc-99")
		if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), `"slug":"film-1"`) || !strings.Contains(detail.Body.String(), `"currently_screened":true`) || !strings.Contains(detail.Body.String(), `"available_dates":[]`) || !strings.Contains(detail.Body.String(), `"theaters":[]`) {
			t.Fatalf("slug=%s status=%d body=%s", slug, detail.Code, detail.Body.String())
		}
	}
	ended := performRequest(t, handler, "/api/v1/movies/film-3/showtimes?date=2026-08-15")
	if ended.Code != http.StatusOK || !strings.Contains(ended.Body.String(), `"currently_screened":false`) || !strings.Contains(ended.Body.String(), `"available_dates":[]`) || !strings.Contains(ended.Body.String(), `"theaters":[]`) {
		t.Fatalf("ended status=%d body=%s", ended.Code, ended.Body.String())
	}
	pastService, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return start.Add(24 * time.Hour) }})
	if err != nil {
		t.Fatal(err)
	}
	past := performRequest(t, NewHandler(pastService, "http://localhost:3000"), "/api/v1/movies/film-1/showtimes?date=2026-08-15")
	if past.Code != http.StatusOK || !strings.Contains(past.Body.String(), `"currently_screened":false`) {
		t.Fatalf("past status=%d body=%s", past.Code, past.Body.String())
	}
	assertAPIError(t, performRequest(t, handler, "/api/v1/movies?include_ended=1"), http.StatusBadRequest, "invalid_query", "Le paramètre include_ended doit être true ou false.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/movies?include_ended=true&currently_screened=true"), http.StatusBadRequest, "invalid_query", "Le paramètre include_ended est incompatible avec currently_screened=true.")
	allWithFalse := performRequest(t, handler, "/api/v1/movies?include_ended=true&currently_screened=false&page_size=10")
	if allWithFalse.Code != http.StatusOK || !strings.Contains(allWithFalse.Body.String(), `"total":2`) {
		t.Fatalf("all with false status=%d body=%s", allWithFalse.Code, allWithFalse.Body.String())
	}

	data.Window.Through = "2026-08-16"
	for i := range data.Theaters {
		data.Theaters[i].AvailableDates = []string{"2026-08-15", "2026-08-16"}
	}
	data.PublicMovies[0].Title, data.PublicMovies[2].Title = "Film Z canonique", "Film A terminé"
	nextDay := data.Showtimes[0]
	nextDay.ID, nextDay.ProviderShowingID, nextDay.ServiceDate = "ugc-showing-2", "2", "2026-08-16"
	nextDay.BookingURL = "https://www.ugc.fr/reservationSeances.html?id=2"
	nextDay.StartTime, nextDay.EndTime = start.Add(24*time.Hour), start.Add(24*time.Hour+90*time.Minute)
	elsewhere := data.Showtimes[0]
	elsewhere.ID, elsewhere.ProviderShowingID, elsewhere.TheaterID = "ugc-showing-3", "3", "ugc-99"
	elsewhere.BookingURL = "https://www.ugc.fr/reservationSeances.html?id=3"
	data.Showtimes = append(data.Showtimes, nextDay, elsewhere)
	service, err = schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return start.Add(-time.Hour) }})
	if err != nil {
		t.Fatal(err)
	}
	handler = NewHandler(service, "http://localhost:3000")
	for _, tc := range []struct {
		name, scope string
		count       int
	}{
		{"selected inclusive range", "&theaters=ugc-25&date=2026-08-15&date_to=2026-08-16", 2},
		{"nationwide inclusive range", "&date=2026-08-15&date_to=2026-08-16", 3},
		{"selected today", "&theaters=ugc-25&date=today", 1},
		{"zero selected tomorrow", "&theaters=ugc-99&date=tomorrow", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := performRequest(t, handler, "/api/v1/movies?include_ended=true&search=film&sort=title_asc&page_size=10"+tc.scope)
			var catalog schedule.MovieCatalog
			if err := json.Unmarshal(response.Body.Bytes(), &catalog); err != nil || response.Code != http.StatusOK || catalog.Total != 2 || len(catalog.Items) != 2 {
				t.Fatalf("status=%d catalog=%+v err=%v", response.Code, catalog, err)
			}
			var raw struct {
				Items []map[string]json.RawMessage `json:"items"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			for i, item := range catalog.Items {
				want := 0
				if item.Slug == "film-1" {
					want = tc.count
				}
				_, hasCount := raw.Items[i]["showtime_count"]
				if item.ShowtimeCount != want || hasCount != (want > 0) {
					t.Fatalf("item=%+v count present=%v want=%d", item, hasCount, want)
				}
			}
			first := "film-1"
			if tc.count == 0 {
				first = "film-3"
			}
			if catalog.Items[0].Slug != first {
				t.Fatalf("scoped order=%+v want first=%s", catalog.Items, first)
			}
		})
	}
}

func pagingShowtimesHandler(t *testing.T) (http.Handler, []string) {
	t.Helper()
	data := fixtureDataset(t)
	theater, showing := data.Theaters[0], data.Showtimes[0]
	data.Theaters, data.Showtimes = nil, nil
	ids := []string{}
	for i := range 24 {
		row := theater
		row.ID, row.Name = fmt.Sprintf("ugc-%02d", i), fmt.Sprintf("Cinema %02d", i)
		row.ProviderID, row.Slug, row.City = fmt.Sprint(i), row.ID, "Paris"
		ids = append(ids, row.ID)
		data.Theaters = append(data.Theaters, row)
		if i == 23 {
			continue
		}
		r := showing
		r.ID, r.ProviderShowingID, r.TheaterID = fmt.Sprintf("ugc-showing-%02d", i), fmt.Sprint(i), row.ID
		r.StartTime = showing.StartTime.Add(time.Duration(23-i) * time.Minute)
		r.EndTime = r.StartTime.Add(100 * time.Minute)
		if i >= 10 {
			r.Language, r.Format = schedule.LanguageVF, schedule.FormatIMAX
		}
		data.Showtimes = append(data.Showtimes, r)
	}
	source := fixtureSource{view: schedule.NewSnapshotView(data, schedule.SnapshotRevision{ScheduleVersion: 7, EnrichmentVersion: 3})}
	service, err := schedule.NewService(source, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	return NewHandlerWithOptions(service, "http://localhost:3000", HandlerOptions{InternalSharedSecret: strings.Repeat("a", 64)}), ids
}

func TestMovieShowtimesPagingTransport(t *testing.T) {
	base := "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15"
	_, ids := pagingShowtimesHandler(t)
	for _, tc := range []struct {
		name, query        string
		count, page, total int
		more               bool
		first              string
	}{
		{"omitted", "", 10, 1, 23, true, "ugc-00"},
		{"second", "&page=2", 10, 2, 23, true, "ugc-10"},
		{"last", "&page=3", 3, 3, 23, false, "ugc-20"},
		{"beyond", "&page=4", 0, 4, 23, false, ""},
		{"machine max", "&page=" + strconv.Itoa(math.MaxInt), 0, math.MaxInt, 23, false, ""},
		{"all IDs with duplicate", "&theaters=" + strings.Join(ids, ",") + "," + ids[0], 10, 1, 23, true, "ugc-00"},
		{"full city", "&city=Paris", 10, 1, 23, true, "ugc-00"},
		{"partial", "&theaters=" + strings.Join(ids[:12], ","), 12, 0, 12, false, "ugc-00"},
		{"partial page", "&theaters=" + strings.Join(ids[:12], ",") + "&page=1", 10, 1, 12, true, "ugc-00"},
		{"filtered beyond ten", "&language=VF&format=IMAX", 10, 1, 13, true, "ugc-10"},
		{"next beyond ten", "&sort=next", 10, 1, 23, true, "ugc-22"},
		{"filtered next", "&language=VF&format=IMAX&sort=next", 10, 1, 13, true, "ugc-22"},
		{"empty filters", "&language=VO", 0, 1, 0, false, ""},
		{"empty defaults", "&language=&format=&sort=", 10, 1, 23, true, "ugc-00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _ := pagingShowtimesHandler(t)
			response := performRequest(t, handler, base+tc.query)
			var result schedule.MovieSchedule
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if len(result.Theaters) != tc.count || (tc.page == 0) != (result.Pagination == nil) || tc.count > 0 && result.Theaters[0].ID != tc.first {
				t.Fatalf("result=%+v", result)
			}
			if result.Pagination != nil && *result.Pagination != (schedule.MovieShowtimesPagination{Page: tc.page, PageSize: 10, Total: tc.total, HasMore: tc.more}) {
				t.Fatalf("pagination=%+v", result.Pagination)
			}
			if result.CatalogRevision != "schedule:7;enrichment:3" || !result.CurrentlyScreened || result.ReleaseStatus != "showing" || !reflect.DeepEqual(result.AvailableDates, []string{"2026-08-15"}) || !reflect.DeepEqual(result.AvailableLanguages, []schedule.Language{schedule.LanguageVOSTFR, schedule.LanguageVF}) || !reflect.DeepEqual(result.AvailableFormats, []schedule.Format{schedule.FormatIMAX, schedule.FormatScreenX}) {
				t.Fatalf("metadata=%+v", result)
			}
		})
	}
}

func TestMovieShowtimesInvalidQueriesTransport(t *testing.T) {
	for _, query := range []string{
		"page=", "page=0", "page=-1", "page=1.5", "page=abc", "page=" + strconv.Itoa(math.MaxInt) + "0",
		"language=invalid", "format=invalid", "sort=invalid", "theaters=", "theaters=unknown",
	} {
		t.Run(query, func(t *testing.T) {
			handler, _ := pagingShowtimesHandler(t)
			response := performRequest(t, handler, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&"+query)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid_query"`) {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestInternalMovieShowtimesPagingTransport(t *testing.T) {
	for _, city := range []string{"", "&city=Paris"} {
		handler, _ := pagingShowtimesHandler(t)
		target := "/api/v1/internal/movies/tmdb-film-42/showtimes-bundle?date=2026-08-15" + city + "&language=VF&format=IMAX&sort=next&page=3&theaters=unknown"
		response := requestFrom(t, handler, http.MethodGet, target, "192.0.2.10:1234", http.Header{internalServiceTokenHeader: {strings.Repeat("a", 64)}})
		var bundle movieShowtimesBundle
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &bundle) != nil {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
		if len(bundle.Scoped.Theaters) != 10 || len(bundle.Nationwide.Theaters) != 10 || bundle.Scoped.Theaters[0].ID != "ugc-22" || bundle.Nationwide.Theaters[0].ID != "ugc-00" || bundle.Scoped.Pagination.Page != 1 || bundle.Scoped.Pagination.Total != 13 || bundle.Nationwide.Pagination.Page != 1 || bundle.Nationwide.Pagination.Total != 23 || bundle.Scoped.CatalogRevision != bundle.Nationwide.CatalogRevision {
			t.Fatalf("bundle=%+v", bundle)
		}
	}
	for _, query := range []string{"language=invalid", "format=invalid", "sort=invalid"} {
		handler, _ := pagingShowtimesHandler(t)
		response := requestFrom(t, handler, http.MethodGet, "/api/v1/internal/movies/tmdb-film-42/showtimes-bundle?date=2026-08-15&"+query, "192.0.2.10:1234", http.Header{internalServiceTokenHeader: {strings.Repeat("a", 64)}})
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid_query"`) {
			t.Fatalf("query=%s status=%d body=%s", query, response.Code, response.Body.String())
		}
	}
}

func TestTimelineAndSlotRequireBoundedScopeTransport(t *testing.T) {
	data := fixtureDataset(t)
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service, "http://localhost:3000")
	assertAPIError(t, performRequest(t, handler, "/api/v1/timeline?date=2026-08-15"), http.StatusBadRequest, "invalid_query", "Le paramètre theaters ou near est requis.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/search/slot?date=2026-08-15&start_after=08:00&finish_before=02:00"), http.StatusBadRequest, "invalid_query", "Le paramètre city, theaters ou near est requis.")
	oversized := strings.TrimSuffix(strings.Repeat("ugc-25,", schedule.MaxSelectedTheaters+1), ",")
	assertAPIError(t, performRequest(t, handler, "/api/v1/timeline?date=2026-08-15&theaters="+oversized), http.StatusBadRequest, "invalid_query", "Le paramètre theaters accepte au plus 100 cinémas.")
	assertAPIError(t, performRequest(t, handler, "/api/v1/search/slot?date=2026-08-15&start_after=08:00&finish_before=02:00&theaters="+oversized), http.StatusBadRequest, "invalid_query", "Le paramètre theaters accepte au plus 100 cinémas.")

	response := performRequest(t, handler, "/api/v1/timeline?date=2026-08-15&theaters=ugc-25,ugc-26,ugc-99")
	var timeline schedule.Timeline
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &timeline) != nil || len(timeline.Theaters) != 3 {
		t.Fatalf("timeline status=%d body=%s", response.Code, response.Body.String())
	}
	response = performRequest(t, handler, "/api/v1/search/slot?date=2026-08-15&start_after=08:00&finish_before=02:00&theaters=ugc-25,ugc-26,ugc-99")
	var results []schedule.SlotResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &results) != nil || len(results) != 3 {
		t.Fatalf("slot status=%d body=%s", response.Code, response.Body.String())
	}
	response = performRequest(t, handler, "/api/v1/search/slot?city=Lyon&date=2026-08-15&start_after=08:00&finish_before=02:00")
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &results) != nil || len(results) != 1 || results[0].Theater.City != "Lyon" {
		t.Fatalf("city slot status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestMovieShowtimesTransport(t *testing.T) {
	handler := testHandler(t)
	response := performRequest(t, handler, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&theaters=ugc-26%20,%20ugc-25")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var result schedule.MovieSchedule
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Movie.Slug != "tmdb-film-42" || result.Date != "2026-08-15" || len(result.Theaters) != 2 || result.Theaters[0].ID != "ugc-25" || result.Theaters[0].CitySlug != "lille" || result.Theaters[1].CitySlug != "villeneuve-d-ascq" || result.Theaters[0].Showtimes[0].Movie.Slug != "tmdb-film-42" || result.Theaters[0].Showtimes[0].StartTime.Location() != time.UTC {
		t.Fatalf("schedule=%+v", result)
	}
	if !reflect.DeepEqual(result.AvailableDates, []string{"2026-08-15"}) {
		t.Fatalf("available dates=%v", result.AvailableDates)
	}
	if result.BackdropURL == nil || *result.BackdropURL != "https://image.tmdb.org/t/p/w780/a.jpg" {
		t.Fatalf("backdrop=%v", result.BackdropURL)
	}
	if result.Movie.TrailerVFYouTubeKey == nil || *result.Movie.TrailerVFYouTubeKey != "FRoff123456" || result.Movie.TrailerVOYouTubeKey == nil || *result.Movie.TrailerVOYouTubeKey != "ENoff123456" {
		t.Fatalf("trailer YouTube keys VF=%v VO=%v", result.Movie.TrailerVFYouTubeKey, result.Movie.TrailerVOYouTubeKey)
	}
	if result.Movie.IMDBID == nil || *result.Movie.IMDBID != "tt1234567" {
		t.Fatalf("IMDb ID=%v", result.Movie.IMDBID)
	}
	missing := performRequest(t, handler, "/api/v1/movies/ugc-film-201/showtimes?date=2026-08-15")
	if missing.Code != http.StatusOK {
		t.Fatalf("missing backdrop status=%d body=%s", missing.Code, missing.Body.String())
	}
	var missingPayload map[string]any
	if err := json.Unmarshal(missing.Body.Bytes(), &missingPayload); err != nil {
		t.Fatal(err)
	}
	if backdrop, exists := missingPayload["backdrop_url"]; !exists || backdrop != nil {
		t.Fatalf("missing backdrop must serialize as explicit null: %+v", missingPayload)
	}
	missingMovie := missingPayload["movie"].(map[string]any)
	if imdbID, exists := missingMovie["imdb_id"]; !exists || imdbID != nil {
		t.Fatalf("missing IMDb ID must serialize as explicit null: %+v", missingMovie)
	}
	emptyAvailability := performRequest(t, handler, "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&theaters=ugc-99")
	if emptyAvailability.Code != http.StatusOK {
		t.Fatalf("empty availability status=%d body=%s", emptyAvailability.Code, emptyAvailability.Body.String())
	}
	var emptyPayload map[string]any
	if err := json.Unmarshal(emptyAvailability.Body.Bytes(), &emptyPayload); err != nil {
		t.Fatal(err)
	}
	availableDates, exists := emptyPayload["available_dates"]
	dates, isArray := availableDates.([]any)
	if !exists || !isArray || len(dates) != 0 {
		t.Fatalf("available_dates must serialize as []: %+v", emptyPayload)
	}
	if emptyPayload["currently_screened"] != true {
		t.Fatalf("global current-screening signal lost under theater filter: %+v", emptyPayload)
	}
	for _, key := range []string{"available_languages", "available_formats", "theaters"} {
		values, ok := emptyPayload[key].([]any)
		if !ok || len(values) != 0 {
			t.Fatalf("%s must serialize as []: %+v", key, emptyPayload)
		}
	}
	if revision, ok := emptyPayload["catalog_revision"].(string); !ok || revision != "" || emptyPayload["pagination"] != nil {
		t.Fatalf("empty partial metadata=%+v", emptyPayload)
	}
	obsolete := performRequest(t, handler, "/api/v1/movies/ugc-film-200/showtimes?date=2026-08-15")
	assertAPIError(t, obsolete, http.StatusNotFound, "not_found", "Film introuvable.")

	notFound := performRequest(t, handler, "/api/v1/movies/inconnu/showtimes?date=2026-08-15")
	assertAPIError(t, notFound, http.StatusNotFound, "not_found", "Film introuvable.")
}

func TestSearchSlotExactTheatersTransport(t *testing.T) {
	handler := testHandler(t)
	response := performRequest(t, handler, "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:00&finish_before=15:00")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var results []schedule.SlotResult
	if err := json.Unmarshal(response.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Theater.ID != "ugc-99" || results[0].BufferAdsMinutes != 15 || !results[0].EffectiveStartTime.Equal(results[0].Showtime.StartTime) || !results[0].EffectiveEndTime.Equal(results[0].Showtime.EndTime) {
		t.Fatalf("results=%+v", results)
	}
}

func TestSearchSlotSpecialTransport(t *testing.T) {
	handler := testHandler(t)
	target := "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:00&finish_before=15:00"
	// Nothing sets the only fixture session apart.
	for value, want := range map[string]int{"": 1, "&special=": 1, "&special=any": 0, "&special=advance_screening": 0, "&special=debate": 0} {
		response := performRequest(t, handler, target+value)
		var results []schedule.SlotResult
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &results) != nil || len(results) != want {
			t.Fatalf("%s: status=%d body=%s", value, response.Code, response.Body)
		}
	}
}

func TestSearchSlotIncludeAdsTransport(t *testing.T) {
	handler := testHandler(t)
	includedResponse := performRequest(t, handler, "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:30&finish_before=14:30")
	excludedResponse := performRequest(t, handler, "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:45&finish_before=14:30&include_ads=false")
	if includedResponse.Code != http.StatusOK || excludedResponse.Code != http.StatusOK {
		t.Fatalf("included status=%d body=%s excluded status=%d body=%s", includedResponse.Code, includedResponse.Body.String(), excludedResponse.Code, excludedResponse.Body.String())
	}
	var included, excluded []schedule.SlotResult
	if err := json.Unmarshal(includedResponse.Body.Bytes(), &included); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(excludedResponse.Body.Bytes(), &excluded); err != nil {
		t.Fatal(err)
	}
	if len(included) != 1 || len(excluded) != 1 {
		t.Fatalf("included=%+v excluded=%+v", included, excluded)
	}
	if !included[0].EffectiveStartTime.Equal(included[0].Showtime.StartTime) || !excluded[0].EffectiveStartTime.Equal(excluded[0].Showtime.StartTime.Add(15*time.Minute)) || !included[0].EffectiveEndTime.Equal(included[0].Showtime.EndTime) || !excluded[0].EffectiveEndTime.Equal(excluded[0].Showtime.EndTime) {
		t.Fatalf("included=%+v excluded=%+v", included[0], excluded[0])
	}
	if included[0].BufferAdsMinutes != 15 || excluded[0].BufferAdsMinutes != 15 || included[0].SlackBeforeMinutes != 0 || excluded[0].SlackBeforeMinutes != 0 || included[0].SlackAfterMinutes != 20 || excluded[0].SlackAfterMinutes != 20 {
		t.Fatalf("included=%+v excluded=%+v", included[0], excluded[0])
	}

	tooLateIncluded := performRequest(t, handler, "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:50&finish_before=14:30&include_ads=true")
	if tooLateIncluded.Code != http.StatusOK || tooLateIncluded.Body.String() != "[]\n" {
		t.Fatalf("too-late included status=%d body=%s", tooLateIncluded.Code, tooLateIncluded.Body.String())
	}
}

func TestSearchSlotExplicitAdsBufferTransport(t *testing.T) {
	handler := testHandler(t)
	tests := []struct {
		name       string
		target     string
		wantBuffer int
		wantShift  time.Duration
	}{
		{"omitted defaults to 15", "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:45&finish_before=15:00&include_ads=false", 15, 15 * time.Minute},
		{"explicit zero", "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:30&finish_before=15:00&include_ads=false&buffer_ads=0", 0, 0},
		{"explicit 20", "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=12:50&finish_before=15:00&include_ads=false&buffer_ads=20", 20, 20 * time.Minute},
		{"ads exceed canonical end", "/api/v1/search/slot?theaters=ugc-99&date=2026-08-15&start_after=14:30&finish_before=15:00&include_ads=false&buffer_ads=120", 120, 120 * time.Minute},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := performRequest(t, handler, test.target)
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var results []schedule.SlotResult
			if err := json.Unmarshal(response.Body.Bytes(), &results); err != nil {
				t.Fatal(err)
			}
			if test.wantBuffer == 120 {
				if len(results) != 0 {
					t.Fatalf("reversed attendance interval returned: %+v", results)
				}
				return
			}
			if len(results) != 1 || results[0].BufferAdsMinutes != test.wantBuffer || !results[0].EffectiveStartTime.Equal(results[0].Showtime.StartTime.Add(test.wantShift)) || !results[0].EffectiveEndTime.Equal(results[0].Showtime.EndTime) {
				t.Fatalf("results=%+v", results)
			}
		})
	}
}

func TestSearchSlotFormatTransport(t *testing.T) {
	handler := testHandler(t)
	filtered := performRequest(t, handler, "/api/v1/search/slot?city=Lille&date=2026-08-15&start_after=11:00&finish_before=15:00&buffer_ads=0&format=SCREENX")
	if filtered.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", filtered.Code, filtered.Body.String())
	}
	var results []schedule.SlotResult
	if err := json.Unmarshal(filtered.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Showtime.ID != "ugc-showing-100" || results[0].Showtime.Format != schedule.FormatScreenX {
		t.Fatalf("results=%+v", results)
	}
	omitted := performRequest(t, handler, "/api/v1/search/slot?city=Lille&date=2026-08-15&start_after=11:00&finish_before=21:00&buffer_ads=0")
	if omitted.Code != http.StatusOK || !strings.Contains(omitted.Body.String(), `"format":"SCREENX"`) || !strings.Contains(omitted.Body.String(), `"format":"LASER_ULTRA"`) {
		t.Fatalf("omitted format status=%d body=%s", omitted.Code, omitted.Body.String())
	}
}

func infinityVisionHandler(t *testing.T) http.Handler {
	t.Helper()
	data := fixtureDataset(t)
	one := data.Showtimes[0]
	one.Format = schedule.FormatInfinityVision
	two := one
	two.ID, two.ProviderShowingID, two.Format = "ugc-showing-999", "999", schedule.FormatICE
	two.BookingURL = "https://www.ugc.fr/reservationSeances.html?id=999"
	data.Showtimes = []schedule.ShowtimeRecord{one, two}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	return NewHandlerWithOptions(service, "", HandlerOptions{})
}

func TestInfinityVisionSlotTransport(t *testing.T) {
	for _, tc := range []struct {
		query string
		ids   []string
	}{
		{"", []string{"ugc-showing-100", "ugc-showing-999"}},
		{"&format=ALL", []string{"ugc-showing-100", "ugc-showing-999"}},
		{"&format=INFINITY_VISION", []string{"ugc-showing-100"}},
		{"&format=ICE", []string{"ugc-showing-999"}},
	} {
		r := performRequest(t, infinityVisionHandler(t), "/api/v1/search/slot?theaters=ugc-25&date=2026-08-15&start_after=11:00&finish_before=21:00"+tc.query)
		var got []schedule.SlotResult
		if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &got) != nil || len(got) != len(tc.ids) {
			t.Fatal(r.Code, r.Body.String())
		}
		for i, id := range tc.ids {
			wantFormat := schedule.FormatInfinityVision
			if id == "ugc-showing-999" {
				wantFormat = schedule.FormatICE
			}
			if got[i].Showtime.ID != id || got[i].Showtime.Format != wantFormat {
				t.Fatal(got)
			}
		}
	}
	for _, format := range []string{"", "infinity_vision", "Infinity+Vision", "invented"} {
		r := performRequest(t, infinityVisionHandler(t), "/api/v1/search/slot?theaters=ugc-25&date=2026-08-15&start_after=11:00&finish_before=21:00&format="+format)
		if r.Code != http.StatusBadRequest {
			t.Fatal(format, r.Code, r.Body.String())
		}
	}
}

func TestInvalidQueriesTransport(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		message string
	}{
		{"page zero", "/api/v1/movies?page=0", "Le paramètre page doit être un entier supérieur ou égal à 1."},
		{"page omitted value", "/api/v1/movies?page=", "Le paramètre page doit être un entier supérieur ou égal à 1."},
		{"page text", "/api/v1/movies?page=un", "Le paramètre page doit être un entier supérieur ou égal à 1."},
		{"page size zero", "/api/v1/movies?page_size=0", "Le paramètre page_size doit être un entier compris entre 1 et 100."},
		{"page size capped", "/api/v1/movies?page_size=101", "Le paramètre page_size doit être un entier compris entre 1 et 100."},
		{"screened boolean", "/api/v1/movies?currently_screened=non", "Le paramètre currently_screened doit être true ou false."},
		{"screened numeric boolean", "/api/v1/movies?currently_screened=1", "Le paramètre currently_screened doit être true ou false."},
		{"movies empty genre", "/api/v1/movies?genres=Drame,", "Le paramètre genres contient une valeur vide."},
		{"movies too many genres", "/api/v1/movies?genres=" + strings.Repeat("Drame,", 100) + "Drame", "Le paramètre genres accepte au plus 100 genres."},
		{"movies long search", "/api/v1/movies?search=" + strings.Repeat("%C3%A9", 201), "Le paramètre search accepte au plus 200 caractères."},
		{"movies empty duration", "/api/v1/movies?duration=", "Le paramètre duration doit être short, medium ou long."},
		{"movies invalid duration", "/api/v1/movies?duration=tiny", "Le paramètre duration doit être short, medium ou long."},
		{"movies empty date", "/api/v1/movies?date=", "Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD."},
		{"movies invalid date", "/api/v1/movies?date=15-08-2026", "Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD."},
		{"movies invalid date to", "/api/v1/movies?date=2026-08-16&date_to=17-08-2026", "Le paramètre date_to doit respecter le format YYYY-MM-DD."},
		{"movies past date", "/api/v1/movies?date=2026-08-14", "Les dates de séance ne peuvent pas être antérieures à aujourd’hui."},
		{"movies inverted dates", "/api/v1/movies?date=2026-08-17&date_to=2026-08-16", "Le paramètre date_to doit être supérieur ou égal au paramètre date."},
		{"movies date to without date", "/api/v1/movies?date_to=2026-08-16", "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{"movies date to with preset", "/api/v1/movies?date=today&date_to=2026-08-16", "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{"movies date to with malformed start", "/api/v1/movies?date=15-08-2026&date_to=2026-08-16", "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{"movies ended invalid date", "/api/v1/movies?include_ended=true&date=invalid", "Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD."},
		{"movies ended date to", "/api/v1/movies?include_ended=true&date_to=2026-08-16", "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{"movies ended invalid date to", "/api/v1/movies?include_ended=true&date=2026-08-15&date_to=invalid", "Le paramètre date_to doit respecter le format YYYY-MM-DD."},
		{"movies ended inverted dates", "/api/v1/movies?include_ended=true&date=2026-08-17&date_to=2026-08-16", "Le paramètre date_to doit être supérieur ou égal au paramètre date."},
		{"movies ended unknown theater", "/api/v1/movies?include_ended=true&theaters=inconnu", "Le paramètre theaters ne contient aucun identifiant de cinéma connu."},
		{"movies ended empty theater", "/api/v1/movies?include_ended=true&theaters=", "Le paramètre theaters contient un identifiant de cinéma vide."},
		{"movies ended invalid screened", "/api/v1/movies?include_ended=true&currently_screened=1", "Le paramètre currently_screened doit être true ou false."},
		{"movies empty theater", "/api/v1/movies?theaters=", "Le paramètre theaters contient un identifiant de cinéma vide."},
		{"movies unknown theater", "/api/v1/movies?theaters=inconnu", "Le paramètre theaters ne contient aucun identifiant de cinéma connu."},
		{"showtimes fixed page size", "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&page_size=999999", "Paramètre inconnu : page_size. Paramètres acceptés : date, city, theaters, near, radius_km, language, format, sort, fallback, page."},
		{"movies unknown search name", "/api/v1/movies?q=dune", "Paramètre inconnu : q. Paramètres acceptés : search, tmdb_id, currently_screened, sort, genres, directors, duration, exclude_special_screenings, special, date, date_to, city, theaters, near, radius_km, screening_summary, include_ended, facets, page, page_size."},
		{"showtimes empty date", "/api/v1/movies/tmdb-film-42/showtimes?date=", "Le paramètre date est requis."},
		{"showtimes scopes", "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&city=Lille&theaters=ugc-25", "Les paramètres city, theaters et near sont mutuellement exclusifs."},
		{"showtimes unknown theater", "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&theaters=inconnu", "Le paramètre theaters ne contient aucun identifiant de cinéma connu."},
		{"slot duplicate scopes", "/api/v1/search/slot?city=Lille&theaters=ugc-25&date=2026-08-15&start_after=12:00&finish_before=15:00", "Les paramètres city, theaters et near sont mutuellement exclusifs."},
		{"slot empty theater", "/api/v1/search/slot?theaters=&date=2026-08-15&start_after=12:00&finish_before=15:00", "Le paramètre theaters contient un identifiant de cinéma vide."},
		{"slot unknown theater", "/api/v1/search/slot?theaters=inconnu&date=2026-08-15&start_after=12:00&finish_before=15:00", "Le paramètre theaters ne contient aucun identifiant de cinéma connu."},
		{"slot empty format", "/api/v1/search/slot?city=Lille&date=2026-08-15&start_after=12:00&finish_before=15:00&format=", "Le paramètre format doit être ALL, 2D, 3D, IMAX, DOLBY, SCREENX, LASER_ULTRA, 4DX, ICE ou INFINITY_VISION."},
		{"slot invalid format", "/api/v1/search/slot?city=Lille&date=2026-08-15&start_after=12:00&finish_before=15:00&format=screenx", "Le paramètre format doit être ALL, 2D, 3D, IMAX, DOLBY, SCREENX, LASER_ULTRA, 4DX, ICE ou INFINITY_VISION."},
		{"slot invalid include ads", "/api/v1/search/slot?city=Lille&date=2026-08-15&start_after=12:00&finish_before=15:00&include_ads=0", "Le paramètre include_ads doit être true ou false."},
		{"slot invalid special", "/api/v1/search/slot?city=Lille&date=2026-08-15&start_after=12:00&finish_before=15:00&special=1", "Le paramètre special doit être any, advance_screening, film_team, debate, cine_club, relaxed, cine_concert, film_lecture, surprise, classics ou young_audience."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := testHandler(t)
			response := performRequest(t, handler, test.target)
			assertAPIError(t, response, http.StatusBadRequest, "invalid_query", test.message)
		})
	}
}

func assertAPIError(t *testing.T, response *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status=%d want=%d body=%s", response.Code, status, response.Body.String())
	}
	var result errorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Error.Code != code || result.Error.Message != message {
		t.Fatalf("error=%+v", result.Error)
	}
}

func TestPublicReadRoutesAnswerHEADLikeGET(t *testing.T) {
	handler := testHandler(t)
	for _, target := range []string{"/api/v1/openapi.json", "/api/v1/cities", "/api/v1/theaters?city=lille", "/api/v1/movies?page_size=1"} {
		get := httptest.NewRecorder()
		handler.ServeHTTP(get, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		head := httptest.NewRecorder()
		handler.ServeHTTP(head, httptest.NewRequestWithContext(t.Context(), http.MethodHead, target, nil))
		if get.Code != http.StatusOK || head.Code != http.StatusOK || head.Header().Get("Content-Type") != get.Header().Get("Content-Type") {
			t.Fatalf("target=%s GET=%d HEAD=%d content-type=%q", target, get.Code, head.Code, head.Header().Get("Content-Type"))
		}
	}
	for _, target := range []string{"/api/v1/nope", "/api/v1/movies/nope-404/missing"} {
		head := httptest.NewRecorder()
		handler.ServeHTTP(head, httptest.NewRequestWithContext(t.Context(), http.MethodHead, target, nil))
		if head.Code != http.StatusNotFound {
			t.Fatalf("target=%s HEAD=%d", target, head.Code)
		}
	}
	// Writes, private and operator routes keep their method rules.
	for _, target := range []string{"/api/v1/shortlinks", "/api/v1/admin/session", "/api/v1/internal/movies/tmdb-film-42/showtimes-bundle", "/metrics"} {
		head := httptest.NewRecorder()
		handler.ServeHTTP(head, httptest.NewRequestWithContext(t.Context(), http.MethodHead, target, nil))
		if head.Code == http.StatusOK {
			t.Fatalf("target=%s HEAD=%d", target, head.Code)
		}
	}
	if publicReadPath("/api/v1/accounts") != true || publicReadPath("/api/v1/account/me") || publicReadPath("/api/v1/auth") || publicReadPath("/healthz") {
		t.Fatal("publicReadPath prefixes")
	}
}
