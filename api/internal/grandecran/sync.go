package grandecran

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
	"messeances/api/internal/sourcepages"
	"messeances/api/internal/syncproxy"
)

type Getter interface {
	Get(context.Context, Operation, string) ([]byte, error)
	RequestCount() int
}
type SyncOptions struct {
	From string
	Now  time.Time
}
type SyncSummary struct {
	Cinemas, Movies, Jobs, Requests, Showtimes                          int
	RoomsAttempted, RoomsRecovered, RoomsUnresolved, RoomsBudgetSkipped int
	GeneratedAt                                                         time.Time
}

var errSnapshotChanged = errors.New("grandecran snapshot changed")

func Sync(ctx context.Context, getter Getter, options SyncOptions) (data schedule.Dataset, summary SyncSummary, err error) {
	for attempt := 0; attempt < 2; attempt++ {
		data, summary, err = syncSnapshot(ctx, getter, options)
		if !errors.Is(err, errSnapshotChanged) {
			break
		}
	}
	if err == nil {
		err = enrichRooms(ctx, getter, data.Showtimes, &summary, roomBudget, roomLimit)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		if validation := schedule.ValidateDataset(data, true); validation != nil {
			err = fmt.Errorf("%w: invalid Grand Ecran dataset", schedule.ErrDatasetValidation)
		}
	}
	summary.Requests = getter.RequestCount()
	if err != nil {
		return schedule.Dataset{}, summary, err
	}
	return data, summary, nil
}

// discoverCinemas reads the theater catalog, a Gatsby static query that www
// serves for the current build only. When the known query misses, the home
// page names the current asset build, and that build's home page data lists
// the static queries that may hold the catalog under a new hash.
func discoverCinemas(ctx context.Context, getter Getter) ([]cinema, error) {
	body, err := getter.Get(ctx, OperationCinemas, CinemasURL)
	if err == nil {
		return parseCinemas(body)
	}
	if fatalRequest(err) || ctx.Err() != nil {
		return nil, err
	}
	html, err := getter.Get(ctx, OperationDiscovery, APIBaseURL+"/")
	if err != nil {
		return nil, err
	}
	root, err := currentAssetRoot(html)
	if err != nil {
		return nil, err
	}
	build := strings.TrimSuffix(root, "/")
	cinemas, ok, err := catalogAt(ctx, getter, build+queryPath)
	if ok || err != nil && !notFound(err) {
		return cinemas, err
	}
	body, err = getter.Get(ctx, OperationPageData, build+boxoffice.PageDataIndexPath)
	if err != nil {
		return nil, buildChanged(err)
	}
	paths, err := boxoffice.ParseStaticQueryPaths(body)
	if err != nil {
		return nil, fmt.Errorf("invalid home page data")
	}
	for _, path := range paths {
		if path == queryPath {
			continue
		}
		if cinemas, ok, err := catalogAt(ctx, getter, build+path); ok || err != nil {
			return cinemas, buildChanged(err)
		}
	}
	return nil, fmt.Errorf("missing cinema catalog query")
}

// currentAssetRoot returns the asset build the home page runs. Its markup can
// still embed static files of an earlier build (app store badges on
// 2026-12-11), so the build of its scripts wins over other references.
func currentAssetRoot(html []byte) (string, error) {
	roots := map[string]bool{}
	for _, m := range assetScript.FindAllSubmatch(html, -1) {
		roots[string(m[1])] = true
	}
	if len(roots) == 0 {
		for _, m := range assetRoot.FindAll(html, -1) {
			roots[string(m)] = true
		}
	}
	if len(roots) > 1 {
		return "", fmt.Errorf("conflicting asset roots")
	}
	for root := range roots {
		return root, nil
	}
	return "", fmt.Errorf("missing current asset root")
}

// catalogAt fetches one static query; ok reports whether it is the theater
// catalog, which must then parse.
func catalogAt(ctx context.Context, getter Getter, raw string) (cinemas []cinema, ok bool, err error) {
	body, err := getter.Get(ctx, OperationCinemas, raw)
	if err != nil {
		return nil, false, err
	}
	var query struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := decodeJSON(body, &query); err != nil {
		return nil, false, err
	}
	if _, ok := query.Data["allTheater"]; !ok {
		return nil, false, nil
	}
	cinemas, err = parseCinemas(body)
	return cinemas, true, err
}

