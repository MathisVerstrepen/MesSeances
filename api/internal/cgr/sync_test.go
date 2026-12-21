package cgr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/schedule"
)

type fakeGetter struct {
	mu                    sync.Mutex
	requests              []string
	maxScheduleWindowDays int
	malformedMovies       bool
	moviesBody            []byte
	scheduleBodies        map[string][]byte
	scheduleUnavailable   bool
}

type linkedGetter struct {
	*fakeGetter
	pageError error
	pageCalls int
}

func (g *linkedGetter) MoviePageIndex(context.Context) ([]byte, error) {
	g.pageCalls++
	return []byte(`<urlset><url><loc>https://www.cgrcinemas.fr/films-a-l-affiche/1001-source-title/</loc></url></urlset>`), g.pageError
}

func TestSyncCapturesPublishedMoviePages(t *testing.T) {
	getter := &linkedGetter{fakeGetter: &fakeGetter{}}
	o := SyncOptions{From: "2026-08-25", Now: time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)}
	d, _, err := Sync(t.Context(), getter, o)
	if err != nil || getter.pageCalls != 1 {
		t.Fatal("source index unavailable", err)
	}
	found := false
	for _, r := range d.Showtimes {
		if r.Movie.ProviderID == "1001" {
			found = true
			if r.Movie.SourcePageURL != "https://www.cgrcinemas.fr/films-a-l-affiche/1001-source-title/" {
				t.Fatal("source URL not captured")
			}
		}
	}
	if !found {
		t.Fatal("fixture movie missing")
	}
	getter = &linkedGetter{fakeGetter: &fakeGetter{}, pageError: context.Canceled}
	if d, _, err := Sync(t.Context(), getter, o); !errors.Is(err, context.Canceled) || len(d.Showtimes) != 0 {
		t.Fatal("failed source lookup must not publish partial dataset", err)
	}
}

type nationalGetter struct {
	mu             sync.Mutex
	requests       int
	failTheater    string
	staleSchedules int
	cinemasBody    []byte
}

func newNationalGetter(t *testing.T, count int) *nationalGetter {
	t.Helper()
	nodes := make([]map[string]any, count)
	for index := range nodes {
		id := fmt.Sprintf("A%04d", index+1)
		nodes[index] = map[string]any{
			"id": id, "name": "CGR Synthetic " + id, "path": "/theaters/" + strings.ToLower(id) + "-cgr-synthetic", "timeZone": schedule.Timezone,
			"practicalInfo": map[string]any{"location": map[string]any{"address": "1 rue Synthetic", "city": "Test", "zip": "75000"}},
		}
	}
	body, err := json.Marshal(map[string]any{"data": map[string]any{"allTheater": map[string]any{"nodes": nodes}}})
	if err != nil {
		t.Fatal(err)
	}
	return &nationalGetter{cinemasBody: body}
}

func (g *nationalGetter) Get(_ context.Context, operation Operation, rawURL string) ([]byte, error) {
	g.mu.Lock()
	g.requests++
	g.mu.Unlock()
	parsed, _ := url.Parse(rawURL)
	switch operation {
	case OperationCinemas:
		return append([]byte(nil), g.cinemasBody...), nil
	case OperationProgram:
		return []byte(`{"movieIds":{"releaseAsc":["1001"],"releaseDesc":["1001"],"titleAsc":["1001"]},"scheduledDays":{"1001":["2026-08-25"]}}`), nil
	case OperationMovies:
		return []byte(`[{"id":"1001","title":"Synthetic","runtime":5400,"poster":null,"genres":"Drame"}]`), nil
	case OperationSchedule:
		var theater struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal([]byte(parsed.Query().Get("theaters")), &theater)
		if theater.ID == g.failTheater {
			return nil, &RequestError{Operation: OperationSchedule, Category: CategoryStatus, StatusCode: 400}
		}
		g.mu.Lock()
		if g.staleSchedules > 0 {
			g.staleSchedules--
			g.mu.Unlock()
			return []byte(fmt.Sprintf(`{"%s":{"schedule":{}}}`, theater.ID)), nil
		}
		g.mu.Unlock()
		body := fmt.Sprintf(`{"%s":{"schedule":{"1001":{"2026-08-25":[{"id":"show-%s","startsAt":"2026-08-25T20:00:00","tags":["Localization.Language.French"],"data":{"ticketing":[{"provider":"default","type":"DESKTOP","urls":["https://achat.cgrcinemas.fr/synthetic/r/%d"]}]}}]}}}}`, theater.ID, theater.ID, 10000+g.RequestCount())
		return []byte(body), nil
	default:
		return nil, fmt.Errorf("unexpected operation")
	}
}

