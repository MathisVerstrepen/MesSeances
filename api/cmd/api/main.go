package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/accountavatar"
	"messeances/api/internal/accountmail"
	"messeances/api/internal/accounts"
	"messeances/api/internal/arinasoft"
	"messeances/api/internal/cgr"
	"messeances/api/internal/cinedigital"
	"messeances/api/internal/cinemasites"
	"messeances/api/internal/cinemovida"
	"messeances/api/internal/cineode"
	"messeances/api/internal/cineville"
	"messeances/api/internal/cinewest"
	runtimeconfig "messeances/api/internal/config"
	"messeances/api/internal/cotecine"
	"messeances/api/internal/database"
	"messeances/api/internal/dataquality"
	"messeances/api/internal/enrichment"
	"messeances/api/internal/geocoding"
	"messeances/api/internal/grandecran"
	"messeances/api/internal/httpapi"
	"messeances/api/internal/ign"
	"messeances/api/internal/kinepolis"
	"messeances/api/internal/majestic"
	"messeances/api/internal/megarama"
	"messeances/api/internal/mk2"
	"messeances/api/internal/noecinemas"
	"messeances/api/internal/notrebilletterie"
	"messeances/api/internal/observability"
	"messeances/api/internal/ocine"
	"messeances/api/internal/pathe"
	"messeances/api/internal/ratings"
	"messeances/api/internal/scare"
	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
	"messeances/api/internal/senscritique"
	"messeances/api/internal/shortlink"
	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncproxy"
	"messeances/api/internal/syncschedule"
	"messeances/api/internal/syncsource"
	"messeances/api/internal/ticketingcine"
	"messeances/api/internal/tmdb"
	"messeances/api/internal/trailer"
	"messeances/api/internal/ugc"
	"messeances/api/internal/veo"
	"messeances/api/internal/webedia"
	"messeances/api/internal/webhook"
	"messeances/api/internal/webpush"
	"messeances/api/internal/wikidata"
)

func main() {
	logger := observability.NewLogger(os.Stderr)
	if len(os.Args) != 1 {
		logProcessFailure(logger, fmt.Errorf("configuration error"))
		os.Exit(1)
	}
	if err := runtimeconfig.LoadDotEnv(); err != nil {
		logDotEnvFailure(logger)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		logProcessFailure(logger, err)
		os.Exit(1)
	}
}

type processFailureDetail struct {
	stage  string
	reason string
}

type processFailureError struct {
	detail processFailureDetail
}

func (err *processFailureError) Error() string {
	return err.detail.reason
}

var migrationHistoryIncompatibleProcessFailure = &processFailureError{detail: processFailureDetail{
	stage:  "migration",
	reason: "database migration history is incompatible",
}}

func logDotEnvFailure(logger *slog.Logger) {
	logger.Error(
		"process_start_failed",
		"component", "api",
		"error_code", "configuration_error",
		"failure_stage", "configuration",
		"failure_reason", "dotenv load failed",
	)
}

func logProcessFailure(logger *slog.Logger, err error) {
	detail := safeProcessFailureDetail(err)
	logger.Error(
		"process_stopped",
		"component", "api",
		"error_code", "process_failure",
		"failure_stage", detail.stage,
		"failure_reason", detail.reason,
	)
}

func safeProcessFailureDetail(err error) processFailureDetail {
	if err == nil {
		return processFailureDetail{stage: "unknown", reason: "process failure"}
	}
	//nolint:errorlint // Exact identity intentionally rejects wrapped errors at the logging boundary.
	if err == migrationHistoryIncompatibleProcessFailure {
		return migrationHistoryIncompatibleProcessFailure.detail
	}

	// Known direct process failure values and exact fixed messages are the
	// logging trust boundary. Do not unwrap or log unrecognized errors because
	// either may contain sensitive runtime values.
	switch err.Error() {
	case "configuration error":
		return processFailureDetail{stage: "configuration", reason: "configuration error"}
	case "sync configuration is invalid":
		return processFailureDetail{stage: "configuration", reason: "sync configuration is invalid"}
	case "database startup failed":
		return processFailureDetail{stage: "database", reason: "database startup failed"}
	case "database migration failed":
		return processFailureDetail{stage: "migration", reason: "database migration failed"}
	case "shortlink retention startup failed":
		return processFailureDetail{stage: "retention", reason: "shortlink retention startup failed"}
	case "sync run retention startup failed":
		return processFailureDetail{stage: "retention", reason: "sync run retention startup failed"}
	case "schedule snapshot startup failed":
		return processFailureDetail{stage: "schedule", reason: "schedule snapshot startup failed"}
	case "schedule service startup failed":
		return processFailureDetail{stage: "schedule", reason: "schedule service startup failed"}
	case "TMDB configuration is invalid":
		return processFailureDetail{stage: "configuration", reason: "TMDB configuration is invalid"}
	case "TMDB metadata refresh configuration is invalid":
		return processFailureDetail{stage: "configuration", reason: "TMDB metadata refresh configuration is invalid"}
	case "geocoding configuration is invalid":
		return processFailureDetail{stage: "configuration", reason: "geocoding configuration is invalid"}
	case "sync schedule configuration is invalid":
		return processFailureDetail{stage: "configuration", reason: "sync schedule configuration is invalid"}
	case "API server failed":
		return processFailureDetail{stage: "server", reason: "API server failed"}
	case "API server shutdown failed":
		return processFailureDetail{stage: "server", reason: "API server shutdown failed"}
	default:
		return processFailureDetail{stage: "unknown", reason: "process failure"}
	}
}

