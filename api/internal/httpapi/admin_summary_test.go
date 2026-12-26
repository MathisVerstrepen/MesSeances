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

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/enrichment"
	"messeances/api/internal/geocoding"
	"messeances/api/internal/schedule"
	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncschedule"
	"messeances/api/internal/syncsource"
)

const adminSummaryPath = "/api/v1/admin/summary"

// summaryReviewStore serves the review page and the summary from one list.
type summaryReviewStore struct {
	adminReviewStore
	matches map[enrichment.PendingMatchFilter][]enrichment.QueuedMatch
	reads   int
	err     error
}

func (s *summaryReviewStore) PendingMatchCount(_ context.Context, filter enrichment.PendingMatchFilter, _ string) (int, error) {
	return len(s.matches[filter]), nil
}

func (s *summaryReviewStore) NextPendingMatches(_ context.Context, filter enrichment.PendingMatchFilter, limit int) (enrichment.PendingMatchQueue, error) {
	s.reads++
	matches := s.matches[filter]
	return enrichment.PendingMatchQueue{Total: len(matches), Items: matches[:min(limit, len(matches))]}, s.err
}

type summaryImages struct {
	theaterImageFake
	items []cinemaimage.Theater
}

func (f *summaryImages) List(_ context.Context, query cinemaimage.ListQuery) (cinemaimage.Inventory, error) {
	f.calls++
	return cinemaimage.Inventory{Items: f.items, Limit: len(f.items), Total: len(f.items)}, f.err
}

type summaryFixture struct {
	handler   http.Handler
	cookie    *http.Cookie
	now       time.Time
	reviews   *summaryReviewStore
	overview  *fakeSyncOverview
	schedules *fakeSyncScheduleController
	sources   *fakeSyncSourceController
	images    *summaryImages
	locations *theaterLocationControllerFake
	movies    *adminMovieStoreStub
}

