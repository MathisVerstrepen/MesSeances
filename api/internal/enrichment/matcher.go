package enrichment

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"messeances/api/internal/nonfilm"
	"messeances/api/internal/tmdb"
)

const (
	metadataTTL         = 30 * 24 * time.Hour
	decisionTTL         = 7 * 24 * time.Hour
	maxStoredCandidates = 5

	// upcomingHomonymLookback keeps a French release in the homonym index while
	// it still plays in cinemas that list films after their national release.
	upcomingHomonymLookback = 183 * 24 * time.Hour

	// A candidate is fresh when the source film is shown at most two years after
	// its release, or up to six months before it (previews, festivals). It is
	// stale when it was released more than two years before the showing.
	freshReleaseBefore = 2 * 365 * 24 * time.Hour
	freshReleaseAfter  = 183 * 24 * time.Hour
	// staleReleasePenalty only applies when a plausible fresh homonym competes:
	// a showing date alone cannot tell a re-release from a new film.
	staleReleasePenalty = 0.05

	// peerRuntimeLookback bounds the other providers' sources whose match a
	// source without runtime may adopt to films still listed recently, so an
	// old homonym shown long ago is not taken for the current film.
	peerRuntimeLookback = 60 * 24 * time.Hour
	// minLoneFeatureRuntime is the shortest TMDB runtime a sole exact-title
	// candidate may have to be accepted for a source without runtime: shorter
	// entries are short films, rarely a whole cinema programme.
	minLoneFeatureRuntime = 20
)

type Store interface {
	IsLocallyMerged(context.Context, string, string) (bool, error)
	// SourceNonFilm tells whether a source's public page is anything but an
	// ordinary film (package nonfilm); known is false for a source without a page yet.
	SourceNonFilm(context.Context, string, string) (nonFilm, known bool, err error)
	Match(context.Context, string, string, string) (Match, bool, error)
	ConfirmedMatches(context.Context, string, string, int, int) ([]ReusableMetadataMatch, error)
	Metadata(context.Context, string, int64, string) (Metadata, bool, error)
	RecentUpcomingTitles(context.Context, time.Time) ([]UpcomingTitle, error)
	RecentConfirmedMatches(context.Context, time.Time) ([]ReusableMetadataMatch, error)
	SaveDecision(context.Context, Match) error
	// AllocineMatches returns the TMDB movie matched to each AlloCiné film ID.
	AllocineMatches(context.Context, []string) (map[string]int64, error)
	// Publish saves confirmed matches and their metadata, all or none.
	Publish(context.Context, ...Publication) error
}

type Provider interface {
	Search(context.Context, string) ([]tmdb.Candidate, error)
	Details(context.Context, int64) (tmdb.Details, error)
}

type Summary struct{ Reused, Matched, ReviewRequired, Unmatched, Failed int }

type Matcher struct {
	store    Store
	provider Provider
	now      func() time.Time
}

func NewMatcher(store Store, provider Provider, now func() time.Time) *Matcher {
	if now == nil {
		now = time.Now
	}
	return &Matcher{store: store, provider: provider, now: now}
}

func (m *Matcher) Run(ctx context.Context, movies []Movie) (Summary, error) {
	return m.run(ctx, movies, false)
}

// ForceRun retries unresolved movies regardless of their retry-after time. All
// other matcher safeguards, including sticky rejections, remain unchanged.
func (m *Matcher) ForceRun(ctx context.Context, movies []Movie) (Summary, error) {
	return m.run(ctx, movies, true)
}

func (m *Matcher) run(ctx context.Context, movies []Movie, force bool) (Summary, error) {
	var summary Summary
	unique := map[string]Movie{}
	for _, movie := range movies {
		if movie.SourceProvider == "" {
			movie.SourceProvider = SourceUGC
		}
		key := movie.SourceProvider + "\x00" + movie.ProviderID
		if _, exists := unique[key]; !exists {
			unique[key] = movie
		}
	}
	ids := make([]string, 0, len(unique))
	for id := range unique {
		ids = append(ids, id)
	}
	sortByLastShowing(ids, unique)
	if len(ids) == 0 {
		return summary, nil
	}
	upcoming, err := m.store.RecentUpcomingTitles(ctx, m.now().UTC().Add(-upcomingHomonymLookback))
	if err != nil {
		return summary, err
	}
	evidence := runEvidence{homonyms: newHomonymIndex(upcoming)}
	for _, movie := range unique {
		if movie.RuntimeMinutes != 0 {
			continue
		}
		peers, err := m.store.RecentConfirmedMatches(ctx, m.now().UTC().Add(-peerRuntimeLookback))
		if err != nil {
			return summary, err
		}
		evidence.peers = newPeerIndex(peers)
		break
	}
	if evidence.allocine, err = m.allocineMatches(ctx, unique); err != nil {
		return summary, err
	}
	batch := &publicationBatch{store: m.store}
	err = m.processAll(ctx, ids, unique, &summary, force, evidence, batch)
	// The matches found before an error or the deadline of the run are kept.
	if flushErr := batch.flush(ctx, &summary); err == nil && force {
		err = flushErr
	}
	return summary, err
}

