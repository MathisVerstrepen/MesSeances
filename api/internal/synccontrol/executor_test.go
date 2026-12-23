package synccontrol

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/cgr"
	"messeances/api/internal/cineville"
	"messeances/api/internal/enrichment"
	"messeances/api/internal/grandecran"
	"messeances/api/internal/kinepolis"
	"messeances/api/internal/megarama"
	"messeances/api/internal/pathe"
	"messeances/api/internal/schedule"
	"messeances/api/internal/ugc"
)

type observedSync struct {
	provider, result, stage, code, enrichment string
}

type captureSyncObserver struct{ observations []observedSync }

func (o *captureSyncObserver) ObserveSync(provider, result, stage, code, enrichment string, _ time.Duration, _ map[string]int) {
	o.observations = append(o.observations, observedSync{provider, result, stage, code, enrichment})
}

type writerFunc func(context.Context, []schedule.Dataset) (int64, error)

func (f writerFunc) Replace(ctx context.Context, data []schedule.Dataset) (schedule.PublicationResult, error) {
	version, err := f(ctx, data)
	result := schedule.PublicationResult{Version: version, Providers: make(map[schedule.Provider]schedule.PublicationMetrics, len(data))}
	for _, dataset := range data {
		result.Providers[dataset.Provider] = schedule.PublicationMetrics{Movies: 1, NewMovies: 1, Showtimes: len(dataset.Showtimes), NewShowtimes: len(dataset.Showtimes)}
	}
	return result, err
}

type unusedGetter struct{}

func (unusedGetter) Get(context.Context, ugc.Operation, string) (ugc.FetchResult, error) {
	return ugc.FetchResult{}, nil
}
func (unusedGetter) RequestCount() int { return 0 }

type countedUGCGetter struct{ requests int }

func (countedUGCGetter) Get(context.Context, ugc.Operation, string) (ugc.FetchResult, error) {
	return ugc.FetchResult{}, nil
}
func (getter countedUGCGetter) RequestCount() int { return getter.requests }

type unusedFetcher struct{}

func (unusedFetcher) Fetch(context.Context) ([]byte, error)               { return nil, nil }
func (unusedFetcher) FetchCinema(context.Context, string) ([]byte, error) { return nil, nil }

type countedFetcher struct{ requests int }

func (countedFetcher) Fetch(context.Context) ([]byte, error)               { return nil, nil }
func (countedFetcher) FetchCinema(context.Context, string) ([]byte, error) { return nil, nil }
func (f countedFetcher) RequestCount() int                                 { return f.requests }

type unusedPatheGetter struct{}

func (unusedPatheGetter) Get(context.Context, pathe.Operation, string) ([]byte, error) {
	return nil, nil
}
func (unusedPatheGetter) RequestCount() int { return 0 }

type unusedCGRGetter struct{}

func (unusedCGRGetter) Get(context.Context, cgr.Operation, string) ([]byte, error) { return nil, nil }
func (unusedCGRGetter) RequestCount() int                                          { return 0 }

type countingCGRGetter struct{ requests int }

func (countingCGRGetter) Get(context.Context, cgr.Operation, string) ([]byte, error) { return nil, nil }
func (g countingCGRGetter) RequestCount() int                                        { return g.requests }

func TestProductionExecutorCommitsBeforeNonFatalEnrichment(t *testing.T) {
	window := Window{From: "2026-08-17"}
	events := []string{}
	executor := &ProductionExecutor{
		now: time.Now, logger: slog.New(slog.DiscardHandler),
		writer: writerFunc(func(_ context.Context, data []schedule.Dataset) (int64, error) {
			events = append(events, "commit:"+string(data[0].Provider))
			return 1, nil
		}),
		connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(_ context.Context, _ ugc.Getter, options ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
			if options.From != window.From {
				t.Fatalf("UGC options=%+v", options)
			}
			return validDataset(t, schedule.ProviderUGC, window), ugc.SyncSummary{}, nil
		}), KinepolisConnector(func() (kinepolis.Fetcher, error) { return unusedFetcher{}, nil }).withSync(func(_ context.Context, _ kinepolis.Fetcher, options kinepolis.SyncOptions) (schedule.Dataset, kinepolis.SyncSummary, error) {
			return validDataset(t, schedule.ProviderKinepolis, window), kinepolis.SyncSummary{}, nil
		}), PatheConnector(func() (pathe.Getter, error) { return unusedPatheGetter{}, nil }).withSync(func(_ context.Context, _ pathe.Getter, options pathe.SyncOptions) (schedule.Dataset, pathe.SyncSummary, error) {
			return validDataset(t, schedule.ProviderPathe, window), pathe.SyncSummary{}, nil
		}), CGRConnector(func() (cgr.Getter, error) { return unusedCGRGetter{}, nil }).withSync(func(_ context.Context, _ cgr.Getter, options cgr.SyncOptions) (schedule.Dataset, cgr.SyncSummary, error) {
			return validDataset(t, schedule.ProviderCGR, window), cgr.SyncSummary{}, nil
		})),
		enrich: func(_ context.Context, movies []enrichment.Movie) (*enrichment.Summary, error) {
			events = append(events, "enrich:"+movies[0].SourceProvider)
			return nil, errors.New("degraded")
		},
	}
	for _, provider := range []Target{TargetUGC, TargetKinepolis, TargetPathe, TargetCGR} {
		if _, err := executor.Run(context.Background(), provider, window); err != nil {
			t.Fatalf("provider=%s err=%v", provider, err)
		}
	}
	want := []string{"commit:ugc", "enrich:ugc", "commit:kinepolis", "enrich:kinepolis", "commit:pathe", "enrich:pathe", "commit:cgr", "enrich:cgr"}
	if len(events) != len(want) {
		t.Fatalf("events=%v", events)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events=%v", events)
		}
	}
}