// buildChanged maps a missing file of the discovered build to a snapshot
// change: the site was redeployed after its home page was read.
func buildChanged(err error) error {
	if notFound(err) {
		return errSnapshotChanged
	}
	return err
}
func notFound(err error) bool {
	var r *syncproxy.RequestError
	return errors.As(err, &r) && r.StatusCode == http.StatusNotFound
}
func syncSnapshot(ctx context.Context, g Getter, o SyncOptions) (schedule.Dataset, SyncSummary, error) {
	summary := SyncSummary{GeneratedAt: o.Now.UTC()}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return schedule.Dataset{}, summary, fmt.Errorf("load schedule timezone")
	}
	from, err := time.ParseInLocation(time.DateOnly, o.From, location)
	if err != nil || from.Format(time.DateOnly) != o.From || o.Now.IsZero() {
		return schedule.Dataset{}, summary, fmt.Errorf("invalid sync window")
	}
	cinemas, err := discoverCinemas(ctx, g)
	if err != nil {
		return schedule.Dataset{}, summary, err
	}
	summary.Cinemas = len(cinemas)
	programs, err := parallel.MapOrdered(ctx, cinemas, parallel.Options{Workers: min(WorkerCount, len(cinemas))}, func(ctx context.Context, c cinema) (map[string][]string, error) {
		body, err := g.Get(ctx, OperationProgram, programURL(c.ID))
		if err != nil {
			return nil, err
		}
		return parseProgram(body, o.From, location)
	})
	if err != nil {
		return schedule.Dataset{}, summary, err
	}
	set := map[string]bool{}
	for _, p := range programs {
		for id, dates := range p {
			if len(dates) > 0 {
				set[id] = true
			}
		}
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	batches := batchMovieIDs(ids)
	groups, err := parallel.MapOrdered(ctx, batches, parallel.Options{Workers: min(WorkerCount, len(batches))}, func(ctx context.Context, ids []string) (map[string]schedule.MovieRecord, error) {
		body, err := g.Get(ctx, OperationMovies, moviesURL(ids))
		if err != nil {
			return nil, err
		}
		items, err := parseMovies(body)
		if err != nil {
			return nil, err
		}
		if len(items) != len(ids) {
			return nil, errSnapshotChanged
		}
		for _, id := range ids {
			if items[id].ProviderID == "" {
				return nil, errSnapshotChanged
			}
		}
		return items, nil
	})
	if err != nil {
		return schedule.Dataset{}, summary, err
	}
	movies := map[string]schedule.MovieRecord{}
	for _, group := range groups {
		for id, m := range group {
			movies[id] = m
		}
	}
	summary.Movies = len(movies)
	data := schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Provider: schedule.ProviderGrandEcran, Scope: schedule.ScopeAll, Timezone: schedule.Timezone, GeneratedAt: o.Now.UTC(), Window: schedule.Window{From: o.From, Through: o.From}, Theaters: []schedule.TheaterRecord{}, Showtimes: []schedule.ShowtimeRecord{}}
	type job struct {
		cinema  cinema
		program map[string][]string
		through string
	}
	jobs := []job{}
	for i, c := range cinemas {
		dates, through := programDates(programs[i])
		l := c.PracticalInfo.Location
		id := "grandecran-" + c.ID
		data.Theaters = append(data.Theaters, schedule.TheaterRecord{Provider: schedule.ProviderGrandEcran, ProviderID: c.ID, ID: id, Slug: id, Name: c.Name, Address: l.Address, City: l.City, PostalCode: l.Zip, AvailableDates: dates, AcceptedPasses: []string{}})
		if through != "" {
			jobs = append(jobs, job{c, programs[i], through})
			if through > data.Window.Through {
				data.Window.Through = through
			}
		}
	}
	summary.Jobs = len(jobs)
	allowMissing := ""
	service := o.Now.In(location)
	if service.Hour() < 3 {
		service = service.AddDate(0, 0, -1)
	}
	if service.Format(time.DateOnly) == o.From {
		allowMissing = o.From
	}
	type scheduleResult struct {
		records  []schedule.ShowtimeRecord
		coverage []schedule.PublicationCoverage
	}
	showings, err := parallel.MapOrdered(ctx, jobs, parallel.Options{Workers: min(WorkerCount, len(jobs))}, func(ctx context.Context, j job) (scheduleResult, error) {
		f := scheduleFetcher{getter: g, cinema: j.cinema, movies: movies, location: location, allowMissing: allowMissing, cache: map[string][]schedule.ShowtimeRecord{}}
		f.unknown = map[string]bool{}
		records, err := f.fetch(ctx, j.program, o.From, j.through)
		return scheduleResult{records, schedule.ProgramCoverage("grandecran-"+j.cinema.ID, j.program, f.unknown)}, err
	})
	if err != nil {
		return schedule.Dataset{}, summary, err
	}
	for _, group := range showings {
		data.Showtimes = append(data.Showtimes, group.records...)
		data.Coverage = append(data.Coverage, group.coverage...)
	}
	schedule.SortShowtimes(data.Showtimes)
	summary.Showtimes = len(data.Showtimes)
	if err := sourcepages.Enrich(ctx, g, &data); err != nil {
		return schedule.Dataset{}, summary, err
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		return schedule.Dataset{}, summary, fmt.Errorf("%w: invalid Grand Ecran snapshot", schedule.ErrDatasetValidation)
	}
	return data, summary, nil
}
func batchMovieIDs(ids []string) [][]string {
	result := [][]string{}
	for start := 0; start < len(ids); {
		end := start + 1
		for end < len(ids) && end-start < MovieBatchSize && len(moviesURL(ids[start:end+1])) <= MaxRequestURLBytes {
			end++
		}
		result = append(result, append([]string(nil), ids[start:end]...))
		start = end
	}
	return result
}
func programDates(p map[string][]string) ([]string, string) {
	set := map[string]bool{}
	for _, dates := range p {
		for _, d := range dates {
			set[d] = true
		}
	}
	dates := make([]string, 0, len(set))
	for d := range set {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	through := ""
	if len(dates) > 0 {
		through = dates[len(dates)-1]
	}
	return dates, through
}

type scheduleFetcher struct {
	unknown      map[string]bool
	getter       Getter
	cinema       cinema
	movies       map[string]schedule.MovieRecord
	location     *time.Location
	allowMissing string
	cache        map[string][]schedule.ShowtimeRecord
}

func (f *scheduleFetcher) window(ctx context.Context, p map[string][]string, from, through string) ([]schedule.ShowtimeRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	filtered := map[string][]string{}
	for id, dates := range p {
		for _, d := range dates {
			if d >= from && d <= through {
				filtered[id] = append(filtered[id], d)
			}
		}
	}
	if len(filtered) == 0 {
		return []schedule.ShowtimeRecord{}, nil
	}
	key := from + "/" + through
	if prior, ok := f.cache[key]; ok {
		return prior, nil
	}
	body, err := f.getter.Get(ctx, OperationSchedule, scheduleURL(f.cinema.ID, from, through))
	if err != nil {
		return nil, err
	}
	records, err := parseSchedule(body, f.cinema, filtered, f.movies, f.location, f.allowMissing, f.unknown)
	if err == nil {
		f.cache[key] = records
	}
	return records, err
}
func (f *scheduleFetcher) fetch(ctx context.Context, p map[string][]string, from, through string) ([]schedule.ShowtimeRecord, error) {
	records, err := f.window(ctx, p, from, through)
	var r *syncproxy.RequestError
	if err == nil || from == through || !errors.As(err, &r) || r.Kind != syncproxy.FailureServer {
		return records, err
	}
	dates, _ := programDates(p)
	for _, date := range dates {
		if date >= from && date <= through {
			if _, err := f.window(ctx, p, date, date); err != nil {
				return nil, err
			}
			break
		}
	}
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, through)
	middle := start.AddDate(0, 0, int(end.Sub(start).Hours()/24)/2)
	left, err := f.fetch(ctx, p, from, middle.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	right, err := f.fetch(ctx, p, middle.AddDate(0, 0, 1).Format(time.DateOnly), through)
	if err != nil {
		return nil, err
	}
	return append(left, right...), nil
}
func fatalRequest(err error) bool {
	var r *syncproxy.RequestError
	return errors.As(err, &r) && r.Kind == syncproxy.FailureChallenge
}
