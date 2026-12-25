package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/enrichment"
	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncschedule"
)

type fakeSyncScheduleController struct {
	list           []syncschedule.Schedule
	available      []syncschedule.Target
	now            time.Time
	err            error
	lastOp         string
	lastID         int64
	lastTarget     syncschedule.Target
	lastEnabled    bool
	lastDefinition syncschedule.Definition
}

func (c *fakeSyncScheduleController) List(context.Context) ([]syncschedule.Schedule, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.list, nil
}
func (c *fakeSyncScheduleController) AvailableTargets() []syncschedule.Target { return c.available }
func (c *fakeSyncScheduleController) Create(_ context.Context, target syncschedule.Target, enabled bool, definition syncschedule.Definition) (syncschedule.Schedule, error) {
	return c.mutate("create", target, 0, enabled, definition)
}
func (c *fakeSyncScheduleController) Update(_ context.Context, target syncschedule.Target, id int64, enabled bool, definition syncschedule.Definition) (syncschedule.Schedule, error) {
	return c.mutate("update", target, id, enabled, definition)
}
func (c *fakeSyncScheduleController) Delete(_ context.Context, target syncschedule.Target, id int64) error {
	c.lastOp, c.lastTarget, c.lastID = "delete", target, id
	return c.err
}
func (c *fakeSyncScheduleController) mutate(op string, target syncschedule.Target, id int64, enabled bool, definition syncschedule.Definition) (syncschedule.Schedule, error) {
	c.lastOp, c.lastTarget, c.lastID, c.lastEnabled, c.lastDefinition = op, target, id, enabled, definition
	if c.err != nil {
		return syncschedule.Schedule{}, c.err
	}
	if id == 0 {
		id = 41
	}
	return syncschedule.Schedule{ID: id, Target: target, Revision: 1, Enabled: enabled, Definition: definition, UpdatedAt: c.now}, nil
}
func (c *fakeSyncScheduleController) NextRuns(definition syncschedule.Definition) ([]time.Time, error) {
	if c.err != nil {
		return nil, c.err
	}
	return syncschedule.NextFive(definition, c.now)
}

func syncScheduleAdminHandler(t *testing.T, controller SyncScheduleController) http.Handler {
	t.Helper()
	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	return testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews, SyncSchedules: controller})
}

func TestAdminSyncSchedulesListAuthenticationOrderAvailabilityAndNoStore(t *testing.T) {
	now := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	controller := &fakeSyncScheduleController{now: now, available: []syncschedule.Target{syncschedule.TargetUGC, syncschedule.TargetMetadataRefresh}, list: []syncschedule.Schedule{
		{ID: 12, Target: syncschedule.TargetMetadataRefresh, Revision: 1, Enabled: false, Definition: syncschedule.Definition{Kind: syncschedule.KindDaily, Time: "21:00"}, UpdatedAt: now},
		{ID: 11, Target: syncschedule.TargetUGC, Revision: 2, Enabled: true, Definition: syncschedule.Definition{Kind: syncschedule.KindDaily, Time: "19:00"}, UpdatedAt: now},
		{ID: 2, Target: syncschedule.TargetUGC, Revision: 4, Enabled: true, Definition: syncschedule.Definition{Kind: syncschedule.KindDaily, Time: "08:00"}, UpdatedAt: now},
	}}
	handler := syncScheduleAdminHandler(t, controller)
	assertAPIError(t, adminRequest(handler, http.MethodGet, "/api/v1/admin/sync-schedules", "", "", nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	cookie := loginAdmin(t, handler, "password")
	response := adminRequest(handler, http.MethodGet, "/api/v1/admin/sync-schedules", "", "", cookie)
	body := response.Body.String()
	first, second, metadata := strings.Index(body, `"id":"2"`), strings.Index(body, `"id":"11"`), strings.Index(body, `"id":"12"`)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || first < 0 || second <= first || metadata <= second || !strings.Contains(body, `"available_targets":["ugc","tmdb_metadata_refresh"]`) || strings.Count(body, `"next_runs":[`) != 3 {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), body)
	}
}