func (g *nationalGetter) RequestCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.requests
}

func (g *fakeGetter) Get(_ context.Context, operation Operation, rawURL string) ([]byte, error) {
	g.mu.Lock()
	g.requests = append(g.requests, rawURL)
	g.mu.Unlock()
	if operation == OperationCinemas {
		return readFixture("cinemas.json")
	}
	parsed, _ := url.Parse(rawURL)
	switch operation {
	case OperationProgram:
		return readFixture(map[string]string{"W8010": "program_w8010.json", "P0867": "program_p0867.json"}[parsed.Query().Get("theaterId")])
	case OperationMovies:
		if g.malformedMovies {
			return []byte(`[{"id":"1001","title":"Film","runtime":5400,"poster":null,"genres":42}]`), nil
		}
		if g.moviesBody != nil {
			return g.moviesBody, nil
		}
		return readFixture("movies.json")
	case OperationSchedule:
		if g.scheduleUnavailable {
			return nil, &RequestError{Operation: OperationSchedule, Category: CategoryServer, StatusCode: 500}
		}
		if g.maxScheduleWindowDays > 0 {
			from, _ := time.Parse("2006-01-02T15:04:05", parsed.Query().Get("from"))
			to, _ := time.Parse("2006-01-02T15:04:05", parsed.Query().Get("to"))
			if int(to.Sub(from).Hours()/24) > g.maxScheduleWindowDays {
				return nil, &RequestError{Operation: OperationSchedule, Category: CategoryServer, StatusCode: 500}
			}
		}
		var theater struct {
			ID string `json:"id"`
		}
		_ = jsonUnmarshal([]byte(parsed.Query().Get("theaters")), &theater)
		if body, ok := g.scheduleBodies[theater.ID]; ok {
			return body, nil
		}
		return readFixture(map[string]string{"W8010": "schedule_w8010.json", "P0867": "schedule_p0867.json"}[theater.ID])
	default:
		return nil, fmt.Errorf("unexpected operation")
	}
}

func TestScheduleWindowFallbackStopsWhenSingleDayProbeFails(t *testing.T) {
	getter := &fakeGetter{scheduleUnavailable: true}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	program := map[string][]string{"1001": {"2026-08-25", "2026-08-26"}}
	_, err = fetchCompleteSchedule(context.Background(), getter, cinema{id: "W8010", timeZone: schedule.Timezone}, program, nil, location, "2026-08-25", "2026-08-26", "")
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || requestErr.Category != CategoryServer || getter.RequestCount() != 2 {
		t.Fatalf("requests=%d err=%v", getter.RequestCount(), err)
	}
}

func TestSyncSplitsRejectedScheduleWindowsWithoutDroppingDates(t *testing.T) {
	getter := &fakeGetter{maxScheduleWindowDays: 1}
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	data, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: now})
	if err != nil || len(data.Showtimes) != 3 || summary.Showtimes != 3 || summary.Requests != 8 {
		t.Fatalf("showtimes=%d summary=%+v err=%v", len(data.Showtimes), summary, err)
	}
	windows := []string{}
	getter.mu.Lock()
	for _, rawURL := range getter.requests {
		parsed, _ := url.Parse(rawURL)
		if parsed.Path == "/api/gatsby-source-boxofficeapi/schedule" {
			var theater struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal([]byte(parsed.Query().Get("theaters")), &theater)
			if theater.ID == "W8010" {
				windows = append(windows, parsed.Query().Get("from")+".."+parsed.Query().Get("to"))
			}
		}
	}
	getter.mu.Unlock()
	sort.Strings(windows)
	want := []string{"2026-08-25T03:00:00..2026-08-26T03:00:00", "2026-08-25T03:00:00..2026-08-27T03:00:00", "2026-08-26T03:00:00..2026-08-27T03:00:00"}
	if !reflect.DeepEqual(windows, want) {
		t.Fatalf("windows=%v", windows)
	}
}

func TestSyncFailureSummaryRetainsCompletedPhaseAndRequestCounters(t *testing.T) {
	getter := &fakeGetter{malformedMovies: true}
	_, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: time.Now()})
	if err == nil || summary.Cinemas != 2 || summary.Movies != 0 || summary.Jobs != 0 || summary.Requests != 4 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}

