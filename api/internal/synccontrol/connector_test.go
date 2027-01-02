package synccontrol

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"
	"time"

	"messeances/api/internal/arinasoft"
	"messeances/api/internal/cinedigital"
	"messeances/api/internal/cinemasites"
	"messeances/api/internal/cotecine"
	"messeances/api/internal/majestic"
	"messeances/api/internal/notrebilletterie"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
	"messeances/api/internal/syncsource"
	"messeances/api/internal/ticketingcine"
	"messeances/api/internal/veo"
	"messeances/api/internal/webedia"
)

func TestProviderRegistryCoversEverySourceProviderOnce(t *testing.T) {
	seen := map[Target]bool{}
	for _, traits := range providerRegistry {
		if seen[traits.target] {
			t.Fatalf("duplicate traits for %s", traits.target)
		}
		seen[traits.target] = true
		if !isProviderTarget(traits.target) {
			t.Fatalf("traits for unknown provider %s", traits.target)
		}
		if traits.classify == nil {
			t.Fatalf("missing failure classification for %s", traits.target)
		}
	}
	for _, provider := range schedule.SourceProviders() {
		if !seen[Target(provider)] {
			t.Fatalf("missing traits for %s", provider)
		}
	}
}

func TestProviderTargetsFollowCanonicalOrder(t *testing.T) {
	want := []Target{TargetUGC, TargetKinepolis, TargetPathe, TargetCGR, TargetMegarama, TargetCineville, TargetMK2, TargetCinewest, TargetGrandEcran, TargetNoeCinemas, TargetVeo, TargetMajestic, TargetCineode, TargetCinemovida, TargetOcine, TargetTicketingcine, TargetScare, TargetWebedia, TargetCotecine, TargetCinedigital, TargetNotreBilletterie, TargetCinemaSites, TargetArinasoft}
	if got := ProviderTargets(); !slices.Equal(got, want) {
		t.Fatalf("targets=%v", got)
	}
	if !slices.Equal(runTargets(TargetAll), want) || !slices.Equal(runTargets(TargetMK2), []Target{TargetMK2}) {
		t.Fatal("run targets")
	}
	if !ValidTarget(TargetAll) || !ValidTarget(TargetOcine) || ValidTarget("combined") || ValidTarget("") {
		t.Fatal("target validity")
	}
}

func TestProviderTraitsPreserveRunPolicies(t *testing.T) {
	unknownRuntime := []Target{TargetPathe, TargetMegarama, TargetCineville, TargetMK2, TargetCinewest, TargetGrandEcran, TargetNoeCinemas, TargetVeo, TargetMajestic, TargetCineode, TargetCinemovida, TargetOcine, TargetTicketingcine, TargetScare, TargetWebedia, TargetCotecine, TargetCinedigital, TargetNotreBilletterie, TargetCinemaSites, TargetArinasoft}
	budgets := map[Target]fetchBudget{TargetCineode: fetchBudgetOperation, TargetCinemovida: fetchBudgetCrawl, TargetOcine: fetchBudgetCrawl, TargetWebedia: fetchBudgetCrawl, TargetCotecine: fetchBudgetCrawl}
	for _, target := range ProviderTargets() {
		traits, ok := traitsFor(target)
		if !ok {
			t.Fatalf("missing traits for %s", target)
		}
		if traits.enrichUnknownRuntime != slices.Contains(unknownRuntime, target) {
			t.Fatalf("%s unknown-runtime enrichment=%t", target, traits.enrichUnknownRuntime)
		}
		want, ok := budgets[target]
		if !ok {
			want = fetchBudgetCaller
		}
		if traits.budget != want {
			t.Fatalf("%s budget=%d", target, traits.budget)
		}
		if traits.retainLogs != (target == TargetVeo) || (traits.logArgs != nil) != (target == TargetVeo) {
			t.Fatalf("%s log policy", target)
		}
		if (traits.typedFetchError != nil) != (target == TargetKinepolis || target == TargetUGC) {
			t.Fatalf("%s typed fetch error policy", target)
		}
	}
}

