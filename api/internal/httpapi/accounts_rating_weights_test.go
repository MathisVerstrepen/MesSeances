package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestRatingWeightsStrictInput(t *testing.T) {
	const path = "/api/v1/account/rating-weights"
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		// 503: valid input reaches the account service, unavailable here.
		{"defaults", `{"expected_username":"owner","ignored":"","half":"","double":""}`, 503},
		{"one of each", `{"expected_username":"owner","ignored":"ugc","half":"imdb,letterboxd","double":"allocine_press"}`, 503},
		{"one rating kept", `{"expected_username":"owner","ignored":"allocine_audience,ugc,senscritique,imdb,letterboxd","half":"","double":""}`, 503},
		{"everything ignored", `{"expected_username":"owner","ignored":"allocine_press,allocine_audience,ugc,senscritique,imdb,letterboxd","half":"","double":""}`, 400},
		{"unknown rating", `{"expected_username":"owner","ignored":"metacritic","half":"","double":""}`, 400},
		{"two weights", `{"expected_username":"owner","ignored":"ugc","half":"ugc","double":""}`, 400},
		{"trailing comma", `{"expected_username":"owner","ignored":"ugc,","half":"","double":""}`, 400},
		{"array", `{"expected_username":"owner","ignored":["ugc"],"half":"","double":""}`, 400},
		{"missing list", `{"expected_username":"owner","ignored":"","half":""}`, 400},
		{"missing username", `{"ignored":"","half":"","double":""}`, 400},
		{"extra", `{"expected_username":"owner","ignored":"","half":"","double":"","triple":""}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, theaterPreferenceRequest(t, "POST", path, tc.body))
			if w.Code != tc.status {
				t.Fatalf("status %d want %d: %s", w.Code, tc.status, w.Body.String())
			}
			assertAccountHeaders(t, w)
		})
	}
}