type httpServer interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

const (
	shutdownTimeout         = 10 * time.Second
	serverReadHeaderTimeout = 5 * time.Second
	serverReadTimeout       = 15 * time.Second
	serverWriteTimeout      = 3 * time.Minute
	serverIdleTimeout       = 120 * time.Second
	serverMaxHeaderBytes    = 1 << 20
)

func run(ctx context.Context) error {
	logger := observability.NewLogger(os.Stderr)
	metrics := observability.NewMetrics()
	cfg, syncConfig, err := loadAPIConfiguration(os.Getenv)
	if err != nil {
		return err
	}
	// Own the media root before any schema change. The deferred close runs after
	// HTTP draining and worker cleanup, including every partial-startup failure.
	var avatars *accountavatar.Store
	if cfg.Accounts.Enabled {
		avatars, err = accountavatar.Open(cfg.Accounts.AvatarDir)
		if err != nil {
			return fmt.Errorf("configuration error")
		}
		defer func() {
			if err := avatars.Close(); err != nil {
				logger.Warn("account_avatar_close_failed")
			}
		}()
	}
	// Cinema media is independently owned and probed before migrations.
	cinemaMedia, err := openCinemaImages(cfg)
	if err != nil {
		return err
	}
	if cinemaMedia != nil {
		defer func() {
			if cinemaMedia.Close() != nil {
				logger.Warn("cinema_image_close_failed")
			}
		}()
	}
	proxies, err := loadSyncProxies(cfg.Proxy.Path, func(path string) (io.ReadCloser, error) { return os.Open(path) })
	if err != nil {
		return err
	}
	startupCtx, cancel := context.WithTimeout(observability.WithBackgroundTask(ctx, "startup"), 30*time.Second)
	defer cancel()
	pool, err := database.OpenPool(startupCtx, cfg.Database.URL, observability.DatabaseTracer{Metrics: metrics})
	if err != nil {
		return fmt.Errorf("database startup failed")
	}
	defer pool.Close()
	if err := database.RunMigrations(startupCtx, pool); err != nil {
		if errors.Is(err, database.ErrMigrationHistoryIncompatible) {
			return migrationHistoryIncompatibleProcessFailure
		}
		return fmt.Errorf("database migration failed")
	}
	shortlinkStore := shortlink.NewPostgresStore(pool)
	if err := purgeShortlinksAtStartup(startupCtx, shortlinkStore, time.Now); err != nil {
		return err
	}
	runStore := synccontrol.NewPostgresRunStore(pool)
	if err := runStore.PurgeTerminalBefore(startupCtx, time.Now().UTC().Add(-synccontrol.TerminalRunRetentionPeriod)); err != nil {
		return fmt.Errorf("sync run retention startup failed")
	}
	schedules, err := newScheduleRuntime(startupCtx, pool, logger, metrics)
	if err != nil {
		return err
	}
	workerCtx, stopWorkers := context.WithCancel(ctx)
	// Names each worker's PostgreSQL time in the background metrics.
	taskCtx := func(task string) context.Context { return observability.WithBackgroundTask(workerCtx, task) }
	var polling sync.WaitGroup
	var admin adminRuntime
	var syncs syncRuntime
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			shutdownWorkers(stopWorkers, syncs.scheduler, syncs.manager, admin.geocodingManager, admin.metadataRefreshManager, admin.rerunManager, &polling)
			admin.upcomingManager.Close()
		})
	}
	defer cleanup()

	admin, err = newAdminRuntime(workerCtx, pool, cfg, logger, metrics)
	if err != nil {
		return err
	}
	syncs, err = newSyncRuntime(workerCtx, pool, schedules.store, runStore, proxies, syncConfig, admin, logger, metrics)
	if err != nil {
		return err
	}
	ratingMonitor := &ratings.Monitor{Store: &ratings.Store{Pool: pool}}
	admin.options.Ratings = ratingMonitor
	var trailerFetcher trailer.Fetcher
	if len(proxies) > 0 {
		f, err := trailer.NewUGCFetcher(proxies, syncConfig.Sync.RequestTimeout)
		if err != nil {
			return fmt.Errorf("trailer transport configuration is invalid")
		}
		trailerFetcher = f
	}
	polling.Add(1)
	go func() {
		defer polling.Done()
		trailer.Run(taskCtx("trailers"), &trailer.Store{Pool: pool}, trailerFetcher, logger)
	}()
	if len(proxies) > 0 {
		source, err := senscritique.NewSource(proxies, syncConfig.Sync.RequestTimeout)
		if err != nil {
			return fmt.Errorf("SensCritique transport configuration is invalid")
		}
		polling.Add(1)
		go func() {
			defer polling.Done()
			senscritique.Run(taskCtx("senscritique"), &senscritique.Store{Pool: pool}, source, logger)
		}()
		ratingSources, err := ratings.Sources(syncConfig.Sync.RatingSources, ratings.Dependencies{Pool: pool, Proxies: proxies, Timeout: syncConfig.Sync.RequestTimeout})
		if err != nil {
			return fmt.Errorf("sync configuration is invalid")
		}
		for _, source := range ratingSources {
			ratingMonitor.Enabled = append(ratingMonitor.Enabled, source.Key)
		}
		polling.Add(1)
		go func() {
			defer polling.Done()
			ratings.Run(taskCtx("ratings"), ratingMonitor.Store, ratingSources, logger)
		}()
	}
	quality := dataquality.NewStore(pool)
	admin.options.DataQuality = quality
	qualityWorker := &dataquality.Worker{Store: quality, PageURL: cfg.Server.Origin + "/admin/data-quality", Logger: logger}
	if cfg.DataQuality.WebhookURL != "" {
		qualityWorker.Webhook = webhook.NewPoster(cfg.DataQuality.WebhookURL, cfg.DataQuality.WebhookSecret)
	}
	polling.Add(1)
	go func() { defer polling.Done(); qualityWorker.Run(taskCtx("data_quality")) }()
	historyCache := &httpapi.HistoryCache{}
	historyUpdates := make(chan time.Time, 1)
	polling.Add(4)
	go func() {
		defer polling.Done()
		runHistoryStatistics(taskCtx("history_statistics"), schedules.store, historyUpdates, logger)
	}()
	go func() {
		defer polling.Done()
		runHistoryCache(taskCtx("history_cache"), schedules.store, historyCache, logger, historyUpdates)
	}()
	go func() {
		defer polling.Done()
		runSyncRunRetention(taskCtx("sync_run_retention"), runStore, logger, time.Now)
	}()
	if syncConfig.Sync.FailureWebhookURL != "" {
		failures := synccontrol.NewFailureWebhook(syncConfig.Sync.FailureWebhookURL, syncConfig.Sync.FailureWebhookSecret, runStore, logger)
		polling.Add(1)
		go func() { defer polling.Done(); failures.Run(taskCtx("sync_failure_webhook")) }()
	}
	go func() {
		defer polling.Done()
		runShortlinkRetention(taskCtx("shortlink_retention"), shortlinkStore, logger, time.Now)
	}()
	admin.options.Syncs = syncs.controller
	admin.options.SyncSchedules = syncs.scheduler
	if syncs.scheduler != nil {
		admin.options.SyncQueue = syncs.scheduler
	}
	admin.options.SyncOverview = runStore
	admin.options.SyncHistory = runStore
	admin.options.SyncConnectors = runStore
	admin.options.SyncSources = syncsource.NewPostgresStore(pool)
	cinemaImages := newCinemaImageService(pool, cinemaMedia, proxies, logger)
	admin.options.TheaterImages = cinemaImages
	var publicTheaterImages httpapi.PublicTheaterImageController
	if cinemaMedia != nil {
		publicTheaterImages = cinemaImages
		polling.Add(1)
		go func() {
			defer polling.Done()
			runCinemaImageCleanup(taskCtx("cinema_image_cleanup"), cinemaImages, logger)
		}()
	}
	theaterCatalog := &httpapi.TheaterCatalogCache{}
	schedules.source.BeforePublish(func(ctx context.Context, view *schedule.SnapshotView) {
		if theaterCatalog.Prepare(ctx, schedules.service, publicTheaterImages, view) != nil && ctx.Err() == nil {
			logger.Warn("theater_catalog_prepare_failed", "component", "schedule")
		}
	})
	polling.Add(1)
	go func() {
		defer polling.Done()
		schedules.source.Run(taskCtx("schedule_reload"))
	}()
	shortlinkService := shortlink.NewService(shortlinkStore, shortlink.ServiceOptions{})
	accountService, err := newAccountService(pool, cfg, avatars, admin.enrichmentProvider, admin.watchlistReleaseProvider, schedules.service.RefreshPublishedMovie)
	if err != nil {
		return err
	}
	if accountService != nil {
		if admin.watchlistReleaseProvider != nil {
			polling.Add(1)
			go func() {
				defer polling.Done()
				runAccountWatchlistReleases(taskCtx("account_watchlist_releases"), accountService, logger)
			}()
		}
		polling.Add(1)
		go func() {
			defer polling.Done()
			runAccountNotifications(taskCtx("account_notifications"), accountService, logger)
		}()
		polling.Add(1)
		go func() { defer polling.Done(); runAccountDigests(taskCtx("account_digests"), accountService, logger) }()
		polling.Add(1)
		go func() {
			defer polling.Done()
			runAccountPlanningAlerts(taskCtx("account_planning_alerts"), accountService, schedules.service.PlanningListings, logger)
		}()
		if cfg.Accounts.PushPublicKey != "" {
			polling.Add(1)
			go func() { defer polling.Done(); runAccountPush(taskCtx("account_push"), accountService, logger) }()
		}
		polling.Add(1)
		go func() {
			defer polling.Done()
			runAccountAvatarCleanup(taskCtx("account_avatar_cleanup"), accountService, logger)
		}()
		polling.Add(1)
		go func() { defer polling.Done(); runAccountCleanup(taskCtx("account_cleanup"), accountService, logger) }()
		polling.Add(1)
		go func() { defer polling.Done(); runAccountMail(taskCtx("account_mail"), pool, cfg.Accounts, logger) }()
	}
	server := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: newAPIHandler(schedules.service, cfg, admin.options, shortlinkService, schedules.store, historyCache, schedules.store, httpapi.ReadinessOptions{
			Schedule:  schedules.source,
			Database:  pool,
			Revisions: schedules.store,
		}, accountService, publicTheaterImages, theaterCatalog, &schedulepg.SitemapObserver{Store: schedules.store, PublicImages: publicTheaterImages != nil, Source: schedules.source}, newContactService(ctx, cfg.Accounts, logger), &ratings.Store{Pool: pool}),
		ReadHeaderTimeout: serverReadHeaderTimeout,
		ReadTimeout:       serverReadTimeout,
		WriteTimeout:      serverWriteTimeout,
		IdleTimeout:       serverIdleTimeout,
		MaxHeaderBytes:    serverMaxHeaderBytes,
	}
	// Drain admitted HTTP work even when graceful shutdown times out. Closing the
	// listener/body transport alone does not wait for bounded synchronous decoders.
	requests := &accountRequestDrain{next: server.Handler}
	server.Handler = requests
	defer func() { requests.stop(); _ = server.Close(); requests.wait() }()
	logger.Info("api_listening", "component", "api")
	return serve(ctx, server, cleanup)
}