func (m *Matcher) processAll(ctx context.Context, ids []string, movies map[string]Movie, summary *Summary, force bool, evidence runEvidence, batch *publicationBatch) error {
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		stop, err := m.process(ctx, movies[id], summary, force, evidence, batch)
		if err != nil {
			summary.Failed++
			if stop {
				return err
			}
			var retryable *retryableProviderError
			if force && !errors.As(err, &retryable) {
				return err
			}
		}
		if len(batch.items) >= publicationBatchSize {
			if err := batch.flush(ctx, summary); err != nil && force {
				return err
			}
		}
	}
	return nil
}

// sortByLastShowing puts first the movies whose showings end soonest. A run
// cut short by its deadline then leaves movies the next sync still offers.
// Movies without showing times come last; ties keep provider and ID order.
func sortByLastShowing(ids []string, movies map[string]Movie) {
	sort.Slice(ids, func(i, j int) bool {
		a, b := movies[ids[i]].LastShowingAt, movies[ids[j]].LastShowingAt
		if a.IsZero() != b.IsZero() {
			return b.IsZero()
		}
		if !a.Equal(b) {
			return a.Before(b)
		}
		return ids[i] < ids[j]
	})
}

// runEvidence is loaded once per run and shared by every source movie.
type runEvidence struct {
	homonyms homonymIndex
	// peers holds other providers' recent matches; it is only loaded when a
	// source movie has no runtime.
	peers peerIndex
	// allocine holds the TMDB movies matched to the AlloCiné IDs of the run.
	allocine map[string]int64
}

