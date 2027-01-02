package synccontrol

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"messeances/api/internal/arinasoft"
	"messeances/api/internal/cgr"
	"messeances/api/internal/cinedigital"
	"messeances/api/internal/cinemasites"
	"messeances/api/internal/cinemovida"
	"messeances/api/internal/cineode"
	"messeances/api/internal/cineville"
	"messeances/api/internal/cinewest"
	"messeances/api/internal/cotecine"
	"messeances/api/internal/grandecran"
	"messeances/api/internal/kinepolis"
	"messeances/api/internal/majestic"
	"messeances/api/internal/megarama"
	"messeances/api/internal/mk2"
	"messeances/api/internal/noecinemas"
	"messeances/api/internal/notrebilletterie"
	"messeances/api/internal/ocine"
	"messeances/api/internal/pathe"
	"messeances/api/internal/scare"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
	"messeances/api/internal/syncsource"
	"messeances/api/internal/ticketingcine"
	"messeances/api/internal/ugc"
	"messeances/api/internal/veo"
	"messeances/api/internal/webedia"
)

// Shared classifiers for providers built on syncproxy.RequestError.
var (
	classifyProxy        = classifyProxyRequest(syncproxy.PhaseUnknown, false)
	classifyProgramProxy = classifyProxyRequest(syncproxy.PhaseProgram, false)
	classifyProgramPages = classifyProxyRequest(syncproxy.PhaseProgram, true)
)

// providerRegistry holds the static traits of every synchronized provider.
// Run order comes from schedule.SourceProviders, not from this table.
var providerRegistry = [...]providerTraits{
	{target: TargetUGC, classify: classifyUGC, typedFetchError: isUGCRequestError},
	{target: TargetKinepolis, classify: classifyKinepolis, typedFetchError: isKinepolisRequestError},
	{target: TargetPathe, enrichUnknownRuntime: true, classify: classifyPathe},
	{target: TargetCGR, classify: classifyCGR},
	{target: TargetMegarama, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetCineville, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetMK2, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetCinewest, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetGrandEcran, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetNoeCinemas, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetVeo, enrichUnknownRuntime: true, retainLogs: true, classify: classifyVeo, logArgs: veoFetchLogArgs},
	{target: TargetMajestic, enrichUnknownRuntime: true, classify: classifyProgramProxy},
	{target: TargetCineode, budget: fetchBudgetOperation, enrichUnknownRuntime: true, classify: classifyProgramPages},
	{target: TargetCinemovida, budget: fetchBudgetCrawl, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetOcine, budget: fetchBudgetCrawl, enrichUnknownRuntime: true, classify: classifyProgramPages},
	{target: TargetTicketingcine, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetScare, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetWebedia, budget: fetchBudgetCrawl, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetCotecine, budget: fetchBudgetCrawl, enrichUnknownRuntime: true, classify: classifyProgramProxy},
	{target: TargetCinedigital, enrichUnknownRuntime: true, classify: classifyProxy},
	{target: TargetNotreBilletterie, enrichUnknownRuntime: true, classify: classifyProgramProxy},
	{target: TargetCinemaSites, enrichUnknownRuntime: true, classify: classifyProgramProxy},
	{target: TargetArinasoft, enrichUnknownRuntime: true, classify: classifyProgramProxy},
}

// sourceOutcome maps the summary counters most providers share.
func sourceOutcome(cinemas, movies, requests, showtimes int, generatedAt time.Time) SyncOutcome {
	return SyncOutcome{Cinemas: cinemas, Movies: movies, Requests: requests, Showtimes: showtimes, GeneratedAt: generatedAt}
}

func UGCConnector(newClient func() (ugc.Getter, error)) *SourceConnector[ugc.Getter, ugc.SyncOptions, ugc.SyncSummary] {
	return &SourceConnector[ugc.Getter, ugc.SyncOptions, ugc.SyncSummary]{
		target: TargetUGC, newClient: newClient, sync: ugc.Sync,
		options: func(from string, now time.Time) ugc.SyncOptions { return ugc.SyncOptions{From: from, Now: now} },
		outcome: func(s ugc.SyncSummary) SyncOutcome {
			return SyncOutcome{Cinemas: s.Cinemas, Dates: s.Dates, Requests: s.Requests, Showtimes: s.Showtimes, Skipped: s.Skipped, GeneratedAt: s.GeneratedAt}
		},
	}
}

