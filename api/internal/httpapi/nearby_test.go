package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

func nearbyHandler(t *testing.T) http.Handler {
	t.Helper()
	data := fixtureDataset(t)
	for index := range data.Theaters {
		if data.Theaters[index].ID == "ugc-25" {
			latitude, longitude := 50.6372, 3.0633
			data.Theaters[index].Latitude, data.Theaters[index].Longitude = &latitude, &longitude
		}
	}
	service, err := schedule.NewService(fixtureSource{view: schedule.NewSnapshotView(data)}, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(service, "http://localhost:3000")
}

func TestNearSelectsCinemasOnEveryRoute(t *testing.T) {
	handler := nearbyHandler(t)
	for _, target := range []string{
		"/api/v1/theaters?",
		"/api/v1/timeline?date=2026-08-15&",
		"/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&",
		"/api/v1/search/slot?date=2026-08-15&start_after=08:00&finish_before=02:00&",
	} {
		near := performRequest(t, handler, target+"near=50.64,3.06")
		if near.Code != http.StatusOK || !strings.Contains(near.Body.String(), `"id":"ugc-25"`) || !strings.Contains(near.Body.String(), `"distance_km":0.39`) {
			t.Fatalf("%s: %d %s", target, near.Code, near.Body)
		}
		far := performRequest(t, handler, target+"near=43.3,5.4&radius_km=2.5")
		if far.Code != http.StatusOK || strings.Contains(far.Body.String(), `"id":"ugc-25"`) {
			t.Fatalf("%s: %d %s", target, far.Code, far.Body)
		}
	}
	if etag := performRequest(t, handler, "/api/v1/theaters?near=50.64,3.06").Header().Get("ETag"); etag != "" {
		t.Fatalf("nearby cinemas carry the full catalog ETag %q", etag)
	}
	total := func(target string) int {
		t.Helper()
		var body struct {
			Total int `json:"total"`
		}
		response := performRequest(t, handler, target)
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", target, response.Code, response.Body)
		}
		return body.Total
	}
	if got := total("/api/v1/movies?tmdb_id=42&near=50.64,3.06"); got != 1 {
		t.Fatalf("film around=%d", got)
	}
	if got := total("/api/v1/movies?tmdb_id=42&near=43.3,5.4"); got != 0 {
		t.Fatalf("film far away=%d", got)
	}
}

func TestInvalidNearTransport(t *testing.T) {
	const nearMessage = "Le paramètre near doit respecter le format latitude,longitude en degrés décimaux, par exemple 48.857,2.352."
	const radiusMessage = "Le paramètre radius_km doit être un nombre supérieur à 0 et inférieur ou égal à 100."
	handler := nearbyHandler(t)
	for query, message := range map[string]string{
		"near=":                        nearMessage,
		"near=50.6":                    nearMessage,
		"near=50,6,3,06":               nearMessage,
		"near=NaN,3":                   nearMessage,
		"near=Inf,3":                   nearMessage,
		"near=lille,3":                 nearMessage,
		"near=50.6,3.06&radius_km=":    radiusMessage,
		"near=50.6,3.06&radius_km=0":   radiusMessage,
		"near=50.6,3.06&radius_km=1e9": radiusMessage,
		"radius_km=5":                  "Le paramètre radius_km nécessite le paramètre near.",
		"near=50.6,3.06&city=lille":    "Les paramètres city et near sont mutuellement exclusifs.",
	} {
		assertAPIError(t, performRequest(t, handler, "/api/v1/theaters?"+query), http.StatusBadRequest, "invalid_query", message)
	}
	const scopes = "Les paramètres city, theaters et near sont mutuellement exclusifs."
	for target, message := range map[string]string{
		"/api/v1/movies?theaters=ugc-25&near=50.6,3.06":                                                       scopes,
		"/api/v1/movies?city=lille&near=50.6,3.06":                                                            scopes,
		"/api/v1/movies?city=lille&theaters=ugc-25":                                                           scopes,
		"/api/v1/movies?city=lile":                                                                            "Le paramètre city ne correspond à aucune ville connue. Les slugs sont donnés par /api/v1/cities.",
		"/api/v1/timeline?date=2026-08-15&theaters=ugc-25&near=50.6,3.06":                                     "Les paramètres theaters et near sont mutuellement exclusifs.",
		"/api/v1/movies/tmdb-film-42/showtimes?city=lille&near=50.6,3.06":                                     scopes,
		"/api/v1/search/slot?date=2026-08-15&start_after=08:00&finish_before=02:00&city=lille&near=50.6,3.06": scopes,
		"/api/v1/movies/tmdb-film-42/showtimes?sort=distance":                                                 "Le tri distance nécessite le paramètre near.",
		"/api/v1/movies?tmdb_id=dune":                                                                         "Le paramètre tmdb_id doit contenir des identifiants de films TMDB séparés par des virgules.",
	} {
		assertAPIError(t, performRequest(t, handler, target), http.StatusBadRequest, "invalid_query", message)
	}
}
