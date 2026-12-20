package enrichment

import (
	"context"
	"math"
	"time"

	"messeances/api/internal/liveshow"
)

// Live shows are broadcasts of stage performances (opera, ballet, theatre,
// concerts sold as live viewings). TMDB often lists an older production or an
// unrelated film under the work's name (Le Cid, Don Giovanni, Così fan tutte),
// so their matches must be dated close to the broadcast.

// isLiveShow reports whether a source movie is the broadcast of a stage
// performance, from its raw title and provider genres.
func isLiveShow(provider, title string, genres []string) bool {
	return liveshow.Detect(provider, title, genres)
}

// liveShowScoreCap keeps a live-show candidate that is not dated close to the
// broadcast below automatic acceptance, so an administrator decides.
const liveShowScoreCap = .90

// capUndatedLiveShowCandidates lowers the live-show candidates released long
// before the broadcast, or without a release date, below acceptance. A
// candidate dated close to the broadcast keeps its score and can win.
func capUndatedLiveShowCandidates(scores []scoredCandidate, showing time.Time) {
	for index := range scores {
		if releaseFreshness(scores[index].release, showing) != 1 {
			scores[index].candidate.Score = math.Min(scores[index].candidate.Score, liveShowScoreCap)
		}
	}
}

// datedForLiveShow reports whether a TMDB movie already known to the store is
// released close enough to a live-show broadcast to be reused for it.
func (m *Matcher) datedForLiveShow(ctx context.Context, tmdbID int64, showing time.Time) (bool, error) {
	metadata, found, err := m.store.Metadata(ctx, ProviderTMDB, tmdbID, LocaleFrench)
	if err != nil || !found {
		return false, err
	}
	return releaseFreshness(metadata.ReleaseDate, showing) == 1, nil
}
