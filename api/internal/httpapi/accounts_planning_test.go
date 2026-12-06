package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"messeances/api/internal/accounts"
)

const planningPath = "/api/v1/account/planning"
const validPlanningItem = `{"expected_username":"owner","theater_id":"ugc-1","showtime_id":"ugc-showing-7"}`
const validPlanningBlock = `{"expected_username":"owner","label":"Travail","start":"09:00","end":"18:00","date":"","weekdays":"1,2,3,4,5"}`

func TestPlanningStrictInput(t *testing.T) {
	withID := strings.Replace(validPlanningBlock, `{`, `{"id":"7",`, 1)
	for _, tc := range []struct {
		name, path, body string
		status           int
	}{
		{"add", planningPath + "/items", validPlanningItem, 503},
		{"add bad theater", planningPath + "/items", strings.Replace(validPlanningItem, "ugc-1", "ugc/1", 1), 400},
		{"add long showtime", planningPath + "/items", strings.Replace(validPlanningItem, "ugc-showing-7", strings.Repeat("a", 129), 1), 400},
		{"add missing showtime", planningPath + "/items", `{"expected_username":"owner","theater_id":"ugc-1"}`, 400},
		{"add missing username", planningPath + "/items", `{"theater_id":"ugc-1","showtime_id":"ugc-showing-7"}`, 400},
		{"add extra", planningPath + "/items", strings.TrimSuffix(validPlanningItem, "}") + `,"start_time":"2026-12-05T19:00:00Z"}`, 400},
		{"remove", planningPath + "/items/delete", `{"expected_username":"owner","id":"7"}`, 503},
		{"remove bad id", planningPath + "/items/delete", `{"expected_username":"owner","id":"07"}`, 400},
		{"remove missing id", planningPath + "/items/delete", `{"expected_username":"owner"}`, 400},
		{"block", planningPath + "/blocks", validPlanningBlock, 503},
		{"block once", planningPath + "/blocks", strings.Replace(strings.Replace(validPlanningBlock, `"date":""`, `"date":"2026-12-24"`, 1), "1,2,3,4,5", "", 1), 503},
		{"block until midnight", planningPath + "/blocks", strings.Replace(validPlanningBlock, "18:00", "24:00", 1), 503},
		{"block with id", planningPath + "/blocks", withID, 400},
		{"block reversed", planningPath + "/blocks", strings.Replace(validPlanningBlock, "18:00", "08:00", 1), 400},
		{"block both recurrences", planningPath + "/blocks", strings.Replace(validPlanningBlock, `"date":""`, `"date":"2026-12-24"`, 1), 400},
		{"block no recurrence", planningPath + "/blocks", strings.Replace(validPlanningBlock, "1,2,3,4,5", "", 1), 400},
		{"block bad weekday", planningPath + "/blocks", strings.Replace(validPlanningBlock, "1,2,3,4,5", "1,9", 1), 400},
		{"block missing date", planningPath + "/blocks", strings.Replace(validPlanningBlock, `"date":"",`, "", 1), 400},
		{"block numeric weekday", planningPath + "/blocks", strings.Replace(validPlanningBlock, `"1,2,3,4,5"`, `1`, 1), 400},
		{"block update", planningPath + "/blocks/update", withID, 503},
		{"block update without id", planningPath + "/blocks/update", validPlanningBlock, 400},
		{"block update bad id", planningPath + "/blocks/update", strings.Replace(withID, `"7"`, `"0"`, 1), 400},
		{"block delete", planningPath + "/blocks/delete", `{"expected_username":"owner","id":"7"}`, 503},
		{"block delete bad id", planningPath + "/blocks/delete", `{"expected_username":"owner","id":"x"}`, 400},
		{"preferences", planningPath + "/preferences", `{"expected_username":"owner","default_view":"mois"}`, 503},
		{"preferences day", planningPath + "/preferences", `{"expected_username":"owner","default_view":"jour"}`, 503},
		{"preferences three days", planningPath + "/preferences", `{"expected_username":"owner","default_view":"3-jours"}`, 503},
		{"preferences three days spelling", planningPath + "/preferences", `{"expected_username":"owner","default_view":"3jours"}`, 400},
		{"preferences unknown view", planningPath + "/preferences", `{"expected_username":"owner","default_view":"month"}`, 400},
		{"preferences casing", planningPath + "/preferences", `{"expected_username":"owner","default_view":"Mois"}`, 400},
		{"preferences missing view", planningPath + "/preferences", `{"expected_username":"owner"}`, 400},
		{"preferences extra", planningPath + "/preferences", `{"expected_username":"owner","default_view":"mois","zoom":"1"}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, theaterPreferenceRequest(t, "POST", tc.path, tc.body))
			if w.Code != tc.status {
				t.Fatalf("status %d want %d: %s", w.Code, tc.status, w.Body.String())
			}
			assertAccountHeaders(t, w)
		})
	}
}

func TestPlanningMutationsRequireBrowserOrigin(t *testing.T) {
	for _, path := range []string{planningPath + "/items", planningPath + "/items/delete", planningPath + "/blocks", planningPath + "/blocks/update", planningPath + "/blocks/delete", planningPath + "/preferences"} {
		h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
		r := theaterPreferenceRequest(t, "POST", path, validPlanningItem)
		r.Header.Set("Origin", "https://evil.example")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("%s cross-origin status %d", path, w.Code)
		}
	}
}

func TestPlanningRead(t *testing.T) {
	for _, tc := range []struct {
		target string
		status int
	}{{planningPath, 503}, {planningPath + "?from=2026-12-01", 400}, {planningPath + "?", 400}} {
		h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", tc.target, nil))
		if w.Code != tc.status {
			t.Fatalf("%s status %d want %d", tc.target, w.Code, tc.status)
		}
		assertAccountHeaders(t, w)
	}
}

func TestPlanningRoutesWhenAccountsDisabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: AccountOptions{Enabled: enabled, Origin: "https://messeances.fr"}})
		for _, tc := range []struct{ method, path string }{
			{"GET", planningPath}, {"POST", planningPath + "/items"}, {"POST", planningPath + "/items/delete"},
			{"POST", planningPath + "/blocks"}, {"POST", planningPath + "/blocks/update"}, {"POST", planningPath + "/blocks/delete"},
			{"POST", planningPath + "/preferences"},
		} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, theaterPreferenceRequest(t, tc.method, tc.path, "{}"))
			if w.Code != 503 {
				t.Fatalf("enabled=%t %s %s status %d", enabled, tc.method, tc.path, w.Code)
			}
		}
	}
}

func TestPlanningErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{accounts.ErrPlanningItemNotFound, 404, "planning_item_not_found"},
		{accounts.ErrPlanningItemLimit, 409, "planning_item_limit_reached"},
		{accounts.ErrPlanningShowtimeNotFound, 404, "planning_showtime_not_found"},
		{accounts.ErrPlanningBlockNotFound, 404, "planning_block_not_found"},
		{accounts.ErrPlanningBlockLimit, 409, "planning_block_limit_reached"},
	} {
		w := httptest.NewRecorder()
		accountError(w, tc.err)
		var body struct {
			Error struct{ Code string } `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != tc.status || body.Error.Code != tc.code {
			t.Fatalf("%v: %d %s %v", tc.err, w.Code, w.Body.String(), err)
		}
	}
}