func (m *Matcher) process(ctx context.Context, movie Movie, summary *Summary, force bool, evidence runEvidence, batch *publicationBatch) (bool, error) {
	now := m.now().UTC()
	normalizedTitle := NormalizeTitle(movie.Title)
	provider := movie.SourceProvider
	if provider == "" {
		provider = SourceUGC
	}
	merged, err := m.store.IsLocallyMerged(ctx, provider, movie.ProviderID)
	if err != nil {
		return false, err
	}
	if merged {
		summary.Reused++
		return false, nil
	}
	existing, found, err := m.store.Match(ctx, provider, movie.ProviderID, ProviderTMDB)
	if err != nil {
		return false, err
	}
	// TMDB knows nothing of room rentals, activities, talks, on-site shows,
	// travel film lectures and surprise films (LOCATION, Kinepolis Play,
	// Connaissance du Monde): they are neither searched there nor offered for
	// review. The page's class decides, an administrator's correction
	// included; a source without a page yet is classified on its own. Like a reused
	// decision, they cost no TMDB request. An administrator's TMDB decision
	// still applies.
	nonFilm, known, err := m.store.SourceNonFilm(ctx, provider, movie.ProviderID)
	if err != nil {
		return false, err
	}
	if !known {
		nonFilm = !nonfilm.Classify(nonfilm.Source{Provider: provider, Title: movie.Title, Genres: movie.Genres}).IsFilm()
	}
	if nonFilm && (!found || existing.DecisionOrigin != DecisionOriginAdmin) {
		summary.Reused++
		return false, nil
	}
	queries, exactTitles := searchQueries(movie.Title, provider)
	showing := showingDate(movie, now)
	liveShow := isLiveShow(provider, movie.Title, movie.Genres)
	upcoming := evidence.homonyms.lookup(exactTitles)
	unknownRuntime := movie.RuntimeMinutes == 0
	var peer *ReusableMetadataMatch
	if unknownRuntime {
		// Without a runtime, the films other providers list under this title
		// with a known runtime are the best evidence.
		peer = evidence.peers.consensus(provider, CanonicalTitle(provider, cleanSearchTitle(movie.Title)))
	}
	sameFingerprint := found && existing.NormalizedSourceTitle == normalizedTitle && existing.SourceRuntimeMinutes == movie.RuntimeMinutes
	automatic := existing.Status != StatusRejected && existing.DecisionOrigin != DecisionOriginAdmin
	// An automatic decision that never weighed a same-title upcoming release may
	// predate that release's French TMDB title; evaluate it again with it. A
	// match without runtime that other providers contradict is evaluated again.
	reevaluate := sameFingerprint && automatic && (len(unweighedHomonyms(existing, upcoming)) > 0 ||
		existing.Status == StatusMatched && peer != nil && peer.MetadataMovieID != existing.MetadataMovieID)
	if sameFingerprint {
		if existing.Status == StatusRejected {
			summary.Reused++
			return false, nil
		}
		if existing.Status == StatusMatched && !reevaluate {
			cached, cachedFound, err := batch.metadata(ctx, existing.MetadataMovieID)
			if err != nil {
				return false, err
			}
			if cachedFound && now.Before(cached.RefreshAfter) {
				summary.Reused++
				return false, nil
			}
			details, err := m.provider.Details(ctx, existing.MetadataMovieID)
			if err != nil {
				return errors.Is(err, tmdb.ErrStop), err
			}
			metadata := metadataFromDetails(details, movie.RuntimeMinutes, now)
			existing.EvaluatedAt, existing.RetryAfter = now, now.Add(metadataTTL)
			batch.add(existing, metadata)
			return false, nil
		}
	}
	base := Match{SourceProvider: provider, SourceMovieID: movie.ProviderID, MetadataProvider: ProviderTMDB, NormalizedSourceTitle: normalizedTitle, SourceRuntimeMinutes: movie.RuntimeMinutes, EvaluatedAt: now, RetryAfter: now.Add(decisionTTL), Candidates: []Candidate{}, DecisionOrigin: DecisionOriginAutomatic}
	reusable := peer
	if !unknownRuntime {
		if reusable, err = m.reusableMatch(ctx, movie, provider); err != nil {
			return false, err
		}
	}
	if reusable != nil && liveShow {
		// Another provider's match of a live show may name an older production.
		if dated, err := datedForLiveShow(ctx, batch, reusable.MetadataMovieID, showing); err != nil {
			return false, err
		} else if !dated {
			reusable = nil
		}
	}
	if reusable != nil && !hasOtherHomonym(upcoming, reusable.MetadataMovieID) {
		return m.publishReusable(ctx, base, *reusable, movie.RuntimeMinutes, now, batch)
	}
	claimed, claimedByAllocine := movie.SourceTMDBID, false
	if claimed == 0 {
		claimed = evidence.allocine[movie.SourceAllocineID]
		claimedByAllocine = claimed > 0
	}
	var claim *tmdb.Details
	if !force && !reevaluate && sameFingerprint && now.Before(existing.RetryAfter) {
		// An unresolved decision that never weighed the TMDB movie the provider
		// links to the film is evaluated again with it, once.
		if claim, err = m.unweighedClaim(ctx, existing, claimed); err != nil {
			return errors.Is(err, tmdb.ErrStop), err
		}
		if claim == nil {
			summary.Reused++
			return false, nil
		}
	}
	// A failed provider call must not demote a match that is only re-evaluated.
	keepOnFailure := reevaluate && existing.Status == StatusMatched

	pinned := make(map[int64]bool, len(upcoming))
	collected := make([]tmdb.Candidate, 0, len(queries)*20+len(upcoming))
	seen := make(map[int64]struct{}, len(queries)*20+len(upcoming))
	for _, query := range queries {
		candidates, searchErr := m.provider.Search(ctx, query)
		for _, candidate := range candidates {
			if candidate.ID <= 0 {
				continue
			}
			if _, duplicate := seen[candidate.ID]; duplicate {
				continue
			}
			seen[candidate.ID] = struct{}{}
			collected = append(collected, candidate)
		}
		if searchErr != nil {
			if errors.Is(searchErr, tmdb.ErrStop) {
				return true, searchErr
			}
			if keepOnFailure {
				return false, &retryableProviderError{cause: searchErr}
			}
			base.Candidates = finalizeCandidates(candidateRecords(collected), pinned)
			return false, m.saveRetryableFailure(ctx, base, searchErr)
		}
	}
	// TMDB search may rank an upcoming homonym past its first page.
	frenchReleases := make(map[int64]string, len(upcoming))
	for _, homonym := range upcoming {
		pinned[homonym.TMDBID] = true
		frenchReleases[homonym.TMDBID] = homonym.FrenchReleaseDate
		if _, duplicate := seen[homonym.TMDBID]; duplicate {
			continue
		}
		seen[homonym.TMDBID] = struct{}{}
		collected = append(collected, tmdb.Candidate{ID: homonym.TMDBID, Title: homonym.Title, OriginalTitle: homonym.OriginalTitle})
	}
	if claimed > 0 && claim == nil {
		details, claimErr := m.provider.Details(ctx, claimed)
		switch {
		case claimErr == nil:
			claim = &details
		case errors.Is(claimErr, tmdb.ErrStop):
			return true, claimErr
		case errors.Is(claimErr, tmdb.ErrNotFound):
		case keepOnFailure:
			return false, &retryableProviderError{cause: claimErr}
		default:
			base.Candidates = finalizeCandidates(candidateRecords(collected), pinned)
			return false, m.saveRetryableFailure(ctx, base, claimErr)
		}
	}
	if claim != nil {
		pinned[claimed] = true
		if _, duplicate := seen[claimed]; !duplicate {
			seen[claimed] = struct{}{}
			collected = append(collected, tmdb.Candidate{ID: claimed, Title: claim.Title, OriginalTitle: claim.OriginalTitle, PosterURL: claim.PosterURL})
		}
	}
	if len(collected) == 0 {
		base.Status = StatusUnmatched
		base.RetryAfter = unmatchedRetryAfter(now, movie.FirstShowingAt)
		if err := m.store.SaveDecision(ctx, base); err != nil {
			return false, err
		}
		summary.Unmatched++
		return false, nil
	}
	records := candidateRecords(collected)
	scores := make([]scoredCandidate, 0, len(collected))
	for index, candidate := range collected {
		stored := records[index]
		isClaim := claim != nil && candidate.ID == claimed
		if !candidateTitleMatches(candidate.Title, exactTitles) {
			if !candidateTitleMatches(candidate.OriginalTitle, exactTitles) {
				if isClaim {
					records[index].Runtime = claim.Runtime
				}
				continue
			}
		}
		var details tmdb.Details
		var detailErr error
		if isClaim {
			details = *claim
		} else {
			details, detailErr = m.provider.Details(ctx, candidate.ID)
		}
		if detailErr != nil {
			if errors.Is(detailErr, tmdb.ErrStop) {
				return true, detailErr
			}
			if pinned[candidate.ID] && errors.Is(detailErr, tmdb.ErrNotFound) {
				// A deleted upcoming entry stays listed so it is not retried.
				continue
			}
			if keepOnFailure {
				return false, &retryableProviderError{cause: detailErr}
			}
			base.Candidates = finalizeCandidates(records, pinned)
			return false, m.saveRetryableFailure(ctx, base, detailErr)
		}
		release := details.ReleaseDate
		if french := frenchReleases[candidate.ID]; french != "" {
			release = french
		}
		if details.Runtime == 0 || unknownRuntime {
			// One unknown side makes runtimes incomparable; a source without
			// runtime is not a zero-minute film.
			stored.Runtime, stored.Score = details.Runtime, .90
			records[index] = stored
			scores = append(scores, scoredCandidate{candidate: stored, details: details, release: release, upcoming: pinned[candidate.ID]})
			continue
		}
		difference := math.Abs(float64(movie.RuntimeMinutes - details.Runtime))
		score := 0.90 + 0.10*math.Max(0, 1-difference/10)
		stored.Runtime, stored.Score = details.Runtime, score
		records[index] = stored
		scores = append(scores, scoredCandidate{candidate: stored, details: details, release: release, upcoming: pinned[candidate.ID]})
	}
	if len(scores) == 1 {
		lone := &scores[0]
		switch {
		case unknownRuntime:
			// Nothing checks the runtime: accept a sole exact title only when it
			// is not a short film nor a much older film.
			if (lone.details.Runtime == 0 || lone.details.Runtime >= minLoneFeatureRuntime) && releaseFreshness(lone.release, showing) >= 0 {
				lone.candidate.Score = .95
			}
		case lone.details.Runtime == 0:
			lone.candidate.Score = .95
		}
	}
	penalizeStaleReleases(scores, showing)
	if liveShow {
		capUndatedLiveShowCandidates(scores, showing)
	}
	for _, scored := range scores {
		for index := range records {
			if records[index].ID == scored.candidate.ID {
				records[index].Score = scored.candidate.Score
				break
			}
		}
	}
	sort.SliceStable(scores, func(i, j int) bool {
		if scores[i].candidate.Score != scores[j].candidate.Score {
			return scores[i].candidate.Score > scores[j].candidate.Score
		}
		return scores[i].candidate.ID < scores[j].candidate.ID
	})
	accepted := len(scores) > 0 && scores[0].candidate.Score+1e-9 >= .95 && (len(scores) == 1 || scores[0].candidate.Score-scores[1].candidate.Score+1e-9 >= .05)
	// The TMDB movie the provider links to the film decides when the search does
	// not, unless a runtime already confirms the accepted title. Live shows stay
	// with an administrator: providers link them to other productions too.
	// The director the source names decides under the same conditions.
	var decisive *tmdb.Details
	if !liveShow {
		confirmed := claim
		if claim != nil && !claimConfirmed(*claim, claimedByAllocine, movie.RuntimeMinutes, exactTitles) {
			confirmed = nil
		}
		if confirmed != nil && !titleClaimProvider(provider) {
			decisive = confirmed
		} else {
			decisive = directedCandidate(scores, confirmed, movie)
		}
	}
	if decisive != nil && (!accepted || scores[0].details.ID != decisive.ID && (unknownRuntime || scores[0].details.Runtime == 0)) {
		accepted = true
		score := claimScore
		for index := range records {
			if records[index].ID == decisive.ID {
				score = max(score, records[index].Score)
				records[index].Score = score
			}
		}
		scores = []scoredCandidate{{candidate: Candidate{ID: decisive.ID, Score: score}, details: *decisive}}
	}
	base.Candidates = finalizeCandidates(records, pinned)
	if !accepted {
		base.Status = StatusReviewRequired
		if err := m.store.SaveDecision(ctx, base); err != nil {
			return false, err
		}
		summary.ReviewRequired++
		return false, nil
	}
	base.Status, base.MetadataMovieID, base.Score, base.RetryAfter = StatusMatched, scores[0].candidate.ID, scores[0].candidate.Score, now.Add(metadataTTL)
	batch.add(base, metadataFromDetails(scores[0].details, movie.RuntimeMinutes, now))
	return false, nil
}