func KinepolisConnector(newClient func() (kinepolis.Fetcher, error)) *SourceConnector[kinepolis.Fetcher, kinepolis.SyncOptions, kinepolis.SyncSummary] {
	return &SourceConnector[kinepolis.Fetcher, kinepolis.SyncOptions, kinepolis.SyncSummary]{
		target: TargetKinepolis, newClient: newClient, sync: kinepolis.Sync,
		options: func(from string, now time.Time) kinepolis.SyncOptions {
			return kinepolis.SyncOptions{From: from, Now: now}
		},
		outcome: func(s kinepolis.SyncSummary) SyncOutcome {
			return SyncOutcome{Cinemas: s.Cinemas, Showtimes: s.Showtimes, GeneratedAt: s.GeneratedAt}
		},
	}
}

func PatheConnector(newClient func() (pathe.Getter, error)) *SourceConnector[pathe.Getter, pathe.SyncOptions, pathe.SyncSummary] {
	return &SourceConnector[pathe.Getter, pathe.SyncOptions, pathe.SyncSummary]{
		target: TargetPathe, newClient: newClient, sync: pathe.Sync,
		options: func(from string, now time.Time) pathe.SyncOptions { return pathe.SyncOptions{From: from, Now: now} },
		outcome: func(s pathe.SyncSummary) SyncOutcome {
			return SyncOutcome{Cinemas: s.Cinemas, Requests: s.Requests, Showtimes: s.Showtimes, GeneratedAt: s.GeneratedAt}
		},
	}
}

