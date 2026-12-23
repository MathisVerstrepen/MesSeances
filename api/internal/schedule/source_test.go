package schedule

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type refreshObservation struct{ result, stage, reason string }
type captureRefreshObserver struct {
	refreshes []refreshObservation
	stages    []string
	freshness [][3]time.Time
	successes []time.Time
	revisions []SnapshotRevision
	completed chan refreshObservation
	loadLimit time.Duration
}

func (o *captureRefreshObserver) ObserveScheduleRefresh(result, stage, reason string, _ time.Duration) {
	observation := refreshObservation{result, stage, reason}
	o.refreshes = append(o.refreshes, observation)
	if o.completed != nil && result != "unchanged" && result != "reloaded" {
		o.completed <- observation
	}
}
func (o *captureRefreshObserver) ObserveScheduleReloadStage(stage string, _ time.Duration) {
	o.stages = append(o.stages, stage)
}
func (o *captureRefreshObserver) SetScheduleLoadLimit(limit time.Duration) { o.loadLimit = limit }
func (o *captureRefreshObserver) SetScheduleRevision(schedule, enrichment int64) {
	o.revisions = append(o.revisions, SnapshotRevision{ScheduleVersion: schedule, EnrichmentVersion: enrichment})
}
func (o *captureRefreshObserver) SetScheduleFreshness(generatedAt, windowStart, windowEnd time.Time) {
	o.freshness = append(o.freshness, [3]time.Time{generatedAt, windowStart, windowEnd})
}
func (o *captureRefreshObserver) SetScheduleRefreshLastSuccess(at time.Time) {
	o.successes = append(o.successes, at)
	if o.completed != nil {
		o.completed <- o.refreshes[len(o.refreshes)-1]
	}
}

type fakeSnapshotReader struct {
	mu                sync.Mutex
	version           int64
	enrichmentVersion int64
	locationVersion   int64
	technologyVersion int64
	data              Dataset
	versionErr        error
	loadErr           error
	loadVersion       int64
	useLoadVersion    bool
	loads             int
	checks            int
	versionStarted    chan struct{}
	versionRelease    chan struct{}
	loadStarted       chan struct{}
	loadRelease       chan struct{}
}

func (f *fakeSnapshotReader) CurrentRevision(ctx context.Context) (SnapshotRevision, error) {
	f.mu.Lock()
	f.checks++
	started, release := f.versionStarted, f.versionRelease
	revision, err := SnapshotRevision{ScheduleVersion: f.version, EnrichmentVersion: f.enrichmentVersion, TheaterLocationVersion: f.locationVersion, TheaterTechnologyVersion: f.technologyVersion}, f.versionErr
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return SnapshotRevision{}, ctx.Err()
		}
	}
	return revision, err
}

func (f *fakeSnapshotReader) Load(ctx context.Context) (Dataset, SnapshotRevision, error) {
	f.mu.Lock()
	f.loads++
	started, release := f.loadStarted, f.loadRelease
	data, version, enrichmentVersion, locationVersion, technologyVersion, err := cloneDataset(f.data), f.version, f.enrichmentVersion, f.locationVersion, f.technologyVersion, f.loadErr
	if f.useLoadVersion {
		version = f.loadVersion
	}
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return Dataset{}, SnapshotRevision{}, ctx.Err()
		}
	}
	return data, SnapshotRevision{ScheduleVersion: version, EnrichmentVersion: enrichmentVersion, TheaterLocationVersion: locationVersion, TheaterTechnologyVersion: technologyVersion}, err
}

