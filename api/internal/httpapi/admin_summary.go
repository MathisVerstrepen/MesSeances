package httpapi

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/enrichment"
	"messeances/api/internal/geocoding"
	"messeances/api/internal/ratings"
	"messeances/api/internal/synccontrol"
)

const (
	// adminSummaryAge bounds how old a part can be: the TMDB queues take a few
	// hundred milliseconds, and the menu of every admin page asks for them.
	adminSummaryAge     = time.Minute
	adminSummaryTimeout = 10 * time.Second
	// adminSummaryReaders leaves most database connections to the site.
	adminSummaryReaders = 3
	adminSummaryItems   = 5
)

var errSummaryUnavailable = errors.New("admin summary part is not configured")

// adminSummaryResponse tells what waits behind each admin page. Every part uses
// the query of its page, so that a number always equals the list it opens. A
// null part could not be read and says nothing about the others.
//
// SyncSources and SyncSchedules are the responses of their pages reduced to
// what the numbers need: their rules live in the web app.
type adminSummaryResponse struct {
	// GeneratedAt is the age of the oldest part.
	GeneratedAt    time.Time              `json:"generated_at"`
	Sync           *adminSummarySync      `json:"sync"`
	SyncSources    *syncSourcesResponse   `json:"sync_sources"`
	SyncSchedules  *syncSchedulesResponse `json:"sync_schedules"`
	TMDBMatches    *adminSummaryMatches   `json:"tmdb_matches"`
	UpcomingMovies *adminSummaryUpcoming  `json:"upcoming_movies"`
	Movies         *adminSummaryMovies    `json:"movies"`
	// Ratings is the response of its page, with the last run of each site.
	Ratings          *ratings.Overview      `json:"ratings"`
	TheaterImages    *adminSummaryImages    `json:"theater_images"`
	TheaterLocations *adminSummaryLocations `json:"theater_locations"`
	// DataQuality counts the open alerts on published data.
	DataQuality *adminSummaryDataQuality `json:"data_quality"`
}

type adminSummarySync struct {
	// LastRun is the latest run of any source.
	LastRun *adminSummaryRun `json:"last_run"`
	// Sources only holds those that failed or need attention.
	Sources []synccontrol.SourceOverview `json:"sources"`
}

type adminSummaryRun struct {
	Target    synccontrol.Target `json:"target"`
	StartedAt time.Time          `json:"started_at"`
}

type adminSummaryMatches struct {
	Unresolved int                      `json:"unresolved"`
	NonFilm    int                      `json:"non_film"`
	Items      []enrichment.QueuedMatch `json:"items"`
}

type adminSummaryUpcoming struct {
	NeedsReview int64 `json:"needs_review"`
	// LastSyncAt is the last successful synchronization.
	LastSyncAt *time.Time                  `json:"last_sync_at"`
	Items      []adminSummaryUpcomingMovie `json:"items"`
}

type adminSummaryUpcomingMovie struct {
	TMDBID            int64   `json:"tmdb_id"`
	Title             string  `json:"title"`
	PosterURL         *string `json:"poster_url"`
	FrenchReleaseDate *string `json:"french_release_date"`
	// Showtimes counts every retained screening, as the row of the page.
	Showtimes int `json:"showtimes"`
}

type adminSummaryMovies struct {
	MissingPoster int64               `json:"missing_poster"`
	Incomplete    int64               `json:"incomplete"`
	Items         []adminSummaryMovie `json:"items"`
}

type adminSummaryMovie struct {
	ID            string                       `json:"id"`
	Title         string                       `json:"title"`
	PosterURL     *string                      `json:"poster_url"`
	ShowtimeCount int                          `json:"showtime_count"`
	Missing       []enrichment.AdminMovieField `json:"missing"`
}

type adminSummaryImages struct {
	Missing int `json:"missing"`
	// Widths counts the photos of each width: the page decides which are small.
	Widths []adminSummaryWidth  `json:"widths"`
	Items  []adminSummaryCinema `json:"items"`
}

type adminSummaryWidth struct {
	Width int `json:"width"`
	Count int `json:"count"`
}

type adminSummaryLocations struct {
	Missing         int                  `json:"missing"`
	ToCheck         int                  `json:"to_check"`
	LastGeocodingAt *time.Time           `json:"last_geocoding_at"`
	Items           []adminSummaryCinema `json:"items"`
}

type adminSummaryCinema struct {
	TheaterID         string `json:"theater_id"`
	Name              string `json:"name"`
	City              string `json:"city"`
	UpcomingShowtimes int    `json:"upcoming_showtimes"`
}

