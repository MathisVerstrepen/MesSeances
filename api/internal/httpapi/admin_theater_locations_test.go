package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/enrichment"
	"messeances/api/internal/geocoding"
)

type theaterLocationControllerFake struct {
	items       []geocoding.PendingLocation
	err         error
	limit       int
	offset      int
	acceptCalls int
	manualCalls int
	provider    string
	theaterID   string
	expectedAt  time.Time
	position    geocoding.ManualPosition
	noExpected  bool
	positions   []geocoding.TheaterPosition
	candidates  []geocoding.ReviewCandidate
	searched    string
	verifyCalls int
}

var theaterLocationFakeNow = time.Date(2026, 8, 26, 13, 0, 0, 0, time.UTC)

func (f *theaterLocationControllerFake) Inventory(context.Context) ([]geocoding.TheaterPosition, error) {
	return f.positions, f.err
}

func (f *theaterLocationControllerFake) Candidates(_ context.Context, provider, theaterID, text string) ([]geocoding.ReviewCandidate, error) {
	f.provider, f.theaterID, f.searched = provider, theaterID, text
	return f.candidates, f.err
}

func (f *theaterLocationControllerFake) Verify(_ context.Context, provider, theaterID string, expectedAt time.Time) (time.Time, error) {
	f.verifyCalls++
	f.provider, f.theaterID, f.expectedAt = provider, theaterID, expectedAt
	return theaterLocationFakeNow, f.err
}

func (f *theaterLocationControllerFake) Pending(_ context.Context, limit, offset int) ([]geocoding.PendingLocation, error) {
	f.limit, f.offset = limit, offset
	return f.items, f.err
}

func (f *theaterLocationControllerFake) AcceptSuggestion(_ context.Context, provider, theaterID string, expectedAt time.Time) (time.Time, error) {
	f.acceptCalls++
	f.provider, f.theaterID, f.expectedAt = provider, theaterID, expectedAt
	return theaterLocationFakeNow, f.err
}

func (f *theaterLocationControllerFake) SetManual(_ context.Context, provider, theaterID string, expectedAt *time.Time, position geocoding.ManualPosition) (time.Time, error) {
	f.manualCalls++
	f.provider, f.theaterID, f.position, f.noExpected = provider, theaterID, position, expectedAt == nil
	return theaterLocationFakeNow, f.err
}

func theaterLocationAdminHandler(t *testing.T, controller TheaterLocationController) http.Handler {
	t.Helper()
	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	return testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews, TheaterLocations: controller})
}

func TestAdminTheaterLocationsRequiresAuthAndReturnsStoredSuggestion(t *testing.T) {
	latitude, longitude, postalCode, city, candidateType := 50.63, 3.06, "59000", "Lille", "street"
	updatedAt := time.Date(2026, 8, 26, 12, 0, 0, 123000000, time.UTC)
	controller := &theaterLocationControllerFake{items: []geocoding.PendingLocation{{
		Provider: "cgr", ProviderTheaterID: "A1234", TheaterID: "cgr-A1234", Name: "CGR Lille",
		Address: "Rue du cinéma", PostalCode: "59000", City: "Lille", Status: geocoding.StatusAmbiguous, UpdatedAt: updatedAt,
		Suggestion:          &geocoding.ResolutionSuggestion{Label: "Rue du cinéma", Score: .81, Latitude: &latitude, Longitude: &longitude, PostalCode: &postalCode, City: &city, Type: &candidateType},
		CanAcceptSuggestion: true,
	}}}
	handler := theaterLocationAdminHandler(t, controller)
	unauthorized := adminRequest(handler, http.MethodGet, "/api/v1/admin/theater-locations", "", "", nil)
	assertAPIError(t, unauthorized, http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	if unauthorized.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unauthorized Cache-Control=%q", unauthorized.Header().Get("Cache-Control"))
	}
	cookie := loginAdmin(t, handler, "password")
	response := adminRequest(handler, http.MethodGet, "/api/v1/admin/theater-locations", "", "", cookie)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || controller.limit != 20 || controller.offset != 0 {
		t.Fatalf("status=%d headers=%v pagination=%d/%d body=%s", response.Code, response.Header(), controller.limit, controller.offset, response.Body.String())
	}
	want := `{"items":[{"provider":"cgr","provider_theater_id":"A1234","theater_id":"cgr-A1234","name":"CGR Lille","address":"Rue du cinéma","postal_code":"59000","city":"Lille","status":"ambiguous","updated_at":"2026-08-26T12:00:00.123Z","suggestion":{"label":"Rue du cinéma","score":0.81,"latitude":50.63,"longitude":3.06,"postal_code":"59000","city":"Lille","type":"street"},"can_accept_suggestion":true}],"limit":20,"offset":0}`
	if strings.TrimSpace(response.Body.String()) != want {
		t.Fatalf("body=%s", response.Body.String())
	}
}