func TestPostgresSourceSnapshotIsDetachedZeroAllocationAndNoIO(t *testing.T) {
	reader := &fakeSnapshotReader{version: 1, data: testDataset()}
	source, err := NewPostgresSource(context.Background(), reader)
	if err != nil {
		t.Fatal(err)
	}
	view := source.Snapshot()
	reader.data.Theaters[0].Name = "mutated"
	reader.data.Theaters[0].AvailableDates[0] = "mutated"
	reader.data.Showtimes[0].Movie.Genres = []string{"mutated"}
	if view.data.Theaters[0].Name == "mutated" || view.data.Theaters[0].AvailableDates[0] == "mutated" || len(view.data.Showtimes[0].Movie.Genres) != 0 {
		t.Fatal("snapshot retained caller-owned memory")
	}
	if allocations := testing.AllocsPerRun(1000, func() { _ = source.Snapshot() }); allocations != 0 {
		t.Fatalf("Snapshot allocations=%v", allocations)
	}
	for range 10 {
		if source.Snapshot() != view {
			t.Fatal("snapshot pointer changed without publication")
		}
	}
	reader.mu.Lock()
	loads, checks := reader.loads, reader.checks
	reader.mu.Unlock()
	if loads != 1 || checks != 0 {
		t.Fatalf("loads=%d checks=%d", loads, checks)
	}
}