type adminSummaryCache struct {
	// mutations invalidates every part: any admin change can move a number.
	mutations     atomic.Int64
	sync          summaryPart[adminSummarySync]
	syncSources   summaryPart[syncSourcesResponse]
	syncSchedules summaryPart[syncSchedulesResponse]
	matches       summaryPart[adminSummaryMatches]
	upcoming      summaryPart[adminSummaryUpcoming]
	movies        summaryPart[adminSummaryMovies]
	ratings       summaryPart[ratings.Overview]
	images        summaryPart[adminSummaryImages]
	locations     summaryPart[adminSummaryLocations]
	dataQuality   summaryPart[adminSummaryDataQuality]
}

// summaryPart keeps the last successful read. Its lock is held while reading,
// so that simultaneous requests share one read.
type summaryPart[T any] struct {
	mu        sync.Mutex
	value     *T
	readAt    time.Time
	mutations int64
}

// expireSummary makes the next summary read again after an admin change.
func (a *adminAPI) expireSummary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// Even a refused change may have been partly applied.
			defer a.summary.mutations.Add(1)
		}
		next.ServeHTTP(w, r)
	})
}

type summaryReader struct {
	api     *adminAPI
	ctx     context.Context
	refresh bool
	slots   chan struct{}
	group   sync.WaitGroup
	mu      sync.Mutex
	oldest  time.Time
}

// readSummaryPart fills target in the background, or leaves it nil on failure.
func readSummaryPart[T any](reader *summaryReader, name string, part *summaryPart[T], target **T, read func(context.Context) (T, error)) {
	reader.group.Go(func() {
		reader.slots <- struct{}{}
		defer func() { <-reader.slots }()
		part.mu.Lock()
		defer part.mu.Unlock()
		now, mutations := reader.api.now(), reader.api.summary.mutations.Load()
		if part.value == nil || reader.refresh || part.mutations != mutations || now.Sub(part.readAt) >= adminSummaryAge {
			part.value = nil
			value, err := read(reader.ctx)
			if err != nil {
				reader.api.logger.WarnContext(reader.ctx, "admin_summary_part_failed", "component", "admin", "part", name)
				return
			}
			part.value, part.readAt, part.mutations = &value, now, mutations
		}
		*target = part.value
		reader.mu.Lock()
		defer reader.mu.Unlock()
		if part.readAt.Before(reader.oldest) {
			reader.oldest = part.readAt
		}
	})
}

func (a *adminAPI) adminSummary(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if len(query) > 1 || len(query) == 1 && !slices.Equal(query["refresh"], []string{"true"}) {
		writeError(w, http.StatusBadRequest, "invalid_query", "Paramètres invalides.")
		return
	}
	// Other requests may wait for this read: it outlives a closed tab.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), adminSummaryTimeout)
	defer cancel()
	reader := &summaryReader{api: a, ctx: ctx, refresh: query.Has("refresh"), slots: make(chan struct{}, adminSummaryReaders), oldest: a.now()}
	var response adminSummaryResponse
	// The slowest parts start first.
	readSummaryPart(reader, "tmdb_matches", &a.summary.matches, &response.TMDBMatches, a.summarizeMatches)
	readSummaryPart(reader, "movies", &a.summary.movies, &response.Movies, a.summarizeMovies)
	readSummaryPart(reader, "theater_locations", &a.summary.locations, &response.TheaterLocations, a.summarizeLocations)
	readSummaryPart(reader, "sync", &a.summary.sync, &response.Sync, a.summarizeSync)
	readSummaryPart(reader, "sync_sources", &a.summary.syncSources, &response.SyncSources, a.summarizeSyncSources)
	readSummaryPart(reader, "sync_schedules", &a.summary.syncSchedules, &response.SyncSchedules, a.summarizeSyncSchedules)
	readSummaryPart(reader, "ratings", &a.summary.ratings, &response.Ratings, a.summarizeRatings)
	readSummaryPart(reader, "theater_images", &a.summary.images, &response.TheaterImages, a.summarizeImages)
	readSummaryPart(reader, "upcoming_movies", &a.summary.upcoming, &response.UpcomingMovies, a.summarizeUpcoming)
	readSummaryPart(reader, "data_quality", &a.summary.dataQuality, &response.DataQuality, a.summarizeDataQuality)
	reader.group.Wait()
	response.GeneratedAt = reader.oldest.UTC()
	writeJSON(w, http.StatusOK, response)
}

