package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/dataquality"
	"messeances/api/internal/enrichment"
)

type fakeDataQuality struct {
	overview dataquality.Overview
	err      error
	changes  []string
}

func (f *fakeDataQuality) Overview(context.Context, time.Time) (dataquality.Overview, error) {
	return f.overview, f.err
}

func (f *fakeDataQuality) Dismiss(_ context.Context, id int64, reason, until string, _ time.Time) error {
	if id == 404 {
		return dataquality.ErrAlertNotFound
	}
	f.changes = append(f.changes, reason+"/"+until)
	return f.err
}

func (f *fakeDataQuality) Restore(_ context.Context, id int64) error {
	if id == 404 {
		return dataquality.ErrAlertNotFound
	}
	f.changes = append(f.changes, "restore")
	return f.err
}

func TestAdminDataQuality(t *testing.T) {
	const path = "/api/v1/admin/data-quality"
	const dismissal = path + "/alerts/7/dismissal"
	now := time.Date(2027, 1, 2, 11, 0, 0, 0, time.UTC)
	store := &fakeDataQuality{overview: dataquality.Overview{EvaluatedAt: &now, Dismissed: []dataquality.Dismissal{}}}
	for _, check := range dataquality.Checks() {
		store.overview.Checks = append(store.overview.Checks, dataquality.CheckOverview{Key: check.Key, Title: check.Title, Severity: check.Severity})
	}
	for id, check := range []string{"emptying", "emptying", "few_showtimes", "few_showtimes", "few_showtimes", "no_booking_link"} {
		store.overview.Alerts = append(store.overview.Alerts, dataquality.Alert{ID: int64(id + 1), Check: check, Name: "Cinéma", Since: now})
	}
	handler := testHandlerWithAdmin(t, AdminOptions{
		Password: "password", SessionSecret: "test-session-secret", Now: func() time.Time { return now },
		Reviews: enrichment.NewReviewService(&adminReviewStore{}, adminProvider{}, time.Now), DataQuality: store,
	})
	assertAPIError(t, adminRequest(handler, http.MethodGet, path, "", "", nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	cookie := loginAdmin(t, handler, "password")
	assertAPIError(t, adminRequest(handler, http.MethodGet, path+"?a=1", "", "", cookie), http.StatusBadRequest, "invalid_query", "Paramètres invalides.")

	read := func(path string, target any) {
		t.Helper()
		response := adminRequest(handler, http.MethodGet, path, "", "", cookie)
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s status=%d body=%s", path, response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	var overview dataquality.Overview
	read(path, &overview)
	if len(overview.Alerts) != 6 || overview.Alerts[0].ID != 1 || len(overview.Checks) != 5 || !overview.EvaluatedAt.Equal(now) {
		t.Fatalf("overview=%+v", overview)
	}
	var summary struct {
		DataQuality *adminSummaryDataQuality `json:"data_quality"`
	}
	read(adminSummaryPath, &summary)
	if s := summary.DataQuality; s == nil || s.Open != 6 || s.Important != 2 || len(s.Items) != 5 {
		t.Fatalf("summary=%+v", summary.DataQuality)
	}

	change := func(method, path, body string) int {
		t.Helper()
		return adminRequest(handler, method, path, body, "http://localhost:3000", cookie).Code
	}
	for body, want := range map[string]int{
		`{"reason":" Travaux ","until":"2027-02-02"}`:                http.StatusNoContent,
		`{"reason":"Travaux","until":null}`:                          http.StatusNoContent,
		`{"reason":"Travaux","until":"2027-01-02"}`:                  http.StatusNoContent,
		`{"reason":"` + strings.Repeat("é", 200) + `","until":null}`: http.StatusNoContent,
		`{"reason":"Travaux","until":"2027-01-01"}`:                  http.StatusBadRequest,
		`{"reason":"Travaux","until":"2027-02-30"}`:                  http.StatusBadRequest,
		`{"reason":"Travaux","until":""}`:                            http.StatusBadRequest,
		`{"reason":"  ","until":null}`:                               http.StatusBadRequest,
		`{"reason":"` + strings.Repeat("é", 201) + `","until":null}`: http.StatusBadRequest,
		`{"reason":"Travaux","until":null,"theater_id":"scare-1"}`:   http.StatusBadRequest,
	} {
		if got := change(http.MethodPut, dismissal, body); got != want {
			t.Errorf("%s status=%d want %d", body, got, want)
		}
	}
	if len(store.changes) != 4 {
		t.Fatal(store.changes)
	}
	store.changes = nil
	change(http.MethodPut, dismissal, `{"reason":" Travaux ","until":"2027-02-02"}`)
	if got := change(http.MethodDelete, dismissal, ""); got != http.StatusNoContent || strings.Join(store.changes, ",") != "Travaux/2027-02-02,restore" {
		t.Fatal(got, store.changes)
	}
	valid := `{"reason":"Travaux","until":null}`
	for _, id := range []string{"0", "-1", "07", "x"} {
		if got := change(http.MethodPut, path+"/alerts/"+id+"/dismissal", valid); got != http.StatusBadRequest {
			t.Errorf("id %s status=%d", id, got)
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		body := ""
		if method == http.MethodPut {
			body = valid
		}
		if got := change(method, path+"/alerts/404/dismissal", body); got != http.StatusNotFound {
			t.Errorf("%s unknown alert status=%d", method, got)
		}
		unauthorized := adminRequest(handler, method, dismissal, body, "http://localhost:3000", nil)
		if unauthorized.Code != http.StatusUnauthorized {
			t.Errorf("%s anonymous status=%d", method, unauthorized.Code)
		}
	}

	store.err = errors.New("down")
	assertAPIError(t, adminRequest(handler, http.MethodGet, path, "", "", cookie), http.StatusServiceUnavailable, "data_quality_unavailable", "Les alertes de qualité sont indisponibles.")
	if got := change(http.MethodDelete, dismissal, ""); got != http.StatusServiceUnavailable {
		t.Fatal(got)
	}
}