func (g *fakeGetter) RequestCount() int { g.mu.Lock(); defer g.mu.Unlock(); return len(g.requests) }

func readFixture(name string) ([]byte, error)          { return os.ReadFile(filepath.Join("testdata", name)) }
func jsonUnmarshal(body []byte, destination any) error { return json.Unmarshal(body, destination) }

func TestSyncBuildsCompleteDeterministicDataset(t *testing.T) {
	getter := &fakeGetter{}
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.FixedZone("test", 3600))
	data, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if data.Provider != schedule.ProviderCGR || data.Scope != schedule.ScopeAll || data.Window.Through != "2026-08-26" || len(data.Theaters) != 2 || len(data.Showtimes) != 3 || summary.Cinemas != 2 || summary.Movies != 2 || summary.Requests != 6 {
		t.Fatalf("data=%+v summary=%+v", data, summary)
	}
	if data.GeneratedAt.Location() != time.UTC || data.Theaters[0].ID != "cgr-P0867" || data.Showtimes[0].TheaterID != "cgr-P0867" {
		t.Fatalf("ordering=%+v", data)
	}
	secondGetter := &fakeGetter{}
	second, _, err := Sync(context.Background(), secondGetter, SyncOptions{From: "2026-08-25", Now: now})
	if err != nil || !reflect.DeepEqual(data, second) {
		t.Fatalf("second err=%v equal=%v", err, reflect.DeepEqual(data, second))
	}
}

func TestSyncPreservesZeroRuntimeMovieAndShowtimes(t *testing.T) {
	getter := &fakeGetter{moviesBody: []byte(`[{"id":"1001","title":"Unknown runtime","runtime":0},{"id":"1002","title":"Known runtime","runtime":6600}]`)}
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	data, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Theaters) != 2 || len(data.Showtimes) != 3 || summary.Cinemas != 2 || summary.Movies != 2 || summary.Jobs != 2 || summary.Showtimes != 3 || summary.Requests != 6 {
		t.Fatalf("theaters=%d showtimes=%d summary=%+v", len(data.Theaters), len(data.Showtimes), summary)
	}
	unknownRuntimeShowtimes := 0
	for _, record := range data.Showtimes {
		switch record.Movie.ProviderID {
		case "1001":
			unknownRuntimeShowtimes++
			if record.Movie.Title != "Unknown runtime" || record.Movie.RuntimeMinutes != 0 || !record.EndTime.Equal(record.StartTime) {
				t.Fatalf("unknown runtime showtime=%+v", record)
			}
		case "1002":
			if record.Movie.RuntimeMinutes != 110 || record.EndTime.Sub(record.StartTime) != 125*time.Minute {
				t.Fatalf("known runtime showtime=%+v", record)
			}
		default:
			t.Fatalf("unexpected movie=%+v", record.Movie)
		}
	}
	if unknownRuntimeShowtimes != 2 {
		t.Fatalf("zero-runtime movie retained %d showtimes, want 2", unknownRuntimeShowtimes)
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatalf("zero-runtime dataset is invalid: %v", err)
	}
}

func TestSyncPublishesSessionWithoutVersionTag(t *testing.T) {
	fixture, err := readFixture("schedule_w8010.json")
	if err != nil {
		t.Fatal(err)
	}
	untagged := strings.Replace(string(fixture), `"Localization.Version.Original","Showtime.Accessibility.Subtitled",`, "", 1)
	if untagged == string(fixture) {
		t.Fatal("fixture no longer carries the replaced version tags")
	}
	getter := &fakeGetter{scheduleBodies: map[string][]byte{"W8010": []byte(untagged)}}
	data, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Showtimes) != 3 || summary.Showtimes != 3 || summary.UnknownVersions != 1 {
		t.Fatalf("showtimes=%d summary=%+v", len(data.Showtimes), summary)
	}
	for _, record := range data.Showtimes {
		unknown := record.Language == "" && record.ProviderVersion == ""
		if unknown != (record.Movie.ProviderID == "1002") || record.Movie.ProviderID == "1002" && record.Format != schedule.Format3D {
			t.Fatalf("record=%+v", record)
		}
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
}