type scoredCandidate struct {
	candidate Candidate
	details   tmdb.Details
	// release is the French release of an upcoming homonym, else TMDB's
	// primary release date.
	release  string
	upcoming bool
}

// penalizeStaleReleases lowers candidates released long before the showing
// when a fresh one is plausible: an acceptable runtime, or an announced French
// release whose runtime TMDB does not know yet.
func penalizeStaleReleases(scores []scoredCandidate, showing time.Time) {
	plausibleFresh := false
	for _, scored := range scores {
		if releaseFreshness(scored.release, showing) > 0 && (scored.candidate.Score+1e-9 >= .95 || scored.upcoming && scored.details.Runtime == 0) {
			plausibleFresh = true
			break
		}
	}
	if !plausibleFresh {
		return
	}
	for index := range scores {
		if releaseFreshness(scores[index].release, showing) < 0 {
			scores[index].candidate.Score = math.Max(0, scores[index].candidate.Score-staleReleasePenalty)
		}
	}
}

// releaseFreshness is 1 for a fresh release, -1 for a stale one and 0 when
// unknown or far in the future.
func releaseFreshness(release string, showing time.Time) int {
	date, err := time.Parse(time.DateOnly, release)
	if err != nil {
		return 0
	}
	switch {
	case date.Before(showing.Add(-freshReleaseBefore)):
		return -1
	case date.After(showing.Add(freshReleaseAfter)):
		return 0
	default:
		return 1
	}
}

