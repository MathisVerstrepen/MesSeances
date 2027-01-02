package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/enrichment"
	"messeances/api/internal/geocoding"
	"messeances/api/internal/observability"
	"messeances/api/internal/schedule"
	"messeances/api/internal/shortlink"
	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncschedule"
	"messeances/api/internal/tmdb"
)

type API struct {
	schedule            *schedule.Service
	admin               *adminAPI
	shortlinks          ShortlinkService
	history             HistoryReader
	historyCache        *HistoryCache
	activity            ActivityReader
	ratings             RatingReader
	publicTheaterImages PublicTheaterImageController
	theaterCatalog      *TheaterCatalogCache
	sitemap             SitemapObserver
	origin              string
	openAPI             []byte
}

type ShortlinkService interface {
	Create(context.Context, string) (shortlink.Link, error)
	Resolve(context.Context, string) (shortlink.Link, error)
}

type HandlerOptions struct {
	Accounts            AccountOptions
	Admin               AdminOptions
	Readiness           ReadinessOptions
	Shortlinks          ShortlinkService
	Contact             ContactService
	History             HistoryReader
	HistoryCache        *HistoryCache
	Activity            ActivityReader
	Ratings             RatingReader
	PublicTheaterImages PublicTheaterImageController
	// TheaterCatalog shares a cache prepared before each schedule publication.
	TheaterCatalog       *TheaterCatalogCache
	Sitemap              SitemapObserver
	TrustedProxyCIDRs    []netip.Prefix
	InternalSharedSecret string
	RateLimitClock       func() time.Time
	// ServerTiming adds each request's database work to a Server-Timing
	// response header. Local diagnostics only: see observability.HTTPMiddleware.
	ServerTiming bool
}

type AdminOptions struct {
	Password      string
	SessionSecret string
	// APIToken enables non-browser admin clients through an Authorization
	// bearer header. It is optional and only effective when admin is configured.
	APIToken         string
	TMDBSearch       AdminTMDBSearcher
	Reviews          *enrichment.ReviewService
	TMDBReruns       TMDBRerunner
	TMDBRefreshes    TMDBMetadataRefresher
	TMDBUpcoming     TMDBUpcomingSyncer
	UpcomingReviews  *enrichment.UpcomingReviewService
	LocalMovies      *enrichment.LocalMovieService
	Syncs            SyncController
	SyncSchedules    SyncScheduleController
	SyncQueue        SyncQueueController
	SyncOverview     SyncOverviewReader
	SyncHistory      SyncScheduleHistoryReader
	SyncSources      SyncSourceController
	SyncConnectors   SyncConnectorHistoryReader
	TheaterLocations TheaterLocationController
	TheaterGeocoding TheaterGeocodingController
	TheaterImages    TheaterImageController
	Movies           *enrichment.AdminMovieService
	Accounts         AdminAccountsLister
	Ratings          AdminRatingReader
	DataQuality      DataQualityController
	Now              func() time.Time
	Logger           *slog.Logger
	Metrics          *observability.Metrics
}

type AdminTMDBSearcher interface {
	Search(context.Context, string) ([]tmdb.Candidate, error)
	Details(context.Context, int64) (tmdb.Details, error)
}

type TMDBRerunner interface {
	Start() (enrichment.RerunStatus, error)
	Snapshot() *enrichment.RerunStatus
}

type TMDBMetadataRefresher interface {
	Start() (enrichment.MetadataRefreshStatus, error)
	Snapshot() *enrichment.MetadataRefreshStatus
}

type TMDBUpcomingSyncer interface {
	Start() (enrichment.UpcomingStatus, error)
	Snapshot() *enrichment.UpcomingStatus
}

type SyncController interface {
	Start(synccontrol.Target) (synccontrol.Status, error)
	Snapshot(context.Context) (synccontrol.Snapshot, error)
}

type SyncScheduleController interface {
	List(context.Context) ([]syncschedule.Schedule, error)
	AvailableTargets() []syncschedule.Target
	Create(context.Context, syncschedule.Target, bool, syncschedule.Definition) (syncschedule.Schedule, error)
	Update(context.Context, syncschedule.Target, int64, bool, syncschedule.Definition) (syncschedule.Schedule, error)
	Delete(context.Context, syncschedule.Target, int64) error
	NextRuns(syncschedule.Definition) ([]time.Time, error)
}