func TestUpcomingSourcePollTransitionsAndFailureRetention(t *testing.T) {
	reader := &fakeSnapshotReader{loadErr: ErrNoCompleteSnapshot, versionErr: ErrNoCompleteSnapshot}
	source, err := NewPostgresSource(context.Background(), reader)
	if err != nil {
		t.Fatal(err)
	}
	source.enrichmentInterval = 0
	service, err := NewService(source, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if service.HasCatalog() || service.HasSnapshot() {
		t.Fatal("pending source available")
	}
	reader.data = upcomingCatalogFixture()
	reader.enrichmentVersion = 1
	reader.loadErr = nil
	reader.versionErr = nil
	source.refresh(context.Background())
	if !service.HasCatalog() || service.HasSnapshot() {
		t.Fatal("catalog publication not loaded")
	}
	old := source.Snapshot()
	reader.enrichmentVersion = 2
	reader.data.UpcomingCompletedAt = time.Time{}
	source.refresh(context.Background())
	if source.Snapshot() != old {
		t.Fatal("invalid catalog replaced successful publication")
	}
	reader.data = testDataset()
	reader.version = 1
	source.refresh(context.Background())
	if !service.HasCatalog() || !service.HasSnapshot() || source.Snapshot() == old {
		t.Fatal("provider publication did not replace catalog-only view")
	}
}

func TestPostgresSourcePollPublishesScheduleAndEnrichmentRevisions(t *testing.T) {
	reader := &fakeSnapshotReader{version: 1, data: testDataset()}
	source, err := NewPostgresSource(context.Background(), reader)
	if err != nil {
		t.Fatal(err)
	}
	source.enrichmentInterval = 0
	old := source.Snapshot()
	replacement := testDataset()
	replacement.Theaters[0].Name = "Replacement"
	reader.mu.Lock()
	reader.version = 2
	reader.data = replacement
	reader.mu.Unlock()
	source.refresh(context.Background())
	current := source.Snapshot()
	if current == old || current.data.Theaters[0].Name != "Replacement" || old.data.Theaters[0].Name == "Replacement" {
		t.Fatal("schedule revision publication did not preserve immutable old view")
	}
	enriched := testDataset()
	enriched.Showtimes[0].Movie.Enrichment = &MovieEnrichment{TMDBID: 42, Genres: []string{"Drame"}, BackdropURL: "https://image.tmdb.org/t/p/w780/a.jpg"}
	reader.mu.Lock()
	reader.enrichmentVersion = 1
	reader.data = enriched
	reader.mu.Unlock()
	source.refresh(context.Background())
	if got := source.Snapshot(); got == current || got.data.Showtimes[0].Movie.Enrichment == nil || got.data.Showtimes[0].Movie.Enrichment.TMDBID != 42 {
		t.Fatal("enrichment revision not published")
	}
	withLocation := testDataset()
	latitude, longitude := 50.63, 3.06
	withLocation.Theaters[0].Latitude, withLocation.Theaters[0].Longitude = &latitude, &longitude
	previous := source.Snapshot()
	reader.mu.Lock()
	reader.locationVersion = 1
	reader.data = withLocation
	reader.mu.Unlock()
	source.refresh(context.Background())
	if got := source.Snapshot(); got == previous || got.data.Theaters[0].Latitude == nil || *got.data.Theaters[0].Latitude != latitude {
		t.Fatal("theater location revision not published")
	}
}

func TestPostgresSourcePollFailuresRetainLastGoodAndRetry(t *testing.T) {
	reader := &fakeSnapshotReader{version: 1, data: testDataset()}
	source, err := NewPostgresSource(context.Background(), reader)
	if err != nil {
		t.Fatal(err)
	}
	want := source.Snapshot()
	reader.mu.Lock()
	reader.version = 2
	reader.versionErr = errors.New("down")
	reader.mu.Unlock()
	source.refresh(context.Background())
	if source.Snapshot() != want {
		t.Fatal("revision failure replaced last good")
	}
	reader.mu.Lock()
	reader.versionErr = nil
	reader.loadErr = errors.New("bad load")
	reader.mu.Unlock()
	source.refresh(context.Background())
	if source.Snapshot() != want {
		t.Fatal("load failure replaced last good")
	}
	reader.mu.Lock()
	reader.loadErr = nil
	reader.data = testDataset()
	reader.data.GeneratedAt = time.Time{}
	reader.mu.Unlock()
	source.refresh(context.Background())
	if source.Snapshot() != want {
		t.Fatal("invalid data replaced last good")
	}
	reader.mu.Lock()
	reader.data = testDataset()
	reader.useLoadVersion = true
	reader.loadVersion = 0
	reader.mu.Unlock()
	source.refresh(context.Background())
	if source.Snapshot() != want {
		t.Fatal("invalid loaded revision replaced last good")
	}
	reader.mu.Lock()
	reader.useLoadVersion = false
	reader.mu.Unlock()
	source.refresh(context.Background())
	if source.Snapshot() == want {
		t.Fatal("failed revision was not retried")
	}
}

func TestPostgresSourceFreshnessStagesReasonsAndFailureRetention(t *testing.T) {
	const secret = "synthetic-refresh-secret"
	data := testDataset()
	reader := &fakeSnapshotReader{version: 1, data: data}
	observer := &captureRefreshObserver{}
	var logs bytes.Buffer
	source, err := NewPostgresSource(context.Background(), reader, SourceOptions{Observer: observer, Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation(Timezone)
	wantStart, _ := time.ParseInLocation(dateLayout, data.Window.From, location)
	wantThrough, _ := time.ParseInLocation(dateLayout, data.Window.Through, location)
	if len(observer.freshness) != 1 || !observer.freshness[0][0].Equal(data.GeneratedAt) || !observer.freshness[0][1].Equal(wantStart) || !observer.freshness[0][2].Equal(wantThrough.AddDate(0, 0, 1)) || len(observer.successes) != 1 {
		t.Fatalf("initial freshness=%+v successes=%d", observer.freshness, len(observer.successes))
	}
	source.refresh(context.Background())
	if got := observer.refreshes[len(observer.refreshes)-1]; got != (refreshObservation{"unchanged", "none", "none"}) || len(observer.successes) != 2 || len(observer.freshness) != 1 {
		t.Fatalf("unchanged=%+v successes=%d freshness=%d", observer.refreshes, len(observer.successes), len(observer.freshness))
	}

	reader.mu.Lock()
	reader.versionErr = errors.New(secret)
	reader.mu.Unlock()
	source.refresh(context.Background())
	reader.mu.Lock()
	reader.versionErr = nil
	reader.version = 0
	reader.mu.Unlock()
	source.refresh(context.Background())
	reader.mu.Lock()
	reader.version = 2
	reader.loadErr = errors.New(secret)
	reader.mu.Unlock()
	source.refresh(context.Background())
	reader.mu.Lock()
	reader.loadErr = nil
	reader.useLoadVersion = true
	reader.loadVersion = 0
	reader.mu.Unlock()
	source.refresh(context.Background())
	reader.mu.Lock()
	reader.useLoadVersion = false
	reader.data = testDataset()
	reader.data.GeneratedAt = time.Time{}
	reader.mu.Unlock()
	source.refresh(context.Background())

	versionStarted := make(chan struct{}, 1)
	reader.mu.Lock()
	reader.data = testDataset()
	reader.versionStarted = versionStarted
	reader.versionRelease = make(chan struct{})
	reader.mu.Unlock()
	checkCtx, cancelCheck := context.WithCancel(context.Background())
	checkDone := make(chan struct{})
	go func() {
		source.refresh(checkCtx)
		close(checkDone)
	}()
	<-versionStarted
	cancelCheck()
	<-checkDone
	reader.mu.Lock()
	reader.versionStarted = nil
	reader.versionRelease = nil
	reader.mu.Unlock()

	loadStarted := make(chan struct{}, 1)
	reader.mu.Lock()
	reader.loadStarted = loadStarted
	reader.loadRelease = make(chan struct{})
	reader.mu.Unlock()
	loadCtx, cancelLoad := context.WithCancel(context.Background())
	loadDone := make(chan struct{})
	go func() {
		source.refresh(loadCtx)
		close(loadDone)
	}()
	<-loadStarted
	cancelLoad()
	<-loadDone
	reader.mu.Lock()
	reader.loadStarted = nil
	reader.loadRelease = nil
	reader.mu.Unlock()

	wantFailures := []refreshObservation{
		{"check_failed", "revision_check", "read_failed"},
		{"invalid_revision", "revision_check", "invalid_revision"},
		{"load_failed", "snapshot_load", "read_failed"},
		{"invalid_revision", "snapshot_load", "invalid_revision"},
		{"invalid_dataset", "dataset_validation", "invalid_dataset"},
		{"canceled", "revision_check", "canceled"},
		{"canceled", "snapshot_load", "canceled"},
	}
	if len(observer.refreshes) != 1+len(wantFailures) {
		t.Fatalf("refreshes=%+v", observer.refreshes)
	}
	for i, want := range wantFailures {
		if observer.refreshes[i+1] != want {
			t.Fatalf("refresh[%d]=%+v want=%+v", i+1, observer.refreshes[i+1], want)
		}
	}
	if len(observer.freshness) != 1 || len(observer.successes) != 2 || strings.Contains(logs.String(), secret) {
		t.Fatalf("freshness=%d successes=%d logs=%q", len(observer.freshness), len(observer.successes), logs.String())
	}

	replacement := testDataset()
	replacement.GeneratedAt = replacement.GeneratedAt.Add(time.Hour)
	reader.mu.Lock()
	reader.data = replacement
	reader.mu.Unlock()
	source.refresh(context.Background())
	if got := observer.refreshes[len(observer.refreshes)-1]; got != (refreshObservation{"reloaded", "none", "none"}) || len(observer.freshness) != 2 || len(observer.successes) != 3 || !observer.freshness[1][0].Equal(replacement.GeneratedAt) {
		t.Fatalf("reload=%+v freshness=%+v successes=%d", observer.refreshes, observer.freshness, len(observer.successes))
	}
}

func TestPostgresSourceBlockedPollDoesNotBlockSnapshotAndCancellationStopsWorker(t *testing.T) {
	reader := &fakeSnapshotReader{version: 1, data: testDataset()}
	source, err := NewPostgresSource(context.Background(), reader)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	reader.mu.Lock()
	reader.version = 2
	reader.loadStarted = started
	reader.loadRelease = release
	reader.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time, 1)
	done := make(chan struct{})
	go func() {
		source.runTicks(ctx, ticks)
		close(done)
	}()
	ticks <- time.Time{}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("poll did not start")
	}
	want := source.Snapshot()
	quick := make(chan *SnapshotView, 1)
	go func() { quick <- source.Snapshot() }()
	select {
	case got := <-quick:
		if got != want {
			t.Fatal("blocked poll leaked unpublished view")
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Snapshot blocked on refresh")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("canceled poll did not exit")
	}
}

func TestPostgresSourcePendingSnapshotTransitionsOnTick(t *testing.T) {
	observer := &captureRefreshObserver{completed: make(chan refreshObservation, 2)}
	var logs bytes.Buffer
	reader := &fakeSnapshotReader{loadErr: fmt.Errorf("load pending: %w", ErrNoCompleteSnapshot), versionErr: ErrNoCompleteSnapshot}
	source, err := NewPostgresSource(context.Background(), reader, SourceOptions{Observer: observer, Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	if err != nil || source == nil {
		t.Fatalf("source=%v error=%v", source != nil, err)
	}
	if source.Snapshot() != nil {
		t.Fatalf("initial snapshot=%v", source.Snapshot())
	}
	if len(observer.revisions) != 0 || len(observer.freshness) != 0 || len(observer.successes) != 0 {
		t.Fatalf("pending metrics revisions=%v freshness=%v successes=%v", observer.revisions, observer.freshness, observer.successes)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		source.runTicks(ctx, ticks)
		close(done)
	}()
	ticks <- time.Time{}
	if got := <-observer.completed; got != (refreshObservation{"pending", "revision_check", "no_complete_snapshot"}) {
		t.Fatalf("pending observation=%+v", got)
	}
	if source.Snapshot() != nil || len(observer.revisions) != 0 || len(observer.freshness) != 0 || len(observer.successes) != 0 || logs.Len() != 0 {
		t.Fatalf("pending snapshot=%v revisions=%v freshness=%v successes=%v logs=%q", source.Snapshot(), observer.revisions, observer.freshness, observer.successes, logs.String())
	}

	reader.mu.Lock()
	reader.version = 1
	reader.data = testDataset()
	reader.versionErr = nil
	reader.loadErr = nil
	reader.mu.Unlock()
	ticks <- time.Time{}
	if got := <-observer.completed; got != (refreshObservation{"reloaded", "none", "none"}) {
		t.Fatalf("reload observation=%+v", got)
	}
	if source.Snapshot() == nil || len(observer.revisions) != 1 || len(observer.freshness) != 1 || len(observer.successes) != 1 {
		t.Fatalf("loaded snapshot=%v revisions=%v freshness=%v successes=%v", source.Snapshot() != nil, observer.revisions, observer.freshness, observer.successes)
	}
	cancel()
	<-done
}

func TestPostgresSourceInitialLoadRejectsNonPendingFailures(t *testing.T) {
	invalid := testDataset()
	invalid.GeneratedAt = time.Time{}
	for _, test := range []struct {
		name   string
		reader *fakeSnapshotReader
	}{
		{name: "read failure", reader: &fakeSnapshotReader{loadErr: errors.New("missing")}},
		{name: "invalid revision", reader: &fakeSnapshotReader{data: testDataset()}},
		{name: "invalid dataset", reader: &fakeSnapshotReader{version: 1, data: invalid}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewPostgresSource(context.Background(), test.reader); err == nil {
				t.Fatal("initial failure accepted")
			}
		})
	}
}

type fakeWeekHistoryReader struct {
	*fakeSnapshotReader
	history WeekHistory
	err     error
	reads   int
}

func (f *fakeWeekHistoryReader) LoadWeekHistory(ctx context.Context) (WeekHistory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if _, ok := ctx.Deadline(); !ok {
		return WeekHistory{}, errors.New("week history read without its own budget")
	}
	return f.history, f.err
}

// weekHistoryDataset gives public movie 1 a source, and a second merged source
// that belongs to secondMovie.
func weekHistoryDataset(secondMovie int64) Dataset {
	data := publicPageFixture()
	first := data.MovieSources[0]
	second := first
	second.SourceMovieID, second.SourceSlug, second.PublicMovieID = "999999", "ugc-film-999999", secondMovie
	data.MovieSources = append(data.MovieSources, second)
	return data
}

func TestPostgresSourceAttachesWeekHistoryAndKeepsPreviousOnFailure(t *testing.T) {
	data := publicPageFixture()
	provider, sourceID, movieID := data.MovieSources[0].Provider, data.MovieSources[0].SourceMovieID, data.MovieSources[0].PublicMovieID
	history := func(from, through, theater, date string, count int) WeekHistory {
		return WeekHistory{From: from, Through: through, Counts: []WeekHistorySourceCount{{Provider: provider, SourceMovieID: sourceID, TheaterID: theater, ServiceDate: date, Count: count}}}
	}
	reader := &fakeWeekHistoryReader{fakeSnapshotReader: &fakeSnapshotReader{version: 1, data: data}, history: history("2026-08-12", "2026-08-15", "ugc-25", "2026-08-12", 3)}
	var logs bytes.Buffer
	source, err := NewPostgresSource(t.Context(), reader, SourceOptions{Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	assertHistory := func(through string, want WeekHistoryCount) {
		t.Helper()
		data := source.Snapshot().data
		if data.WeekHistoryFrom != "2026-08-12" || data.WeekHistoryThrough != through || len(data.WeekHistory) != 1 || data.WeekHistory[0] != want {
			t.Fatalf("history=%+v %s..%s want=%+v", data.WeekHistory, data.WeekHistoryFrom, data.WeekHistoryThrough, want)
		}
	}
	first := WeekHistoryCount{PublicMovieID: movieID, TheaterID: "ugc-25", ServiceDate: "2026-08-12", Count: 3}
	assertHistory("2026-08-15", first)
	// A failed or invalid read never blocks the newer snapshot; previous counts stay.
	for i, failure := range []func(){
		func() { reader.err = errors.New("history unavailable") },
		func() { reader.err, reader.history = nil, WeekHistory{From: "2026-08-11", Through: "2026-08-15"} },
		func() { reader.history = history("2026-08-12", "2026-08-15", "ugc-25", "2026-08-12", 0) },
	} {
		reader.mu.Lock()
		failure()
		reader.version = int64(i + 2)
		reader.mu.Unlock()
		if err := source.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		if source.revision.ScheduleVersion != int64(i+2) {
			t.Fatalf("snapshot not refreshed: %+v", source.revision)
		}
		assertHistory("2026-08-15", first)
	}
	if strings.Count(logs.String(), "schedule_week_history_unavailable") != 3 {
		t.Fatalf("logs=%s", logs.String())
	}
	reader.mu.Lock()
	reader.history, reader.version = history("2026-08-12", "2026-08-16", "ugc-26", "2026-08-16", 4), 5
	reader.mu.Unlock()
	if err := source.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertHistory("2026-08-16", WeekHistoryCount{PublicMovieID: movieID, TheaterID: "ugc-26", ServiceDate: "2026-08-16", Count: 4})
	if reader.reads != 5 {
		t.Fatalf("history reads=%d", reader.reads)
	}
}

func TestPostgresSourceReusesWeekHistoryUntilScheduleOrDayChanges(t *testing.T) {
	data := weekHistoryDataset(1)
	today := time.Now()
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		t.Fatal(err)
	}
	from, through := FormatServiceDate(CinemaWeekStart(today.In(location))), FormatServiceDate(today.In(location))
	first, second := data.MovieSources[0], data.MovieSources[len(data.MovieSources)-1]
	if first.PublicMovieID != 1 || second.PublicMovieID != 1 {
		t.Fatalf("fixture sources=%+v", data.MovieSources)
	}
	reader := &fakeWeekHistoryReader{fakeSnapshotReader: &fakeSnapshotReader{version: 1, data: data}, history: WeekHistory{From: from, Through: through, Counts: []WeekHistorySourceCount{
		{Provider: first.Provider, SourceMovieID: first.SourceMovieID, TheaterID: "ugc-25", ServiceDate: through, Count: 3},
		{Provider: second.Provider, SourceMovieID: second.SourceMovieID, TheaterID: "ugc-25", ServiceDate: through, Count: 4},
		{Provider: second.Provider, SourceMovieID: "unknown", TheaterID: "ugc-25", ServiceDate: through, Count: 9},
	}}}
	source, err := NewPostgresSource(t.Context(), reader)
	if err != nil {
		t.Fatal(err)
	}
	refresh := func(change func(), reads int, want ...WeekHistoryCount) {
		t.Helper()
		reader.mu.Lock()
		change()
		reader.mu.Unlock()
		if err := source.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := source.Snapshot().data.WeekHistory; reader.reads != reads || !slices.Equal(got, want) {
			t.Fatalf("reads=%d want=%d history=%+v want=%+v", reader.reads, reads, got, want)
		}
	}
	merged := WeekHistoryCount{PublicMovieID: 1, TheaterID: "ugc-25", ServiceDate: through, Count: 7}
	refresh(func() {}, 1, merged)
	// An enrichment publication that splits the sources moves their counts
	// without another read.
	refresh(func() { reader.enrichmentVersion, reader.data = 1, weekHistoryDataset(2) }, 1,
		WeekHistoryCount{PublicMovieID: 1, TheaterID: "ugc-25", ServiceDate: through, Count: 3},
		WeekHistoryCount{PublicMovieID: 2, TheaterID: "ugc-25", ServiceDate: through, Count: 4})
	refresh(func() { reader.version, reader.data = 2, weekHistoryDataset(1) }, 2, merged)
	// Counts read on an earlier day are read again.
	source.weekHistory.Through = "2000-01-01"
	refresh(func() { reader.enrichmentVersion = 2 }, 3, merged)
}

func TestPostgresSourcePollSpacesEnrichmentReloads(t *testing.T) {
	reader := &fakeSnapshotReader{version: 1, enrichmentVersion: 1, data: testDataset()}
	observer := &captureRefreshObserver{}
	source, err := NewPostgresSource(t.Context(), reader, SourceOptions{Observer: observer})
	if err != nil {
		t.Fatal(err)
	}
	poll := func(result string, loads int, change func()) {
		t.Helper()
		reader.mu.Lock()
		change()
		reader.mu.Unlock()
		source.refresh(t.Context())
		if got := observer.refreshes[len(observer.refreshes)-1]; got != (refreshObservation{result, "none", "none"}) || reader.loads != loads {
			t.Fatalf("poll=%+v loads=%d want %s/%d", got, reader.loads, result, loads)
		}
	}
	if observer.loadLimit != snapshotLoadTimeout {
		t.Fatalf("load limit=%s", observer.loadLimit)
	}
	successes := len(observer.successes)
	poll("deferred", 1, func() { reader.enrichmentVersion = 2 })
	if len(observer.successes) != successes+1 || len(observer.stages) != 0 {
		t.Fatalf("deferred poll successes=%d stages=%v", len(observer.successes), observer.stages)
	}
	// Any other change loads at once, with the waiting enrichment.
	poll("reloaded", 2, func() { reader.version = 2 })
	if source.revision.EnrichmentVersion != 2 || !slices.Equal(observer.stages, []string{"load", "week_history", "view"}) {
		t.Fatalf("revision=%+v stages=%v", source.revision, observer.stages)
	}
	poll("reloaded", 3, func() { reader.locationVersion = 1 })
	poll("reloaded", 4, func() { reader.technologyVersion = 1 })
	poll("deferred", 4, func() { reader.enrichmentVersion = 3 })
	// Synchronous publication reads never wait.
	if err := source.Refresh(t.Context()); err != nil || reader.loads != 5 || source.revision.EnrichmentVersion != 3 {
		t.Fatalf("synchronous refresh loads=%d revision=%+v err=%v", reader.loads, source.revision, err)
	}
	poll("deferred", 5, func() { reader.enrichmentVersion = 4 })
	source.reloadedAt = time.Now().Add(-enrichmentReloadInterval)
	poll("reloaded", 6, func() {})
	poll("unchanged", 6, func() {})
}

func TestPostgresSourcePreparesSnapshotsBeforePublication(t *testing.T) {
	reader := &fakeSnapshotReader{version: 1, data: testDataset()}
	observer := &captureRefreshObserver{}
	source, err := NewPostgresSource(t.Context(), reader, SourceOptions{Observer: observer})
	if err != nil {
		t.Fatal(err)
	}
	initial := source.Snapshot()
	var prepared, published []*SnapshotView
	source.BeforePublish(func(_ context.Context, view *SnapshotView) {
		prepared, published = append(prepared, view), append(published, source.Snapshot())
	})
	if err := source.Refresh(t.Context()); err != nil || len(prepared) != 0 {
		t.Fatalf("unchanged revision prepared %d snapshots, err=%v", len(prepared), err)
	}
	reader.mu.Lock()
	reader.version = 2
	reader.mu.Unlock()
	if err := source.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(prepared) != 1 || prepared[0] != source.Snapshot() || published[0] != initial || !slices.Equal(observer.stages, []string{"load", "week_history", "view", "prepare"}) {
		t.Fatalf("prepared=%d stages=%v", len(prepared), observer.stages)
	}
	// Run prepares the snapshot loaded before the callback existed.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	source.Run(ctx)
	if len(prepared) != 2 || prepared[1] != source.Snapshot() {
		t.Fatalf("startup snapshot prepared %d times", len(prepared)-1)
	}
}