func TestNewProductionExecutorValidatesConnectors(t *testing.T) {
	base := ProductionExecutorOptions{Writer: writerFunc(nil), Now: time.Now, Logger: slog.New(slog.DiscardHandler), OperationTimeout: time.Second}
	newMajestic := func() (majestic.Getter, error) { return unusedMajesticGetter{}, nil }
	for name, connectors := range map[string][]Connector{
		"empty":     nil,
		"nil":       {nil},
		"duplicate": {MajesticConnector(newMajestic), MajesticConnector(newMajestic)},
		"unknown":   {&SourceConnector[majestic.Getter, majestic.SyncOptions, majestic.SyncSummary]{target: "combined"}},
	} {
		options := base
		options.Connectors = connectors
		if _, err := NewProductionExecutor(options); err == nil {
			t.Fatalf("%s connectors accepted", name)
		}
	}
	options := base
	options.Connectors = []Connector{MajesticConnector(newMajestic)}
	executor, err := NewProductionExecutor(options)
	if err != nil || len(executor.connectors) != 1 {
		t.Fatalf("executor=%v err=%v", executor, err)
	}
	if _, err := MajesticConnector(nil).NewClient(); err == nil {
		t.Fatal("missing factory produced a client")
	}
}

func TestProductionExecutorMissingConnectorFailsClientCreation(t *testing.T) {
	executor := &ProductionExecutor{now: time.Now, logger: slog.New(slog.DiscardHandler), operationTimeout: time.Second, writer: writerFunc(nil)}
	_, err := executor.Run(t.Context(), TargetMajestic, Window{From: "2026-08-17"})
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Stage != StageClientCreation || runErr.Code != FailureInternal {
		t.Fatalf("err=%v", err)
	}
	_, err = executor.Run(t.Context(), "combined", Window{From: "2026-08-17"})
	if !errors.As(err, &runErr) || runErr.Stage != StageOrchestration {
		t.Fatalf("invalid target err=%v", err)
	}
}

func TestClassifyProxyRequestMapsPhases(t *testing.T) {
	for _, test := range []struct {
		name         string
		classify     func(error, *logFailure)
		err          error
		wantOp       logOperation
		wantCategory logCategory
		wantStatus   int
	}{
		{"cinemas", classifyProxy, &syncproxy.RequestError{Operation: syncproxy.Operation{Phase: syncproxy.PhaseCinemas}, Kind: syncproxy.FailureChallenge, StatusCode: 403}, operationCinemas, categoryChallenge, 403},
		{"movies", classifyProxy, &syncproxy.RequestError{Operation: syncproxy.Operation{Phase: syncproxy.PhaseMovies}, Kind: syncproxy.FailureTransport}, operationMovies, categoryTransport, 0},
		{"showings", classifyProxy, &syncproxy.RequestError{Operation: syncproxy.Operation{Phase: syncproxy.PhaseShowings}, Kind: syncproxy.FailureServer, StatusCode: 503}, operationShowings, categoryHTTPStatus, 503},
		{"unnamed phase stays unknown", classifyProxy, &syncproxy.RequestError{Kind: syncproxy.FailureRedirect}, operationUnknown, categoryRedirect, 0},
		{"parse failure stays unknown", classifyProxy, errors.New("parse"), operationUnknown, categoryUnknown, 0},
		{"default program phase", classifyProgramProxy, &syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404}, operationProgram, categoryHTTPStatus, 404},
		{"program proxy parse failure", classifyProgramProxy, errors.New("parse"), operationUnknown, categoryUnknown, 0},
		{"program pages parse failure", classifyProgramPages, errors.New("parse"), operationProgram, categoryInvalidPayload, 0},
		{"program pages request", classifyProgramPages, &syncproxy.RequestError{Kind: syncproxy.FailureChallenge}, operationProgram, categoryChallenge, 0},
		{"veo errors are not shared errors", classifyProxy, &veo.RequestError{Operation: veo.OperationCheckout, Kind: syncproxy.FailureChallenge}, operationUnknown, categoryUnknown, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			details := logFailure{Operation: operationUnknown, Category: categoryUnknown}
			test.classify(test.err, &details)
			if details.Operation != test.wantOp || details.Category != test.wantCategory || details.HTTPStatus != test.wantStatus {
				t.Fatalf("details=%+v", details)
			}
		})
	}
}