func TestCountUnknownVersionsFailsOnTagSchemeChange(t *testing.T) {
	showtimes := func(total, unknown int) []schedule.ShowtimeRecord {
		records := make([]schedule.ShowtimeRecord, total)
		for i := unknown; i < total; i++ {
			records[i].Language = schedule.LanguageVF
		}
		return records
	}
	for _, tc := range []struct {
		total, unknown int
		fail           bool
	}{
		{3, 0, false},
		{3, 1, false},
		{20, 10, false},
		{20, 11, true},
		{1100, 11, false},
		{1100, 12, true},
		{14000, 140, false},
		{14000, 141, true},
		{14000, 14000, true},
	} {
		count, err := countUnknownVersions(showtimes(tc.total, tc.unknown))
		if count != tc.unknown || (err != nil) != tc.fail || err != nil && !errors.Is(err, schedule.ErrDatasetValidation) {
			t.Fatalf("total=%d unknown=%d count=%d err=%v", tc.total, tc.unknown, count, err)
		}
	}
}

func TestSyncRequiresEveryTheaterInNationalFanout(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	getter := newNationalGetter(t, 73)
	data, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: now})
	if err != nil || len(data.Theaters) != 73 || len(data.Showtimes) != 73 || summary.Cinemas != 73 || summary.Movies != 1 || summary.Jobs != 73 || summary.Showtimes != 73 || summary.Requests != 148 {
		t.Fatalf("theaters=%d showtimes=%d summary=%+v err=%v", len(data.Theaters), len(data.Showtimes), summary, err)
	}
	failed := newNationalGetter(t, 73)
	failed.failTheater = "A0037"
	data, summary, err = Sync(context.Background(), failed, SyncOptions{From: "2026-08-25", Now: now})
	if err == nil || len(data.Theaters) != 0 || len(data.Showtimes) != 0 || summary.Cinemas != 73 || summary.Movies != 1 || summary.Jobs != 73 || summary.Showtimes != 0 {
		t.Fatalf("failed theaters=%d showtimes=%d summary=%+v err=%v", len(data.Theaters), len(data.Showtimes), summary, err)
	}
}

func TestSyncRetriesOneChangedProviderSnapshot(t *testing.T) {
	getter := newNationalGetter(t, 1)
	getter.staleSchedules = 1
	data, summary, err := Sync(context.Background(), getter, SyncOptions{From: "2026-08-25", Now: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)})
	if err != nil || len(data.Theaters) != 1 || len(data.Showtimes) != 1 || summary.Cinemas != 1 || summary.Movies != 1 || summary.Showtimes != 1 || summary.Requests != 6 {
		t.Fatalf("theaters=%d showtimes=%d summary=%+v err=%v", len(data.Theaters), len(data.Showtimes), summary, err)
	}
}

// discoveryGetter serves a rebuilt site whose catalog moved off CinemasURL.
// Static queries it does not list in bodies answer 404, like the stale hash.
type discoveryGetter struct {
	*fakeGetter
	bodies    map[string]string
	gonePath  string
	goneCalls int
}

const (
	settingsQuery = `{"data":{"settings":{},"allTheater":{"nodes":[{"id":"W8010","ticketingProvider":"default"},{"id":"P0867","ticketingProvider":"default"}]}}}`
	eventsQuery   = `{"data":{"allEvent":{"nodes":[]}}}`
)

func newDiscoveryGetter(t *testing.T, catalogHash string, others map[string]string) *discoveryGetter {
	t.Helper()
	bodies := map[string]string{PageDataURL: `{"componentChunkName":"component---src-pages-index-tsx","staticQueryHashes":["1575531621","2379724323","677546327","906269967"]}`}
	for hash, body := range others {
		bodies[APIBaseURL+boxoffice.StaticQueryPath(hash)] = body
	}
	if catalogHash != "" {
		catalog, err := readFixture("cinemas.json")
		if err != nil {
			t.Fatal(err)
		}
		bodies[APIBaseURL+boxoffice.StaticQueryPath(catalogHash)] = string(catalog)
	}
	return &discoveryGetter{fakeGetter: &fakeGetter{}, bodies: bodies}
}