func TestProductionExecutorPublishesTargetAllOnce(t *testing.T) {
	window := Window{From: "2026-08-17"}
	writes, enrichments := 0, 0
	executor := &ProductionExecutor{
		now: time.Now, logger: slog.New(slog.DiscardHandler),
		writer: writerFunc(func(_ context.Context, datasets []schedule.Dataset) (int64, error) {
			writes++
			if len(datasets) != 15 || datasets[14].Provider != schedule.ProviderOcine || datasets[13].Provider != schedule.ProviderCinemovida || datasets[12].Provider != schedule.ProviderCineode || datasets[11].Provider != schedule.ProviderMajestic || datasets[10].Provider != schedule.ProviderVeo || datasets[9].Provider != schedule.ProviderNoeCinemas || datasets[8].Provider != schedule.ProviderGrandEcran || datasets[7].Provider != schedule.ProviderCinewest || datasets[6].Provider != schedule.ProviderMK2 || datasets[5].Provider != schedule.ProviderCineville || datasets[4].Provider != schedule.ProviderMegarama || datasets[0].Provider != schedule.ProviderUGC || datasets[1].Provider != schedule.ProviderKinepolis || datasets[2].Provider != schedule.ProviderPathe || datasets[3].Provider != schedule.ProviderCGR || datasets[0].Window.Through != "2027-01-10" || datasets[1].Window.Through != "2026-11-20" || datasets[2].Window.Through != "2026-12-15" || datasets[3].Window.Through != "2026-10-30" {
				t.Fatalf("datasets=%+v", datasets)
			}
			return 11, nil
		}),
		connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
			data := validDataset(t, schedule.ProviderUGC, window)
			data.Window.Through = "2027-01-10"
			return data, ugc.SyncSummary{}, nil
		}), KinepolisConnector(func() (kinepolis.Fetcher, error) { return unusedFetcher{}, nil }).withSync(func(context.Context, kinepolis.Fetcher, kinepolis.SyncOptions) (schedule.Dataset, kinepolis.SyncSummary, error) {
			data := validDataset(t, schedule.ProviderKinepolis, window)
			data.Window.Through = "2026-11-20"
			return data, kinepolis.SyncSummary{}, nil
		}), PatheConnector(func() (pathe.Getter, error) { return unusedPatheGetter{}, nil }).withSync(func(context.Context, pathe.Getter, pathe.SyncOptions) (schedule.Dataset, pathe.SyncSummary, error) {
			data := validDataset(t, schedule.ProviderPathe, window)
			data.Window.Through = "2026-12-15"
			return data, pathe.SyncSummary{Requests: 17}, nil
		}), CGRConnector(func() (cgr.Getter, error) { return unusedCGRGetter{}, nil }).withSync(func(context.Context, cgr.Getter, cgr.SyncOptions) (schedule.Dataset, cgr.SyncSummary, error) {
			data := validDataset(t, schedule.ProviderCGR, window)
			data.Window.Through = "2026-10-30"
			return data, cgr.SyncSummary{Requests: 8}, nil
		})),
		enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) {
			enrichments++
			if writes != 1 {
				t.Fatal("enrichment ran before publication")
			}
			return nil, nil
		},
	}
	configureMegaramaTestExecutor(t, executor, window)
	configureCinevilleTestExecutor(t, executor, window)
	configureMK2TestExecutor(t, executor, window)
	configureCinewestTestExecutor(t, executor, window)
	configureGrandEcranTestExecutor(t, executor, window)
	configureNoeCinemasTestExecutor(t, executor, window)
	configureVeoTestExecutor(t, executor, window)
	configureMajesticTestExecutor(t, executor, window)
	configureCineodeTestExecutor(t, executor, window)
	configureCinemovidaTestExecutor(t, executor, window)
	configureOcineTestExecutor(t, executor, window)
	skipSourceProviders(executor)
	outcomes, err := executor.Run(context.Background(), TargetAll, window)
	if err != nil || writes != 1 || enrichments != 15 || outcomes[TargetOcine].Sync.Version != 11 || outcomes[TargetCinemovida].Sync.Version != 11 || outcomes[TargetCineode].Sync.Version != 11 || outcomes[TargetMajestic].Sync.Version != 11 || outcomes[TargetVeo].Sync.Version != 11 || outcomes[TargetNoeCinemas].Sync.Version != 11 || outcomes[TargetCinewest].Sync.Version != 11 || outcomes[TargetGrandEcran].Sync.Version != 11 || outcomes[TargetMK2].Sync.Version != 11 || outcomes[TargetCineville].Sync.Version != 11 || outcomes[TargetMegarama].Sync.Version != 11 || outcomes[TargetUGC].Sync.Version != 11 || outcomes[TargetKinepolis].Sync.Version != 11 || outcomes[TargetPathe].Sync.Version != 11 || outcomes[TargetCGR].Sync.Version != 11 || outcomes[TargetUGC].Sync.Through != "2027-01-10" || outcomes[TargetKinepolis].Sync.Through != "2026-11-20" || outcomes[TargetPathe].Sync.Through != "2026-12-15" || outcomes[TargetCGR].Sync.Through != "2026-10-30" || outcomes[TargetPathe].Sync.Requests != 17 || outcomes[TargetCGR].Sync.Requests != 8 {
		t.Fatalf("outcomes=%+v writes=%d enrichments=%d err=%v", outcomes, writes, enrichments, err)
	}
	// TargetAll above skipped TicketingCiné: it has no enabled source.
	// Failure of Grand Ecran cannot publish the already-prepared snapshots.
	grandEcranOf(executor).sync = func(context.Context, grandecran.Getter, grandecran.SyncOptions) (schedule.Dataset, grandecran.SyncSummary, error) {
		return schedule.Dataset{}, grandecran.SyncSummary{}, errors.New("synthetic acquisition failure")
	}
	_, err = executor.Run(t.Context(), TargetAll, window)
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Provider != TargetGrandEcran || writes != 1 || enrichments != 15 {
		t.Fatalf("late provider failure published partial data: writes=%d enrichments=%d err=%v", writes, enrichments, err)
	}
}

func TestProductionExecutorPopulatesKinepolisRequestCount(t *testing.T) {
	window := Window{From: "2026-08-17"}
	executor := &ProductionExecutor{
		now: time.Now, logger: slog.New(slog.DiscardHandler),
		writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { return 4, nil }),
		connectors: testConnectors(KinepolisConnector(func() (kinepolis.Fetcher, error) { return countedFetcher{requests: 6}, nil }).withSync(func(context.Context, kinepolis.Fetcher, kinepolis.SyncOptions) (schedule.Dataset, kinepolis.SyncSummary, error) {
			return validDataset(t, schedule.ProviderKinepolis, window), kinepolis.SyncSummary{Cinemas: 1, Showtimes: 1}, nil
		})),
	}
	outcomes, err := executor.Run(context.Background(), TargetKinepolis, window)
	if err != nil || outcomes[TargetKinepolis].Sync.Requests != 6 {
		t.Fatalf("outcomes=%+v err=%v", outcomes, err)
	}
}