// SyncQueueController holds the launches waiting for the running sync.
type SyncQueueController interface {
	EnqueueManual(syncschedule.Target) error
	Queue() []syncschedule.QueueEntry
	Retries() []syncschedule.RetryEntry
}

// SyncOverviewReader reads the recorded runs source by source.
type SyncOverviewReader interface {
	CurrentRun(context.Context) (synccontrol.CurrentRun, error)
	SourceOverviews(ctx context.Context, now time.Time) ([]synccontrol.SourceOverview, error)
	SourceRuns(ctx context.Context, target synccontrol.Target, now time.Time) ([]synccontrol.SourceRun, error)
}

type SyncScheduleHistoryReader interface {
	ScheduleHistories(ctx context.Context, scheduleIDs []int64, since time.Time) (map[int64]synccontrol.ScheduleHistory, error)
}

type TheaterLocationController interface {
	Pending(context.Context, int, int) ([]geocoding.PendingLocation, error)
	Inventory(context.Context) ([]geocoding.TheaterPosition, error)
	Candidates(ctx context.Context, provider, providerTheaterID, text string) ([]geocoding.ReviewCandidate, error)
	AcceptSuggestion(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt time.Time) (time.Time, error)
	SetManual(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt *time.Time, position geocoding.ManualPosition) (time.Time, error)
	Verify(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt time.Time) (time.Time, error)
}

type TheaterGeocodingController interface {
	Start() (geocoding.RunStatus, error)
	Snapshot(context.Context) (*geocoding.RunStatus, error)
}

type TheaterImageController interface {
	List(context.Context, cinemaimage.ListQuery) (cinemaimage.Inventory, error)
	Upload(context.Context, cinemaimage.Identity, func() (cinemaimage.UploadInput, error)) (cinemaimage.Result, error)
	Import(context.Context, cinemaimage.Identity, int64, string) (cinemaimage.Result, error)
	Remove(context.Context, cinemaimage.Identity, int64) (cinemaimage.Result, error)
	SetFocus(context.Context, cinemaimage.Identity, int64, cinemaimage.Focus) (cinemaimage.Result, error)
	Read(context.Context, cinemaimage.Identity, int64) ([]byte, error)
	ReadVariant(context.Context, cinemaimage.Identity, int64, int) ([]byte, bool, error)
}

type PublicTheaterImageController interface {
	PublicImage(context.Context, cinemaimage.Identity) (*cinemaimage.PublicImage, error)
	PublicImages(context.Context) (map[string]cinemaimage.PublicImage, error)
	Read(context.Context, cinemaimage.Identity, int64) ([]byte, error)
	ReadVariant(context.Context, cinemaimage.Identity, int64, int) ([]byte, bool, error)
}

func NewHandler(service *schedule.Service, webOrigin string) http.Handler {
	return NewHandlerWithOptions(service, webOrigin, HandlerOptions{})
}

func NewHandlerWithAdmin(service *schedule.Service, webOrigin string, options AdminOptions) http.Handler {
	return NewHandlerWithOptions(service, webOrigin, HandlerOptions{Admin: options})
}

func NewHandlerWithOptions(service *schedule.Service, webOrigin string, options HandlerOptions) http.Handler {
	return accountBoundary(newRouter(service, webOrigin, options))
}

