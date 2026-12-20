package enrichment

import (
	"context"
	"math"
	"regexp"
	"strings"
	"time"
)

// Live shows are broadcasts of stage performances (opera, ballet, theatre,
// concerts sold as live viewings). TMDB often lists an older production or an
// unrelated film under the work's name (Le Cid, Don Giovanni, Così fan tutte),
// so their matches must be dated close to the broadcast.

// liveShowMarkers are institutions and broadcast labels found anywhere in a
// normalized source title.
var liveShowMarkers = []string{
	"comedie francaise",
	"opera de paris", "opera national de paris", "opera bastille", "palais garnier",
	"royal opera", "royal ballet",
	"metropolitan opera", "met opera",
	"bolchoi", "bolshoi",
	"glyndebourne",
	"national theatre live", "nt live",
	"pathe live", "viva l opera",
	"live viewing",
}

// liveShowLeadingMarkers are broadcast labels that open a normalized source
// title: RBO 2027 TOSCA, ROH CASSE NOISETTE 2025.
var liveShowLeadingMarkers = []string{"rbo", "roh"}

// liveShowGenres are provider genres only given to stage performances. Concert
// and Show also label concert films and musicals, which TMDB knows well.
var liveShowGenres = map[string]struct{}{"opera": {}, "ballet": {}, "theatre": {}, "spectacle": {}}

// metAnnotation is the Metropolitan Opera label of Pathé: Silent Night (MET).
var metAnnotation = regexp.MustCompile(`(?i)\(\s*met\s*\)`)

// isLiveShow reports whether a source movie is the broadcast of a stage
// performance, from its raw title and provider genres.
func isLiveShow(provider, title string, genres []string) bool {
	for _, genre := range genres {
		if _, found := liveShowGenres[NormalizeTitle(genre)]; found {
			return true
		}
	}
	if metAnnotation.MatchString(title) {
		return true
	}
	normalized := " " + NormalizeTitle(expandTitleLigatures(title)) + " "
	for _, marker := range liveShowMarkers {
		if strings.Contains(normalized, " "+marker+" ") {
			return true
		}
	}
	parts := strings.Fields(normalized)
	if len(parts) < 2 {
		return false
	}
	for _, marker := range liveShowLeadingMarkers {
		if parts[0] == marker {
			return true
		}
	}
	// Kinepolis season labels: Saison 26/27 : Macbeth, Saison 2027 : Don Giovanni.
	return provider == SourceKinepolis && len(parts) > 2 && parts[0] == "saison" &&
		(fourDigits(parts[1]) || len(parts) > 3 && twoDigits(parts[1]) && twoDigits(parts[2]))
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