func TestProductionExecutorLogsSanitizedKinepolisFetchDiagnostics(t *testing.T) {
	const sensitive = "https://user:proxy-password@proxy.example/path?token=token-secret cookie=session-secret body=provider-body-secret cause=transport-secret"
	tests := []struct {
		name          string
		category      kinepolis.ErrorCategory
		status        int
		operation     kinepolis.Operation
		wantCategory  string
		wantOperation string
		wantStatus    bool
	}{
		{name: "schedule invalid payload", category: kinepolis.CategoryInvalidPayload, operation: kinepolis.OperationSchedule, wantCategory: "invalid_payload", wantOperation: "cinemas"},
		{name: "cinema invalid payload", category: kinepolis.CategoryInvalidPayload, operation: kinepolis.OperationCinema, wantCategory: "invalid_payload", wantOperation: "cinema"},
		{name: "transport", category: kinepolis.CategoryTransport, operation: kinepolis.OperationCinema, wantCategory: "transport", wantOperation: "cinema"},
		{name: "redirect", category: kinepolis.CategoryRedirect, operation: kinepolis.OperationCinema, wantCategory: "redirect", wantOperation: "cinema"},
		{name: "response read", category: kinepolis.CategoryResponseRead, operation: kinepolis.OperationSchedule, wantCategory: "response_read", wantOperation: "cinemas"},
		{name: "response large", category: kinepolis.CategoryResponseLarge, operation: kinepolis.OperationSchedule, wantCategory: "response_too_large", wantOperation: "cinemas"},
		{name: "challenge", category: kinepolis.CategoryChallenge, operation: kinepolis.OperationCinema, wantCategory: "challenge", wantOperation: "cinema"},
		{name: "forbidden", category: kinepolis.CategoryStatus, status: 403, operation: kinepolis.OperationCinema, wantCategory: "http_status", wantOperation: "cinema", wantStatus: true},
		{name: "server", category: kinepolis.CategoryServer, status: 503, operation: kinepolis.OperationSchedule, wantCategory: "http_status", wantOperation: "cinemas", wantStatus: true},
		{name: "content type", category: kinepolis.CategoryContentType, operation: kinepolis.OperationSchedule, wantCategory: "content_type", wantOperation: "cinemas"},
		{name: "empty", category: kinepolis.CategoryEmptyResponse, operation: kinepolis.OperationCinema, wantCategory: "empty_response", wantOperation: "cinema"},
		{name: "canceled", category: kinepolis.CategoryCanceled, operation: kinepolis.OperationCinema, wantCategory: "canceled", wantOperation: "cinema"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			executor := failedKinepolisExecutor(&logs, fmt.Errorf("%s: %w", sensitive, &kinepolis.RequestError{Operation: test.operation, Category: test.category, StatusCode: test.status}))
			_, err := executor.Run(context.Background(), TargetKinepolis, Window{From: "2026-08-17"})
			var runErr *RunError
			if !errors.As(err, &runErr) || runErr.Stage != StageProviderFetch || runErr.Code != FailureProviderSync {
				t.Fatalf("err=%v", err)
			}
			journal := strings.Join(runErr.logs[TargetKinepolis], "\n")
			if !strings.Contains(journal, " detail=") || !strings.Contains(journal, sensitive) {
				t.Fatalf("admin journal lost original error: %s", journal)
			}
			combined := journal + logs.String()
			for _, want := range []string{"operation=" + test.wantOperation, "category=" + test.wantCategory, `"request_operation":"` + test.wantOperation + `"`, `"fetch_category":"` + test.wantCategory + `"`, "requests=1"} {
				if !strings.Contains(combined, want) {
					t.Fatalf("output missing %q: %s", want, combined)
				}
			}
			if test.wantStatus != strings.Contains(combined, "http_status=") || test.wantStatus != strings.Contains(combined, `"http_status":`) {
				t.Fatalf("status mismatch: %s", combined)
			}
			for _, forbidden := range []string{sensitive, "proxy-password", "proxy.example", "token-secret", "session-secret", "provider-body-secret", "transport-secret"} {
				if strings.Contains(logs.String(), forbidden) {
					t.Fatalf("process log leaked %q: %s", forbidden, logs.String())
				}
			}
		})
	}
}

func TestProductionExecutorKinepolisTypedErrorPrecedesDatasetSentinel(t *testing.T) {
	requestErr := &kinepolis.RequestError{Operation: kinepolis.OperationSchedule, Category: kinepolis.CategoryInvalidPayload}
	typed := fmt.Errorf("typed: %w; validation: %w", requestErr, schedule.ErrDatasetValidation)
	executor := failedKinepolisExecutor(&bytes.Buffer{}, typed)
	_, err := executor.Run(context.Background(), TargetKinepolis, Window{From: "2026-08-17"})
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Stage != StageProviderFetch || runErr.Code != FailureProviderSync {
		t.Fatalf("typed precedence err=%v", err)
	}

	executor = failedKinepolisExecutor(&bytes.Buffer{}, fmt.Errorf("%w: final", schedule.ErrDatasetValidation))
	_, err = executor.Run(context.Background(), TargetKinepolis, Window{From: "2026-08-17"})
	if !errors.As(err, &runErr) || runErr.Stage != StageDatasetValidation || runErr.Code != FailureDatasetRejected {
		t.Fatalf("bare validation err=%v", err)
	}
}

func TestProductionExecutorRetainsTypedKinepolisOperationOnCancellation(t *testing.T) {
	requestErr := &kinepolis.RequestError{Operation: kinepolis.OperationCinema, Category: kinepolis.CategoryCanceled}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var logs bytes.Buffer
	executor := failedKinepolisExecutor(&logs, fmt.Errorf("request: %w; context: %w", requestErr, context.Canceled))
	_, err := executor.Run(ctx, TargetKinepolis, Window{From: "2026-08-17"})
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Stage != StageProviderFetch || runErr.Code != FailureCanceled {
		t.Fatalf("err=%v", err)
	}
	combined := strings.Join(runErr.logs[TargetKinepolis], "\n") + logs.String()
	if !strings.Contains(combined, "operation=cinema category=canceled") || !strings.Contains(combined, `"request_operation":"cinema"`) || !strings.Contains(combined, `"fetch_category":"canceled"`) {
		t.Fatalf("output=%s", combined)
	}
}

func TestProductionExecutorBoundsKinepolisFetchDiagnostics(t *testing.T) {
	const malicious = "proxy-password token-secret provider-body-secret raw-url?secret"
	var logs bytes.Buffer
	executor := failedKinepolisExecutor(&logs, &kinepolis.RequestError{Operation: kinepolis.Operation(malicious), Category: kinepolis.ErrorCategory(malicious), StatusCode: 999})
	_, err := executor.Run(context.Background(), TargetKinepolis, Window{From: "2026-08-17"})
	var runErr *RunError
	if !errors.As(err, &runErr) {
		t.Fatal(err)
	}
	combined := strings.Join(runErr.logs[TargetKinepolis], "\n") + logs.String()
	if !strings.Contains(combined, "operation=unknown category=unknown") || !strings.Contains(combined, `"request_operation":"unknown"`) || strings.Contains(combined, "http_status") || strings.Contains(combined, malicious) {
		t.Fatalf("unbounded output: %s", combined)
	}
}

func failedKinepolisExecutor(logs *bytes.Buffer, fetchErr error) *ProductionExecutor {
	return &ProductionExecutor{
		now:    time.Now,
		logger: slog.New(slog.NewJSONHandler(logs, nil)),
		connectors: testConnectors(KinepolisConnector(func() (kinepolis.Fetcher, error) { return countedFetcher{requests: 1}, nil }).withSync(func(context.Context, kinepolis.Fetcher, kinepolis.SyncOptions) (schedule.Dataset, kinepolis.SyncSummary, error) {
			return schedule.Dataset{}, kinepolis.SyncSummary{}, fetchErr
		})),
	}
}

