package enrichment

import (
	"context"
	"errors"

	"messeances/api/internal/tmdb"
)

// Some providers link their films to TMDB themselves (TicketingCiné's
// tmdb_id). Over 850 films both sides had matched, 98 % of the links were the
// matcher's own choice; the others named a duplicate entry, another film of the
// director or another production of the work. A claim is therefore evidence the
// matcher checks: it settles what the title search leaves open, and never
// replaces an existing match.

const (
	// claimScore is the least score of a match decided by a confirmed claim.
	claimScore = .95
	// claimTitleRuntimeTolerance bounds the runtime gap, in minutes, of a claim
	// whose title is the source's.
	claimTitleRuntimeTolerance = 10
	// claimRuntimeTolerance bounds it for a claim under another title, such as
	// an original title the search cannot find: the runtime is then the only
	// confirmation.
	claimRuntimeTolerance = 5
	// allocineRuntimeTolerance replaces it for a claim read from an AlloCiné ID.
	allocineRuntimeTolerance = 2
)

// allocineProviders are the providers whose film IDs are AlloCiné IDs. Their
// matches tell which TMDB movie an AlloCiné ID names, which makes the ID another
// provider publishes (Ciné Digital's allocineid) a claim as well.
var allocineProviders = []string{SourceCGR, SourceWebedia, SourceNoeCinemas, SourceVeo, SourceGrandEcran, SourceCinemovida, SourceOcine}

// allocineMatches loads the TMDB movies matched to the AlloCiné IDs of a run.
func (m *Matcher) allocineMatches(ctx context.Context, movies map[string]Movie) (map[string]int64, error) {
	ids := []string{}
	for _, movie := range movies {
		if movie.SourceAllocineID != "" {
			ids = append(ids, movie.SourceAllocineID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return m.store.AllocineMatches(ctx, ids)
}

// claimConfirmed reports whether the claimed TMDB movie agrees with the
// source's title or runtime. Runtimes that contradict each other never do,
// except under the same title and AlloCiné ID: cinemas then only announce
// another length, such as a programme's (Timioche) or a provisional one. Under
// another title, cinemas sometimes give a new film the ID of the previous one
// (Avengers: Doomsday, Endgame), so the runtime must be nearly the same.
func claimConfirmed(claim tmdb.Details, allocine bool, sourceRuntime int, exactTitles map[string]struct{}) bool {
	comparable := sourceRuntime > 0 && claim.Runtime > 0
	difference := abs(sourceRuntime - claim.Runtime)
	if candidateTitleMatches(claim.Title, exactTitles) || candidateTitleMatches(claim.OriginalTitle, exactTitles) {
		return allocine || !comparable || difference <= claimTitleRuntimeTolerance
	}
	if allocine {
		return comparable && difference <= allocineRuntimeTolerance
	}
	return comparable && difference <= claimRuntimeTolerance
}

// unweighedClaim fetches the claimed TMDB movie when an unresolved automatic
// decision does not list it among its candidates. It is nil when there is
// nothing new to weigh, a movie TMDB deleted included.
func (m *Matcher) unweighedClaim(ctx context.Context, existing Match, claimed int64) (*tmdb.Details, error) {
	if claimed <= 0 || existing.DecisionOrigin == DecisionOriginAdmin ||
		existing.Status != StatusReviewRequired && existing.Status != StatusUnmatched {
		return nil, nil
	}
	for _, candidate := range existing.Candidates {
		if candidate.ID == claimed {
			return nil, nil
		}
	}
	details, err := m.provider.Details(ctx, claimed)
	if errors.Is(err, tmdb.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, &retryableProviderError{cause: err}
	}
	return &details, nil
}
