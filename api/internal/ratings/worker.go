package ratings

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

const (
	pollInterval  = 5 * time.Minute
	leasePeriod   = 15 * time.Minute
	runTimeout    = 4 * time.Hour // A first pass takes over an hour on page sites.
	failurePeriod = 6 * time.Hour
	blockedPeriod = day

	missingRefresh = 7 * day        // Not found, or the wrong film.
	failedRefresh  = 20 * time.Hour // No usable answer.

	saveSize   = 100
	savePeriod = time.Minute

	runHistory = 60 * day

	// A run stops when it would withdraw the ratings of this many films and of
	// one in lossShare of those it read again: the site has probably changed.
	lossMinimum = 5
	lossShare   = 5
)

var errMassLoss = errors.New("too many ratings would disappear")

// Outcome is how a run ended, as stored in rating_runs.
type Outcome string

const (
	Succeeded        Outcome = "succeeded"
	Blocked          Outcome = "blocked"
	MassLoss         Outcome = "mass_loss"
	RepeatedFailures Outcome = "repeated_failures"
	TimedOut         Outcome = "timeout"
	RunFailed        Outcome = "failed"
)

func outcomeOf(err error) Outcome {
	switch {
	case err == nil:
		return Succeeded
	case errors.Is(err, ErrBlocked):
		return Blocked
	case errors.Is(err, errMassLoss):
		return MassLoss
	case errors.Is(err, errRepeatedFailures):
		return RepeatedFailures
	case errors.Is(err, context.DeadlineExceeded):
		return TimedOut
	}
	return RunFailed
}

// Run reads each source on its own schedule until ctx ends.
func Run(ctx context.Context, store *Store, sources []Source, logger *slog.Logger) {
	var running sync.WaitGroup
	for _, source := range sources {
		running.Go(func() {
			tick := time.NewTicker(pollInterval)
			defer tick.Stop()
			for {
				runOnce(ctx, store, source, logger, time.Now)
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
				}
			}
		})
	}
	running.Wait()
}

func runOnce(ctx context.Context, store *Store, source Source, logger *slog.Logger, now func() time.Time) {
	logger = logger.With("component", "ratings", "source", source.Key)
	id, err := store.claim(ctx, source.Key, now().UTC())
	if err != nil || id == 0 {
		if err != nil && ctx.Err() == nil {
			logger.Warn("ratings_sync_failed", "error", err.Error())
		}
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	run := &run{id: id, store: store, source: source, logger: logger, now: now, known: map[int64]Film{}, saved: now()}
	err = run.extract(runCtx)
	if ctx.Err() != nil {
		return // The lease ends soon and a later start resumes.
	}
	counts := []any{"films", len(run.known), "rated", run.counts[Rated], "unrated", run.counts[Unrated], "not_found", run.counts[NotFound], "mismatch", run.counts[Mismatch], "failed", run.counts[Failed]}
	next, outcome := source.Every, outcomeOf(err)
	if err == nil {
		logger.Info("ratings_sync_succeeded", counts...)
	} else {
		next = failurePeriod
		if outcome == Blocked {
			next = blockedPeriod
		}
		logger.Warn("ratings_sync_failed", append(counts, "error", err.Error(), "retry_in", next.String())...)
	}
	if err := store.finish(ctx, source.Key, id, now().UTC(), now().UTC().Add(next), outcome, len(run.known), run.counts); err != nil && ctx.Err() == nil {
		logger.Warn("ratings_sync_failed", "error", err.Error())
	}
}

// run is one pass over the due films of a source.
type run struct {
	id     int64
	store  *Store
	source Source
	logger *slog.Logger
	now    func() time.Time

	known   map[int64]Film
	counts  statusCounts
	pending []filmCheck
	saved   time.Time
	// Among the films that had a rating, those read again and those without one now.
	reread, lost int
}

type statusCounts map[Status]int

func (r *run) extract(ctx context.Context) error {
	r.counts = statusCounts{}
	films, err := r.store.films(ctx, r.source.Key, r.now().UTC(), r.source.Refresh == nil)
	if err != nil {
		return err
	}
	if films, err = r.identify(ctx, films); err != nil || len(films) == 0 {
		return err
	}
	for _, film := range films {
		r.known[film.TMDBID] = film
	}
	if err := r.store.progress(ctx, r.id, len(r.known), r.counts); err != nil {
		return err
	}
	extractErr := r.source.Extract(ctx, films, func(result Result) error { return r.add(ctx, result) })
	if errors.Is(extractErr, errMassLoss) {
		return extractErr // The pending checks are the suspect ones.
	}
	// What was read before a refusal or a failure is still good.
	return errors.Join(extractErr, r.save(ctx))
}

// identify keeps the films that have an identifier on the site. One source of
// identifiers may fail: its films wait for the next run.
func (r *run) identify(ctx context.Context, films []Film) ([]Film, error) {
	if len(films) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(films))
	for i, film := range films {
		ids[i] = film.TMDBID
	}
	links, failures := map[int64][]string{}, []error{}
	for _, read := range r.source.Links {
		found, err := read(ctx, ids)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		for id, siteIDs := range found {
			links[id] = append(links[id], siteIDs...)
		}
	}
	if len(failures) == len(r.source.Links) {
		return nil, errors.Join(failures...)
	}
	for _, err := range failures {
		r.logger.Warn("ratings_identifiers_incomplete", "error", err.Error())
	}
	identified := films[:0]
	for _, film := range films {
		slices.Sort(links[film.TMDBID])
		if film.SiteIDs = slices.Compact(links[film.TMDBID]); len(film.SiteIDs) > 0 {
			identified = append(identified, film)
		}
	}
	return identified, nil
}

func (r *run) add(ctx context.Context, result Result) error {
	film, known := r.known[result.TMDBID]
	if !known {
		return errors.New("result about an unrequested film")
	}
	if slices.ContainsFunc(result.Ratings, func(rating Rating) bool { return !rating.valid() }) || (result.Status == Rated) != (len(result.Ratings) > 0) {
		result.Status, result.Ratings = Failed, nil
	}
	if film.rated && result.Status != Failed {
		r.reread++
		if result.Status != Rated {
			r.lost++
		}
	}
	r.counts[result.Status]++
	r.pending = append(r.pending, filmCheck{Result: result, next: r.now().UTC().Add(r.refresh(film, result.Status))})
	if r.lost >= lossMinimum && r.lost*lossShare > r.reread {
		return errMassLoss
	}
	if len(r.pending) >= saveSize || r.now().Sub(r.saved) >= savePeriod {
		return r.save(ctx)
	}
	return nil
}

func (r *run) refresh(film Film, status Status) time.Duration {
	switch {
	case status == Failed:
		return failedRefresh
	case status == NotFound || status == Mismatch:
		return missingRefresh
	case r.source.Refresh == nil:
		return r.source.Every
	}
	period := r.source.Refresh(film, r.now())
	if period > day {
		// Spreads the films read together on the first pass.
		period -= time.Duration(rand.Int64N(int64(period / 4)))
	}
	return period
}

func (r *run) save(ctx context.Context) error {
	r.saved = r.now()
	if len(r.pending) == 0 {
		return nil
	}
	err := r.store.save(ctx, r.source.Key, r.pending, r.now().UTC())
	r.pending = r.pending[:0]
	if err != nil {
		return err
	}
	return r.store.progress(ctx, r.id, len(r.known), r.counts)
}