type scheduleRuntime struct {
	store   *schedulepg.Store
	source  *schedule.PostgresSource
	service *schedule.Service
}

func newScheduleRuntime(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, metrics *observability.Metrics) (scheduleRuntime, error) {
	store := schedulepg.NewStore(pool)
	source, err := schedule.NewPostgresSource(ctx, store, schedule.SourceOptions{Logger: logger, Observer: metrics})
	if err != nil {
		return scheduleRuntime{}, fmt.Errorf("schedule snapshot startup failed")
	}
	service, err := schedule.NewService(source, newProductionScheduleOptions())
	if err != nil {
		return scheduleRuntime{}, fmt.Errorf("schedule service startup failed")
	}
	return scheduleRuntime{store: store, source: source, service: service}, nil
}

type adminRuntime struct {
	upcomingManager          *enrichment.UpcomingManager
	options                  httpapi.AdminOptions
	enrichmentStore          *enrichment.PostgresStore
	enrichmentProvider       enrichment.Provider
	watchlistReleaseProvider accounts.WatchlistReleaseProvider
	metadataRefreshManager   *enrichment.MetadataRefreshManager
	rerunManager             *enrichment.RerunManager
	geocodingManager         *geocoding.Manager
}

func newAdminRuntime(ctx context.Context, pool *pgxpool.Pool, cfg runtimeconfig.Config, logger *slog.Logger, metrics *observability.Metrics) (adminRuntime, error) {
	// Searches made by a person have their own client: a run never delays them.
	addressSearch, err := ign.NewClient(ign.Config{Timeout: runtimeconfig.DefaultRequestTimeout})
	if err != nil {
		return adminRuntime{}, fmt.Errorf("geocoding configuration is invalid")
	}
	store := enrichment.NewPostgresStore(pool)
	var provider adminTMDBProvider
	var upcomingProvider enrichment.UpcomingProvider
	var releaseProvider accounts.WatchlistReleaseProvider
	if cfg.TMDB.Token != "" {
		client, err := tmdb.NewClient(cfg.TMDB.Token)
		if err != nil {
			return adminRuntime{}, fmt.Errorf("TMDB configuration is invalid")
		}
		decorated := enrichment.NewMetacriticProvider(client, wikidata.NewClient())
		provider = decorated
		upcomingProvider = decorated
		releaseProvider = client
	}
	gate := enrichment.NewTMDBRunGate()
	options, metadataRefreshManager, rerunManager, err := newAdminOptions(ctx, cfg.Admin.Password, cfg.Admin.SessionSecret, store, provider, gate)
	if err != nil {
		return adminRuntime{}, fmt.Errorf("TMDB metadata refresh configuration is invalid")
	}
	options.APIToken = cfg.Admin.APIToken
	geocodingManager, err := newTheaterGeocodingManager(observability.WithBackgroundTask(ctx, "theater_geocoding"), pool, time.Now)
	if err != nil {
		rerunManager.Close()
		if metadataRefreshManager != nil {
			metadataRefreshManager.Close()
		}
		return adminRuntime{}, fmt.Errorf("geocoding configuration is invalid")
	}
	options.TheaterLocations = newTheaterLocationController(pool, addressSearch, time.Now)
	options.UpcomingReviews = enrichment.NewUpcomingReviewService(store, time.Now)
	// Admin reads remain available even when account providers are disabled.
	options.Accounts = accounts.NewAdminService(accounts.NewPostgresStore(pool), time.Now)
	options.TheaterGeocoding = geocodingManager
	options.Logger = logger
	options.Metrics = metrics
	var upcomingManager *enrichment.UpcomingManager
	if upcomingProvider != nil && cfg.Admin.Password != "" {
		upcomingManager, err = enrichment.NewUpcomingManager(observability.WithBackgroundTask(ctx, "upcoming_sync"), enrichment.NewUpcomingService(store, upcomingProvider, nil, gate), enrichment.NewPostgresUpcomingLocker(pool))
		if err != nil {
			rerunManager.Close()
			metadataRefreshManager.Close()
			geocodingManager.Close()
			return adminRuntime{}, fmt.Errorf("upcoming configuration is invalid")
		}
		options.TMDBUpcoming = upcomingManager
	}
	return adminRuntime{
		upcomingManager:          upcomingManager,
		options:                  options,
		enrichmentStore:          store,
		enrichmentProvider:       provider,
		watchlistReleaseProvider: releaseProvider,
		metadataRefreshManager:   metadataRefreshManager,
		rerunManager:             rerunManager,
		geocodingManager:         geocodingManager,
	}, nil
}

