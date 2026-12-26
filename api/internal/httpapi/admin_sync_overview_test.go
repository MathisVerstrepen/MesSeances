package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/enrichment"
	"messeances/api/internal/synccontrol"
)

type fakeSyncOverview struct {
	current   synccontrol.CurrentRun
	overviews []synccontrol.SourceOverview
	runs      []synccontrol.SourceRun
	err       error
	target    synccontrol.Target
	now       time.Time
}

func (o *fakeSyncOverview) CurrentRun(context.Context) (synccontrol.CurrentRun, error) {
	return o.current, o.err
}

func (o *fakeSyncOverview) SourceOverviews(_ context.Context, now time.Time) ([]synccontrol.SourceOverview, error) {
	o.now = now
	return o.overviews, o.err
}

func (o *fakeSyncOverview) SourceRuns(_ context.Context, target synccontrol.Target, now time.Time) ([]synccontrol.SourceRun, error) {
	o.target, o.now = target, now
	return o.runs, o.err
}

func TestAdminSyncOverviewRoutes(t *testing.T) {
	now := time.Date(2026, 12, 24, 13, 32, 0, 0, time.UTC)
	showtimes := 27382
	overview := &fakeSyncOverview{
		current: synccontrol.CurrentRun{
			Job:         &synccontrol.Status{ID: "8", Target: synccontrol.TargetPathe, State: synccontrol.StateRunning, Trigger: synccontrol.TriggerManual, StartedAt: now, Providers: map[string]synccontrol.ProviderStatus{"pathe": {State: synccontrol.ProviderRunning, Log: []string{"sensitive-log"}}}},
			LatestRunID: "7",
		},
		overviews: []synccontrol.SourceOverview{{
			Target: synccontrol.TargetPathe, Attention: []synccontrol.SourceAttention{synccontrol.AttentionCinemas},
			MissingCinemas: []synccontrol.MissingCinema{{Name: "Le Cézanne", City: "Aix-en-Provence", LastSeenAt: now.Add(-24 * time.Hour)}},
			Points:         []synccontrol.SourcePoint{{At: now, Showtimes: &showtimes}, {At: now}},
		}},
		runs: []synccontrol.SourceRun{{ID: "7", Target: synccontrol.TargetAll, Trigger: synccontrol.TriggerManual, State: synccontrol.ProviderFailed, StartedAt: now, ErrorCode: synccontrol.FailureProviderSync, Detail: "invalid movie poster", Log: []string{"line"}}},
	}
	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	options := AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews, Syncs: &fakeSyncController{}, SyncQueue: &fakeSyncQueue{}, SyncOverview: overview, Now: func() time.Time { return now }}
	handler := testHandlerWithAdmin(t, options)
	cookie := loginAdmin(t, handler, "password")
	paths := []string{"/api/v1/admin/syncs/current", "/api/v1/admin/syncs/overview", "/api/v1/admin/syncs/pathe/runs"}

	for _, path := range paths {
		assertAPIError(t, adminRequest(handler, http.MethodGet, path, "", "", nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	}

	current := adminRequest(handler, http.MethodGet, paths[0], "", "", cookie)
	body := current.Body.String()
	for _, want := range []string{`"job":{"id":"8"`, `"queue":[]`, `"retries":[{"target":"cinemovida","attempt":1,"at":"2026-12-23T02:30:00Z"}]`, `"latest_run_id":"7"`} {
		if current.Code != http.StatusOK || !strings.Contains(body, want) || strings.Contains(body, "sensitive-log") {
			t.Fatalf("current status=%d missing=%s body=%s", current.Code, want, body)
		}
	}
	overview.current = synccontrol.CurrentRun{}
	if idle := adminRequest(handler, http.MethodGet, paths[0], "", "", cookie); !strings.Contains(idle.Body.String(), `"job":null`) || !strings.Contains(idle.Body.String(), `"latest_run_id":null`) {
		t.Fatalf("idle body=%s", idle.Body.String())
	}

	sources := adminRequest(handler, http.MethodGet, paths[1], "", "", cookie)
	body = sources.Body.String()
	for _, want := range []string{`"sources":[{"target":"pathe","last_run":null,"failures":0,"last_success":null,"reference":null,"attention":["cinemas"]`, `"city":"Aix-en-Provence"`, `"median_duration_seconds":null`, `"showtimes":27382}`, `"showtimes":null}`} {
		if sources.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Fatalf("overview status=%d missing=%s body=%s", sources.Code, want, body)
		}
	}
	if !overview.now.Equal(now) {
		t.Fatalf("now=%v", overview.now)
	}

	runs := adminRequest(handler, http.MethodGet, paths[2], "", "", cookie)
	body = runs.Body.String()
	if runs.Code != http.StatusOK || overview.target != synccontrol.TargetPathe || !strings.Contains(body, `"error_detail":"invalid movie poster"`) || !strings.Contains(body, `"finished_at":null`) || !strings.Contains(body, `"log":["line"]`) {
		t.Fatalf("runs status=%d target=%s body=%s", runs.Code, overview.target, body)
	}

	overview.err = synccontrol.ErrInvalidTarget
	assertAPIError(t, adminRequest(handler, http.MethodGet, "/api/v1/admin/syncs/all/runs", "", "", cookie), http.StatusBadRequest, "invalid_sync_target", "Cible de synchronisation invalide.")
	overview.err = errors.New("database synthetic-secret")
	assertAPIError(t, adminRequest(handler, http.MethodGet, paths[0], "", "", cookie), http.StatusBadGateway, "sync_state_failed", "L'état des synchronisations n'a pas pu être chargé.")
	assertAPIError(t, adminRequest(handler, http.MethodGet, paths[1], "", "", cookie), http.StatusBadGateway, "sync_state_failed", "L'état des synchronisations n'a pas pu être chargé.")
	assertAPIError(t, adminRequest(handler, http.MethodGet, paths[2], "", "", cookie), http.StatusBadGateway, "sync_state_failed", "Les exécutions n'ont pas pu être chargées.")

	options.Syncs = nil
	unavailable := testHandlerWithAdmin(t, options)
	unavailableCookie := loginAdmin(t, unavailable, "password")
	for _, path := range paths {
		assertAPIError(t, adminRequest(unavailable, http.MethodGet, path, "", "", unavailableCookie), http.StatusServiceUnavailable, "sync_unavailable", "Service de synchronisation indisponible.")
	}
}
