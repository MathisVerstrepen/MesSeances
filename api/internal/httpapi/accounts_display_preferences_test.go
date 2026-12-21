package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestDisplayPreferencesStrictInput(t *testing.T) {
	const path = "/api/v1/account/display-preferences"
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		// 503: valid input reaches the account service, unavailable here.
		{"hide activities", `{"expected_username":"owner","hidden_non_film_categories":"activity"}`, 503},
		{"hide nothing", `{"expected_username":"owner","hidden_non_film_categories":""}`, 503},
		{"hide every type", `{"expected_username":"owner","hidden_non_film_categories":"activity,talk,stage,film_lecture,surprise"}`, 503},
		{"unknown category", `{"expected_username":"owner","hidden_non_film_categories":"screening"}`, 400},
		{"duplicate", `{"expected_username":"owner","hidden_non_film_categories":"activity,activity"}`, 400},
		{"trailing comma", `{"expected_username":"owner","hidden_non_film_categories":"activity,"}`, 400},
		{"array", `{"expected_username":"owner","hidden_non_film_categories":["activity"]}`, 400},
		{"missing categories", `{"expected_username":"owner"}`, 400},
		{"missing username", `{"hidden_non_film_categories":"activity"}`, 400},
		{"extra", `{"expected_username":"owner","hidden_non_film_categories":"","talks":"1"}`, 400},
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