type syncRuntime struct {
	controller httpapi.SyncController
	manager    *synccontrol.Manager
	scheduler  *syncschedule.Service
}

func newSyncRuntime(ctx context.Context, pool *pgxpool.Pool, store *schedulepg.Store, runStore *synccontrol.PostgresRunStore, proxies []syncproxy.Proxy, cfg runtimeconfig.Config, admin adminRuntime, logger *slog.Logger, metrics *observability.Metrics) (syncRuntime, error) {
	var runtime syncRuntime
	if len(proxies) != 0 {
		var enrich synccontrol.EnrichFunc
		if admin.enrichmentProvider != nil {
			enrich = func(ctx context.Context, movies []enrichment.Movie) (*enrichment.Summary, error) {
				summary, err := enrichment.NewMatcher(admin.enrichmentStore, admin.enrichmentProvider, time.Now).Run(ctx, movies)
				return &summary, err
			}
		}
		executor, err := synccontrol.NewProductionExecutor(newSyncExecutorOptions(store, syncsource.NewPostgresStore(pool), store, proxies, cfg, enrich, time.Now, logger, metrics))
		if err != nil {
			return syncRuntime{}, fmt.Errorf("sync configuration is invalid")
		}
		manager, err := synccontrol.NewManager(observability.WithBackgroundTask(ctx, "provider_sync"), time.Now, geocodingAfterSync{Executor: executor, request: admin.geocodingManager.Request}, runStore, synccontrol.NewPostgresRunLocker(pool))
		if err != nil {
			return syncRuntime{}, fmt.Errorf("sync configuration is invalid")
		}
		runtime.controller = manager
		runtime.manager = manager
	}
	if runtime.manager == nil && admin.metadataRefreshManager == nil && admin.upcomingManager == nil {
		return runtime, nil
	}
	scheduleStore := syncschedule.NewPostgresStore(pool)
	starter := syncScheduleStarter{claimer: scheduleStore}
	// Do not put typed nil pointers into availability interfaces.
	if runtime.manager != nil {
		starter.providers = runtime.manager
	}
	if admin.metadataRefreshManager != nil {
		starter.metadata = admin.metadataRefreshManager
	}
	if admin.upcomingManager != nil {
		starter.upcoming = admin.upcomingManager
	}
	scheduler, err := syncschedule.NewService(scheduleStore, starter)
	if err != nil {
		if runtime.manager != nil {
			runtime.manager.Close()
		}
		return syncRuntime{}, fmt.Errorf("sync schedule configuration is invalid")
	}
	if err := scheduler.Start(observability.WithBackgroundTask(ctx, "sync_scheduler")); err != nil {
		scheduler.Close()
		if runtime.manager != nil {
			runtime.manager.Close()
		}
		return syncRuntime{}, fmt.Errorf("sync schedule configuration is invalid")
	}
	runtime.scheduler = scheduler
	return runtime, nil
}

