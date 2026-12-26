package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"messeances/api/internal/enrichment"
	"messeances/api/internal/ratings"
)

type fakeRatingOverview struct {
	overview ratings.Overview
	err      error
}

func (f *fakeRatingOverview) Overview(_ context.Context, now time.Time) (ratings.Overview, error) {
	f.overview.GeneratedAt = now
	return f.overview, f.err
}

func TestAdminRatings(t *testing.T) {
	const path = "/api/v1/admin/ratings"
	now := time.Date(2026, 12, 26, 11, 0, 0, 0, time.UTC)
	reader := &fakeRatingOverview{overview: ratings.Overview{Films: 5, Sources: []ratings.SourceOverview{{
		Source: "ugc", Enabled: true, Runs: []ratings.RunOverview{{StartedAt: now, Total: 5}, {StartedAt: now.Add(-time.Hour)}},
		Problems: []ratings.FilmProblem{{TMDBID: 4, Title: "Film", Status: ratings.Mismatch}},
	}}}}
	handler := testHandlerWithAdmin(t, AdminOptions{
		Password: "password", SessionSecret: "test-session-secret", Now: func() time.Time { return now },
		Reviews: enrichment.NewReviewService(&adminReviewStore{}, adminProvider{}, time.Now), Ratings: reader,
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
	var overview ratings.Overview
	read(path, &overview)
	if len(overview.Sources) != 1 || len(overview.Sources[0].Runs) != 2 || overview.Sources[0].Problems[0].Status != ratings.Mismatch || !overview.GeneratedAt.Equal(now) {
		t.Fatalf("overview=%+v", overview)
	}

	var summary struct{ Ratings *ratings.Overview }
	read(adminSummaryPath, &summary)
	if summary.Ratings == nil || summary.Ratings.Films != 5 || len(summary.Ratings.Sources[0].Runs) != 1 || len(summary.Ratings.Sources[0].Problems) != 0 {
		t.Fatalf("summary=%+v", summary.Ratings)
	}

	reader.err = errors.New("down")
	assertAPIError(t, adminRequest(handler, http.MethodGet, path, "", "", cookie), http.StatusServiceUnavailable, "ratings_unavailable", "L’état des notes est indisponible.")
}