func TestAdminSyncScheduleCRUDStrictBodiesOriginAndErrors(t *testing.T) {
	now := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	controller := &fakeSyncScheduleController{now: now, available: []syncschedule.Target{syncschedule.TargetUGC}}
	handler := syncScheduleAdminHandler(t, controller)
	cookie := loginAdmin(t, handler, "password")
	origin := "http://localhost:3000"
	body := `{"enabled":true,"schedule":{"kind":"daily","time":"09:30"}}`

	wrongOrigin := adminRequest(handler, http.MethodPost, "/api/v1/admin/sync-schedules/ugc", body, "https://evil.example", cookie)
	assertAPIError(t, wrongOrigin, http.StatusForbidden, "origin_forbidden", "Origine non autorisée.")
	invalid := adminRequest(handler, http.MethodPost, "/api/v1/admin/sync-schedules/all", body, origin, cookie)
	assertAPIError(t, invalid, http.StatusBadRequest, "invalid_sync_schedule", "Configuration de synchronisation invalide.")
	invalid = adminRequest(handler, http.MethodPost, "/api/v1/admin/sync-schedules/ugc", `{"enabled":true,"schedule":{"kind":"daily","time":"09:30"},"extra":1}`, origin, cookie)
	assertAPIError(t, invalid, http.StatusBadRequest, "invalid_sync_schedule", "Configuration de synchronisation invalide.")

	created := adminRequest(handler, http.MethodPost, "/api/v1/admin/sync-schedules/ugc", body, origin, cookie)
	if created.Code != http.StatusCreated || controller.lastOp != "create" || !strings.Contains(created.Body.String(), `"id":"41"`) || !strings.Contains(created.Body.String(), `"target":"ugc"`) {
		t.Fatalf("created status=%d call=%s body=%s", created.Code, controller.lastOp, created.Body.String())
	}
	updated := adminRequest(handler, http.MethodPut, "/api/v1/admin/sync-schedules/ugc/41", body, origin, cookie)
	if updated.Code != http.StatusOK || controller.lastOp != "update" || controller.lastID != 41 {
		t.Fatalf("update status=%d op=%s id=%d", updated.Code, controller.lastOp, controller.lastID)
	}
	badID := adminRequest(handler, http.MethodPut, "/api/v1/admin/sync-schedules/ugc/041", body, origin, cookie)
	assertAPIError(t, badID, http.StatusBadRequest, "invalid_sync_schedule", "Configuration de synchronisation invalide.")
	badDelete := adminRequest(handler, http.MethodDelete, "/api/v1/admin/sync-schedules/ugc/41", `{}`, origin, cookie)
	assertAPIError(t, badDelete, http.StatusBadRequest, "invalid_sync_schedule", "Configuration de synchronisation invalide.")
	deleted := adminRequest(handler, http.MethodDelete, "/api/v1/admin/sync-schedules/ugc/41", "", origin, cookie)
	if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 || controller.lastOp != "delete" {
		t.Fatalf("delete status=%d body=%s", deleted.Code, deleted.Body.String())
	}

	controller.err = syncschedule.ErrScheduleMissing
	notFound := adminRequest(handler, http.MethodPut, "/api/v1/admin/sync-schedules/ugc/41", body, origin, cookie)
	assertAPIError(t, notFound, http.StatusNotFound, "sync_schedule_not_found", "Planification de synchronisation introuvable.")
	controller.err = syncschedule.ErrTargetUnavailable
	unavailable := adminRequest(handler, http.MethodPost, "/api/v1/admin/sync-schedules/ugc", body, origin, cookie)
	assertAPIError(t, unavailable, http.StatusServiceUnavailable, "sync_schedule_target_unavailable", "Cette synchronisation n'est pas disponible.")
	controller.err = errors.New("database synthetic-secret")
	failure := adminRequest(handler, http.MethodPost, "/api/v1/admin/sync-schedules/ugc", body, origin, cookie)
	assertAPIError(t, failure, http.StatusBadGateway, "sync_schedule_failed", "La planification des synchronisations n'a pas pu être traitée.")
	if strings.Contains(failure.Body.String(), "synthetic") {
		t.Fatalf("leaked body=%s", failure.Body.String())
	}
}