func newSummaryFixture(t *testing.T) *summaryFixture {
	t.Helper()
	start := time.Date(2026, 12, 26, 11, 0, 0, 0, time.UTC)
	f := &summaryFixture{now: start}
	at := func(hours int) *time.Time {
		value := start.Add(time.Duration(hours) * time.Hour)
		return &value
	}
	showtimes := 900
	run := func(id string, state synccontrol.ProviderState, hours int) *synccontrol.SourceRun {
		return &synccontrol.SourceRun{ID: id, Target: synccontrol.TargetAll, State: state, StartedAt: *at(hours), FinishedAt: at(hours)}
	}
	f.overview = &fakeSyncOverview{overviews: []synccontrol.SourceOverview{
		{Target: synccontrol.TargetUGC, LastRun: run("1", synccontrol.ProviderSucceeded, -3), Attention: []synccontrol.SourceAttention{}, Points: []synccontrol.SourcePoint{{At: start, Showtimes: &showtimes}}},
		{Target: synccontrol.TargetPathe, LastRun: run("2", synccontrol.ProviderSucceeded, -2), Attention: []synccontrol.SourceAttention{synccontrol.AttentionCinemas}, MissingCinemas: []synccontrol.MissingCinema{{Name: "Pathé Annecy", LastSeenAt: start}}, Points: []synccontrol.SourcePoint{{At: start, Showtimes: &showtimes}}},
		{Target: synccontrol.TargetCinemovida, LastRun: run("3", synccontrol.ProviderFailed, -1), Failures: 3, Attention: []synccontrol.SourceAttention{}},
		{Target: synccontrol.TargetVeo, Attention: []synccontrol.SourceAttention{}},
	}}
	daily := syncschedule.Definition{Kind: syncschedule.KindDaily, Time: "01:30"}
	f.schedules = &fakeSyncScheduleController{now: start, available: []syncschedule.Target{syncschedule.TargetUGC}, list: []syncschedule.Schedule{{ID: 4, Target: syncschedule.TargetUGC, Revision: 2, Enabled: true, Definition: daily, UpdatedAt: start}}}
	planned := start.Add(-24 * time.Hour)
	history := &fakeSyncScheduleHistoryReader{histories: map[int64]synccontrol.ScheduleHistory{4: {
		MedianDuration: new(time.Minute), MaxDuration: new(2 * time.Minute),
		Runs: []synccontrol.ScheduleRun{{ScheduledFor: planned, Attempts: []synccontrol.ScheduleAttempt{{State: synccontrol.ProviderSucceeded, StartedAt: planned}}}},
	}}}
	source := func(key string, enabled bool) syncsource.AdminSource {
		return syncsource.AdminSource{Source: syncsource.Source{Provider: schedule.ProviderScare, Key: key, Name: key}, Enabled: enabled, CreatedAt: planned, UpdatedAt: planned}
	}
	f.sources = &fakeSyncSourceController{
		sources: []syncsource.AdminSource{source("open", true), source("never", true), source("closed", true), source("disabled", false)},
		theaters: []syncsource.Theater{
			{ID: "scare-open", Provider: schedule.ProviderScare, ProviderID: "open", Name: "Ouvert", Upcoming: 12},
			{ID: "scare-closed", Provider: schedule.ProviderScare, ProviderID: "closed", Name: "Fermé", LastPastDate: &planned},
			{ID: "ugc-1", Provider: schedule.ProviderUGC, ProviderID: "1", Name: "UGC", Upcoming: 90},
		},
	}
	match := func(id string, startTime *time.Time) enrichment.QueuedMatch {
		return enrichment.QueuedMatch{SourceProvider: enrichment.SourceUGC, SourceMovieID: id, SourceTitle: "Film " + id, StartTime: startTime}
	}
	f.reviews = &summaryReviewStore{matches: map[enrichment.PendingMatchFilter][]enrichment.QueuedMatch{
		enrichment.PendingMatchFilterUnresolved: {match("1", at(5)), match("2", at(30)), match("3", at(40)), match("4", nil), match("5", nil), match("6", nil)},
		enrichment.PendingMatchFilterNonFilm:    {match("7", at(6)), match("8", nil)},
	}}
	f.movies = &adminMovieStoreStub{showtimeCount: 8}
	cinema := func(id string, upcoming int, image *cinemaimage.Image) cinemaimage.Theater {
		return cinemaimage.Theater{TheaterID: id, Name: "Cinéma " + id, City: "Lille", UpcomingShowtimes: upcoming, Result: cinemaimage.Result{Image: image}}
	}
	f.images = &summaryImages{items: []cinemaimage.Theater{
		cinema("a", 5, nil), cinema("b", 90, nil), cinema("c", 50, nil), cinema("d", 7, nil), cinema("e", 60, nil), cinema("f", 1, nil),
		cinema("g", 10, &cinemaimage.Image{Width: 2720}), cinema("h", 10, &cinemaimage.Image{Width: 1200}), cinema("i", 10, &cinemaimage.Image{Width: 1200}),
	}}
	f.locations = &theaterLocationControllerFake{positions: []geocoding.TheaterPosition{
		{TheaterID: "a", Name: "Placé", UpcomingShowtimes: 500, Published: true},
		{TheaterID: "b", Name: "Nouveau", UpcomingShowtimes: 3, Issue: geocoding.IssueNew},
		{TheaterID: "c", Name: "Ambigu", UpcomingShowtimes: 30, Issue: geocoding.IssueAmbiguous},
		{TheaterID: "d", Name: "Douteux", UpcomingShowtimes: 300, Published: true, Check: &geocoding.PositionCheck{Reason: geocoding.CheckNearTheater}},
	}}
	poster := "https://image.tmdb.org/t/p/w500/king.jpg"
	date := "2026-12-30"
	upcoming := &summaryUpcomingStore{upcomingReviewHTTPStore{item: enrichment.AdminUpcomingMovie{TMDBID: 42, Title: "King", PosterURL: &poster, FrenchReleaseDate: &date, Screenings: enrichment.UpcomingScreenings{Total: 78, Upcoming: 12}}}}
	f.handler = testHandlerWithAdmin(t, AdminOptions{
		Password: "password", SessionSecret: "test-session-secret", Now: func() time.Time { return f.now },
		Reviews: enrichment.NewReviewService(f.reviews, adminProvider{}, time.Now),
		Syncs:   &fakeSyncController{}, SyncOverview: f.overview, SyncSchedules: f.schedules, SyncHistory: history, SyncSources: f.sources,
		Movies: enrichment.NewAdminMovieService(f.movies, nil), TheaterImages: f.images, TheaterLocations: f.locations,
		TheaterGeocoding: &fakeTheaterGeocodingController{snapshot: &geocoding.RunStatus{ID: "1", StartedAt: planned, FinishedAt: at(-20)}},
		UpcomingReviews:  enrichment.NewUpcomingReviewService(upcoming, func() time.Time { return start }),
	})
	f.cookie = loginAdmin(t, f.handler, "password")
	return f
}