func TestAdminTheaterLocationPaginationAndUnavailableController(t *testing.T) {
	controller := &theaterLocationControllerFake{}
	handler := theaterLocationAdminHandler(t, controller)
	cookie := loginAdmin(t, handler, "password")
	valid := adminRequest(handler, http.MethodGet, "/api/v1/admin/theater-locations?limit=100&offset=12", "", "", cookie)
	if valid.Code != http.StatusOK || controller.limit != 100 || controller.offset != 12 {
		t.Fatalf("valid status=%d pagination=%d/%d", valid.Code, controller.limit, controller.offset)
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?offset=-1", "?limit=x", "?limit=20&limit=30", "?unknown=1", "?offset="} {
		response := adminRequest(handler, http.MethodGet, "/api/v1/admin/theater-locations"+query, "", "", cookie)
		assertAPIError(t, response, http.StatusBadRequest, "invalid_query", "Pagination invalide.")
	}
	unavailableHandler := theaterLocationAdminHandler(t, nil)
	unavailableCookie := loginAdmin(t, unavailableHandler, "password")
	unavailable := adminRequest(unavailableHandler, http.MethodGet, "/api/v1/admin/theater-locations", "", "", unavailableCookie)
	assertAPIError(t, unavailable, http.StatusServiceUnavailable, "theater_location_unavailable", "Service de localisation indisponible.")
}

