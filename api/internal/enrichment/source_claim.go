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
)

// claimConfirmed reports whether the claimed TMDB movie agrees with the
// source's title or runtime. Runtimes that contradict each other never do.
func claimConfirmed(claim tmdb.Details, sourceRuntime int, exactTitles map[string]struct{}) bool {
	comparable := sourceRuntime > 0 && claim.Runtime > 0
	difference := abs(sourceRuntime - claim.Runtime)
	if candidateTitleMatches(claim.Title, exactTitles) || candidateTitleMatches(claim.OriginalTitle, exactTitles) {
		return !comparable || difference <= claimTitleRuntimeTolerance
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