func TestAdminSyncSchedulesUnavailableController(t *testing.T) {
	handler := syncScheduleAdminHandler(t, nil)
	cookie := loginAdmin(t, handler, "password")
	for _, request := range []struct{ method, path, body, origin string }{
		{http.MethodGet, "/api/v1/admin/sync-schedules", "", ""},
		{http.MethodPost, "/api/v1/admin/sync-schedules/ugc", `{"enabled":false,"schedule":{"kind":"daily","time":"09:30"}}`, "http://localhost:3000"},
		{http.MethodPut, "/api/v1/admin/sync-schedules/ugc/1", `{"enabled":false,"schedule":{"kind":"daily","time":"09:30"}}`, "http://localhost:3000"},
		{http.MethodDelete, "/api/v1/admin/sync-schedules/ugc/1", "", "http://localhost:3000"},
	} {
		assertAPIError(t, adminRequest(handler, request.method, request.path, request.body, request.origin, cookie), http.StatusServiceUnavailable, "sync_schedule_unavailable", "Planification des synchronisations indisponible.")
	}
}

func TestAdminNoeCinemasScheduleCRUDAndOrder(t *testing.T) {
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	c := &fakeSyncScheduleController{now: now, available: []syncschedule.Target{syncschedule.TargetGrandEcran, syncschedule.TargetNoeCinemas, syncschedule.TargetMetadataRefresh}}
	for i, target := range []syncschedule.Target{syncschedule.TargetMetadataRefresh, syncschedule.TargetNoeCinemas, syncschedule.TargetGrandEcran} {
		c.list = append(c.list, syncschedule.Schedule{ID: int64(i + 1), Target: target, Revision: 1, Definition: syncschedule.Definition{Kind: syncschedule.KindDaily, Time: "10:00"}, UpdatedAt: now})
	}
	h := syncScheduleAdminHandler(t, c)
	origin := "http://localhost:3000"
	path := "/api/v1/admin/sync-schedules/noecinemas"
	body := `{"enabled":false,"schedule":{"kind":"daily","time":"10:00"}}`
	assertAPIError(t, adminRequest(h, http.MethodPost, path, body, origin, nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	cookie := loginAdmin(t, h, "password")
	assertAPIError(t, adminRequest(h, http.MethodPost, path, body, "https://evil.example", cookie), http.StatusForbidden, "origin_forbidden", "Origine non autorisée.")
	list := adminRequest(h, http.MethodGet, "/api/v1/admin/sync-schedules", "", "", cookie)
	text := list.Body.String()
	if list.Code != 200 || strings.Index(text, `"id":"3"`) > strings.Index(text, `"id":"2"`) || strings.Index(text, `"id":"2"`) > strings.Index(text, `"id":"1"`) || !strings.Contains(text, `"available_targets":["grandecran","noecinemas","tmdb_metadata_refresh"]`) {
		t.Fatalf("list=%s", text)
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{{http.MethodPost, path, body, 201}, {http.MethodPut, path + "/41", body, 200}, {http.MethodDelete, path + "/41", "", 204}} {
		r := adminRequest(h, tc.method, tc.path, tc.body, origin, cookie)
		if r.Code != tc.status || c.lastTarget != syncschedule.TargetNoeCinemas {
			t.Fatalf("mutation status=%d target=%s", r.Code, c.lastTarget)
		}
	}
	c.err = syncschedule.ErrTargetUnavailable
	assertAPIError(t, adminRequest(h, http.MethodPost, path, body, origin, cookie), http.StatusServiceUnavailable, "sync_schedule_target_unavailable", "Cette synchronisation n'est pas disponible.")
}

type fakeSyncScheduleHistoryReader struct {
	histories map[int64]synccontrol.ScheduleHistory
	err       error
	ids       []int64
	since     time.Time
}

func (r *fakeSyncScheduleHistoryReader) ScheduleHistories(_ context.Context, ids []int64, since time.Time) (map[int64]synccontrol.ScheduleHistory, error) {
	r.ids, r.since = ids, since
	return r.histories, r.err
}

func TestAdminSyncSchedulesListRunHistoryPerSchedule(t *testing.T) {
	now := time.Date(2026, 12, 24, 13, 0, 0, 0, time.UTC)
	daily := syncschedule.Definition{Kind: syncschedule.KindDaily, Time: "01:30"}
	controller := &fakeSyncScheduleController{now: now, list: []syncschedule.Schedule{
		{ID: 4, Target: syncschedule.TargetCGR, Revision: 2, Definition: daily, UpdatedAt: now},
		{ID: 27, Target: syncschedule.TargetCGR, Revision: 1, Definition: daily, UpdatedAt: now},
		{ID: 28, Target: syncschedule.TargetCotecine, Revision: 1, Definition: daily, UpdatedAt: now},
		{ID: 7, Target: syncschedule.TargetMetadataRefresh, Revision: 1, Definition: daily, UpdatedAt: now},
	}}
	planned := time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC)
	finished := planned.Add(30*time.Minute + 7*time.Second)
	median, longest := 54*time.Second+499*time.Millisecond, 69*time.Second+500*time.Millisecond
	reader := &fakeSyncScheduleHistoryReader{histories: map[int64]synccontrol.ScheduleHistory{
		4: {MedianDuration: &median, MaxDuration: &longest},
		27: {Runs: []synccontrol.ScheduleRun{{ScheduledFor: planned, Attempts: []synccontrol.ScheduleAttempt{
			{Attempt: 0, State: synccontrol.ProviderFailed, StartedAt: planned.Add(48 * time.Second), FinishedAt: &finished},
			{Attempt: 2, State: synccontrol.ProviderFailed, StartedAt: planned.Add(30 * time.Minute), FinishedAt: &finished, ErrorCode: synccontrol.FailureProviderSync, ErrorDetail: "showtime language is unknown"},
		}}}},
	}}
	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	handler := testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews, SyncSchedules: controller, SyncHistory: reader, Now: func() time.Time { return now }})
	cookie := loginAdmin(t, handler, "password")

	response := adminRequest(handler, http.MethodGet, "/api/v1/admin/sync-schedules", "", "", cookie)
	var body struct {
		Schedules []struct {
			ID      string `json:"id"`
			History *struct {
				Median     *int64 `json:"median_duration_seconds"`
				Max        *int64 `json:"max_duration_seconds"`
				RecentRuns []struct {
					Wait     *int64 `json:"wait_seconds"`
					Attempts []struct {
						Attempt     int    `json:"attempt"`
						State       string `json:"state"`
						ErrorCode   string `json:"error_code"`
						ErrorDetail string `json:"error_detail"`
					} `json:"attempts"`
				} `json:"recent_runs"`
			} `json:"history"`
		} `json:"schedules"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK || len(body.Schedules) != 4 {
		t.Fatalf("status=%d err=%v body=%s", response.Code, err, response.Body.String())
	}
	if !slices.Equal(reader.ids, []int64{4, 27, 28}) || !reader.since.Equal(now.AddDate(0, 0, -14)) {
		t.Fatalf("ids=%v since=%v", reader.ids, reader.since)
	}
	daily4, monday, empty, metadata := body.Schedules[0].History, body.Schedules[1].History, body.Schedules[2].History, body.Schedules[3].History
	if daily4 == nil || *daily4.Median != 54 || *daily4.Max != 70 {
		t.Fatalf("daily history=%+v", daily4)
	}
	if monday == nil || monday.Median != nil || len(monday.RecentRuns) != 1 || *monday.RecentRuns[0].Wait != 48 || len(monday.RecentRuns[0].Attempts) != 2 || monday.RecentRuns[0].Attempts[1].State != "failed" || monday.RecentRuns[0].Attempts[1].ErrorCode != "provider_sync_failed" || monday.RecentRuns[0].Attempts[1].ErrorDetail != "showtime language is unknown" {
		t.Fatalf("monday history=%+v", monday)
	}
	if empty == nil || empty.RecentRuns == nil || len(empty.RecentRuns) != 0 || metadata != nil {
		t.Fatalf("empty=%+v metadata=%+v", empty, metadata)
	}

	saved := adminRequest(handler, http.MethodPut, "/api/v1/admin/sync-schedules/cgr/27", `{"enabled":false,"schedule":{"kind":"daily","time":"09:30"}}`, "http://localhost:3000", cookie)
	if saved.Code != http.StatusOK || strings.Contains(saved.Body.String(), "history") {
		t.Fatalf("saved status=%d body=%s", saved.Code, saved.Body.String())
	}

	reader.err = errors.New("database synthetic-secret")
	failure := adminRequest(handler, http.MethodGet, "/api/v1/admin/sync-schedules", "", "", cookie)
	assertAPIError(t, failure, http.StatusBadGateway, "sync_schedule_failed", "La planification des synchronisations n'a pas pu être traitée.")
}