func TestProductionExecutorTargetAllSecondPreparationAndPublicationFailuresAreAtomic(t *testing.T) {
	window := Window{From: "2026-08-17"}
	writes, enrichments := 0, 0
	executor := &ProductionExecutor{
		now: time.Now, logger: slog.New(slog.DiscardHandler),
		writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { writes++; return 0, nil }),
		connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
			return validDataset(t, schedule.ProviderUGC, window), ugc.SyncSummary{}, nil
		}), KinepolisConnector(func() (kinepolis.Fetcher, error) { return unusedFetcher{}, nil }).withSync(func(context.Context, kinepolis.Fetcher, kinepolis.SyncOptions) (schedule.Dataset, kinepolis.SyncSummary, error) {
			return schedule.Dataset{}, kinepolis.SyncSummary{}, errors.New("second-provider-secret")
		}), PatheConnector(func() (pathe.Getter, error) { return unusedPatheGetter{}, nil }).withSync(func(context.Context, pathe.Getter, pathe.SyncOptions) (schedule.Dataset, pathe.SyncSummary, error) {
			return validDataset(t, schedule.ProviderPathe, window), pathe.SyncSummary{}, nil
		}), CGRConnector(func() (cgr.Getter, error) { return unusedCGRGetter{}, nil }).withSync(func(context.Context, cgr.Getter, cgr.SyncOptions) (schedule.Dataset, cgr.SyncSummary, error) {
			return validDataset(t, schedule.ProviderCGR, window), cgr.SyncSummary{}, nil
		})), enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) { enrichments++; return nil, nil },
	}
	configureMegaramaTestExecutor(t, executor, window)
	configureCinevilleTestExecutor(t, executor, window)
	configureMK2TestExecutor(t, executor, window)
	configureCinewestTestExecutor(t, executor, window)
	configureGrandEcranTestExecutor(t, executor, window)
	configureNoeCinemasTestExecutor(t, executor, window)
	configureVeoTestExecutor(t, executor, window)
	configureMajesticTestExecutor(t, executor, window)
	configureCineodeTestExecutor(t, executor, window)
	configureCinemovidaTestExecutor(t, executor, window)
	configureOcineTestExecutor(t, executor, window)
	skipSourceProviders(executor)
	_, err := executor.Run(context.Background(), TargetAll, window)
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Provider != TargetKinepolis || runErr.Stage != StageProviderFetch || writes != 0 || enrichments != 0 {
		t.Fatalf("err=%v writes=%d enrichments=%d", err, writes, enrichments)
	}
	kinepolisOf(executor).sync = func(context.Context, kinepolis.Fetcher, kinepolis.SyncOptions) (schedule.Dataset, kinepolis.SyncSummary, error) {
		return validDataset(t, schedule.ProviderKinepolis, window), kinepolis.SyncSummary{}, nil
	}
	patheOf(executor).sync = func(context.Context, pathe.Getter, pathe.SyncOptions) (schedule.Dataset, pathe.SyncSummary, error) {
		return schedule.Dataset{}, pathe.SyncSummary{}, errors.New("third-provider-secret")
	}
	_, err = executor.Run(context.Background(), TargetAll, window)
	if !errors.As(err, &runErr) || runErr.Provider != TargetPathe || runErr.Stage != StageProviderFetch || writes != 0 || enrichments != 0 {
		t.Fatalf("err=%v writes=%d enrichments=%d", err, writes, enrichments)
	}
	patheOf(executor).sync = func(context.Context, pathe.Getter, pathe.SyncOptions) (schedule.Dataset, pathe.SyncSummary, error) {
		return validDataset(t, schedule.ProviderPathe, window), pathe.SyncSummary{}, nil
	}
	executor.writer = writerFunc(func(context.Context, []schedule.Dataset) (int64, error) {
		writes++
		return 0, errors.New("publication-secret")
	})
	_, err = executor.Run(context.Background(), TargetAll, window)
	if !errors.As(err, &runErr) || runErr.Stage != StagePublication || runErr.Code != FailureReplacement || writes != 1 || enrichments != 0 {
		t.Fatalf("err=%v writes=%d enrichments=%d", err, writes, enrichments)
	}
}

func TestProductionExecutorTelemetryIsBoundedAndRedacted(t *testing.T) {
	const secret = "synthetic-telemetry-secret"
	window := Window{From: "2026-08-17"}
	tests := []struct {
		name      string
		configure func(*ProductionExecutor)
		want      observedSync
	}{
		{name: "client", configure: func(e *ProductionExecutor) {
			ugcOf(e).newClient = func() (ugc.Getter, error) { return nil, errors.New(secret) }
		}, want: observedSync{"ugc", "failed", "client_creation", "client_creation_failed", ""}},
		{name: "fetch", configure: func(e *ProductionExecutor) {
			ugcOf(e).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return schedule.Dataset{}, ugc.SyncSummary{}, errors.New(secret)
			}
		}, want: observedSync{"ugc", "failed", "provider_fetch", "provider_sync_failed", ""}},
		{name: "validation", configure: func(e *ProductionExecutor) {
			ugcOf(e).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return schedule.Dataset{}, ugc.SyncSummary{}, fmt.Errorf("%w: %s", schedule.ErrDatasetValidation, secret)
			}
		}, want: observedSync{"ugc", "failed", "dataset_validation", "dataset_rejected", ""}},
		{name: "publication", configure: func(e *ProductionExecutor) {
			e.writer = writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { return 0, errors.New(secret) })
		}, want: observedSync{"ugc", "failed", "publication", "replacement_failed", ""}},
		{name: "enrichment", configure: func(e *ProductionExecutor) {
			e.enrich = func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) {
				return &enrichment.Summary{Failed: 1}, errors.New(secret)
			}
		}, want: observedSync{"ugc", "succeeded", "none", "none", "degraded"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			observer := &captureSyncObserver{}
			executor := &ProductionExecutor{
				now: time.Now, logger: slog.New(slog.NewJSONHandler(&logs, nil)), observer: observer,
				writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { return 7, nil }),
				connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
					return validDataset(t, schedule.ProviderUGC, window), ugc.SyncSummary{}, nil
				})),
			}
			test.configure(executor)
			_, _ = executor.Run(context.Background(), TargetUGC, window)
			if strings.Contains(logs.String(), secret) || len(observer.observations) != 1 || observer.observations[0] != test.want {
				t.Fatalf("logs=%q observations=%+v want=%+v", logs.String(), observer.observations, test.want)
			}
		})
	}
}