func newProductionScheduleOptions() schedule.ServiceOptions {
	return schedule.ServiceOptions{
		CityAliases: map[string][]string{
			"Lille": {"Lille", "Villeneuve d'Ascq"},
		},
	}
}

func runSyncRunRetention(ctx context.Context, store *synccontrol.PostgresRunStore, logger *slog.Logger, now func() time.Time) {
	ticker := time.NewTicker(synccontrol.TerminalRunRetentionPurgeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			purgeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := store.PurgeTerminalBefore(purgeCtx, now().UTC().Add(-synccontrol.TerminalRunRetentionPeriod))
			cancel()
			if err != nil {
				logger.Error("sync_run_retention_failed", "component", "sync", "error_code", "database_error")
			}
		}
	}
}

type shortlinkRetentionStore interface {
	PurgeCreatedBefore(context.Context, time.Time) error
}

func purgeShortlinksAtStartup(ctx context.Context, store shortlinkRetentionStore, now func() time.Time) error {
	if err := store.PurgeCreatedBefore(ctx, now().UTC().Add(-shortlink.RetentionPeriod)); err != nil {
		return fmt.Errorf("shortlink retention startup failed")
	}
	return nil
}

func runShortlinkRetention(ctx context.Context, store shortlinkRetentionStore, logger *slog.Logger, now func() time.Time) {
	ticker := time.NewTicker(shortlink.RetentionPurgeInterval)
	defer ticker.Stop()
	runShortlinkRetentionTicks(ctx, store, logger, now, ticker.C)
}

