package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/enrichment"
	"messeances/api/internal/schedule"
	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncsource"
)

type fakeSyncSourceController struct {
	sources     []syncsource.AdminSource
	err         error
	lastBulk    *schedule.Provider
	lastEnabled bool
	lastListed  []syncsource.Ref
	theaters    []syncsource.Theater
	days        *syncsource.DailyShowtimes
	today       string
}

func (f *fakeSyncSourceController) SetListEnabled(_ context.Context, refs []syncsource.Ref, enabled bool) (int64, error) {
	for _, ref := range refs {
		if !slices.ContainsFunc(f.sources, func(source syncsource.AdminSource) bool {
			return source.Provider == ref.Provider && source.Key == ref.Key
		}) {
			return 0, syncsource.ErrNotFound
		}
	}
	f.lastListed, f.lastEnabled = refs, enabled
	return int64(len(refs)), f.err
}

func (f *fakeSyncSourceController) Theaters(_ context.Context, _ time.Time, today string) ([]syncsource.Theater, error) {
	f.today = today
	return f.theaters, f.err
}

func (f *fakeSyncSourceController) DailyShowtimes(_ context.Context, today string) (*syncsource.DailyShowtimes, error) {
	f.today = today
	return f.days, f.err
}

type fakeConnectorHistories struct {
	histories map[synccontrol.Target]synccontrol.ConnectorHistory
	targets   []synccontrol.Target
	since     time.Time
}

func (f *fakeConnectorHistories) ConnectorHistories(_ context.Context, targets []synccontrol.Target, since time.Time) (map[synccontrol.Target]synccontrol.ConnectorHistory, error) {
	f.targets, f.since = targets, since
	return f.histories, nil
}

func (f *fakeSyncSourceController) List(context.Context) ([]syncsource.AdminSource, error) {
	return f.sources, f.err
}

func (f *fakeSyncSourceController) SetEnabled(_ context.Context, provider schedule.Provider, key string, enabled bool) (syncsource.AdminSource, error) {
	for i, source := range f.sources {
		if source.Provider == provider && source.Key == key {
			f.sources[i].Enabled = enabled
			return f.sources[i], nil
		}
	}
	return syncsource.AdminSource{}, syncsource.ErrNotFound
}

func (f *fakeSyncSourceController) SetAllEnabled(_ context.Context, provider schedule.Provider, enabled bool) (int64, error) {
	f.lastBulk, f.lastEnabled = &provider, enabled
	n := int64(0)
	for i, source := range f.sources {
		if (provider == "" || source.Provider == provider) && source.Enabled != enabled {
			f.sources[i].Enabled = enabled
			n++
		}
	}
	return n, f.err
}

func syncSourceAdminHandler(t *testing.T, controller SyncSourceController) http.Handler {
	t.Helper()
	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	return testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews, SyncSources: controller})
}