func TestProductionExecutorLogsSanitizedPatheFetchDiagnostics(t *testing.T) {
	const sensitive = "https://user:proxy-password@proxy.example/path?token=token-secret cookie=session-secret body=provider-body-secret transport=underlying-sensitive-error"
	tests := []struct {
		name          string
		category      pathe.ErrorCategory
		status        int
		operation     pathe.Operation
		wantCategory  string
		wantOperation string
		wantStatus    string
	}{
		{name: "transport", category: pathe.CategoryTransport, operation: pathe.OperationCinemas, wantCategory: "transport", wantOperation: "cinemas"},
		{name: "forbidden", category: pathe.CategoryStatus, status: 403, operation: pathe.OperationShows, wantCategory: "http_status", wantOperation: "program", wantStatus: "403"},
		{name: "rate limited", category: pathe.CategoryStatus, status: 429, operation: pathe.OperationCinemaProgram, wantCategory: "http_status", wantOperation: "program", wantStatus: "429"},
		{name: "server status", category: pathe.CategoryServer, status: 503, operation: pathe.OperationMovieTimes, wantCategory: "http_status", wantOperation: "showings", wantStatus: "503"},
		{name: "challenge", category: pathe.CategoryChallenge, operation: pathe.OperationEventTimes, wantCategory: "challenge", wantOperation: "showings"},
		{name: "content type", category: pathe.CategoryContentType, operation: pathe.OperationCinemas, wantCategory: "content_type", wantOperation: "cinemas"},
		{name: "redirect", category: pathe.CategoryRedirect, operation: pathe.OperationShows, wantCategory: "redirect", wantOperation: "program"},
		{name: "response too large", category: pathe.CategoryResponseLarge, operation: pathe.OperationCinemaProgram, wantCategory: "response_too_large", wantOperation: "program"},
		{name: "invalid JSON", category: pathe.CategoryInvalidJSON, operation: pathe.OperationMovieTimes, wantCategory: "invalid_payload", wantOperation: "showings"},
		{name: "invalid payload", category: pathe.CategoryInvalidPayload, operation: pathe.OperationMovieTimes, wantCategory: "invalid_payload", wantOperation: "showings"},
		{name: "canceled", category: pathe.CategoryCanceled, operation: pathe.OperationEventTimes, wantCategory: "canceled", wantOperation: "showings"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			executor := failedPatheExecutor(&logs, fmt.Errorf("%s: %w", sensitive, &pathe.RequestError{Operation: test.operation, Category: test.category, StatusCode: test.status}))
			_, err := executor.Run(context.Background(), TargetPathe, Window{From: "2026-08-17"})
			var runErr *RunError
			if !errors.As(err, &runErr) || runErr.Code != FailureProviderSync {
				t.Fatalf("err=%v", err)
			}
			logLine := logs.String()
			for _, want := range []string{`"provider":"pathe"`, `"result":"failed"`, `"stage":"provider_fetch"`, `"error_code":"provider_sync_failed"`, `"fetch_category":"` + test.wantCategory + `"`, `"request_operation":"` + test.wantOperation + `"`} {
				if !strings.Contains(logLine, want) {
					t.Fatalf("log missing %q: %s", want, logLine)
				}
			}
			if test.wantStatus != "" && !strings.Contains(logLine, `"http_status":`+test.wantStatus) {
				t.Fatalf("log missing status %s: %s", test.wantStatus, logLine)
			}
			if test.wantStatus == "" && strings.Contains(logLine, `"http_status"`) {
				t.Fatalf("log contains unexpected status: %s", logLine)
			}
			for _, forbidden := range []string{sensitive, "user:proxy-password", "proxy.example", "token-secret", "session-secret", "provider-body-secret", "underlying-sensitive-error"} {
				if strings.Contains(logLine, forbidden) {
					t.Fatalf("log leaked %q: %s", forbidden, logLine)
				}
			}
		})
	}
}

func TestProductionExecutorBoundsPatheFetchDiagnostics(t *testing.T) {
	const malicious = "https://user:password@proxy.example/?token=secret"
	var logs bytes.Buffer
	executor := failedPatheExecutor(&logs, &pathe.RequestError{Operation: pathe.Operation(malicious), Category: pathe.ErrorCategory(malicious), StatusCode: 999})
	_, _ = executor.Run(context.Background(), TargetPathe, Window{From: "2026-08-17"})
	logLine := logs.String()
	if !strings.Contains(logLine, `"fetch_category":"unknown"`) || !strings.Contains(logLine, `"request_operation":"unknown"`) || strings.Contains(logLine, `"http_status"`) || strings.Contains(logLine, malicious) {
		t.Fatalf("unbounded diagnostic log: %s", logLine)
	}
}

type countingPatheGetter struct {
	unusedPatheGetter
	requests int
}

func (g countingPatheGetter) RequestCount() int { return g.requests }

func TestProductionExecutorRetainsPatheParserFailureDiagnostics(t *testing.T) {
	var logs bytes.Buffer
	executor := failedPatheExecutor(&logs, fmt.Errorf("synthetic-secret: %w", &pathe.RequestError{Operation: pathe.OperationMovieTimes, Category: pathe.CategoryInvalidPayload}))
	patheOf(executor).newClient = func() (pathe.Getter, error) { return countingPatheGetter{requests: 660}, nil }
	_, err := executor.Run(context.Background(), TargetPathe, Window{From: "2026-08-17"})
	var runErr *RunError
	if !errors.As(err, &runErr) {
		t.Fatalf("expected run error: %v", err)
	}
	canonical := strings.Join(runErr.logs[TargetPathe], "\n")
	for _, want := range []string{"operation=showings", "category=invalid_payload", "requests=660"} {
		if !strings.Contains(canonical, want) {
			t.Fatalf("canonical log missing %q: %s", want, canonical)
		}
	}
	if !strings.Contains(canonical, `detail="synthetic-secret:`) || strings.Contains(logs.String(), "synthetic-secret") || !strings.Contains(logs.String(), `"requests":660`) {
		t.Fatalf("unsafe or missing diagnostic: %s", canonical)
	}
}

func TestProductionExecutorRetainsCGRFailureProgressCounters(t *testing.T) {
	const secret = "synthetic-parser-secret"
	var logs bytes.Buffer
	executor := &ProductionExecutor{
		now:    time.Now,
		logger: slog.New(slog.NewJSONHandler(&logs, nil)),
		connectors: testConnectors(CGRConnector(func() (cgr.Getter, error) { return countingCGRGetter{requests: 82}, nil }).withSync(func(context.Context, cgr.Getter, cgr.SyncOptions) (schedule.Dataset, cgr.SyncSummary, error) {
			return schedule.Dataset{}, cgr.SyncSummary{Cinemas: 73, Movies: 380, Requests: 0}, errors.New(secret)
		})),
	}
	_, err := executor.Run(context.Background(), TargetCGR, Window{From: "2026-08-25"})
	if err == nil || strings.Contains(logs.String(), secret) || !strings.Contains(logs.String(), `"cinemas":73`) || !strings.Contains(logs.String(), `"movies":380`) || !strings.Contains(logs.String(), `"requests":82`) {
		t.Fatalf("logs=%q err=%v", logs.String(), err)
	}
}

func TestProductionExecutorBuildsCanonicalUGCFailureLog(t *testing.T) {
	const secret = "https://user:proxy-password@proxy.example/path?token=token-secret cookie=session-secret body=provider-body-secret cause=underlying-secret"
	timestamp := time.Date(2026, 8, 26, 7, 57, 6, 0, time.UTC)
	var slogOutput bytes.Buffer
	executor := &ProductionExecutor{
		now:    func() time.Time { return timestamp },
		logger: slog.New(slog.NewJSONHandler(&slogOutput, nil)),
		connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return countedUGCGetter{requests: 26}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
			return schedule.Dataset{}, ugc.SyncSummary{}, fmt.Errorf("%s: %w", secret, &ugc.RequestError{Operation: ugc.OperationShowings, Category: ugc.CategoryHTTPStatus, StatusCode: 403, Attempt: 1, AttemptLimit: 4})
		})),
	}
	_, err := executor.Run(context.Background(), TargetUGC, Window{From: "2026-08-26"})
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Code != FailureProviderSync || runErr.Stage != StageProviderFetch {
		t.Fatalf("error=%v", err)
	}
	lines := runErr.logs[TargetUGC]
	if len(lines) != 4 {
		t.Fatalf("lines=%q", lines)
	}
	wantTerminal := `ts=2026-08-26T07:57:06Z level=error provider=ugc event=provider_failed stage=provider_fetch operation=showings category=http_status http_status=403 attempt=1/4 requests=26 message="Le fournisseur a renvoyé un statut HTTP inattendu."`
	if lines[3] != wantTerminal+` detail="`+secret+`: UGC request failed"` || !strings.Contains(lines[0], "event=provider_started") || !strings.Contains(lines[1], "event=client_ready") || !strings.Contains(lines[2], "event=fetch_started") {
		t.Fatalf("lines=%q", lines)
	}
	for _, forbidden := range []string{secret, "proxy-password", "proxy.example", "token-secret", "session-secret", "provider-body-secret", "underlying-secret"} {
		if strings.Contains(slogOutput.String(), forbidden) {
			t.Fatalf("process log leaked %q: %s", forbidden, slogOutput.String())
		}
	}
	for _, want := range []string{`"fetch_category":"http_status"`, `"request_operation":"showings"`, `"http_status":403`, `"attempt":1`, `"attempt_limit":4`, `"requests":26`} {
		if !strings.Contains(slogOutput.String(), want) {
			t.Fatalf("slog missing %q: %s", want, slogOutput.String())
		}
	}
}