// summaryUpcomingStore counts its films in the tab the summary reads.
type summaryUpcomingStore struct{ upcomingReviewHTTPStore }

func (s *summaryUpcomingStore) UpcomingReviews(ctx context.Context, q enrichment.UpcomingReviewQuery, now time.Time) (enrichment.UpcomingReviewList, error) {
	list, err := s.upcomingReviewHTTPStore.UpcomingReviews(ctx, q, now)
	if list.Summary != nil {
		list.Summary.Filters["needs_review"] = list.Total
	}
	return list, err
}

func (f *summaryFixture) get(t *testing.T, path string, target any) string {
	t.Helper()
	response := adminRequest(f.handler, http.MethodGet, path, "", "", f.cookie)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s status=%d body=%s", path, response.Code, response.Body.String())
	}
	body := response.Body.String()
	if err := json.Unmarshal([]byte(body), target); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return body
}

// syncSourceItem embeds an unexported pointer, which JSON cannot fill.
type sourcesView struct {
	Sources []struct {
		Key     string
		Enabled bool
		Theater *struct {
			UpcomingShowtimes int `json:"upcoming_showtimes"`
		}
	}
	Today              string
	Chains, Connectors []json.RawMessage
}

type summaryView struct {
	adminSummaryResponse
	SyncSources *sourcesView `json:"sync_sources"`
}

func (f *summaryFixture) read(t *testing.T) summaryView {
	t.Helper()
	var summary summaryView
	f.get(t, adminSummaryPath, &summary)
	return summary
}