func (a *adminAPI) summarizeSync(ctx context.Context) (adminSummarySync, error) {
	if a.syncs == nil || a.syncOverview == nil {
		return adminSummarySync{}, errSummaryUnavailable
	}
	overviews, err := a.syncOverview.SourceOverviews(ctx, a.now())
	if err != nil {
		return adminSummarySync{}, err
	}
	summary := adminSummarySync{Sources: []synccontrol.SourceOverview{}}
	for _, overview := range overviews {
		if last := overview.LastRun; last != nil {
			if summary.LastRun == nil || last.StartedAt.After(summary.LastRun.StartedAt) {
				summary.LastRun = &adminSummaryRun{Target: overview.Target, StartedAt: last.StartedAt}
			}
			if last.State == synccontrol.ProviderFailed || len(overview.Attention) != 0 {
				overview.Points = []synccontrol.SourcePoint{}
				summary.Sources = append(summary.Sources, overview)
			}
		}
	}
	return summary, nil
}

// summarizeSyncSources keeps the sources that may be silent: enabled, without
// any upcoming showtime.
func (a *adminAPI) summarizeSyncSources(ctx context.Context) (syncSourcesResponse, error) {
	if a.syncSourceStore == nil {
		return syncSourcesResponse{}, errSummaryUnavailable
	}
	response, err := a.readSyncSources(ctx)
	if err != nil {
		return syncSourcesResponse{}, err
	}
	response.Chains = []syncChainTheater{}
	response.Sources = slices.DeleteFunc(response.Sources, func(source syncSourceItem) bool {
		return !source.Enabled || source.Theater != nil && source.Theater.UpcomingShowtimes != 0
	})
	return response, nil
}

func (a *adminAPI) summarizeSyncSchedules(ctx context.Context) (syncSchedulesResponse, error) {
	if a.schedules == nil {
		return syncSchedulesResponse{}, errSummaryUnavailable
	}
	response, err := a.readSyncSchedules(ctx)
	if err != nil {
		return syncSchedulesResponse{}, err
	}
	for i := range response.Schedules {
		if history := response.Schedules[i].History; history != nil {
			history.RecentRuns = []syncScheduleRun{}
		}
	}
	return response, nil
}

func (a *adminAPI) summarizeMatches(ctx context.Context) (adminSummaryMatches, error) {
	unresolved, err := a.reviews.NextPending(ctx, enrichment.PendingMatchFilterUnresolved, adminSummaryItems)
	if err != nil {
		return adminSummaryMatches{}, err
	}
	nonFilm, err := a.reviews.NextPending(ctx, enrichment.PendingMatchFilterNonFilm, adminSummaryItems)
	if err != nil {
		return adminSummaryMatches{}, err
	}
	// One tab shows both lists.
	items := slices.Concat(unresolved.Items, nonFilm.Items)
	slices.SortStableFunc(items, func(left, right enrichment.QueuedMatch) int {
		switch {
		case left.StartTime == nil && right.StartTime == nil:
			return 0
		case left.StartTime == nil:
			return 1
		case right.StartTime == nil:
			return -1
		}
		return left.StartTime.Compare(*right.StartTime)
	})
	return adminSummaryMatches{Unresolved: unresolved.Total, NonFilm: nonFilm.Total, Items: firstItems(items)}, nil
}

// summarizeUpcoming reads the first films of the page, in its order.
func (a *adminAPI) summarizeUpcoming(ctx context.Context) (adminSummaryUpcoming, error) {
	if a.upcomingReview == nil {
		return adminSummaryUpcoming{}, errSummaryUnavailable
	}
	list, err := a.upcomingReview.List(ctx, enrichment.UpcomingReviewQuery{Filter: "needs_review", ByGroup: true, Summary: true, Limit: adminSummaryItems})
	if err != nil {
		return adminSummaryUpcoming{}, err
	}
	if list.Summary == nil {
		return adminSummaryUpcoming{}, errSummaryUnavailable
	}
	summary := adminSummaryUpcoming{NeedsReview: list.Summary.Filters["needs_review"], LastSyncAt: list.Summary.LastSyncAt, Items: []adminSummaryUpcomingMovie{}}
	for _, item := range list.Items {
		summary.Items = append(summary.Items, adminSummaryUpcomingMovie{TMDBID: item.TMDBID, Title: item.Title, PosterURL: item.PosterURL, FrenchReleaseDate: item.FrenchReleaseDate, Showtimes: item.Screenings.Total})
	}
	return summary, nil
}