// An HTTP client timeout wraps context.DeadlineExceeded. While the run's own
// context is live, the typed UGC failure must keep its category instead of
// being reported as an interrupted synchronization.
func TestProductionExecutorKeepsUGCClientTimeoutAsFetchFailure(t *testing.T) {
	timestamp := time.Date(2026, 12, 3, 0, 34, 47, 0, time.UTC)
	clientTimeout := fmt.Errorf("read body: %w", context.DeadlineExceeded)
	for _, test := range []struct {
		name     string
		category ugc.ErrorCategory
		cancel   bool
		code     FailureCode
		want     string
	}{
		{name: "client timeout", category: ugc.CategoryResponseRead, code: FailureProviderSync, want: `level=error provider=ugc event=provider_failed stage=provider_fetch operation=showings category=response_read attempt=4/4 requests=376`},
		{name: "parent canceled", category: ugc.CategoryCanceled, cancel: true, code: FailureCanceled, want: `level=warn provider=ugc event=provider_failed stage=provider_fetch operation=showings category=canceled attempt=4/4 requests=376`},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.cancel {
				cancel()
			}
			requestErr := &ugc.RequestError{Operation: ugc.OperationShowings, Category: test.category, Attempt: 4, AttemptLimit: 4}
			executor := &ProductionExecutor{
				now:    func() time.Time { return timestamp },
				logger: slog.New(slog.DiscardHandler),
				connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return countedUGCGetter{requests: 376}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
					return schedule.Dataset{}, ugc.SyncSummary{}, fmt.Errorf("%w: %w", requestErr, clientTimeout)
				})),
			}
			_, err := executor.Run(ctx, TargetUGC, Window{From: "2026-12-03"})
			var runErr *RunError
			if !errors.As(err, &runErr) || runErr.Code != test.code || runErr.Stage != StageProviderFetch {
				t.Fatalf("error=%v", err)
			}
			lines := runErr.logs[TargetUGC]
			if len(lines) == 0 || !strings.Contains(lines[len(lines)-1], test.want) {
				t.Fatalf("lines=%q", lines)
			}
		})
	}
}

func TestProductionExecutorBoundsUGCParseReason(t *testing.T) {
	const secret = "proxy-password token-secret provider-body-secret raw-url?query=secret"
	timestamp := time.Date(2026, 8, 26, 9, 9, 51, 0, time.UTC)
	for _, test := range []struct {
		name   string
		reason ugc.ParseReason
		want   string
	}{
		{name: "known", reason: ugc.ParseReasonShowingEndMissingOrConflicting, want: "showing_end_missing_or_conflicting"},
		{name: "malicious", reason: ugc.ParseReason(secret), want: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var slogOutput bytes.Buffer
			executor := &ProductionExecutor{
				now:    func() time.Time { return timestamp },
				logger: slog.New(slog.NewJSONHandler(&slogOutput, nil)),
				connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return countedUGCGetter{requests: 64}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
					return schedule.Dataset{}, ugc.SyncSummary{}, fmt.Errorf("%s: %w", secret, &ugc.RequestError{Operation: ugc.OperationShowings, Category: ugc.CategoryInvalidPayload, ParseReason: test.reason})
				})),
			}
			_, err := executor.Run(context.Background(), TargetUGC, Window{From: "2026-08-26"})
			var runErr *RunError
			if !errors.As(err, &runErr) {
				t.Fatalf("error=%v", err)
			}
			lines := runErr.logs[TargetUGC]
			wantTerminal := `ts=2026-08-26T09:09:51Z level=error provider=ugc event=provider_failed stage=provider_fetch operation=showings category=invalid_payload parse_reason=` + test.want + ` requests=64 message="La réponse du fournisseur n’a pas pu être interprétée."`
			if len(lines) != 4 || lines[3] != wantTerminal+` detail="`+secret+`: UGC request failed"` || strings.Contains(slogOutput.String(), "proxy-password") || strings.Contains(slogOutput.String(), "provider-body-secret") {
				t.Fatalf("lines=%q slog=%q", lines, slogOutput.String())
			}
		})
	}
}

func failedPatheExecutor(logs *bytes.Buffer, fetchErr error) *ProductionExecutor {
	return &ProductionExecutor{
		now:    time.Now,
		logger: slog.New(slog.NewJSONHandler(logs, nil)),
		connectors: testConnectors(PatheConnector(func() (pathe.Getter, error) { return unusedPatheGetter{}, nil }).withSync(func(context.Context, pathe.Getter, pathe.SyncOptions) (schedule.Dataset, pathe.SyncSummary, error) {
			return schedule.Dataset{}, pathe.SyncSummary{}, fetchErr
		})),
	}
}

func TestProductionExecutorRejectsInvalidDataAndCommitFailure(t *testing.T) {
	writes := 0
	executor := &ProductionExecutor{
		now: time.Now, logger: slog.New(slog.DiscardHandler),
		writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { writes++; return 0, errors.New("db secret") }),
		connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
			return schedule.Dataset{}, ugc.SyncSummary{}, nil
		})),
	}
	if _, err := executor.Run(context.Background(), TargetUGC, Window{}); err == nil || writes != 0 {
		t.Fatalf("invalid data err=%v writes=%d", err, writes)
	}
	ugcOf(executor).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
		return validDataset(t, schedule.ProviderUGC, Window{From: "2026-08-17"}), ugc.SyncSummary{}, nil
	}
	if _, err := executor.Run(context.Background(), TargetUGC, Window{From: "2026-08-17"}); err == nil || writes != 1 {
		t.Fatalf("commit err=%v writes=%d", err, writes)
	}
}