func (g *discoveryGetter) Get(ctx context.Context, operation Operation, rawURL string) ([]byte, error) {
	if operation != OperationCinemas {
		return g.fakeGetter.Get(ctx, operation, rawURL)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || !operationMatchesURL(operation, parsed) {
		return nil, fmt.Errorf("unexpected cinemas request")
	}
	g.mu.Lock()
	g.requests = append(g.requests, rawURL)
	g.mu.Unlock()
	if parsed.Path == g.gonePath && g.goneCalls > 0 {
		g.goneCalls--
	} else if body, ok := g.bodies[rawURL]; ok {
		return []byte(body), nil
	}
	return nil, &RequestError{Operation: OperationCinemas, Category: CategoryStatus, StatusCode: 404}
}

func (g *discoveryGetter) cinemaRequests() []string {
	var result []string
	for _, raw := range g.requests {
		if strings.Contains(raw, "/page-data/") {
			result = append(result, strings.TrimPrefix(raw, APIBaseURL))
		}
	}
	return result
}

func TestSyncDiscoversRebuiltCatalogQuery(t *testing.T) {
	const known = "/page-data/sq/d/2379724323.json"
	index := strings.TrimPrefix(PageDataURL, APIBaseURL)
	options := SyncOptions{From: "2026-08-25", Now: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)}
	walk := []string{known, index, boxoffice.StaticQueryPath("1575531621"), boxoffice.StaticQueryPath("677546327"), boxoffice.StaticQueryPath("906269967")}
	for _, test := range []struct {
		name      string
		catalog   string
		others    map[string]string
		gone      string
		want      []string
		wantError string
	}{
		{"catalog after settings query", "906269967", map[string]string{"1575531621": eventsQuery, "677546327": settingsQuery}, "", walk, ""},
		{"missing", "", map[string]string{"1575531621": eventsQuery, "677546327": eventsQuery, "906269967": eventsQuery}, "", walk, "CGR cinema catalog query is missing"},
		{"only bare theater ids", "", map[string]string{"1575531621": eventsQuery, "677546327": settingsQuery, "906269967": eventsQuery}, "", walk, "parse CGR cinemas: cinema metadata is invalid"},
		{"rebuilt during discovery", "906269967", map[string]string{"1575531621": eventsQuery, "677546327": settingsQuery}, "/page-data/sq/d/677546327.json", append(walk[:4:4], walk...), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			g := newDiscoveryGetter(t, test.catalog, test.others)
			g.gonePath, g.goneCalls = test.gone, 1
			data, summary, err := Sync(t.Context(), g, options)
			if !reflect.DeepEqual(g.cinemaRequests(), test.want) {
				t.Fatalf("requests=%v", g.cinemaRequests())
			}
			if test.wantError != "" {
				if err == nil || err.Error() != test.wantError || summary.Cinemas != 0 || len(data.Showtimes) != 0 {
					t.Fatalf("summary=%+v err=%v", summary, err)
				}
				return
			}
			if err != nil || summary.Cinemas != 2 || len(data.Theaters) != 2 || len(data.Showtimes) == 0 {
				t.Fatalf("summary=%+v err=%v", summary, err)
			}
		})
	}
}

func TestDiscoveryKeepsNonNotFoundCatalogFailure(t *testing.T) {
	g := newDiscoveryGetter(t, "906269967", nil)
	failing := &failingCatalogGetter{discoveryGetter: g}
	_, err := discoverCinemas(t.Context(), failing)
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || requestErr.Category != CategoryServer || len(g.cinemaRequests()) != 0 {
		t.Fatalf("requests=%v err=%v", g.cinemaRequests(), err)
	}
}

// failingCatalogGetter fails the known catalog with a server error, which
// must not start discovery.
type failingCatalogGetter struct{ *discoveryGetter }

func (g *failingCatalogGetter) Get(ctx context.Context, operation Operation, rawURL string) ([]byte, error) {
	if operation == OperationCinemas && rawURL == CinemasURL {
		return nil, &RequestError{Operation: OperationCinemas, Category: CategoryServer, StatusCode: 503}
	}
	return g.discoveryGetter.Get(ctx, operation, rawURL)
}

func TestMovieBatchesNeverExceedFifty(t *testing.T) {
	ids := make([]string, 121)
	for index := range ids {
		ids[index] = fmt.Sprint(index + 1)
	}
	batches := batchMovieIDs(ids)
	if len(batches) != 3 || len(batches[0]) != 50 || len(batches[1]) != 50 || len(batches[2]) != 21 {
		t.Fatalf("batch sizes=%d/%d/%d", len(batches[0]), len(batches[1]), len(batches[2]))
	}
	for _, batch := range batches {
		parsed, _ := url.Parse(moviesURL(batch))
		if !operationMatchesURL(OperationMovies, parsed) {
			t.Fatalf("invalid batch URL with %d IDs", len(batch))
		}
	}
}