func showingDate(movie Movie, now time.Time) time.Time {
	if movie.FirstShowingAt.IsZero() {
		return now
	}
	return movie.FirstShowingAt.UTC()
}

// homonymIndex finds upcoming TMDB releases by the same title keys the matcher
// compares candidates with.
type homonymIndex map[string][]UpcomingTitle

func newHomonymIndex(titles []UpcomingTitle) homonymIndex {
	index := homonymIndex{}
	for _, title := range titles {
		if title.TMDBID <= 0 {
			continue
		}
		keys := map[string]struct{}{}
		for _, value := range []string{title.Title, title.OriginalTitle} {
			for _, key := range candidateTitleKeys(value) {
				keys[key] = struct{}{}
			}
		}
		for key := range keys {
			index[key] = append(index[key], title)
		}
	}
	return index
}

func (index homonymIndex) lookup(exactTitles map[string]struct{}) []UpcomingTitle {
	byID := map[int64]UpcomingTitle{}
	for key := range exactTitles {
		for _, title := range index[key] {
			byID[title.TMDBID] = title
		}
	}
	result := make([]UpcomingTitle, 0, len(byID))
	for _, title := range byID {
		result = append(result, title)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].TMDBID < result[j].TMDBID })
	return result
}

// unweighedHomonyms returns the upcoming homonyms a decision neither chose nor
// listed among its candidates.
func unweighedHomonyms(match Match, homonyms []UpcomingTitle) []UpcomingTitle {
	result := []UpcomingTitle{}
	for _, homonym := range homonyms {
		weighed := homonym.TMDBID == match.MetadataMovieID
		for _, candidate := range match.Candidates {
			weighed = weighed || candidate.ID == homonym.TMDBID
		}
		if !weighed {
			result = append(result, homonym)
		}
	}
	return result
}

// peerIndex groups other providers' recent matches by canonical source title.
type peerIndex map[string][]ReusableMetadataMatch

func newPeerIndex(matches []ReusableMetadataMatch) peerIndex {
	index := peerIndex{}
	for _, match := range matches {
		if match.MetadataMovieID <= 0 || match.SourceRuntimeMinutes <= 0 {
			continue
		}
		if canonical := CanonicalTitle(match.SourceProvider, match.NormalizedSourceTitle); canonical != "" {
			index[canonical] = append(index[canonical], match)
		}
	}
	return index
}

// consensus returns the match other providers agree on for a title, or nil
// when they list none or disagree.
func (index peerIndex) consensus(excludeProvider, canonical string) *ReusableMetadataMatch {
	if canonical == "" {
		return nil
	}
	byID := make(map[int64]ReusableMetadataMatch)
	for _, match := range index[canonical] {
		if match.SourceProvider == excludeProvider {
			continue
		}
		if current, found := byID[match.MetadataMovieID]; !found || match.Score > current.Score {
			byID[match.MetadataMovieID] = match
		}
	}
	if len(byID) != 1 {
		return nil
	}
	for _, match := range byID {
		return &match
	}
	return nil
}

func hasOtherHomonym(homonyms []UpcomingTitle, id int64) bool {
	for _, homonym := range homonyms {
		if homonym.TMDBID != id {
			return true
		}
	}
	return false
}