func TestProductionExecutorFailureCodes(t *testing.T) {
	window := Window{From: "2026-08-17"}
	base := func() *ProductionExecutor {
		return &ProductionExecutor{
			now: time.Now, logger: slog.New(slog.DiscardHandler),
			writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { return 7, nil }),
			connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return validDataset(t, schedule.ProviderUGC, window), ugc.SyncSummary{}, nil
			})),
		}
	}
	tests := []struct {
		name string
		code FailureCode
		run  func(*ProductionExecutor) error
	}{
		{name: "missing factory", code: FailureInternal, run: func(e *ProductionExecutor) error {
			ugcOf(e).newClient = nil
			_, err := e.Run(context.Background(), TargetUGC, window)
			return err
		}},
		{name: "invalid target", code: FailureInternal, run: func(e *ProductionExecutor) error {
			_, err := e.Run(context.Background(), Target("bad"), window)
			return err
		}},
		{name: "client creation", code: FailureClientCreation, run: func(e *ProductionExecutor) error {
			ugcOf(e).newClient = func() (ugc.Getter, error) { return nil, errors.New("secret") }
			_, err := e.Run(context.Background(), TargetUGC, window)
			return err
		}},
		{name: "provider sync", code: FailureProviderSync, run: func(e *ProductionExecutor) error {
			ugcOf(e).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return schedule.Dataset{}, ugc.SyncSummary{}, errors.New("secret")
			}
			_, err := e.Run(context.Background(), TargetUGC, window)
			return err
		}},
		{name: "dataset rejected", code: FailureDatasetRejected, run: func(e *ProductionExecutor) error {
			ugcOf(e).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return schedule.Dataset{}, ugc.SyncSummary{}, nil
			}
			_, err := e.Run(context.Background(), TargetUGC, window)
			return err
		}},
		{name: "replacement", code: FailureReplacement, run: func(e *ProductionExecutor) error {
			e.writer = writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { return 0, errors.New("secret") })
			_, err := e.Run(context.Background(), TargetUGC, window)
			return err
		}},
		{name: "parent canceled", code: FailureCanceled, run: func(e *ProductionExecutor) error {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			ugcOf(e).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return schedule.Dataset{}, ugc.SyncSummary{}, context.Canceled
			}
			_, err := e.Run(ctx, TargetUGC, window)
			return err
		}},
		{name: "parent deadline", code: FailureCanceled, run: func(e *ProductionExecutor) error {
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			defer cancel()
			ugcOf(e).sync = func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
				return schedule.Dataset{}, ugc.SyncSummary{}, context.DeadlineExceeded
			}
			_, err := e.Run(ctx, TargetUGC, window)
			return err
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertRunErrorCode(t, test.run(base()), test.code)
		})
	}
	if err := stageError(context.Background(), TargetUGC, StagePublication, FailureReplacement, context.DeadlineExceeded); err == nil {
		t.Fatal("child timeout returned nil")
	} else {
		assertRunErrorCode(t, err, FailureReplacement)
	}
}

func TestProductionExecutorClassifiesEmptyUGCOutputsAsDatasetRejections(t *testing.T) {
	window := Window{From: "2026-08-17"}
	for _, name := range []string{"zero cinemas", "zero showtimes"} {
		t.Run(name, func(t *testing.T) {
			executor := &ProductionExecutor{
				now: time.Now, logger: slog.New(slog.DiscardHandler),
				writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) {
					t.Fatal("published rejected dataset")
					return 0, nil
				}),
				connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
					return schedule.Dataset{}, ugc.SyncSummary{}, fmt.Errorf("%w: %s", schedule.ErrDatasetValidation, name)
				})),
			}
			_, err := executor.Run(context.Background(), TargetUGC, window)
			var runErr *RunError
			if !errors.As(err, &runErr) || runErr.Stage != StageDatasetValidation || runErr.Code != FailureDatasetRejected {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestProductionExecutorEnrichmentOutcomes(t *testing.T) {
	window := Window{From: "2026-08-17"}
	tests := []struct {
		name   string
		enrich EnrichFunc
		status EnrichmentState
		counts *EnrichmentCounts
	}{
		{name: "nil function", status: "skipped"},
		{name: "lazy skip", enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) { return nil, nil }, status: "skipped"},
		{name: "degraded without counts", enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) {
			return nil, errors.New("secret")
		}, status: "degraded"},
		{name: "complete", enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) {
			return &enrichment.Summary{Matched: 2}, nil
		}, status: "complete", counts: &EnrichmentCounts{Matched: 2}},
		{name: "failed items without fatal error", enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) {
			return &enrichment.Summary{Matched: 2, Failed: 1}, nil
		}, status: "degraded", counts: &EnrichmentCounts{Matched: 2, Failed: 1}},
		{name: "degraded", enrich: func(context.Context, []enrichment.Movie) (*enrichment.Summary, error) {
			return &enrichment.Summary{Failed: 1}, errors.New("secret")
		}, status: "degraded", counts: &EnrichmentCounts{Failed: 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			executor := &ProductionExecutor{
				now: time.Now, logger: slog.New(slog.DiscardHandler), enrich: test.enrich,
				writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) { return 7, nil }),
				connectors: testConnectors(UGCConnector(func() (ugc.Getter, error) { return unusedGetter{}, nil }).withSync(func(context.Context, ugc.Getter, ugc.SyncOptions) (schedule.Dataset, ugc.SyncSummary, error) {
					return validDataset(t, schedule.ProviderUGC, window), ugc.SyncSummary{}, nil
				})),
			}
			outcomes, err := executor.Run(context.Background(), TargetUGC, window)
			outcome := outcomes[TargetUGC]
			if err != nil || outcome.Sync.Version != 7 || outcome.Enrichment.Status != test.status {
				t.Fatalf("outcome=%+v err=%v", outcome, err)
			}
			if test.counts == nil && outcome.Enrichment.Counts != nil || test.counts != nil && (outcome.Enrichment.Counts == nil || *outcome.Enrichment.Counts != *test.counts) {
				t.Fatalf("counts=%+v want=%+v", outcome.Enrichment.Counts, test.counts)
			}
		})
	}
}

func TestEnrichmentMoviesKeepsEarliestAndLatestShowings(t *testing.T) {
	data := validDataset(t, schedule.ProviderUGC, Window{From: "2026-08-17"})
	latest := data.Showtimes[0]
	latest.ID = "ugc-showing-latest"
	latest.ProviderShowingID = "latest"
	latest.StartTime = latest.StartTime.Add(3 * time.Hour)
	earliest := data.Showtimes[0]
	earliest.ID = "ugc-showing-earliest"
	earliest.ProviderShowingID = "earliest"
	earliest.StartTime = earliest.StartTime.Add(-2 * time.Hour)
	data.Showtimes = []schedule.ShowtimeRecord{latest, data.Showtimes[0], earliest}
	// One cinema may not link the film to TMDB.
	data.Showtimes[1].Movie.SourceTMDBID = 42
	data.Showtimes[1].Movie.SourceDirectors, data.Showtimes[1].Movie.SourceYear = []string{"Alan Mak"}, 2002
	data.Showtimes[1].Movie.SourceAllocineID = "1000014027"
	movies := enrichmentMovies(TargetUGC, data)
	if len(movies) != 1 || movies[0].SourceTMDBID != 42 || movies[0].SourceAllocineID != "1000014027" || len(movies[0].SourceDirectors) != 1 || movies[0].SourceYear != 2002 || !movies[0].FirstShowingAt.Equal(earliest.StartTime) || !movies[0].LastShowingAt.Equal(latest.StartTime) {
		t.Fatalf("movies=%+v", movies)
	}
}