func sourceTestExecutor(t *testing.T, sources SourceLister) (*ProductionExecutor, *int) {
	t.Helper()
	clients := 0
	executor := &ProductionExecutor{now: time.Now, logger: slog.New(slog.DiscardHandler), operationTimeout: time.Second, writer: writerFunc(func(context.Context, []schedule.Dataset) (int64, error) {
		t.Fatal("source-less provider published")
		return 0, nil
	})}
	connector := ticketingcineOf(executor)
	connector.sources = sources
	connector.newClient = func() (ticketingcine.Getter, error) {
		clients++
		return nil, errors.New("synthetic client")
	}
	return executor, &clients
}

func TestSourceConnectorSkipsProvidersWithoutEnabledSources(t *testing.T) {
	window := Window{From: "2026-08-17"}
	executor, clients := sourceTestExecutor(t, staticSources{})
	if _, err := executor.Run(t.Context(), TargetTicketingcine, window); !errors.Is(err, ErrNoSources) || *clients != 0 {
		t.Fatalf("err=%v clients=%d", err, *clients)
	}
	manager, err := newTestManager(t.Context(), time.Now, executor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	if _, err := manager.Start(TargetTicketingcine); err != nil {
		t.Fatal(err)
	}
	status := waitForTerminal(t, manager)
	if status.State != StateSucceeded || status.Providers[string(TargetTicketingcine)].State != ProviderSkipped || status.Providers[string(TargetTicketingcine)].Outcome != nil {
		t.Fatalf("status=%+v", status)
	}
}

func TestSourceConnectorReportsSourceLoadFailures(t *testing.T) {
	executor, clients := sourceTestExecutor(t, staticSources{err: errors.New("database-secret")})
	_, err := executor.Run(t.Context(), TargetTicketingcine, Window{From: "2026-08-17"})
	var runErr *RunError
	if !errors.As(err, &runErr) || runErr.Stage != StageClientCreation || runErr.Code != FailureClientCreation || *clients != 0 {
		t.Fatalf("err=%v clients=%d", err, *clients)
	}
	executor, _ = sourceTestExecutor(t, nil)
	if _, err := executor.Run(t.Context(), TargetTicketingcine, Window{From: "2026-08-17"}); !errors.As(err, &runErr) || runErr.Code != FailureInternal {
		t.Fatalf("missing source lister err=%v", err)
	}
}

func TestSourceConnectorPassesEnabledSourcesToSync(t *testing.T) {
	executor, _ := sourceTestExecutor(t, staticSources{sources: []syncsource.Source{{Key: "EMS1234"}, {Key: "EMS0042"}}})
	connector := ticketingcineOf(executor)
	connector.newClient = func() (ticketingcine.Getter, error) { return nil, nil }
	var got []ticketingcine.Source
	connector.sync = func(_ context.Context, _ ticketingcine.Getter, options ticketingcine.SyncOptions) (schedule.Dataset, ticketingcine.SyncSummary, error) {
		got = options.Sources
		return schedule.Dataset{}, ticketingcine.SyncSummary{}, errors.New("stop after options")
	}
	if _, err := executor.Run(t.Context(), TargetTicketingcine, Window{From: "2026-08-17"}); err == nil {
		t.Fatal("expected synthetic sync failure")
	}
	if len(got) != 2 || got[0].SiteID != "EMS1234" || got[1].SiteID != "EMS0042" {
		t.Fatalf("sources=%+v", got)
	}
}

func TestWebediaConnectorDecodesSources(t *testing.T) {
	connector := WebediaConnector(nil, nil)
	options := connector.withSources(connector.options("2027-01-02", time.Now()), []syncsource.Source{
		{Key: "P0027", Website: "https://a.example/", Params: json.RawMessage(`{"name":"Le Star"}`)},
		{Key: "W5740", Website: "https://b.example/", Params: json.RawMessage(`{}`)},
	})
	want := []webedia.Source{{TheaterID: "P0027", Origin: "https://a.example/", Name: "Le Star"}, {TheaterID: "W5740", Origin: "https://b.example/"}}
	if !reflect.DeepEqual(options.Sources, want) {
		t.Fatalf("sources=%+v", options.Sources)
	}
}

func TestCotecineConnectorDecodesSources(t *testing.T) {
	connector := CotecineConnector(nil, nil, detailFixture{"1": "https://static.cotecine.fr/a.jpg"})
	options := connector.withSources(connector.options("2026-12-22", time.Now()), []syncsource.Source{
		{Key: "577", Website: "https://a.example/", Params: json.RawMessage(`{"address":"1 rue A","postal_code":"75002","city":"Paris","mode":"ticketing","excluded_films":["1","2"],"programme_page":true}`)},
		{Key: "4630", Website: "https://b.example/", Params: json.RawMessage(`{"name":"Cinéma B","address":"1 rue B","postal_code":"75008","city":"Paris"}`)},
		{Key: "9", Website: "https://c.example/", Params: json.RawMessage(`{"address":"1 rue C","city":3}`)},
	})
	want := []cotecine.Source{
		{TheaterID: "577", Website: "https://a.example/", Address: "1 rue A", PostalCode: "75002", City: "Paris", Mode: cotecine.ModeTicketing, ExcludedFilms: []string{"1", "2"}, ProgrammePage: true},
		{TheaterID: "4630", Website: "https://b.example/", Name: "Cinéma B", Address: "1 rue B", PostalCode: "75008", City: "Paris"},
		{TheaterID: "9", Website: "https://c.example/"},
	}
	if !reflect.DeepEqual(options.Sources, want) {
		t.Fatalf("sources=%+v", options.Sources)
	}
	if posters, err := options.StoredPosters(t.Context()); err != nil || posters["1"] == "" {
		t.Fatalf("posters=%v err=%v", posters, err)
	}
	if runtimes, err := options.KnownRuntimes(t.Context()); err != nil || runtimes["1"].Source != 107 {
		t.Fatalf("runtimes=%v err=%v", runtimes, err)
	}
}

type detailFixture map[string]string

func (f detailFixture) MoviePosters(_ context.Context, provider schedule.Provider) (map[string]string, error) {
	if provider != schedule.ProviderCotecine {
		return nil, errors.New("unexpected provider")
	}
	return f, nil
}

func (f detailFixture) KnownRuntimes(_ context.Context, provider schedule.Provider) (map[string]schedule.KnownRuntime, error) {
	if provider != schedule.ProviderCotecine {
		return nil, errors.New("unexpected provider")
	}
	return map[string]schedule.KnownRuntime{"1": {Source: 107}}, nil
}

func TestCinedigitalConnectorDecodesSources(t *testing.T) {
	connector := CinedigitalConnector(nil, nil)
	options := connector.withSources(connector.options("2026-12-22", time.Now()), []syncsource.Source{
		{Key: "parisleciney", Params: json.RawMessage(`{"name":"Le CiNey","address":"126 boulevard Ney","postal_code":"75018","city":"Paris"}`)},
		{Key: "autrecinema", Params: json.RawMessage(`{"name":"Autre","city":3}`)},
	})
	want := []cinedigital.Source{{Cinema: "parisleciney", Name: "Le CiNey", Address: "126 boulevard Ney", PostalCode: "75018", City: "Paris"}, {Cinema: "autrecinema"}}
	if !reflect.DeepEqual(options.Sources, want) {
		t.Fatalf("sources=%+v", options.Sources)
	}
	if outcome := connector.outcome(cinedigital.SyncSummary{Cinemas: 1, Skipped: 2}); outcome.Cinemas != 1 || outcome.Skipped != 2 {
		t.Fatalf("outcome=%+v", outcome)
	}
}

func TestNotreBilletterieConnectorDecodesSources(t *testing.T) {
	connector := NotreBilletterieConnector(nil, nil)
	options := connector.withSources(connector.options("2026-12-23", time.Now()), []syncsource.Source{
		{Key: "larose", Params: json.RawMessage(`{"name":"Le Méliès","address":"11 rue Traversière","postal_code":"59650","city":"Villeneuve-d'Ascq","calendar":"CINE{season}","film_pages":"larose"}`)},
		{Key: "merysuroise", Params: json.RawMessage(`{"calendar":"CINE","hall":"LUCIN"}`)},
		{Key: "autre", Params: json.RawMessage(`{"name":"Autre","calendar":3}`)},
	})
	want := []notrebilletterie.Source{
		{Cinema: "larose", Name: "Le Méliès", Address: "11 rue Traversière", PostalCode: "59650", City: "Villeneuve-d'Ascq", Calendar: "CINE{season}", FilmPages: notrebilletterie.FilmPagesLaRose},
		{Cinema: "merysuroise", Calendar: "CINE", Hall: "LUCIN"},
		{Cinema: "autre"},
	}
	if !reflect.DeepEqual(options.Sources, want) {
		t.Fatalf("sources=%+v", options.Sources)
	}
	if outcome := connector.outcome(notrebilletterie.SyncSummary{Cinemas: 1, Skipped: 2}); outcome.Cinemas != 1 || outcome.Skipped != 2 {
		t.Fatalf("outcome=%+v", outcome)
	}
}

func TestCinemaSitesConnectorDecodesSources(t *testing.T) {
	connector := CinemaSitesConnector(nil, nil)
	options := connector.withSources(connector.options("2026-12-23", time.Now()), []syncsource.Source{
		{Key: "cosmograph", Params: json.RawMessage(`{"name":"American Cosmograph","address":"24 rue Montardy","postal_code":"31000","city":"Toulouse"}`)},
		{Key: "autre", Params: json.RawMessage(`{"name":3}`)},
	})
	want := []cinemasites.Source{
		{Cinema: "cosmograph", Name: "American Cosmograph", Address: "24 rue Montardy", PostalCode: "31000", City: "Toulouse"},
		{Cinema: "autre"},
	}
	if !reflect.DeepEqual(options.Sources, want) {
		t.Fatalf("sources=%+v", options.Sources)
	}
	if outcome := connector.outcome(cinemasites.SyncSummary{Cinemas: 2, Showtimes: 3}); outcome.Cinemas != 2 || outcome.Showtimes != 3 {
		t.Fatalf("outcome=%+v", outcome)
	}
}

func TestArinasoftConnectorDecodesSources(t *testing.T) {
	connector := ArinasoftConnector(nil, nil)
	options := connector.withSources(connector.options("2026-12-23", time.Now()), []syncsource.Source{
		{Key: "sezart", Website: "https://le-sezart.webticket.fr/", Params: json.RawMessage(`{"name":"Le Sez'Art","address":"Rue des Lys","postal_code":"51120","city":"Sézanne"}`)},
		{Key: "autre", Website: "https://autre.webticket.fr/", Params: json.RawMessage(`{"name":3}`)},
	})
	want := []arinasoft.Source{
		{Cinema: "sezart", Website: "https://le-sezart.webticket.fr/", Name: "Le Sez'Art", Address: "Rue des Lys", PostalCode: "51120", City: "Sézanne"},
		{Cinema: "autre", Website: "https://autre.webticket.fr/"},
	}
	if !reflect.DeepEqual(options.Sources, want) {
		t.Fatalf("sources=%+v", options.Sources)
	}
	if outcome := connector.outcome(arinasoft.SyncSummary{Cinemas: 1, Skipped: 2}); outcome.Cinemas != 1 || outcome.Skipped != 2 {
		t.Fatalf("outcome=%+v", outcome)
	}
}