func (m *Matcher) reusableMatch(ctx context.Context, movie Movie, provider string) (*ReusableMetadataMatch, error) {
	canonical := CanonicalTitle(provider, cleanSearchTitle(movie.Title))
	if canonical == "" {
		return nil, nil
	}
	matches, err := m.store.ConfirmedMatches(ctx, provider, ProviderTMDB, max(1, movie.RuntimeMinutes-2), movie.RuntimeMinutes+2)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]ReusableMetadataMatch)
	for _, match := range matches {
		if match.MetadataMovieID <= 0 || abs(match.SourceRuntimeMinutes-movie.RuntimeMinutes) > 2 || CanonicalTitle(match.SourceProvider, match.NormalizedSourceTitle) != canonical {
			continue
		}
		if current, found := byID[match.MetadataMovieID]; !found || match.Score > current.Score {
			byID[match.MetadataMovieID] = match
		}
	}
	if len(byID) != 1 {
		return nil, nil
	}
	for _, match := range byID {
		return &match, nil
	}
	return nil, nil
}

func (m *Matcher) publishReusable(ctx context.Context, base Match, reusable ReusableMetadataMatch, sourceRuntime int, now time.Time, batch *publicationBatch) (bool, error) {
	metadata, found, err := batch.metadata(ctx, reusable.MetadataMovieID)
	if err != nil {
		return false, err
	}
	var candidate Candidate
	if found && now.Before(metadata.RefreshAfter) {
		candidate = Candidate{ID: reusable.MetadataMovieID, Title: metadata.LocalizedTitle, OriginalTitle: metadata.ProviderTitle, Runtime: metadata.RuntimeMinutes, Score: reusable.Score, PosterURL: metadata.PosterURL}
	} else {
		details, detailErr := m.provider.Details(ctx, reusable.MetadataMovieID)
		if detailErr != nil {
			return errors.Is(detailErr, tmdb.ErrStop), detailErr
		}
		metadata = metadataFromDetails(details, sourceRuntime, now)
		candidate = Candidate{ID: reusable.MetadataMovieID, Title: details.Title, OriginalTitle: details.OriginalTitle, Runtime: details.Runtime, Score: reusable.Score, PosterURL: details.PosterURL}
	}
	base.Status, base.MetadataMovieID, base.Score, base.RetryAfter = StatusMatched, reusable.MetadataMovieID, reusable.Score, now.Add(metadataTTL)
	base.Candidates = []Candidate{candidate}
	batch.add(base, metadata)
	return false, nil
}

func (m *Matcher) saveRetryableFailure(ctx context.Context, match Match, cause error) error {
	match.Status = StatusReviewRequired
	match.RetryAfter = match.EvaluatedAt
	if err := m.store.SaveDecision(ctx, match); err != nil {
		return err
	}
	return &retryableProviderError{cause: cause}
}

type retryableProviderError struct {
	cause error
}

func (e *retryableProviderError) Error() string { return e.cause.Error() }
func (e *retryableProviderError) Unwrap() error { return e.cause }

func metadataFromDetails(details tmdb.Details, sourceRuntime int, now time.Time) Metadata {
	runtime := details.Runtime
	if runtime == 0 {
		runtime = sourceRuntime
	}
	genres := make([]string, len(details.Genres))
	copy(genres, details.Genres)
	directors := append(make([]tmdb.Person, 0, len(details.Directors)), details.Directors...)
	return Metadata{Directors: directors, Provider: ProviderTMDB, ProviderMovieID: details.ID, IMDBID: details.IMDBID, MetacriticID: details.MetacriticID, MetacriticChecked: details.MetacriticChecked, OriginalLanguage: details.OriginalLanguage, SpokenLanguages: details.SpokenLanguages, Locale: LocaleFrench, ProviderTitle: details.OriginalTitle, LocalizedTitle: details.Title, Overview: details.Overview, ReleaseDate: details.ReleaseDate, PosterURL: details.PosterURL, BackdropURL: details.BackdropURL, TrailerVFYouTubeKey: details.TrailerVFYouTubeKey, TrailerVOYouTubeKey: details.TrailerVOYouTubeKey, RuntimeMinutes: runtime, Genres: genres, FetchedAt: now, RefreshAfter: now.Add(metadataTTL)}
}

func candidateRecords(candidates []tmdb.Candidate) []Candidate {
	records := make([]Candidate, len(candidates))
	for index, candidate := range candidates {
		records[index] = Candidate{ID: candidate.ID, Title: candidate.Title, OriginalTitle: candidate.OriginalTitle, PosterURL: candidate.PosterURL}
	}
	return records
}

// finalizeCandidates keeps the best candidates, always including pinned
// upcoming homonyms so a later run knows they were weighed.
func finalizeCandidates(candidates []Candidate, pinned map[int64]bool) []Candidate {
	result := append([]Candidate(nil), candidates...)
	byScore := func(i, j int) bool {
		if result[i].Score != result[j].Score {
			return result[i].Score > result[j].Score
		}
		return result[i].ID < result[j].ID
	}
	sort.SliceStable(result, byScore)
	if len(result) <= maxStoredCandidates {
		return result
	}
	kept := append([]Candidate(nil), result[:maxStoredCandidates]...)
	for _, candidate := range result[maxStoredCandidates:] {
		if !pinned[candidate.ID] {
			continue
		}
		for index := len(kept) - 1; index >= 0; index-- {
			if !pinned[kept[index].ID] {
				kept[index] = candidate
				break
			}
		}
	}
	result = kept
	sort.SliceStable(result, byScore)
	return result
}