// summarizeMovies lists the first incomplete films as their page opens them.
func (a *adminAPI) summarizeMovies(ctx context.Context) (adminSummaryMovies, error) {
	if a.movies == nil {
		return adminSummaryMovies{}, errSummaryUnavailable
	}
	list, err := a.movies.List(ctx, enrichment.AdminMovieQuery{
		Limit: adminSummaryItems, OverrideStatus: "all", NonFilm: "film", Showtimes: "upcoming", Missing: enrichment.AdminMovieMissingAny,
		Totals: true, Sort: "showtime_count", Direction: "desc",
	})
	if err != nil {
		return adminSummaryMovies{}, err
	}
	if list.Totals == nil {
		return adminSummaryMovies{}, errSummaryUnavailable
	}
	summary := adminSummaryMovies{MissingPoster: list.Totals.MissingPoster, Incomplete: list.Totals.Incomplete, Items: []adminSummaryMovie{}}
	for _, item := range list.Items {
		summary.Items = append(summary.Items, adminSummaryMovie{
			ID: item.ID, Title: item.Values.Title, PosterURL: item.Values.PosterURL, ShowtimeCount: item.ShowtimeCount,
			Missing: enrichment.MissingAdminMovieFields(item.Values),
		})
	}
	return summary, nil
}

func (a *adminAPI) summarizeImages(ctx context.Context) (adminSummaryImages, error) {
	if a.theaterImages == nil {
		return adminSummaryImages{}, errSummaryUnavailable
	}
	inventory, err := a.theaterImages.List(ctx, cinemaimage.ListQuery{All: true})
	if err != nil {
		return adminSummaryImages{}, err
	}
	var missing []adminSummaryCinema
	widths := map[int]int{}
	for _, theater := range inventory.Items {
		if theater.Image != nil {
			widths[theater.Image.Width]++
			continue
		}
		missing = append(missing, adminSummaryCinema{TheaterID: theater.TheaterID, Name: theater.Name, City: theater.City, UpcomingShowtimes: theater.UpcomingShowtimes})
	}
	summary := adminSummaryImages{Missing: len(missing), Items: busiestCinemas(missing), Widths: []adminSummaryWidth{}}
	for width, count := range widths {
		summary.Widths = append(summary.Widths, adminSummaryWidth{Width: width, Count: count})
	}
	slices.SortFunc(summary.Widths, func(left, right adminSummaryWidth) int { return left.Width - right.Width })
	return summary, nil
}

func (a *adminAPI) summarizeLocations(ctx context.Context) (adminSummaryLocations, error) {
	if a.locations == nil || a.geocoding == nil {
		return adminSummaryLocations{}, errSummaryUnavailable
	}
	positions, err := a.locations.Inventory(ctx)
	if err != nil {
		return adminSummaryLocations{}, err
	}
	run, err := a.geocoding.Snapshot(ctx)
	if err != nil {
		return adminSummaryLocations{}, err
	}
	cinema := func(position geocoding.TheaterPosition) adminSummaryCinema {
		return adminSummaryCinema{TheaterID: position.TheaterID, Name: position.Name, City: position.City, UpcomingShowtimes: position.UpcomingShowtimes}
	}
	var missing, toCheck []adminSummaryCinema
	for _, position := range positions {
		if position.Issue != "" {
			missing = append(missing, cinema(position))
		}
		if position.Check != nil {
			toCheck = append(toCheck, cinema(position))
		}
	}
	summary := adminSummaryLocations{Missing: len(missing), ToCheck: len(toCheck), Items: firstItems(append(busiestCinemas(missing), busiestCinemas(toCheck)...))}
	if run != nil {
		at := run.StartedAt.UTC()
		if run.FinishedAt != nil {
			at = run.FinishedAt.UTC()
		}
		summary.LastGeocodingAt = &at
	}
	return summary, nil
}

// busiestCinemas returns the first cinemas of a page that sorts by showtimes.
func busiestCinemas(cinemas []adminSummaryCinema) []adminSummaryCinema {
	slices.SortFunc(cinemas, func(left, right adminSummaryCinema) int {
		return cmp.Or(right.UpcomingShowtimes-left.UpcomingShowtimes, strings.Compare(left.Name, right.Name), strings.Compare(left.TheaterID, right.TheaterID))
	})
	return firstItems(cinemas)
}

// firstItems copies the head of a list, never nil.
func firstItems[T any](items []T) []T {
	return append([]T{}, items[:min(len(items), adminSummaryItems)]...)
}