// Every number must equal the list of its page, read here on the same data.
func TestAdminSummaryCountsWhatEachPageLists(t *testing.T) {
	f := newSummaryFixture(t)
	assertAPIError(t, adminRequest(f.handler, http.MethodGet, adminSummaryPath, "", "", nil), http.StatusUnauthorized, "unauthorized", "Authentification requise.")
	var summary summaryView
	body := f.get(t, adminSummaryPath, &summary)
	if strings.Contains(body, "account") {
		t.Fatalf("accounts in summary: %s", body)
	}
	if !summary.GeneratedAt.Equal(f.now) {
		t.Fatalf("generated_at=%v", summary.GeneratedAt)
	}

	var overview syncOverviewResponse
	f.get(t, "/api/v1/admin/syncs/overview", &overview)
	var problems []synccontrol.Target
	for _, source := range overview.Sources {
		if source.LastRun != nil && (source.LastRun.State == synccontrol.ProviderFailed || len(source.Attention) != 0) {
			problems = append(problems, source.Target)
		}
	}
	var listed []synccontrol.Target
	for _, source := range summary.Sync.Sources {
		listed = append(listed, source.Target)
		if len(source.Points) != 0 {
			t.Fatalf("curve in summary: %+v", source)
		}
	}
	if !slices.Equal(listed, problems) || len(listed) != 2 || len(overview.Sources[1].Points) != 1 {
		t.Fatalf("sync=%v want=%v", listed, problems)
	}
	if last := summary.Sync.LastRun; last == nil || last.Target != synccontrol.TargetCinemovida {
		t.Fatalf("last run=%+v", last)
	}

	var sources sourcesView
	f.get(t, "/api/v1/admin/sync-sources", &sources)
	var silent, summarized []string
	for _, source := range sources.Sources {
		if source.Enabled && (source.Theater == nil || source.Theater.UpcomingShowtimes == 0) {
			silent = append(silent, source.Key)
		}
	}
	for _, source := range summary.SyncSources.Sources {
		summarized = append(summarized, source.Key)
	}
	if !slices.Equal(summarized, silent) || len(silent) != 2 || len(sources.Chains) != 1 || len(summary.SyncSources.Chains) != 0 ||
		summary.SyncSources.Today != sources.Today || len(summary.SyncSources.Connectors) != len(sources.Connectors) {
		t.Fatalf("sources=%+v want=%v", summary.SyncSources, silent)
	}

	var schedules syncSchedulesResponse
	f.get(t, "/api/v1/admin/sync-schedules", &schedules)
	got, want := summary.SyncSchedules.Schedules[0], schedules.Schedules[0]
	if len(want.History.RecentRuns) != 1 || len(got.History.RecentRuns) != 0 || *got.History.MaxDurationSeconds != *want.History.MaxDurationSeconds ||
		got.ID != want.ID || !slices.Equal(summary.SyncSchedules.AvailableTargets, schedules.AvailableTargets) {
		t.Fatalf("schedule=%+v want=%+v", got, want)
	}

	for status, count := range map[string]int{"unresolved": summary.TMDBMatches.Unresolved, "non_film": summary.TMDBMatches.NonFilm} {
		var page struct{ Total int }
		f.get(t, "/api/v1/admin/tmdb-matches?status="+status, &page)
		if page.Total != count || count == 0 {
			t.Fatalf("%s=%d page=%d", status, count, page.Total)
		}
	}
	var queued []string
	for _, item := range summary.TMDBMatches.Items {
		queued = append(queued, item.SourceMovieID)
	}
	if !slices.Equal(queued, []string{"1", "7", "2", "3", "4"}) {
		t.Fatalf("next screenings first: %v", queued)
	}

	var movies enrichment.AdminMovieList
	f.get(t, "/api/v1/admin/movies?totals=true&showtimes=upcoming&missing=any&non_film=film&sort=showtime_count&direction=desc", &movies)
	if summary.Movies.MissingPoster != movies.Totals.MissingPoster || summary.Movies.Incomplete != movies.Totals.Incomplete || summary.Movies.Items[0].ID != movies.Items[0].ID ||
		f.movies.query.Missing != enrichment.AdminMovieMissingAny || len(summary.Movies.Items[0].Missing) != 5 {
		t.Fatalf("movies=%+v", summary.Movies)
	}

	var images cinemaimage.Inventory
	f.get(t, "/api/v1/admin/theaters?all=true", &images)
	without := 0
	for _, theater := range images.Items {
		if theater.Image == nil {
			without++
		}
	}
	if summary.TheaterImages.Missing != without || !slices.Equal(summary.TheaterImages.Widths, []adminSummaryWidth{{1200, 2}, {2720, 1}}) ||
		!slices.Equal(theaterIDs(summary.TheaterImages.Items), []string{"b", "e", "c", "d", "a"}) {
		t.Fatalf("images=%+v", summary.TheaterImages)
	}

	var positions theaterPositionsResponse
	f.get(t, "/api/v1/admin/theater-locations?scope=all", &positions)
	missing, toCheck := 0, 0
	for _, position := range positions.Items {
		if position.Issue != "" {
			missing++
		}
		if position.Check != nil {
			toCheck++
		}
	}
	locations := summary.TheaterLocations
	if locations.Missing != missing || locations.ToCheck != toCheck || missing != 2 || toCheck != 1 || !slices.Equal(theaterIDs(locations.Items), []string{"c", "b", "d"}) ||
		locations.LastGeocodingAt == nil || !locations.LastGeocodingAt.Equal(f.now.Add(-20*time.Hour)) {
		t.Fatalf("locations=%+v", locations)
	}

	var upcoming enrichment.UpcomingReviewList
	f.get(t, "/api/v1/admin/tmdb-upcoming-movies?filter=needs_review&sort=group&summary=true", &upcoming)
	if summary.UpcomingMovies.NeedsReview != upcoming.Total || summary.UpcomingMovies.NeedsReview != upcoming.Summary.Filters["needs_review"] || summary.UpcomingMovies.Items[0].Showtimes != 78 || summary.UpcomingMovies.Items[0].TMDBID != upcoming.Items[0].TMDBID {
		t.Fatalf("upcoming=%+v", summary.UpcomingMovies)
	}
}