func TestAdminTheaterLocationWritesEnforceOriginAndTrustStoredSuggestion(t *testing.T) {
	controller := &theaterLocationControllerFake{}
	handler := theaterLocationAdminHandler(t, controller)
	cookie := loginAdmin(t, handler, "password")
	timestamp := "2026-08-26T12:00:00.123Z"
	target := "/api/v1/admin/theater-locations/cgr/A1234/accept-suggestion"
	for _, origin := range []string{"", "https://evil.example"} {
		response := adminRequest(handler, http.MethodPost, target, `{"expected_updated_at":"`+timestamp+`"}`, origin, cookie)
		assertAPIError(t, response, http.StatusForbidden, "origin_forbidden", "Origine non autorisée.")
	}
	accepted := adminRequest(handler, http.MethodPost, target, `{"expected_updated_at":"`+timestamp+`"}`, "http://localhost:3000", cookie)
	if accepted.Code != http.StatusOK || accepted.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(accepted.Body.String()) != `{"status":"manual","updated_at":"2026-08-26T13:00:00Z"}` || controller.acceptCalls != 1 || controller.provider != "cgr" || controller.theaterID != "A1234" || controller.expectedAt.Format(time.RFC3339Nano) != timestamp {
		t.Fatalf("accept status=%d body=%s fake=%+v", accepted.Code, accepted.Body.String(), controller)
	}
	manual := adminRequest(handler, http.MethodPost, "/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"`+timestamp+`","latitude":-90,"longitude":180}`, "http://localhost:3000", cookie)
	if manual.Code != http.StatusOK || controller.manualCalls != 1 || controller.position != (geocoding.ManualPosition{Latitude: -90, Longitude: 180, Origin: geocoding.OriginPoint}) || controller.noExpected {
		t.Fatalf("manual status=%d body=%s fake=%+v", manual.Code, manual.Body.String(), controller)
	}
}

func TestAdminTheaterLocationWritesRejectMalformedInputs(t *testing.T) {
	controller := &theaterLocationControllerFake{}
	handler := theaterLocationAdminHandler(t, controller)
	cookie := loginAdmin(t, handler, "password")
	timestamp := "2026-08-26T12:00:00Z"
	tests := []struct{ target, body string }{
		{"/api/v1/admin/theater-locations/other/25/accept-suggestion", `{"expected_updated_at":"` + timestamp + `"}`},
		{"/api/v1/admin/theater-locations/cgr/12345/accept-suggestion", `{"expected_updated_at":"` + timestamp + `"}`},
		{"/api/v1/admin/theater-locations/ugc/25/accept-suggestion", `{}`},
		{"/api/v1/admin/theater-locations/ugc/25/accept-suggestion", `{"expected_updated_at":"bad"}`},
		{"/api/v1/admin/theater-locations/ugc/25/accept-suggestion", `{"expected_updated_at":"` + timestamp + `","latitude":1}`},
		{"/api/v1/admin/theater-locations/ugc/25/accept-suggestion", `{"expected_updated_at":"` + timestamp + `"} {}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"` + timestamp + `","longitude":3}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"` + timestamp + `","latitude":91,"longitude":3}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"` + timestamp + `","latitude":50,"longitude":181}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"` + timestamp + `","latitude":50,"longitude":3,"unknown":true}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"` + timestamp + `","latitude":50,"longitude":3,"origin":"google"}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"bad","latitude":50,"longitude":3}`},
		{"/api/v1/admin/theater-locations/ugc/25/verify", `{}`},
		{"/api/v1/admin/theater-locations/other/25/verify", `{"expected_updated_at":"` + timestamp + `"}`},
		{"/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"` + timestamp + `","latitude":50,"longitude":3,"padding":"` + strings.Repeat("x", maxAdminBody) + `"}`},
	}
	for _, test := range tests {
		response := adminRequest(handler, http.MethodPost, test.target, test.body, "http://localhost:3000", cookie)
		assertAPIError(t, response, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/admin/theater-locations/ugc/25/manual", strings.NewReader(`{"expected_updated_at":"`+timestamp+`","latitude":50,"longitude":3}`))
	request.Header.Set("Content-Type", "text/plain")
	request.Header.Set("Origin", "http://localhost:3000")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assertAPIError(t, response, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	if controller.acceptCalls != 0 || controller.manualCalls != 0 || controller.verifyCalls != 0 {
		t.Fatalf("controller called accept=%d manual=%d", controller.acceptCalls, controller.manualCalls)
	}
}

func TestAdminTheaterLocationErrorMappings(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{geocoding.ErrResolutionInvalid, http.StatusBadRequest, "invalid_request"},
		{geocoding.ErrResolutionNotFound, http.StatusNotFound, "theater_location_not_found"},
		{geocoding.ErrResolutionConflict, http.StatusConflict, "theater_location_conflict"},
		{geocoding.ErrCandidateSearch, http.StatusBadGateway, "theater_candidates_failed"},
		{geocoding.ErrResolutionUnavailable, http.StatusServiceUnavailable, "theater_location_unavailable"},
		{errors.New("database secret"), http.StatusInternalServerError, "internal_error"},
	}
	for _, test := range tests {
		controller := &theaterLocationControllerFake{err: test.err}
		handler := theaterLocationAdminHandler(t, controller)
		cookie := loginAdmin(t, handler, "password")
		response := adminRequest(handler, http.MethodPost, "/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":"2026-08-26T12:00:00Z","latitude":50,"longitude":3}`, "http://localhost:3000", cookie)
		if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), `"code":"`+test.wantCode+`"`) || strings.Contains(response.Body.String(), "database secret") {
			t.Fatalf("err=%v status=%d body=%s", test.err, response.Code, response.Body.String())
		}
	}
}

func TestAdminTheaterPositionsListEveryCinema(t *testing.T) {
	latitude, longitude, score := 45.83, 1.26, .97
	updatedAt := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	controller := &theaterLocationControllerFake{positions: []geocoding.TheaterPosition{
		{Provider: "ugc", ProviderTheaterID: "1", TheaterID: "ugc-1", Slug: "ugc-1", Name: "Nouveau", Address: "1 rue A", PostalCode: "59000", City: "Lille", UpcomingShowtimes: 3, Issue: geocoding.IssueNew},
		{
			Provider: "ugc", ProviderTheaterID: "2", TheaterID: "ugc-2", Slug: "ugc-2", Name: "Ester", Address: "2 rue B", PostalCode: "87000", City: "Limoges", Published: true,
			Location: &geocoding.Location{Status: geocoding.StatusManual, UpdatedAt: updatedAt, Latitude: &latitude, Longitude: &longitude, Origin: geocoding.OriginIGN, VerifiedAt: &updatedAt},
			Check:    &geocoding.PositionCheck{Reason: geocoding.CheckNearTheater, DistanceMeters: 0, NearTheaterID: "ugc-3", NearName: "Lido"},
		},
		{
			Provider: "ugc", ProviderTheaterID: "3", TheaterID: "ugc-3", Slug: "ugc-3", Name: "Ambigu", Address: "3 rue C", PostalCode: "87000", City: "Limoges", Issue: geocoding.IssueAmbiguous, CanAcceptSuggestion: true,
			Location: &geocoding.Location{Status: geocoding.StatusAmbiguous, UpdatedAt: updatedAt, MatchedLabel: "Rue C", MatchScore: &score, Suggestion: &geocoding.CandidateSuggestion{Latitude: &latitude, Longitude: &longitude, City: "Couzeix"}},
		},
	}}
	handler := theaterLocationAdminHandler(t, controller)
	cookie := loginAdmin(t, handler, "password")
	response := adminRequest(handler, http.MethodGet, "/api/v1/admin/theater-locations?scope=all", "", "", cookie)
	want := `{"items":[` +
		`{"provider":"ugc","provider_theater_id":"1","theater_id":"ugc-1","slug":"ugc-1","name":"Nouveau","address":"1 rue A","postal_code":"59000","city":"Lille","status":"none","updated_at":null,"suggestion":null,"can_accept_suggestion":false,"upcoming_showtimes":3,"published":false,"issue":"new"},` +
		`{"provider":"ugc","provider_theater_id":"2","theater_id":"ugc-2","slug":"ugc-2","name":"Ester","address":"2 rue B","postal_code":"87000","city":"Limoges","status":"manual","updated_at":"2026-08-26T12:00:00Z","suggestion":null,"can_accept_suggestion":false,"upcoming_showtimes":0,"published":true,"latitude":45.83,"longitude":1.26,"origin":"ign","verified_at":"2026-08-26T12:00:00Z","check":{"reason":"near_theater","distance_meters":0,"near_theater_id":"ugc-3","near_name":"Lido"}},` +
		`{"provider":"ugc","provider_theater_id":"3","theater_id":"ugc-3","slug":"ugc-3","name":"Ambigu","address":"3 rue C","postal_code":"87000","city":"Limoges","status":"ambiguous","updated_at":"2026-08-26T12:00:00Z","suggestion":{"label":"Rue C","score":0.97,"latitude":45.83,"longitude":1.26,"postal_code":null,"city":"Couzeix","type":null,"same_city":false},"can_accept_suggestion":true,"upcoming_showtimes":0,"published":false,"label":"Rue C","score":0.97,"issue":"ambiguous"}` +
		`],"limit":3,"offset":0}`
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != want {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	for _, query := range []string{"?scope=", "?scope=pending", "?scope=all&limit=10", "?scope=all&scope=all"} {
		response := adminRequest(handler, http.MethodGet, "/api/v1/admin/theater-locations"+query, "", "", cookie)
		assertAPIError(t, response, http.StatusBadRequest, "invalid_query", "Paramètres invalides.")
	}
}

func TestAdminTheaterLocationCandidates(t *testing.T) {
	controller := &theaterLocationControllerFake{candidates: []geocoding.ReviewCandidate{{Label: "Place du Marché 33470 Gujan-Mestras", Score: .64, Latitude: 44.64, Longitude: -1.11, PostalCode: "33470", City: "Gujan-Mestras", Type: "street", SameCity: true}}}
	handler := theaterLocationAdminHandler(t, controller)
	target := "/api/v1/admin/theater-locations/webedia/G0123/candidates"
	assertAPIError(t, adminRequest(handler, http.MethodGet, target, "", "", nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	cookie := loginAdmin(t, handler, "password")
	response := adminRequest(handler, http.MethodGet, target+"?q=Place+du+March%C3%A9", "", "", cookie)
	want := `{"candidates":[{"label":"Place du Marché 33470 Gujan-Mestras","score":0.64,"latitude":44.64,"longitude":-1.11,"postal_code":"33470","city":"Gujan-Mestras","type":"street","same_city":true}]}`
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != want || controller.searched != "Place du Marché" || controller.theaterID != "G0123" {
		t.Fatalf("status=%d searched=%q body=%s", response.Code, controller.searched, response.Body.String())
	}
	if response := adminRequest(handler, http.MethodGet, target, "", "", cookie); response.Code != http.StatusOK || controller.searched != "" {
		t.Fatalf("own address status=%d searched=%q", response.Code, controller.searched)
	}
	for _, query := range []string{"?q=", "?q=a&q=b", "?q=abc&limit=2", "?address=x"} {
		assertAPIError(t, adminRequest(handler, http.MethodGet, target+query, "", "", cookie), http.StatusBadRequest, "invalid_query", "Recherche invalide.")
	}
}

func TestAdminTheaterLocationVerifyAndFirstPosition(t *testing.T) {
	controller := &theaterLocationControllerFake{}
	handler := theaterLocationAdminHandler(t, controller)
	cookie := loginAdmin(t, handler, "password")
	target := "/api/v1/admin/theater-locations/ugc/25/verify"
	body := `{"expected_updated_at":"2026-08-26T12:00:00Z"}`
	assertAPIError(t, adminRequest(handler, http.MethodPost, target, body, "https://evil.example", cookie), http.StatusForbidden, "origin_forbidden", "Origine non autorisée.")
	response := adminRequest(handler, http.MethodPost, target, body, "http://localhost:3000", cookie)
	if response.Code != http.StatusOK || controller.verifyCalls != 1 || strings.TrimSpace(response.Body.String()) != `{"verified_at":"2026-08-26T13:00:00Z","updated_at":"2026-08-26T13:00:00Z"}` {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, controller.verifyCalls, response.Body.String())
	}
	response = adminRequest(handler, http.MethodPost, "/api/v1/admin/theater-locations/ugc/25/manual", `{"expected_updated_at":null,"latitude":50,"longitude":3,"origin":"ign"}`, "http://localhost:3000", cookie)
	if response.Code != http.StatusOK || !controller.noExpected || controller.position.Origin != geocoding.OriginIGN {
		t.Fatalf("first position status=%d fake=%+v", response.Code, controller)
	}
}