func CGRConnector(newClient func() (cgr.Getter, error)) *SourceConnector[cgr.Getter, cgr.SyncOptions, cgr.SyncSummary] {
	return &SourceConnector[cgr.Getter, cgr.SyncOptions, cgr.SyncSummary]{
		target: TargetCGR, newClient: newClient, sync: cgr.Sync,
		options: func(from string, now time.Time) cgr.SyncOptions { return cgr.SyncOptions{From: from, Now: now} },
		outcome: func(s cgr.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
		report: func(e *ProductionExecutor, s cgr.SyncSummary, _ error, _ *[]string) {
			if s.UnknownVersions > 0 {
				e.logger.Info("cgr_source_summary", "unknown_versions", s.UnknownVersions)
			}
		},
	}
}

func MegaramaConnector(newClient func() (megarama.Getter, error)) *SourceConnector[megarama.Getter, megarama.SyncOptions, megarama.SyncSummary] {
	return &SourceConnector[megarama.Getter, megarama.SyncOptions, megarama.SyncSummary]{
		target: TargetMegarama, newClient: newClient, sync: megarama.Sync,
		options: func(from string, now time.Time) megarama.SyncOptions {
			return megarama.SyncOptions{From: from, Now: now}
		},
		outcome: func(s megarama.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func CinevilleConnector(newClient func() (cineville.Fetcher, error)) *SourceConnector[cineville.Fetcher, cineville.SyncOptions, cineville.SyncSummary] {
	return &SourceConnector[cineville.Fetcher, cineville.SyncOptions, cineville.SyncSummary]{
		target: TargetCineville, newClient: newClient, sync: cineville.Sync,
		options: func(from string, now time.Time) cineville.SyncOptions {
			return cineville.SyncOptions{From: from, Now: now}
		},
		outcome: func(s cineville.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func MK2Connector(newClient func() (mk2.Fetcher, error)) *SourceConnector[mk2.Fetcher, mk2.SyncOptions, mk2.SyncSummary] {
	return &SourceConnector[mk2.Fetcher, mk2.SyncOptions, mk2.SyncSummary]{
		target: TargetMK2, newClient: newClient, sync: mk2.Sync,
		options: func(from string, now time.Time) mk2.SyncOptions { return mk2.SyncOptions{From: from, Now: now} },
		outcome: func(s mk2.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func CinewestConnector(newClient func() (cinewest.Fetcher, error)) *SourceConnector[cinewest.Fetcher, cinewest.SyncOptions, cinewest.SyncSummary] {
	return &SourceConnector[cinewest.Fetcher, cinewest.SyncOptions, cinewest.SyncSummary]{
		target: TargetCinewest, newClient: newClient, sync: cinewest.Sync,
		options: func(from string, now time.Time) cinewest.SyncOptions {
			return cinewest.SyncOptions{From: from, Now: now}
		},
		outcome: func(s cinewest.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

func GrandEcranConnector(newClient func() (grandecran.Getter, error)) *SourceConnector[grandecran.Getter, grandecran.SyncOptions, grandecran.SyncSummary] {
	return &SourceConnector[grandecran.Getter, grandecran.SyncOptions, grandecran.SyncSummary]{
		target: TargetGrandEcran, newClient: newClient, sync: grandecran.Sync,
		options: func(from string, now time.Time) grandecran.SyncOptions {
			return grandecran.SyncOptions{From: from, Now: now}
		},
		outcome: func(s grandecran.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func NoeCinemasConnector(newClient func() (noecinemas.Getter, error)) *SourceConnector[noecinemas.Getter, noecinemas.SyncOptions, noecinemas.SyncSummary] {
	return &SourceConnector[noecinemas.Getter, noecinemas.SyncOptions, noecinemas.SyncSummary]{
		target: TargetNoeCinemas, newClient: newClient, sync: noecinemas.Sync,
		options: func(from string, now time.Time) noecinemas.SyncOptions {
			return noecinemas.SyncOptions{From: from, Now: now}
		},
		outcome: func(s noecinemas.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func VeoConnector(newClient func() (veo.Getter, error)) *SourceConnector[veo.Getter, veo.SyncOptions, veo.SyncSummary] {
	return &SourceConnector[veo.Getter, veo.SyncOptions, veo.SyncSummary]{
		target: TargetVeo, newClient: newClient, sync: veo.Sync,
		options: func(from string, now time.Time) veo.SyncOptions { return veo.SyncOptions{From: from, Now: now} },
		outcome: func(s veo.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
		report: reportVeo,
	}
}

func MajesticConnector(newClient func() (majestic.Getter, error)) *SourceConnector[majestic.Getter, majestic.SyncOptions, majestic.SyncSummary] {
	return &SourceConnector[majestic.Getter, majestic.SyncOptions, majestic.SyncSummary]{
		target: TargetMajestic, newClient: newClient, sync: majestic.Sync,
		options: func(from string, now time.Time) majestic.SyncOptions {
			return majestic.SyncOptions{From: from, Now: now}
		},
		outcome: func(s majestic.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func CineodeConnector(newClient func() (cineode.Getter, error)) *SourceConnector[cineode.Getter, cineode.SyncOptions, cineode.SyncSummary] {
	return &SourceConnector[cineode.Getter, cineode.SyncOptions, cineode.SyncSummary]{
		target: TargetCineode, newClient: newClient, sync: cineode.Sync,
		options: func(from string, now time.Time) cineode.SyncOptions {
			return cineode.SyncOptions{From: from, Now: now}
		},
		outcome: func(s cineode.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

func CinemovidaConnector(newClient func() (cinemovida.Getter, error)) *SourceConnector[cinemovida.Getter, cinemovida.SyncOptions, cinemovida.SyncSummary] {
	return &SourceConnector[cinemovida.Getter, cinemovida.SyncOptions, cinemovida.SyncSummary]{
		target: TargetCinemovida, newClient: newClient, sync: cinemovida.Sync,
		options: func(from string, now time.Time) cinemovida.SyncOptions {
			return cinemovida.SyncOptions{From: from, Now: now}
		},
		outcome: func(s cinemovida.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
		report: func(e *ProductionExecutor, s cinemovida.SyncSummary, _ error, _ *[]string) {
			e.logger.Info("cinemovida_source_end_summary", "attempted", s.EndsAttempted, "recovered", s.EndsRecovered, "unresolved", s.EndsUnresolved, "budget_skipped", s.EndsBudgetSkipped)
		},
	}
}

func OcineConnector(newClient func() (ocine.Getter, error)) *SourceConnector[ocine.Getter, ocine.SyncOptions, ocine.SyncSummary] {
	return &SourceConnector[ocine.Getter, ocine.SyncOptions, ocine.SyncSummary]{
		target: TargetOcine, newClient: newClient, sync: ocine.Sync,
		options: func(from string, now time.Time) ocine.SyncOptions { return ocine.SyncOptions{From: from, Now: now} },
		outcome: func(s ocine.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
		report: func(e *ProductionExecutor, s ocine.SyncSummary, _ error, _ *[]string) {
			e.logger.Info("ocine_source_summary", "checkouts", s.EndsAttempted, "ends", s.EndsRecovered, "missing_rooms", s.RoomsMissing, "checkout_transient_failures", s.CheckoutTransientFailures, "checkout_budget_skipped", s.CheckoutBudgetSkipped)
		},
	}
}

// TicketingcineConnector serves the generic TicketingCiné cinemas listed in
// sync sources; source keys are EMSdddd sites.
func TicketingcineConnector(newClient func() (ticketingcine.Getter, error), sources SourceLister) *SourceConnector[ticketingcine.Getter, ticketingcine.SyncOptions, ticketingcine.SyncSummary] {
	return &SourceConnector[ticketingcine.Getter, ticketingcine.SyncOptions, ticketingcine.SyncSummary]{
		target: TargetTicketingcine, newClient: newClient, sync: ticketingcine.Sync, sources: sources,
		options: func(from string, now time.Time) ticketingcine.SyncOptions {
			return ticketingcine.SyncOptions{From: from, Now: now}
		},
		withSources: func(o ticketingcine.SyncOptions, sources []syncsource.Source) ticketingcine.SyncOptions {
			o.Sources = make([]ticketingcine.Source, len(sources))
			for i, source := range sources {
				o.Sources[i] = ticketingcine.Source{SiteID: source.Key}
			}
			return o
		},
		outcome: func(s ticketingcine.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

// ScareConnector serves the SCARE open programme cinemas listed in
// sync_sources.
func ScareConnector(newClient func() (scare.Getter, error), sources SourceLister) *SourceConnector[scare.Getter, scare.SyncOptions, scare.SyncSummary] {
	return &SourceConnector[scare.Getter, scare.SyncOptions, scare.SyncSummary]{
		target: TargetScare, newClient: newClient, sync: scare.Sync, sources: sources,
		options: func(from string, now time.Time) scare.SyncOptions {
			return scare.SyncOptions{From: from, Now: now}
		},
		withSources: func(o scare.SyncOptions, sources []syncsource.Source) scare.SyncOptions {
			o.Sources = make([]scare.Source, len(sources))
			for i, source := range sources {
				o.Sources[i] = scare.Source{CinemaID: source.Key}
			}
			return o
		},
		outcome: func(s scare.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

// WebediaConnector serves the Webedia Movies Pro cinemas listed in
// sync_sources: the source key is the Boxoffice theater id, the website the
// site origin and params optionally the "name" replacing the site's one.
func WebediaConnector(newClient func() (webedia.Getter, error), sources SourceLister) *SourceConnector[webedia.Getter, webedia.SyncOptions, webedia.SyncSummary] {
	return &SourceConnector[webedia.Getter, webedia.SyncOptions, webedia.SyncSummary]{
		target: TargetWebedia, newClient: newClient, sync: webedia.Sync, sources: sources,
		options: func(from string, now time.Time) webedia.SyncOptions {
			return webedia.SyncOptions{From: from, Now: now}
		},
		withSources: func(o webedia.SyncOptions, sources []syncsource.Source) webedia.SyncOptions {
			o.Sources = make([]webedia.Source, len(sources))
			for i, source := range sources {
				var params struct {
					Name string `json:"name"`
				}
				// The name is optional: undecodable params keep the site's one.
				_ = json.Unmarshal(source.Params, &params)
				o.Sources[i] = webedia.Source{TheaterID: source.Key, Origin: source.Website, Name: params.Name}
			}
			return o
		},
		outcome: func(s webedia.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

// CotecineConnector serves the Cotecine (Cinegroup) cinemas listed in
// sync_sources: the source key is the Cinegroup theater id, the website the
// site base URL and params the cinema address, optionally its "name", plus
// "mode", "excluded_films" and "programme_page" for a cinema read from its
// ticketing funnel. A source whose params do not decode keeps an empty address, which the synchronizer rejects.
func CotecineConnector(newClient func() (cotecine.Getter, error), sources SourceLister, details MovieDetailLister) *SourceConnector[cotecine.Getter, cotecine.SyncOptions, cotecine.SyncSummary] {
	return &SourceConnector[cotecine.Getter, cotecine.SyncOptions, cotecine.SyncSummary]{
		target: TargetCotecine, newClient: newClient, sync: cotecine.Sync, sources: sources,
		options: func(from string, now time.Time) cotecine.SyncOptions {
			options := cotecine.SyncOptions{From: from, Now: now}
			if details != nil {
				options.StoredPosters = func(ctx context.Context) (map[string]string, error) {
					return details.MoviePosters(ctx, schedule.ProviderCotecine)
				}
				options.KnownRuntimes = func(ctx context.Context) (map[string]schedule.KnownRuntime, error) {
					return details.KnownRuntimes(ctx, schedule.ProviderCotecine)
				}
			}
			return options
		},
		withSources: func(o cotecine.SyncOptions, sources []syncsource.Source) cotecine.SyncOptions {
			o.Sources = make([]cotecine.Source, len(sources))
			for i, source := range sources {
				var params struct {
					Name          string   `json:"name"`
					Address       string   `json:"address"`
					PostalCode    string   `json:"postal_code"`
					City          string   `json:"city"`
					Mode          string   `json:"mode"`
					ExcludedFilms []string `json:"excluded_films"`
					ProgrammePage bool     `json:"programme_page"`
				}
				o.Sources[i] = cotecine.Source{TheaterID: source.Key, Website: source.Website}
				if json.Unmarshal(source.Params, &params) != nil {
					continue
				}
				o.Sources[i].Address, o.Sources[i].PostalCode, o.Sources[i].City = params.Address, params.PostalCode, params.City
				o.Sources[i].Name = params.Name
				o.Sources[i].Mode, o.Sources[i].ExcludedFilms, o.Sources[i].ProgrammePage = params.Mode, params.ExcludedFilms, params.ProgrammePage
			}
			return o
		},
		report: func(e *ProductionExecutor, s cotecine.SyncSummary, _ error, _ *[]string) {
			if s.BookingFailures > 0 || s.ProgrammePageFailures > 0 {
				e.logger.Info("cotecine_source_summary", "booking_failures", s.BookingFailures, "programme_page_failures", s.ProgrammePageFailures)
			}
		},
		outcome: func(s cotecine.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

// CinedigitalConnector serves the Ciné Digital cinemas listed in sync_sources:
// the source key is the host name of the cinema's ticketing site and params its
// name and address. A source whose params do not decode keeps empty fields,
// which the synchronizer rejects.
func CinedigitalConnector(newClient func() (cinedigital.Getter, error), sources SourceLister) *SourceConnector[cinedigital.Getter, cinedigital.SyncOptions, cinedigital.SyncSummary] {
	return &SourceConnector[cinedigital.Getter, cinedigital.SyncOptions, cinedigital.SyncSummary]{
		target: TargetCinedigital, newClient: newClient, sync: cinedigital.Sync, sources: sources,
		options: func(from string, now time.Time) cinedigital.SyncOptions {
			return cinedigital.SyncOptions{From: from, Now: now}
		},
		withSources: func(o cinedigital.SyncOptions, sources []syncsource.Source) cinedigital.SyncOptions {
			o.Sources = make([]cinedigital.Source, len(sources))
			for i, source := range sources {
				o.Sources[i] = cinedigital.Source{Cinema: source.Key}
				var params struct {
					Name       string `json:"name"`
					Address    string `json:"address"`
					PostalCode string `json:"postal_code"`
					City       string `json:"city"`
				}
				if json.Unmarshal(source.Params, &params) != nil {
					continue
				}
				o.Sources[i].Name, o.Sources[i].Address, o.Sources[i].PostalCode, o.Sources[i].City = params.Name, params.Address, params.PostalCode, params.City
			}
			return o
		},
		outcome: func(s cinedigital.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

// ArinasoftConnector serves the ArinaSoft cinemas listed in sync_sources: the
// website is the ticketing site and params hold the cinema name and address. A
// source whose params do not decode keeps empty fields, which the synchronizer
// rejects.
func ArinasoftConnector(newClient func() (arinasoft.Getter, error), sources SourceLister) *SourceConnector[arinasoft.Getter, arinasoft.SyncOptions, arinasoft.SyncSummary] {
	return &SourceConnector[arinasoft.Getter, arinasoft.SyncOptions, arinasoft.SyncSummary]{
		target: TargetArinasoft, newClient: newClient, sync: arinasoft.Sync, sources: sources,
		options: func(from string, now time.Time) arinasoft.SyncOptions {
			return arinasoft.SyncOptions{From: from, Now: now}
		},
		withSources: func(o arinasoft.SyncOptions, sources []syncsource.Source) arinasoft.SyncOptions {
			o.Sources = make([]arinasoft.Source, len(sources))
			for i, source := range sources {
				o.Sources[i] = arinasoft.Source{Cinema: source.Key, Website: source.Website}
				var params struct {
					Name       string `json:"name"`
					Address    string `json:"address"`
					PostalCode string `json:"postal_code"`
					City       string `json:"city"`
				}
				if json.Unmarshal(source.Params, &params) != nil {
					continue
				}
				o.Sources[i] = arinasoft.Source{Cinema: source.Key, Website: source.Website, Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City}
			}
			return o
		},
		outcome: func(s arinasoft.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

// CinemaSitesConnector serves the cinemas read on their own website, listed in
// sync_sources: the source key selects the reader of the site and params hold
// the cinema name and address. A source whose params do not decode keeps empty
// fields, which the synchronizer rejects.
func CinemaSitesConnector(newClient func() (cinemasites.Getter, error), sources SourceLister) *SourceConnector[cinemasites.Getter, cinemasites.SyncOptions, cinemasites.SyncSummary] {
	return &SourceConnector[cinemasites.Getter, cinemasites.SyncOptions, cinemasites.SyncSummary]{
		target: TargetCinemaSites, newClient: newClient, sync: cinemasites.Sync, sources: sources,
		options: func(from string, now time.Time) cinemasites.SyncOptions {
			return cinemasites.SyncOptions{From: from, Now: now}
		},
		withSources: func(o cinemasites.SyncOptions, sources []syncsource.Source) cinemasites.SyncOptions {
			o.Sources = make([]cinemasites.Source, len(sources))
			for i, source := range sources {
				o.Sources[i] = cinemasites.Source{Cinema: source.Key}
				var params struct {
					Name       string `json:"name"`
					Address    string `json:"address"`
					PostalCode string `json:"postal_code"`
					City       string `json:"city"`
				}
				if json.Unmarshal(source.Params, &params) != nil {
					continue
				}
				o.Sources[i] = cinemasites.Source{Cinema: source.Key, Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City}
			}
			return o
		},
		report: func(e *ProductionExecutor, s cinemasites.SyncSummary, _ error, _ *[]string) {
			if s.FilmPageFailures > 0 {
				e.logger.Info("cinemasites_source_summary", "film_page_failures", s.FilmPageFailures)
			}
		},
		outcome: func(s cinemasites.SyncSummary) SyncOutcome {
			return sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
		},
	}
}

// NotreBilletterieConnector serves the Notre-Billetterie cinemas listed in
// sync_sources: the source key is the host name of the venue's ticketing site
// and params its calendar, name and address. A source whose params do not decode
// keeps empty fields, which the synchronizer rejects.
func NotreBilletterieConnector(newClient func() (notrebilletterie.Getter, error), sources SourceLister) *SourceConnector[notrebilletterie.Getter, notrebilletterie.SyncOptions, notrebilletterie.SyncSummary] {
	return &SourceConnector[notrebilletterie.Getter, notrebilletterie.SyncOptions, notrebilletterie.SyncSummary]{
		target: TargetNotreBilletterie, newClient: newClient, sync: notrebilletterie.Sync, sources: sources,
		options: func(from string, now time.Time) notrebilletterie.SyncOptions {
			return notrebilletterie.SyncOptions{From: from, Now: now}
		},
		withSources: func(o notrebilletterie.SyncOptions, sources []syncsource.Source) notrebilletterie.SyncOptions {
			o.Sources = make([]notrebilletterie.Source, len(sources))
			for i, source := range sources {
				o.Sources[i] = notrebilletterie.Source{Cinema: source.Key}
				var params struct {
					Name       string `json:"name"`
					Address    string `json:"address"`
					PostalCode string `json:"postal_code"`
					City       string `json:"city"`
					Calendar   string `json:"calendar"`
					Hall       string `json:"hall"`
					FilmPages  string `json:"film_pages"`
				}
				if json.Unmarshal(source.Params, &params) != nil {
					continue
				}
				o.Sources[i] = notrebilletterie.Source{
					Cinema: source.Key, Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City,
					Calendar: params.Calendar, Hall: params.Hall, FilmPages: params.FilmPages,
				}
			}
			return o
		},
		report: func(e *ProductionExecutor, s notrebilletterie.SyncSummary, _ error, _ *[]string) {
			if s.Closed > 0 || s.FilmPageFailures > 0 {
				e.logger.Info("notrebilletterie_source_summary", "closed_calendars", s.Closed, "film_page_failures", s.FilmPageFailures)
			}
		},
		outcome: func(s notrebilletterie.SyncSummary) SyncOutcome {
			outcome := sourceOutcome(s.Cinemas, s.Movies, s.Requests, s.Showtimes, s.GeneratedAt)
			outcome.Skipped = s.Skipped
			return outcome
		},
	}
}

func reportVeo(e *ProductionExecutor, summary veo.SyncSummary, err error, lines *[]string) {
	if err == nil {
		for _, entry := range []struct {
			count    int
			category logCategory
		}{
			{summary.CheckoutTransientFailures, categoryTransport},
			{summary.CheckoutBudgetSkipped, categoryCanceled},
			{summary.CheckoutStartMismatches, categoryRedirect},
		} {
			if entry.count > 0 {
				line, ok := serializeLogRecord(logRecord{Timestamp: e.now().UTC(), Provider: TargetVeo, Event: eventCheckoutEnrichmentIncomplete, Stage: StageProviderFetch, Operation: operationShowings, Category: entry.category, Progress: logProgress{Skipped: &entry.count}})
				if ok {
					*lines = append(*lines, line)
				}
			}
		}
	}
	if args := veoCheckoutRetryLogArgs(summary); len(args) != 0 {
		e.logger.Info("veo_checkout_retry_summary", args...)
	}
}

// isUGCRequestError keeps a typed UGC failure in its own category: an HTTP
// client timeout wraps context.DeadlineExceeded but is not a cancellation.
func isUGCRequestError(err error) bool {
	var requestErr *ugc.RequestError
	return errors.As(err, &requestErr)
}

func isKinepolisRequestError(err error) bool {
	var requestErr *kinepolis.RequestError
	return errors.As(err, &requestErr)
}

func classifyUGC(err error, details *logFailure) {
	var requestErr *ugc.RequestError
	if errors.As(err, &requestErr) {
		details.Operation = safeUGCOperation(requestErr.Operation)
		details.Category = safeUGCCategory(requestErr.Category)
		if details.Operation == operationShowings && details.Category == categoryInvalidPayload {
			details.ParseReason = safeUGCParseReason(requestErr.ParseReason)
		}
		details.HTTPStatus = requestErr.StatusCode
		details.Attempt = requestErr.Attempt
		details.AttemptLimit = requestErr.AttemptLimit
	}
}

func classifyKinepolis(err error, details *logFailure) {
	var requestErr *kinepolis.RequestError
	if errors.As(err, &requestErr) {
		details.Operation = safeKinepolisOperation(requestErr.Operation)
		details.Category = safeKinepolisCategory(requestErr.Category)
		details.HTTPStatus = requestErr.StatusCode
	}
}

func classifyPathe(err error, details *logFailure) {
	var requestErr *pathe.RequestError
	if errors.As(err, &requestErr) {
		details.Operation = safePatheRequestOperation(requestErr.Operation)
		details.Category = safePatheFetchCategory(requestErr.Category)
		details.HTTPStatus = requestErr.StatusCode
	}
}

func classifyCGR(err error, details *logFailure) {
	var requestErr *cgr.RequestError
	if errors.As(err, &requestErr) {
		details.Operation = safeCGROperation(requestErr.Operation)
		details.Category = safeCGRCategory(requestErr.Category)
		details.HTTPStatus = requestErr.StatusCode
	}
}

// classifyProxyRequest classifies the shared syncproxy.RequestError by its
// operation phase. defaultPhase applies when the error names no phase;
// payloadOnParse reports every other failure (parser rejections) as an
// invalid payload of that phase.
func classifyProxyRequest(defaultPhase syncproxy.Phase, payloadOnParse bool) func(error, *logFailure) {
	return func(err error, details *logFailure) {
		if payloadOnParse {
			details.Operation = phaseOperation(defaultPhase)
		}
		var requestErr *syncproxy.RequestError
		if errors.As(err, &requestErr) {
			phase := requestErr.Operation.Phase
			if phase == syncproxy.PhaseUnknown {
				phase = defaultPhase
			}
			if operation := phaseOperation(phase); operation != operationUnknown {
				details.Operation = operation
			}
			details.Category = safeMegaramaCategory(requestErr.Kind)
			details.HTTPStatus = requestErr.StatusCode
		} else if payloadOnParse {
			details.Category = categoryInvalidPayload
		}
	}
}

func phaseOperation(phase syncproxy.Phase) logOperation {
	switch phase {
	case syncproxy.PhaseCinemas:
		return operationCinemas
	case syncproxy.PhaseProgram:
		return operationProgram
	case syncproxy.PhaseMovies:
		return operationMovies
	case syncproxy.PhaseShowings:
		return operationShowings
	default:
		return operationUnknown
	}
}

func classifyVeo(err error, details *logFailure) {
	var requestErr *veo.RequestError
	var payloadErr *veo.PayloadError
	var op veo.Operation
	if errors.As(err, &requestErr) {
		op = requestErr.Operation
		details.Category = safeMegaramaCategory(requestErr.Kind)
		details.HTTPStatus = requestErr.StatusCode
	} else if errors.As(err, &payloadErr) {
		op, details.Category = payloadErr.Operation(), categoryInvalidPayload
	} else {
		var rejected *veo.CheckoutParseError
		if errors.As(err, &rejected) {
			details.Operation, details.Category = operationShowings, categoryInvalidPayload
		}
	}
	switch op {
	case veo.OperationCinemas:
		details.Operation = operationCinemas
	case veo.OperationProgram, veo.OperationCastelia:
		details.Operation = operationProgram
	case veo.OperationMovies:
		details.Operation = operationMovies
	case veo.OperationSchedule, veo.OperationCheckout:
		details.Operation = operationShowings
	}
}

// veoFetchLogArgs adds the whitelisted Veo checkout facts to a fetch failure.
func veoFetchLogArgs(err error, details logFailure) []any {
	var args []any
	if details.Category == categoryRedirect {
		var rejected *veo.RequestError
		if errors.As(err, &rejected) && rejected.Operation == veo.OperationCheckout && rejected.Kind == syncproxy.FailureRedirect {
			if facts, ok := rejected.RedirectFacts(); ok {
				args = append(args, safeVeoRedirectLogArgs(facts)...)
			}
		}
	}
	if details.Category == categoryInvalidPayload {
		var rejected *veo.CheckoutParseError
		if errors.As(err, &rejected) {
			// Revalidate at the logging boundary, including errors constructed by
			// callers. No provider strings or error/cause rendering is permitted.
			switch rejected.Reason {
			case veo.RejectRoom, veo.RejectBookingForm, veo.RejectClock, veo.RejectEndResolution:
				args = append(args, "veo_checkout_reason", string(rejected.Reason))
				if rejected.Reason == veo.RejectBookingForm {
					if subreason := safeVeoFormSubreason(rejected.FormSubreason()); subreason != "" {
						args = append(args, "veo_form_subreason", subreason)
					}
				}
				if schedule.ValidVeoIdentity("theater", rejected.CinemaID) && schedule.ValidVeoIdentity("showing", rejected.ShowingID) && strings.HasPrefix(rejected.ShowingID, rejected.CinemaID+"-") {
					args = append(args, "veo_cinema_id", rejected.CinemaID, "veo_showing_id", rejected.ShowingID)
					if rejected.Reason == veo.RejectBookingForm && rejected.FormSubreason() == "action_mismatch" {
						if names := safeVeoActionDifferences(rejected.ActionDifferences()); names != "" {
							args = append(args, "veo_action_difference_bits", rejected.ActionDifferences(), "veo_action_differences", names)
						}
						if facts, ok := rejected.ActionPathFacts(); ok {
							args = append(args, safeVeoActionPathLogArgs(facts)...)
						}
					}
					index, count := rejected.ClientPoolPosition()
					if validVeoClientPoolPosition(index, count) {
						args = append(args, "veo_client_pool_position", index, "veo_client_pool_size", count)
					}
				}
			}
		}
	}
	return args
}