func assertRunErrorCode(t *testing.T, err error, code FailureCode) {
	t.Helper()
	var runError *RunError
	if !errors.As(err, &runError) {
		t.Fatalf("err=%v is not RunError", err)
	}
	if runError.Code != code {
		t.Fatalf("err=%v code=%q want=%q", err, runError.Code, code)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("public error leaked cause: %v", err)
	}
}

func validDataset(t *testing.T, provider schedule.Provider, window Window) schedule.Dataset {
	t.Helper()
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 8, 17, 12, 0, 0, 0, location)
	theaterID, theaterProviderID, movieID, showingID := string(provider)+"-cinema", "cinema", "movie", "showing"
	address, postal, passes := "", "", []string{}
	booking := "https://kinepolis.fr/direct-vista-redirect/showing/0/cinema/0"
	switch provider {
	case schedule.ProviderUGC:
		theaterID, theaterProviderID, movieID, showingID = "ugc-25", "25", "200", "100"
		address, postal, passes = "1 rue", "59000", []string{"UGC_ILLIMITE"}
		booking = "https://www.ugc.fr/reservationSeances.html?id=100"
	case schedule.ProviderPathe:
		theaterID, theaterProviderID, movieID, showingID = "pathe-cinema", "cinema", "movie", "V3308S1"
		address, postal = "1 rue", "59000"
		booking = "https://s.pathe.fr/fr/V3308S1/booking"
	case schedule.ProviderCGR:
		theaterID, theaterProviderID, movieID, showingID = "cgr-W8010", "W8010", "1001", "W8010-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		address, postal = "1 rue", "59000"
		booking = "https://achat.cgrcinemas.fr/lille/r/123"
	case schedule.ProviderMegarama:
		theaterID, theaterProviderID, movieID, showingID = "megarama-EMS0565", "EMS0565", "ABCDE", "emsx056500000001"
		address, postal = "1 rue", "33000"
		booking = "https://bordeaux.megarama.fr/"
	}
	return schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Provider: provider, Scope: schedule.ScopeAll, GeneratedAt: time.Now().UTC(), Timezone: schedule.Timezone, Window: schedule.Window{From: window.From, Through: window.From},
		Theaters:  []schedule.TheaterRecord{{ID: theaterID, ProviderID: theaterProviderID, Slug: theaterID, Name: "Cinéma", Address: address, City: "Lille", PostalCode: postal, AvailableDates: []string{window.From}, AcceptedPasses: passes}},
		Showtimes: []schedule.ShowtimeRecord{{ID: string(provider) + "-showing-" + showingID, ProviderShowingID: showingID, ServiceDate: window.From, TheaterID: theaterID, Movie: schedule.MovieRecord{ProviderID: movieID, Slug: string(provider) + "-film-" + movieID, Title: "Film", RuntimeMinutes: 100}, StartTime: start, EndTime: start.Add(100 * time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: "2D", BookingURL: booking}},
	}
}

type unusedMegaramaGetter struct{}

func (unusedMegaramaGetter) Config(context.Context) ([]byte, error)                  { return nil, nil }
func (unusedMegaramaGetter) SiteConfig(context.Context, string) ([]byte, error)      { return nil, nil }
func (unusedMegaramaGetter) Program(context.Context, string, string) ([]byte, error) { return nil, nil }
func (unusedMegaramaGetter) Poster(context.Context, string) ([]byte, error)          { return nil, nil }
func (unusedMegaramaGetter) RequestCount() int                                       { return 3 }

func configureMegaramaTestExecutor(t *testing.T, executor *ProductionExecutor, window Window) {
	t.Helper()
	megaramaOf(executor).newClient = func() (megarama.Getter, error) { return unusedMegaramaGetter{}, nil }
	megaramaOf(executor).sync = func(context.Context, megarama.Getter, megarama.SyncOptions) (schedule.Dataset, megarama.SyncSummary, error) {
		return validDataset(t, schedule.ProviderMegarama, window), megarama.SyncSummary{Requests: 3}, nil
	}
}

type countedCinevilleFetcher struct{ requests int }

func (countedCinevilleFetcher) Fetch(context.Context) ([]byte, error) { return nil, nil }
func (countedCinevilleFetcher) FetchCinema(context.Context, string, string) ([]byte, error) {
	return nil, nil
}
func (c countedCinevilleFetcher) RequestCount() int { return c.requests }

func cinevilleDataset(t *testing.T, window Window) schedule.Dataset {
	t.Helper()
	data := validDataset(t, schedule.ProviderUGC, window)
	data.Provider = schedule.ProviderCineville
	data.Theaters[0] = schedule.TheaterRecord{Provider: schedule.ProviderCineville, ID: "cineville-639", ProviderID: "639", Slug: "cineville-639", Name: "Katorza", City: "Quimper", PostalCode: "29000", AvailableDates: []string{window.From}, AcceptedPasses: []string{}}
	r := &data.Showtimes[0]
	r.Provider, r.ID, r.ProviderShowingID, r.TheaterID = schedule.ProviderCineville, "cineville-showing-639-1", "639-1", "cineville-639"
	r.Movie = schedule.MovieRecord{Provider: schedule.ProviderCineville, ProviderID: "-693091020261", Slug: "cineville-film--693091020261", Title: "Event"}
	r.EndTime, r.Room, r.BookingURL = r.StartTime, "1", "https://www.cineville.fr/vad/639/1/9"
	return data
}
func configureCinevilleTestExecutor(t *testing.T, executor *ProductionExecutor, window Window) {
	t.Helper()
	cinevilleOf(executor).newClient = func() (cineville.Fetcher, error) { return countedCinevilleFetcher{requests: 27}, nil }
	cinevilleOf(executor).sync = func(_ context.Context, _ cineville.Fetcher, options cineville.SyncOptions) (schedule.Dataset, cineville.SyncSummary, error) {
		if options.From != window.From || options.Now.IsZero() {
			t.Fatal("Cineville sync options")
		}
		return cinevilleDataset(t, window), cineville.SyncSummary{Requests: 25, Cinemas: 1, Movies: 1, Showtimes: 1}, nil
	}
}

func TestEnrichmentUsesIndependentPassBudget(t *testing.T) {
	var observed time.Duration
	executor := &ProductionExecutor{operationTimeout: 2 * time.Second, enrichmentTimeout: 10 * time.Minute, logger: slog.New(slog.DiscardHandler), enrich: func(ctx context.Context, _ []enrichment.Movie) (*enrichment.Summary, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("unbounded enrichment")
		}
		observed = time.Until(deadline)
		return &enrichment.Summary{Reused: 1}, nil
	}}
	outcome := executor.runEnrichment(t.Context(), TargetUGC, validDataset(t, schedule.ProviderUGC, Window{From: "2026-08-17"}))
	if observed < 9*time.Minute || observed > 10*time.Minute || outcome.Status != EnrichmentComplete {
		t.Fatal("publication budget constrained enrichment", observed, outcome)
	}
}