func searchQueries(rawTitle, provider string) ([]string, map[string]struct{}) {
	rawTitle = cleanSearchTitle(rawTitle)
	rawNormalized := NormalizeTitle(rawTitle)
	if rawNormalized == "" {
		return nil, nil
	}
	canonical := CanonicalTitle(provider, rawTitle)
	queries := []string{rawTitle}
	if canonical != "" && canonical != rawNormalized {
		queries = append(queries, canonical)
	}
	// Comparison aliases never change the persisted source fingerprint.
	exact := map[string]struct{}{rawNormalized: {}, comparisonTitle(rawTitle): {}}
	if canonical != "" {
		exact[canonical] = struct{}{}
		exact[comparisonTitle(canonical)] = struct{}{}
	}
	alias := comparisonTitle(canonical)
	if alias != "" && alias != rawNormalized && alias != canonical {
		queries = append(queries, alias)
	}
	return queries, exact
}

func CanonicalTitle(provider, value string) string {
	for {
		trimmed := trimSourceEventSuffix(provider, trimSourceEventPrefix(provider, value))
		if trimmed == value {
			break
		}
		value = trimmed
	}
	title := NormalizeTitle(expandTitleLigatures(value))
	for {
		previous := title
		switch provider {
		case SourceKinepolis:
			title = trimKinepolisPrefix(title)
		case SourcePathe:
			title = trimPatheLabel(title)
		case SourceUGC:
			title = trimUGCSuffix(title)
		case SourceScare:
			title = trimScareLabel(title)
		}
		title = trimEditionMarker(title)
		if title == previous {
			return title
		}
	}
}

var kinepolisPrefixes = []string{
	"visite d equipe", "matinee magique", "seance speciale", "seance super fan", "seance unique", "seance tout petits", "avant premiere", "lumiere sur", "ap cine cool", "cine concert", "cine debat", "cine relax", "cine d ailleurs", "cine junior", "silent movie cine concert", "les classiques", "masterclass", "kultissime", "manga k",
}

var (
	pathePrefixes = []string{"les rendez vous de l anime", "les vendredis de l horreur", "la seance club palace", "la seance 35mm", "la seance 70mm", "ma mini seance", "seance speciale", "cine hits"}
	patheSuffixes = []string{"la grande journee des enfants", "projection imax 70mm", "seance speciale"}
)

func trimPatheLabel(title string) string {
	for _, prefix := range pathePrefixes {
		if remainder, ok := trimLeadingTokens(title, prefix); ok {
			return remainder
		}
	}
	for _, suffix := range patheSuffixes {
		if remainder, ok := trimTrailingTokens(title, suffix); ok {
			return remainder
		}
	}
	return title
}

// SCARE cinemas prefix some programmes with CM- and append the distributor
// of the Films du Préau children's programmes.
func trimScareLabel(title string) string {
	if remainder, ok := trimLeadingTokens(title, "cm"); ok {
		return remainder
	}
	if remainder, ok := trimTrailingTokens(title, "les films du preau"); ok {
		return remainder
	}
	return title
}

func trimKinepolisPrefix(title string) string {
	for _, prefix := range kinepolisPrefixes {
		if remainder, ok := trimLeadingTokens(title, prefix); ok {
			return remainder
		}
	}
	parts := strings.Fields(title)
	if len(parts) > 3 && parts[0] == "saison" && twoDigits(parts[1]) && twoDigits(parts[2]) {
		return strings.Join(parts[3:], " ")
	}
	if len(parts) > 3 && parts[0] == "comedie" && parts[1] == "francaise" && fourDigits(parts[2]) {
		return strings.Join(parts[3:], " ")
	}
	return title
}

// UGC appends broadcast labels and, for Indian films, the spoken language:
// JAILER 2 - TAMOUL, I'M GAME - TAMOUL - SOUS-TITRE ANGLAIS.
var ugcSuffixes = []string{"the royal opera", "the royal ballet", "opera de paris", "comedie francaise", "sous titre anglais", "tamoul", "hindi", "telougou", "malayalam", "kannada", "punjabi"}

func trimUGCSuffix(title string) string {
	for _, suffix := range ugcSuffixes {
		if remainder, ok := trimTrailingTokens(title, suffix); ok {
			return remainder
		}
	}
	return title
}

func trimLeadingTokens(title, prefix string) (string, bool) {
	if title == prefix || !strings.HasPrefix(title, prefix+" ") {
		return title, false
	}
	return strings.TrimPrefix(title, prefix+" "), true
}