func TestAdminSyncSourcesListToggleAndBulk(t *testing.T) {
	now := time.Date(2026, 11, 25, 8, 0, 0, 0, time.UTC)
	controller := &fakeSyncSourceController{sources: []syncsource.AdminSource{
		{Source: syncsource.Source{Provider: schedule.ProviderTicketingcine, Key: "EMS0963", Name: "Amphi (Vienne)", Website: "https://www.amphi-vienne.fr/", CNCID: "308102"}, UpdatedAt: now},
		{Source: syncsource.Source{Provider: schedule.ProviderScare, Key: "1854", Name: "Café des Images"}, UpdatedAt: now},
	}}
	h := syncSourceAdminHandler(t, controller)
	origin := "http://localhost:3000"
	assertAPIError(t, adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources", "", "", nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	cookie := loginAdmin(t, h, "password")
	r := adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources", "", "", cookie)
	if body := r.Body.String(); r.Code != http.StatusOK || r.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, `"key":"EMS0963"`) || !strings.Contains(body, `"cnc_id":"308102"`) || !strings.Contains(body, `"enabled":false`) || strings.Contains(body, "params") {
		t.Fatalf("list status=%d body=%s", r.Code, body)
	}

	path := "/api/v1/admin/sync-sources/ticketingcine/EMS0963"
	assertAPIError(t, adminRequest(h, http.MethodPatch, path, `{"enabled":true}`, "https://evil.example", cookie), http.StatusForbidden, "origin_forbidden", "Origine non autorisée.")
	if r := adminRequest(h, http.MethodPatch, path, `{"enabled":true}`, origin, cookie); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"enabled":true`) || !controller.sources[0].Enabled {
		t.Fatalf("toggle status=%d body=%s", r.Code, r.Body.String())
	}
	for _, bad := range []struct{ path, body string }{
		{path, `{}`},
		{path, `{"enabled":"yes"}`},
		{path, `{"enabled":true,"extra":1}`},
		{"/api/v1/admin/sync-sources/unknown/EMS0963", `{"enabled":true}`},
		{"/api/v1/admin/sync-sources/ticketingcine/bad%20key", `{"enabled":true}`},
	} {
		assertAPIError(t, adminRequest(h, http.MethodPatch, bad.path, bad.body, origin, cookie), http.StatusBadRequest, "invalid_sync_source", "Requête de cinéma source invalide.")
	}
	assertAPIError(t, adminRequest(h, http.MethodPatch, "/api/v1/admin/sync-sources/ticketingcine/EMS0000", `{"enabled":true}`, origin, cookie), http.StatusNotFound, "sync_source_not_found", "Cinéma source introuvable.")

	bulk := "/api/v1/admin/sync-sources/enabled"
	if r := adminRequest(h, http.MethodPost, bulk, `{"provider":"scare","enabled":true}`, origin, cookie); r.Code != http.StatusOK || r.Body.String() != "{\"updated\":1}\n" || *controller.lastBulk != schedule.ProviderScare {
		t.Fatalf("provider bulk status=%d body=%q", r.Code, r.Body.String())
	}
	if r := adminRequest(h, http.MethodPost, bulk, `{"enabled":false}`, origin, cookie); r.Code != http.StatusOK || r.Body.String() != "{\"updated\":2}\n" || *controller.lastBulk != "" || controller.lastEnabled {
		t.Fatalf("all bulk status=%d body=%q", r.Code, r.Body.String())
	}
	for _, body := range []string{`{"provider":"scare"}`, `{"provider":"combined","enabled":true}`, `{"provider":"independants","enabled":true}`} {
		assertAPIError(t, adminRequest(h, http.MethodPost, bulk, body, origin, cookie), http.StatusBadRequest, "invalid_sync_source", "Requête de cinéma source invalide.")
	}
	listed := `{"enabled":true,"sources":[{"provider":"scare","key":"1854"},{"provider":"ticketingcine","key":"EMS0963"}]}`
	if r := adminRequest(h, http.MethodPost, bulk, listed, origin, cookie); r.Code != http.StatusOK || r.Body.String() != "{\"updated\":2}\n" || !controller.lastEnabled ||
		!slices.Equal(controller.lastListed, []syncsource.Ref{{Provider: schedule.ProviderScare, Key: "1854"}, {Provider: schedule.ProviderTicketingcine, Key: "EMS0963"}}) {
		t.Fatalf("listed bulk status=%d body=%q listed=%+v", r.Code, r.Body.String(), controller.lastListed)
	}
	assertAPIError(t, adminRequest(h, http.MethodPost, bulk, `{"enabled":true,"sources":[{"provider":"scare","key":"1"}]}`, origin, cookie), http.StatusNotFound, "sync_source_not_found", "Cinéma source introuvable.")
	controller.lastBulk = nil
	for _, body := range []string{
		`{"enabled":true,"sources":[]}`,
		`{"sources":[{"provider":"scare","key":"1854"}]}`,
		`{"enabled":true,"provider":"scare","sources":[{"provider":"scare","key":"1854"}]}`,
		`{"enabled":true,"sources":[{"provider":"unknown","key":"1854"}]}`,
		`{"enabled":true,"sources":[{"provider":"scare","key":"bad key"}]}`,
		`{"enabled":true,"sources":[{"provider":"scare","key":"1854","name":"x"}]}`,
		`{"enabled":true,"sources":[` + strings.Repeat(`{"provider":"scare","key":"1854"},`, maxSyncSourceList) + `{"provider":"scare","key":"1854"}]}`,
	} {
		assertAPIError(t, adminRequest(h, http.MethodPost, bulk, body, origin, cookie), http.StatusBadRequest, "invalid_sync_source", "Requête de cinéma source invalide.")
	}
	if controller.lastBulk != nil {
		t.Fatal("an invalid list changed every source")
	}
	controller.err = errors.New("database-secret")
	r = adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources", "", "", cookie)
	if r.Code != http.StatusBadGateway || strings.Contains(r.Body.String(), "secret") {
		t.Fatalf("failure status=%d body=%s", r.Code, r.Body.String())
	}
}

func TestAdminSyncSourcesUnavailableWithoutStore(t *testing.T) {
	h := syncSourceAdminHandler(t, nil)
	cookie := loginAdmin(t, h, "password")
	assertAPIError(t, adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources", "", "", cookie), http.StatusServiceUnavailable, "sync_source_unavailable", "Gestion des cinémas sources indisponible.")
}

func TestAdminSyncSourcesDescribeProgrammesAndConnectors(t *testing.T) {
	// 00:30 on 25 December in Paris.
	now := time.Date(2026, 12, 24, 23, 30, 0, 0, time.UTC)
	day := func(day int) *time.Time {
		date := time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC)
		return &date
	}
	created := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	source := func(provider schedule.Provider, key, name, params string) syncsource.AdminSource {
		return syncsource.AdminSource{Source: syncsource.Source{Provider: provider, Key: key, Name: name, Params: []byte(params)}, Enabled: true, CreatedAt: created, UpdatedAt: created}
	}
	controller := &fakeSyncSourceController{
		sources: []syncsource.AdminSource{
			source(schedule.ProviderScare, "1854", "Le Star (Strasbourg)", "{}"),
			source(schedule.ProviderScare, "8369781", "Le Star Saint-Exupéry (Strasbourg)", "{}"),
			source(schedule.ProviderCotecine, "42", "Le Rex (Foix)", `{"address":"1 rue du Rex","postal_code":"09000","city":"Foix"}`),
		},
		theaters: []syncsource.Theater{
			{ID: "scare-1854", Provider: schedule.ProviderScare, ProviderID: "1854", Name: "Le Star", Address: "27 rue du Jeu", City: "STRASBOURG", PostalCode: "67000", Upcoming: 12, FirstDate: day(25), LastDate: day(31), LastPastDate: day(24)},
			{ID: "ugc-30", Provider: schedule.ProviderUGC, ProviderID: "30", Name: "UGC Ciné Cité", Address: "25 avenue du Rhin", City: "Strasbourg", PostalCode: "67100"},
			{ID: "cotecine-9", Provider: schedule.ProviderCotecine, ProviderID: "9", Name: "Source supprimée", City: "Foix"},
		},
		days: &syncsource.DailyShowtimes{Today: "2026-12-25", Counts: map[string][]int{"scare-1854": {1, 2}}},
	}
	started, median := now.Add(-time.Hour), 95*time.Second
	histories := &fakeConnectorHistories{histories: map[synccontrol.Target]synccontrol.ConnectorHistory{
		synccontrol.TargetScare: {LastRunAt: &started, LastSuccessAt: &created, MedianDuration: &median, Failures: []synccontrol.ConnectorFailure{
			{StartedAt: started, ErrorCode: synccontrol.FailureProviderSync, SourceKey: "1854", Operation: "cinemas", Category: "http_status", HTTPStatus: 404, Detail: "HTTP 404"},
		}},
	}}
	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	h := testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews, SyncSources: controller, SyncConnectors: histories, Now: func() time.Time { return now }})
	cookie := loginAdmin(t, h, "password")
	r := adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources", "", "", cookie)
	want := `{"sources":[` +
		`{"provider":"scare","key":"1854","name":"Le Star (Strasbourg)","enabled":true,"created_at":"2026-12-23T08:00:00Z","updated_at":"2026-12-23T08:00:00Z","city":"Strasbourg","city_slug":"strasbourg","address":"27 rue du Jeu, 67000 STRASBOURG",` +
		`"theater":{"id":"scare-1854","name":"Le Star","upcoming_showtimes":12,"first_upcoming_date":"2026-12-25","last_upcoming_date":"2026-12-31","last_past_date":"2026-12-24"}},` +
		`{"provider":"scare","key":"8369781","name":"Le Star Saint-Exupéry (Strasbourg)","enabled":true,"created_at":"2026-12-23T08:00:00Z","updated_at":"2026-12-23T08:00:00Z","city":"Strasbourg","city_slug":"strasbourg","address":"Strasbourg"},` +
		`{"provider":"cotecine","key":"42","name":"Le Rex (Foix)","enabled":true,"created_at":"2026-12-23T08:00:00Z","updated_at":"2026-12-23T08:00:00Z","city":"Foix","city_slug":"foix","address":"1 rue du Rex, 09000 Foix"}],` +
		`"today":"2026-12-25",` +
		`"chains":[{"provider":"ugc","city":"Strasbourg","city_slug":"strasbourg","address":"25 avenue du Rhin, 67100 Strasbourg","theater":{"id":"ugc-30","name":"UGC Ciné Cité","upcoming_showtimes":0,"first_upcoming_date":null,"last_upcoming_date":null,"last_past_date":null}}],` +
		`"connectors":[{"provider":"scare","last_run_at":"2026-12-24T22:30:00Z","last_success_at":"2026-12-23T08:00:00Z","median_duration_seconds":95,"failures":[{"started_at":"2026-12-24T22:30:00Z","error_code":"provider_sync_failed","source_key":"1854","operation":"cinemas","category":"http_status","http_status":404,"detail":"HTTP 404"}]},` +
		`{"provider":"cotecine","last_run_at":null,"last_success_at":null,"median_duration_seconds":null,"failures":[]}]}` + "\n"
	if r.Code != http.StatusOK || r.Body.String() != want || controller.today != "2026-12-25" {
		t.Fatalf("status=%d today=%s\ngot  %s\nwant %s", r.Code, controller.today, r.Body.String(), want)
	}
	if !slices.Equal(histories.targets, []synccontrol.Target{synccontrol.TargetScare, synccontrol.TargetCotecine}) || !histories.since.Equal(now.Add(-syncScheduleDurationPeriod)) {
		t.Fatalf("targets=%v since=%v", histories.targets, histories.since)
	}

	r = adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources/showtimes", "", "", cookie)
	if want := `{"from":"2026-12-11","today":"2026-12-25","through":"2027-01-07","theaters":{"scare-1854":[1,2]}}` + "\n"; r.Code != http.StatusOK || r.Body.String() != want {
		t.Fatalf("showtimes status=%d body=%s", r.Code, r.Body.String())
	}
	controller.err = errors.New("database-secret")
	r = adminRequest(h, http.MethodGet, "/api/v1/admin/sync-sources/showtimes", "", "", cookie)
	if r.Code != http.StatusBadGateway || strings.Contains(r.Body.String(), "secret") {
		t.Fatalf("failure status=%d body=%s", r.Code, r.Body.String())
	}
}