// newRouter registers every route; NewHandlerWithOptions adds the account boundary.
func newRouter(service *schedule.Service, webOrigin string, options HandlerOptions) *chi.Mux {
	if options.Admin.Logger == nil {
		options.Admin.Logger = observability.NewLogger(io.Discard)
	}
	if options.Admin.Metrics == nil {
		options.Admin.Metrics = observability.NewMetrics()
	}
	readiness := newReadinessChecker(options.Readiness)
	if options.RateLimitClock == nil {
		options.RateLimitClock = time.Now
	}
	if options.TheaterCatalog == nil {
		options.TheaterCatalog = &TheaterCatalogCache{}
	}
	openAPI, err := renderPublicOpenAPI(webOrigin)
	if err != nil {
		// The spec is embedded at build time and parsed by tests.
		panic(err)
	}
	knownParameters, err := documentedParametersOnly()
	if err != nil {
		panic(err)
	}
	api := &API{schedule: service, admin: newAdminAPI(webOrigin, options.Admin), shortlinks: options.Shortlinks, history: options.History, historyCache: options.HistoryCache, activity: options.Activity, ratings: options.Ratings, publicTheaterImages: options.PublicTheaterImages, theaterCatalog: options.TheaterCatalog, sitemap: options.Sitemap, origin: webOrigin, openAPI: openAPI}
	clients := newClientIdentifier(options.TrustedProxyCIDRs)
	authenticator := newInternalServiceAuthenticator(options.InternalSharedSecret)
	publicExpensiveReads := newTokenBucketLimiter(expensiveReadBurst, expensiveReadRefillRate, expensiveReadIdleHorizon, maxRateLimitClients, options.RateLimitClock)
	internalVisitorReads := newTokenBucketLimiter(internalVisitorReadBurst, internalVisitorReadRefillRate, internalVisitorReadIdleHorizon, maxRateLimitClients, options.RateLimitClock)
	internalExpensiveReads := newTokenBucketLimiter(internalExpensiveReadBurst, internalExpensiveReadRefillRate, internalExpensiveReadIdleHorizon, internalRateLimitClients, options.RateLimitClock)
	expensiveReads := expensiveReadRateLimit(publicExpensiveReads, internalVisitorReads, internalExpensiveReads, options.Admin.Metrics)
	options.Admin.Metrics.SetInternalReadLimit(internalExpensiveReadRefillRate)
	// Read by the browser beside each film page: their own budget keeps them
	// from using up the one of the screenings.
	publicRatingReads := newTokenBucketLimiter(expensiveReadBurst, expensiveReadRefillRate, expensiveReadIdleHorizon, maxRateLimitClients, options.RateLimitClock)
	ratingReads := expensiveReadRateLimit(publicRatingReads, internalVisitorReads, internalExpensiveReads, options.Admin.Metrics)
	shortlinkCreations := rateLimit(newTokenBucketLimiter(shortlinkCreationBurst, shortlinkCreationRefillRate, shortlinkCreationIdleHorizon, maxRateLimitClients, options.RateLimitClock), func(r *http.Request) string {
		return requestIdentityFromContext(r.Context()).publicKey
	})
	router := chi.NewRouter()
	router.Use(requestMetadata(clients, authenticator))
	router.Use(publicReadHead)
	router.Use(observability.HTTPMiddleware(options.Admin.Logger, options.Admin.Metrics, options.ServerTiming))
	router.Use(jsonContentType)
	router.Use(recoverJSON(options.Admin.Logger))
	router.Use(accountAwareCORS(cors.Handler(cors.Options{
		AllowedOrigins:   []string{webOrigin},
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Accept", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	})))
	options.Accounts.schedule = service
	registerAccountRoutes(router, options.Accounts)

	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, probeResponse{Status: "ok"})
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if !readiness.ready(r.Context()) {
			writeJSON(w, http.StatusServiceUnavailable, probeResponse{Status: "not_ready"})
			return
		}
		writeJSON(w, http.StatusOK, probeResponse{Status: "ready"})
	})
	router.Get("/metrics", options.Admin.Metrics.Handler().ServeHTTP)
	router.Get("/api/v1/openapi.json", api.publicOpenAPI)
	router.With(knownParameters, api.requireSchedule, expensiveReads, publicReadCache(briefPublicRead)).Get("/api/v1/timeline", api.timeline)
	router.With(api.requireSchedule, expensiveReads).Get("/api/v1/statistics", api.statistics)
	router.With(noStoreHistory, expensiveReads).Get("/api/v1/statistics/history", api.historyStatistics)
	router.With(noStoreHistory, expensiveReads).Get("/api/v1/statistics/history/options", api.historyOptions)
	router.With(noStoreHistory, expensiveReads).Get("/api/v1/theaters/{slug}/activity", api.theaterActivity)
	router.With(noStoreHistory, expensiveReads).Post("/api/v1/theaters/activity-preview", api.theaterActivityPreview)
	router.With(knownParameters, api.requireSchedule).Get("/api/v1/theaters", api.theaters)
	router.With(knownParameters, api.requireSchedule, expensiveReads, publicReadCache(briefPublicRead)).Get("/api/v1/theaters/{slug}/showtimes", api.theaterShowtimes)
	router.With(noStorePublicTheaterImages, expensiveReads).Get("/api/v1/theaters/{provider}/{providerTheaterID}/image/{revision}", api.publicTheaterImage)
	router.With(noStorePublicTheaterImages, expensiveReads).Get("/api/v1/theaters/{provider}/{providerTheaterID}/image/{revision}/{width}", api.publicTheaterImage)
	router.With(knownParameters, api.requireSchedule, publicReadCache(briefPublicRead)).Get("/api/v1/cities", api.cities)
	router.With(knownParameters, api.requireSchedule, publicReadCache(revalidatedPublicRead)).Get("/api/v1/cities/{slug}", api.city)
	router.With(knownParameters, api.requireSchedule, expensiveReads, publicReadCache(briefPublicRead)).Get("/api/v1/cities/{slug}/programme", api.cityProgramme)
	router.With(knownParameters, api.requireCatalog, expensiveReads, publicReadCache(revalidatedPublicRead)).Get("/api/v1/movies", api.movies)
	// Each read loads the whole schedule from PostgreSQL and records page
	// changes under a row lock: only server-side Nuxt, which caches it, may call it.
	router.With(api.requireInternalService, expensiveReads).Get("/api/v1/sitemap-data", api.sitemapData)
	router.With(knownParameters, api.requireCatalog, expensiveReads, publicReadCache(revalidatedPublicRead)).Get("/api/v1/movies/upcoming", api.upcomingMovies)
	router.With(knownParameters, expensiveReads, api.refreshMissingMovie, api.requireCatalog, publicReadCache(revalidatedPublicRead)).Get("/api/v1/movies/{slug}", api.movie)
	router.With(knownParameters, expensiveReads, api.refreshMissingMovie, api.requireCatalog, publicReadCache(revalidatedPublicRead)).Get("/api/v1/movies/{slug}/showtimes", api.movieShowtimes)
	// Ratings of other sites: shown on our pages, not given to other clients.
	router.With(api.requireSitePage, ratingReads, api.requireCatalog, publicReadCache(briefPublicRead)).Get("/api/v1/movies/{slug}/ratings", api.movieRatings)
	router.With(api.requireSitePage, ratingReads, api.requireSchedule, publicReadCache(briefPublicRead)).Get("/api/v1/ratings/examples", api.ratingExamples)
	router.With(api.requireSitePage, ratingReads, api.requireCatalog, publicReadCache(briefPublicRead)).Get("/api/v1/ratings/averages", api.ratingAverages)
	// Same lists as the public routes, whose parameters they take.
	router.With(api.requireSitePage, api.requireCatalog, expensiveReads, publicReadCache(briefPublicRead)).Get("/api/v1/ratings/movies", api.withRatings(api.writeMovies))
	router.With(api.requireSitePage, api.requireSchedule, expensiveReads, publicReadCache(briefPublicRead)).Get("/api/v1/ratings/cities/{slug}/programme", api.withRatings(api.writeCityProgramme))
	router.With(api.requireInternalService, expensiveReads, api.refreshMissingMovie, api.requireCatalog).Get("/api/v1/internal/movies/{slug}/showtimes-bundle", api.movieShowtimesBundle)
	router.With(knownParameters, api.requireSchedule, expensiveReads, publicReadCache(briefPublicRead)).Get("/api/v1/search/slot", api.searchSlot)
	router.With(noStore, api.requireSiteOrigin, shortlinkCreations).Post("/api/v1/shortlinks", api.createShortlink)
	router.Get("/api/v1/shortlinks/{code}", api.resolveShortlink)
	router.With(noStore, api.requireSiteOrigin).Post("/api/v1/contact", newContactHTTP(options.Contact, options.Admin.Logger, options.RateLimitClock).send)
	router.Route("/api/v1/admin", api.admin.routes)
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Méthode non autorisée.")
	})

	return router
}

func jsonContentType(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}

func recoverJSON(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recover() != nil {
					logger.ErrorContext(r.Context(), "http_panic_recovered", "component", "http", "error_code", "internal_failure")
					writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