func runShortlinkRetentionTicks(ctx context.Context, store shortlinkRetentionStore, logger *slog.Logger, now func() time.Time, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			purgeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := store.PurgeCreatedBefore(purgeCtx, now().UTC().Add(-shortlink.RetentionPeriod))
			cancel()
			if err != nil {
				logger.Error("shortlink_retention_failed", "component", "shortlink", "error_code", "database_error")
			}
		}
	}
}

func newSyncExecutorOptions(writer schedule.SnapshotWriter, sources synccontrol.SourceLister, details synccontrol.MovieDetailLister, proxies []syncproxy.Proxy, cfg runtimeconfig.Config, enrich synccontrol.EnrichFunc, now func() time.Time, logger *slog.Logger, observer synccontrol.SyncObserver) synccontrol.ProductionExecutorOptions {
	return synccontrol.ProductionExecutorOptions{
		Writer: writer, Now: now, Logger: logger, Observer: observer, Enrich: enrich, OperationTimeout: cfg.Sync.OperationTimeout, EnrichmentTimeout: cfg.Sync.EnrichmentTimeout,
		Connectors: []synccontrol.Connector{
			synccontrol.UGCConnector(func() (ugc.Getter, error) {
				return ugc.NewClient(ugc.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.KinepolisConnector(func() (kinepolis.Fetcher, error) {
				return kinepolis.NewClient(kinepolis.ClientConfig{Proxies: proxies, RequestInterval: cfg.Sync.KinepolisRequestInterval, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.PatheConnector(func() (pathe.Getter, error) {
				return pathe.NewClient(pathe.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.CGRConnector(func() (cgr.Getter, error) {
				return cgr.NewClient(cgr.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.MegaramaConnector(func() (megarama.Getter, error) {
				return megarama.NewClient(megarama.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.CinevilleConnector(func() (cineville.Fetcher, error) {
				return cineville.NewClient(cineville.ClientConfig{Proxies: proxies, RequestInterval: cfg.Sync.CinevilleRequestInterval, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.MK2Connector(func() (mk2.Fetcher, error) {
				return mk2.NewClient(mk2.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.CinewestConnector(func() (cinewest.Fetcher, error) {
				return cinewest.NewClient(cinewest.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.GrandEcranConnector(func() (grandecran.Getter, error) {
				return grandecran.NewClient(grandecran.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.NoeCinemasConnector(func() (noecinemas.Getter, error) {
				return noecinemas.NewClient(noecinemas.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.VeoConnector(func() (veo.Getter, error) {
				return veo.NewClient(veo.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.MajesticConnector(func() (majestic.Getter, error) {
				return majestic.NewClient(majestic.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.CineodeConnector(func() (cineode.Getter, error) {
				return cineode.NewClient(cineode.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.CinemovidaConnector(func() (cinemovida.Getter, error) {
				return cinemovida.NewClient(cinemovida.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.OcineConnector(func() (ocine.Getter, error) {
				return ocine.NewClient(ocine.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}),
			synccontrol.TicketingcineConnector(func() (ticketingcine.Getter, error) {
				return ticketingcine.NewClient(ticketingcine.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
			synccontrol.ScareConnector(func() (scare.Getter, error) {
				return scare.NewClient(scare.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
			synccontrol.WebediaConnector(func() (webedia.Getter, error) {
				return webedia.NewClient(webedia.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
			synccontrol.CotecineConnector(func() (cotecine.Getter, error) {
				return cotecine.NewClient(cotecine.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources, details),
			synccontrol.CinedigitalConnector(func() (cinedigital.Getter, error) {
				return cinedigital.NewClient(cinedigital.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
			synccontrol.NotreBilletterieConnector(func() (notrebilletterie.Getter, error) {
				return notrebilletterie.NewClient(notrebilletterie.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
			synccontrol.CinemaSitesConnector(func() (cinemasites.Getter, error) {
				return cinemasites.NewClient(cinemasites.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
			synccontrol.ArinasoftConnector(func() (arinasoft.Getter, error) {
				return arinasoft.NewClient(arinasoft.ClientConfig{Proxies: proxies, Timeout: cfg.Sync.RequestTimeout})
			}, sources),
		},
	}
}

type closeableWorker interface {
	Close()
}

func shutdownWorkers(stopWorkers context.CancelFunc, schedules, syncManager, geocodingManager, metadataRefreshManager, rerunManager closeableWorker, polling *sync.WaitGroup) {
	stopWorkers()
	if schedules != nil {
		schedules.Close()
	}
	if syncManager != nil {
		syncManager.Close()
	}
	if geocodingManager != nil {
		geocodingManager.Close()
	}
	if metadataRefreshManager != nil {
		metadataRefreshManager.Close()
	}
	if rerunManager != nil {
		rerunManager.Close()
	}
	polling.Wait()
}

func newAPIHandler(service *schedule.Service, cfg runtimeconfig.Config, adminOptions httpapi.AdminOptions, shortlinks httpapi.ShortlinkService, history httpapi.HistoryReader, historyCache *httpapi.HistoryCache, activity httpapi.ActivityReader, readiness httpapi.ReadinessOptions, accountService *accounts.Service, publicTheaterImages httpapi.PublicTheaterImageController, theaterCatalog *httpapi.TheaterCatalogCache, sitemap httpapi.SitemapObserver, contact httpapi.ContactService, ratingReader httpapi.RatingReader) http.Handler {
	return httpapi.NewHandlerWithOptions(service, cfg.Server.Origin, httpapi.HandlerOptions{
		Accounts:             httpapi.AccountOptions{Enabled: cfg.Accounts.Enabled, Service: accountService, Origin: cfg.Server.Origin},
		Admin:                adminOptions,
		Readiness:            readiness,
		Shortlinks:           shortlinks,
		Contact:              contact,
		History:              history,
		HistoryCache:         historyCache,
		Activity:             activity,
		Ratings:              ratingReader,
		PublicTheaterImages:  publicTheaterImages,
		TheaterCatalog:       theaterCatalog,
		Sitemap:              sitemap,
		TrustedProxyCIDRs:    cfg.Server.TrustedProxyCIDRs,
		InternalSharedSecret: cfg.Internal.SharedSecret,
		ServerTiming:         cfg.Server.ServerTiming,
	})
}

func newAccountService(pool *pgxpool.Pool, cfg runtimeconfig.Config, avatars *accountavatar.Store, provider accounts.WatchlistProvider, releases accounts.WatchlistReleaseProvider, refresh func(context.Context, string) error) (*accounts.Service, error) {
	if !cfg.Accounts.Enabled {
		return nil, nil
	}
	hasher, err := accounts.NewArgonHasher(nil)
	if err != nil {
		return nil, fmt.Errorf("configuration error")
	}
	google, err := accounts.NewGoogleProvider(cfg.Accounts.GoogleClientID, cfg.Accounts.GoogleClientSecret, cfg.Accounts.GoogleCallbackURL)
	if err != nil {
		return nil, fmt.Errorf("configuration error")
	}
	cipher, err := accountmail.NewCipher(cfg.Accounts.OutboxKeyID, cfg.Accounts.OutboxKey[:], nil)
	if err != nil {
		return nil, fmt.Errorf("configuration error")
	}
	if avatars == nil {
		return nil, fmt.Errorf("configuration error")
	}
	options := accounts.ServiceOptions{
		Hasher: hasher, Origin: cfg.Server.Origin, AddressHMACKey: cfg.Accounts.AddressHMACKey[:],
		Google: google, FlowCipher: cipher, Mail: &accountmail.Outbox{Cipher: cipher},
		Avatars:           avatars,
		WatchlistProvider: provider, WatchlistRefresh: refresh,
		WatchlistReleaseProvider: releases,
	}
	if cfg.Accounts.PushPublicKey != "" {
		vapid, err := webpush.NewVAPID(cfg.Accounts.PushPublicKey, cfg.Accounts.PushPrivateKey, cfg.Accounts.PushSubject)
		if err != nil {
			return nil, fmt.Errorf("configuration error")
		}
		options.Push, options.PushCipher, options.PushPublicKey = webpush.NewSender(vapid), cipher, vapid.PublicKey()
	}
	service, err := accounts.NewService(accounts.NewPostgresStore(pool), options)
	if err != nil {
		return nil, fmt.Errorf("configuration error")
	}
	return service, nil
}

func loadAPIConfiguration(getenv func(string) string) (runtimeconfig.Config, runtimeconfig.Config, error) {
	cfg, err := runtimeconfig.Load(runtimeconfig.APIBase, getenv)
	if err != nil {
		return runtimeconfig.Config{}, runtimeconfig.Config{}, err
	}
	if cfg.Proxy.Path == "" {
		return cfg, runtimeconfig.Config{}, nil
	}
	syncConfig, err := runtimeconfig.Load(runtimeconfig.APISync, getenv)
	if err != nil {
		return runtimeconfig.Config{}, runtimeconfig.Config{}, err
	}
	return cfg, syncConfig, nil
}

func serve(ctx context.Context, server httpServer, stopWorkers context.CancelFunc) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("API server failed")
		}
		return nil
	case <-ctx.Done():
		stopWorkers()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("API server shutdown failed")
		}
		if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("API server failed")
		}
		return nil
	}
}

type adminTMDBProvider interface {
	enrichment.Provider
	enrichment.AdminMoviePosterProvider
}

func newAdminOptions(ctx context.Context, password, sessionSecret string, store *enrichment.PostgresStore, provider adminTMDBProvider, gate *enrichment.TMDBRunGate) (httpapi.AdminOptions, *enrichment.MetadataRefreshManager, *enrichment.RerunManager, error) {
	options := httpapi.AdminOptions{
		Password:      password,
		SessionSecret: sessionSecret,
		Reviews:       enrichment.NewReviewService(store, provider, nil),
		LocalMovies:   enrichment.NewLocalMovieService(store),
		Movies:        enrichment.NewAdminMovieService(store, provider),
	}
	if provider != nil {
		options.TMDBSearch = provider
		if gate == nil {
			gate = enrichment.NewTMDBRunGate()
		}
		manager, err := enrichment.NewMetadataRefreshManager(observability.WithBackgroundTask(ctx, "metadata_refresh"), enrichment.NewMetadataRefreshService(store, provider, nil, gate), nil)
		if err != nil {
			return httpapi.AdminOptions{}, nil, nil, err
		}
		reruns, err := enrichment.NewRerunManager(observability.WithBackgroundTask(ctx, "tmdb_rerun"), enrichment.NewRerunService(store, enrichment.NewMatcher(store, provider, nil), gate), nil)
		if err != nil {
			manager.Close()
			return httpapi.AdminOptions{}, nil, nil, err
		}
		options.TMDBReruns = reruns
		options.TMDBRefreshes = manager
		return options, manager, reruns, nil
	}
	return options, nil, nil, nil
}

func newTheaterLocationController(pool *pgxpool.Pool, search geocoding.Provider, now func() time.Time) httpapi.TheaterLocationController {
	return geocoding.NewResolutionService(geocoding.NewPostgresResolutionStore(pool), search, now)
}

// geocodingAfterSync asks for the geocoding of the cinemas a synchronization
// has just published. The request never blocks nor fails the synchronization.
type geocodingAfterSync struct {
	synccontrol.Executor
	request func()
}

func (e geocodingAfterSync) Run(ctx context.Context, target synccontrol.Target, window synccontrol.Window) (map[synccontrol.Target]synccontrol.ProviderOutcome, error) {
	outcomes, err := e.Executor.Run(ctx, target, window)
	// Even after an error: the schedule may be published before a later stage fails.
	e.request()
	return outcomes, err
}

func newTheaterGeocodingManager(ctx context.Context, pool *pgxpool.Pool, now func() time.Time) (*geocoding.Manager, error) {
	runner, err := newTheaterGeocodingRunner(geocoding.NewPostgresStore(pool), runtimeconfig.DefaultRequestTimeout, now)
	if err != nil {
		return nil, err
	}
	return geocoding.NewManager(ctx, now, runner, geocoding.NewPostgresRunStore(pool), geocoding.NewPostgresRunLocker(pool))
}

func newTheaterGeocodingRunner(store geocoding.Store, timeout time.Duration, now func() time.Time) (*geocoding.Runner, error) {
	client, err := ign.NewClient(ign.Config{Timeout: timeout})
	if err != nil {
		return nil, err
	}
	return geocoding.NewRunner(store, client, now)
}

func loadSyncProxies(path string, open func(string) (io.ReadCloser, error)) ([]syncproxy.Proxy, error) {
	if path == "" {
		return nil, nil
	}
	file, err := open(path)
	if err != nil {
		return nil, fmt.Errorf("sync configuration is invalid")
	}
	proxies, parseErr := syncproxy.Parse(file)
	closeErr := file.Close()
	if parseErr != nil || closeErr != nil {
		return nil, fmt.Errorf("sync configuration is invalid")
	}
	return proxies, nil
}