func theaterIDs(cinemas []adminSummaryCinema) []string {
	ids := make([]string, len(cinemas))
	for i, cinema := range cinemas {
		ids[i] = cinema.TheaterID
	}
	return ids
}

func TestAdminSummaryIsKeptAMinuteAndReadAgainAfterAChange(t *testing.T) {
	f := newSummaryFixture(t)
	f.read(t)
	started := f.now
	reads := func() [2]int { return [2]int{f.reviews.reads, f.images.calls} }
	first := reads()
	f.now = started.Add(59 * time.Second)
	if summary := f.read(t); reads() != first || !summary.GeneratedAt.Equal(started) {
		t.Fatalf("reads=%v generated_at=%v", reads(), summary.GeneratedAt)
	}
	f.now = started.Add(time.Minute)
	if summary := f.read(t); reads() != [2]int{2 * first[0], 2 * first[1]} || !summary.GeneratedAt.Equal(f.now) {
		t.Fatalf("after a minute: reads=%v generated_at=%v", reads(), summary.GeneratedAt)
	}
	f.get(t, adminSummaryPath+"?refresh=true", &summaryView{})
	if reads() != [2]int{3 * first[0], 3 * first[1]} {
		t.Fatalf("refresh reads=%v", reads())
	}

	f.locations.positions = f.locations.positions[:2]
	if summary := f.read(t); summary.TheaterLocations.Missing != 2 {
		t.Fatalf("kept part=%+v", summary.TheaterLocations)
	}
	changed := adminRequest(f.handler, http.MethodDelete, "/api/v1/admin/sync-schedules/ugc/4", "", "http://localhost:3000", f.cookie)
	if changed.Code != http.StatusNoContent {
		t.Fatalf("change status=%d", changed.Code)
	}
	if summary := f.read(t); summary.TheaterLocations.Missing != 1 {
		t.Fatalf("after a change=%+v", summary.TheaterLocations)
	}

	for _, query := range []string{"?refresh=1", "?refresh=true&refresh=true", "?other=true", "?refresh=true&other=1"} {
		assertAPIError(t, adminRequest(f.handler, http.MethodGet, adminSummaryPath+query, "", "", f.cookie), http.StatusBadRequest, "invalid_query", "Paramètres invalides.")
	}
}

func TestAdminSummaryFailuresStayInTheirPart(t *testing.T) {
	f := newSummaryFixture(t)
	f.reviews.err = errors.New("synthetic-secret")
	var summary summaryView
	body := f.get(t, adminSummaryPath, &summary)
	if summary.TMDBMatches != nil || !strings.Contains(body, `"tmdb_matches":null`) || strings.Contains(body, "synthetic-secret") ||
		summary.Sync == nil || summary.SyncSources == nil || summary.SyncSchedules == nil || summary.UpcomingMovies == nil || summary.Movies == nil || summary.TheaterImages == nil || summary.TheaterLocations == nil {
		t.Fatalf("one failure: %s", body)
	}
	images := f.images.calls
	f.reviews.err = nil
	// Only what failed is read again.
	if summary := f.read(t); summary.TMDBMatches == nil || f.images.calls != images {
		t.Fatalf("after a failure: %+v images=%d", summary.TMDBMatches, f.images.calls)
	}
	// A part that fails later is not answered with its previous value.
	f.now = f.now.Add(2 * time.Minute)
	f.images.err = errors.New("synthetic-secret")
	if summary := f.read(t); summary.TheaterImages != nil {
		t.Fatalf("stale part=%+v", summary.TheaterImages)
	}

	reviews := enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now)
	bare := testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-session-secret", Reviews: reviews})
	response := adminRequest(bare, http.MethodGet, adminSummaryPath, "", "", loginAdmin(t, bare, "password"))
	for _, part := range []string{"sync", "sync_sources", "sync_schedules", "upcoming_movies", "movies", "theater_images", "theater_locations"} {
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"`+part+`":null`) {
			t.Fatalf("unconfigured %s: status=%d body=%s", part, response.Code, response.Body.String())
		}
	}
}