func trimTrailingTokens(title, suffix string) (string, bool) {
	if title == suffix || !strings.HasSuffix(title, " "+suffix) {
		return title, false
	}
	return strings.TrimSuffix(title, " "+suffix), true
}

var (
	// Edition markers found before or after the title.
	editionMarkers = []string{"40th anniversary", "20th anniversary", "rediffusion"}
	// Edition markers found only after the title; imax extended precedes
	// extended so that no IMAX token is left behind.
	trailingEditionMarkers = []string{"imax extended", "extended", "version integrale", "version inedite", "l integrale", "en 3d", "ressortie"}
)

func trimEditionMarker(title string) string {
	for _, marker := range editionMarkers {
		if remainder, ok := trimLeadingTokens(title, marker); ok {
			return remainder
		}
		if remainder, ok := trimTrailingTokens(title, marker); ok {
			return remainder
		}
	}
	for _, marker := range trailingEditionMarkers {
		if remainder, ok := trimTrailingTokens(title, marker); ok {
			return remainder
		}
	}
	return title
}

func twoDigits(value string) bool {
	return len(value) == 2 && value[0] >= '0' && value[0] <= '9' && value[1] >= '0' && value[1] <= '9'
}

func fourDigits(value string) bool {
	return len(value) == 4 && twoDigits(value[:2]) && twoDigits(value[2:])
}

func candidateTitleMatches(value string, exactTitles map[string]struct{}) bool {
	for _, key := range candidateTitleKeys(value) {
		if _, exact := exactTitles[key]; exact {
			return true
		}
	}
	return false
}

// candidateTitleKeys returns the normalized forms of a TMDB title that are
// compared with a source movie's exact titles.
func candidateTitleKeys(value string) []string {
	value = cleanSearchTitle(value)
	keys := make([]string, 0, 4)
	for _, title := range []string{value, cleanCandidateTitle(value)} {
		for _, normalized := range []string{NormalizeTitle(title), comparisonTitle(title)} {
			if normalized != "" {
				keys = append(keys, normalized)
			}
		}
	}
	return keys
}

func cleanCandidateTitle(value string) string {
	title := strings.TrimSpace(value)
	for {
		previous := title
		title = trimRoyalBalletOperaPrefix(title)
		title = trimCandidateSuffix(title, "(Opéra Bastille)")
		title = trimCandidateSuffix(title, "[Opéra National de Paris]")
		if title == previous {
			return title
		}
	}
}

func trimRoyalBalletOperaPrefix(title string) string {
	colon := strings.IndexByte(title, ':')
	if colon < 0 {
		return title
	}
	prefix := strings.Fields(strings.TrimSpace(title[:colon]))
	if len(prefix) != 5 || !strings.EqualFold(prefix[0], "Royal") || !strings.EqualFold(prefix[1], "Ballet") || prefix[2] != "&" || !strings.EqualFold(prefix[3], "Opera") || !shortSeason(prefix[4]) {
		return title
	}
	remainder := strings.TrimSpace(title[colon+1:])
	if remainder == "" {
		return title
	}
	return remainder
}

func trimCandidateSuffix(title, suffix string) string {
	if len(title) <= len(suffix) || !strings.EqualFold(title[len(title)-len(suffix):], suffix) {
		return title
	}
	remainder := strings.TrimSpace(title[:len(title)-len(suffix)])
	if remainder == "" {
		return title
	}
	return remainder
}

func shortSeason(value string) bool {
	return len(value) == 7 && fourDigits(value[:4]) && value[4] == '/' && twoDigits(value[5:])
}

func unmatchedRetryAfter(now, firstShowing time.Time) time.Time {
	if firstShowing.IsZero() {
		return now.Add(decisionTTL)
	}
	location := firstShowing.Location()
	localNow := now.In(location)
	nowYear, nowMonth, nowDay := localNow.Date()
	showingYear, showingMonth, showingDay := firstShowing.Date()
	nowDate := time.Date(nowYear, nowMonth, nowDay, 0, 0, 0, 0, location)
	showingDate := time.Date(showingYear, showingMonth, showingDay, 0, 0, 0, 0, location)
	if showingDate.After(nowDate) {
		return now.Add(24 * time.Hour)
	}
	return now.Add(decisionTTL)
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func NormalizeTitle(value string) string {
	decomposed := norm.NFKD.String(strings.ToLower(value))
	var builder strings.Builder
	space := true
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			space = false
			continue
		}
		if !space {
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

// cleanSearchTitle removes balanced annotations only. Keep NormalizeTitle unchanged:
// it also fingerprints stored decisions, including sticky rejections and reviews.
func cleanSearchTitle(value string) string {
	var builder strings.Builder
	depth, start, kept := 0, 0, 0
	for index, r := range value {
		switch r {
		case '(':
			if depth == 0 {
				start = index
			}
			depth++
		case ')':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 {
				builder.WriteString(value[kept:start])
				builder.WriteByte(' ')
				kept = index + 1
			}
		}
	}
	builder.WriteString(value[kept:])
	return strings.Join(strings.Fields(builder.String()), " ")
}
