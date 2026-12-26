package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"messeances/api/internal/schedule"
)

func TestEveryDocumentedRouteRejectsUnknownParameters(t *testing.T) {
	known, err := documentedQueryParameters()
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandlerWithOptions(nil, "https://site.test", HandlerOptions{})
	for path, accepted := range known {
		if path == "/api/v1/openapi.json" {
			continue
		}
		target := strings.ReplaceAll(path, "{slug}", "x")
		assertAPIError(t, performRequest(t, handler, target+"?zz=1&nope="), http.StatusBadRequest, "invalid_query", unknownParameterMessage("nope", accepted))
		// A documented parameter goes through to the next step: here, no schedule yet.
		if len(accepted) > 0 {
			target += "?" + strings.Join(accepted, "=1&") + "=1"
		}
		if response := performRequest(t, handler, target); strings.Contains(response.Body.String(), "Paramètre inconnu") {
			t.Errorf("%s: %s", target, response.Body)
		}
	}
	if got := known["/api/v1/timeline"]; strings.Join(got, ",") != "date,theaters,near,radius_km,language" {
		t.Fatalf("timeline parameters=%v", got)
	}
}

func TestUnknownParameterMessageIsBounded(t *testing.T) {
	if got := unknownParameterMessage(strings.Repeat("é", 5000), nil); got != "Paramètre inconnu : "+strings.Repeat("é", 40)+"…. Cette route n'accepte aucun paramètre." {
		t.Fatalf("got %q", got)
	}
}

func TestMovieDetailMatchesUndatedShowtimes(t *testing.T) {
	handler := testHandler(t)
	catalog := performRequest(t, handler, "/api/v1/movies?page_size=1")
	var list schedule.MovieCatalog
	if err := json.Unmarshal(catalog.Body.Bytes(), &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("catalog=%s err=%v", catalog.Body, err)
	}
	path := "/api/v1/movies/" + list.Items[0].Slug
	detail, undated := performRequest(t, handler, path), performRequest(t, handler, path+"/showtimes")
	if detail.Code != http.StatusOK || undated.Code != http.StatusOK || detail.Header().Get("ETag") == "" {
		t.Fatalf("detail=%d undated=%d %s", detail.Code, undated.Code, undated.Body)
	}
	var movie schedule.MovieDetail
	var showtimes schedule.MovieSchedule
	if json.Unmarshal(detail.Body.Bytes(), &movie) != nil || json.Unmarshal(undated.Body.Bytes(), &showtimes) != nil {
		t.Fatal("invalid JSON")
	}
	if movie.Movie.Slug != showtimes.Movie.Slug || movie.ReleaseStatus != showtimes.ReleaseStatus || len(movie.AvailableDates) == 0 || len(showtimes.Theaters) == 0 {
		t.Fatalf("movie=%+v showtimes=%+v", movie, showtimes)
	}
	// Undated reads answer like today with the next-day fallback.
	if dated := performRequest(t, handler, path+"/showtimes?fallback=next&date="+showtimes.Date); dated.Body.String() != undated.Body.String() {
		t.Fatalf("dated=%s undated=%s", dated.Body, undated.Body)
	}
	assertAPIError(t, performRequest(t, handler, "/api/v1/movies/inconnu"), http.StatusNotFound, "not_found", "Film introuvable.")
	assertAPIError(t, performRequest(t, handler, path+"/showtimes?fallback=bad"), http.StatusBadRequest, "invalid_query", "Le paramètre fallback doit être next.")
}
