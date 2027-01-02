package httpapi

import (
	"crypto/sha256"
	"log/slog"
	"strings"
	"time"

	"messeances/api/internal/enrichment"
)

type adminAPI struct {
	origin          string
	password        string
	key             [32]byte
	hasKey          bool
	tokenHash       [32]byte
	hasToken        bool
	tmdbSearch      AdminTMDBSearcher
	logger          *slog.Logger
	reviews         *enrichment.ReviewService
	tmdbReruns      TMDBRerunner
	tmdbRefreshes   TMDBMetadataRefresher
	tmdbUpcoming    TMDBUpcomingSyncer
	upcomingReview  *enrichment.UpcomingReviewService
	locals          *enrichment.LocalMovieService
	syncs           SyncController
	schedules       SyncScheduleController
	syncQueue       SyncQueueController
	syncOverview    SyncOverviewReader
	syncHistory     SyncScheduleHistoryReader
	syncConnectors  SyncConnectorHistoryReader
	syncSourceStore SyncSourceController
	locations       TheaterLocationController
	geocoding       TheaterGeocodingController
	theaterImages   TheaterImageController
	movies          *enrichment.AdminMovieService
	accounts        AdminAccountsLister
	ratings         AdminRatingReader
	dataQuality     DataQualityController
	summary         adminSummaryCache
	now             func() time.Time
}

type sessionResponse struct {
	Authenticated bool `json:"authenticated"`
}

func newAdminAPI(origin string, options AdminOptions) *adminAPI {
	if options.Now == nil {
		options.Now = time.Now
	}
	password := options.Password
	if strings.TrimSpace(password) == "" {
		password = ""
	}
	var key [32]byte
	hasKey := strings.TrimSpace(options.SessionSecret) != ""
	if hasKey {
		key = sha256.Sum256([]byte("messeances-admin-session-secret-v1\x00" + options.SessionSecret))
	}
	var tokenHash [32]byte
	hasToken := options.APIToken != ""
	if hasToken {
		tokenHash = sha256.Sum256([]byte(options.APIToken))
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &adminAPI{
		origin: origin, password: password, key: key, hasKey: hasKey,
		tokenHash: tokenHash, hasToken: hasToken, tmdbSearch: options.TMDBSearch, logger: logger,
		tmdbUpcoming:   options.TMDBUpcoming,
		upcomingReview: options.UpcomingReviews,
		accounts:       options.Accounts,
		ratings:        options.Ratings,
		dataQuality:    options.DataQuality,
		theaterImages:  options.TheaterImages,
		syncHistory:    options.SyncHistory,
		syncConnectors: options.SyncConnectors,
		reviews:        options.Reviews, tmdbReruns: options.TMDBReruns, tmdbRefreshes: options.TMDBRefreshes, locals: options.LocalMovies, syncs: options.Syncs, schedules: options.SyncSchedules, syncQueue: options.SyncQueue, syncOverview: options.SyncOverview, syncSourceStore: options.SyncSources, locations: options.TheaterLocations, geocoding: options.TheaterGeocoding, movies: options.Movies, now: options.Now,
	}
}

func (a *adminAPI) configured() bool { return a.password != "" && a.hasKey && a.reviews != nil }
