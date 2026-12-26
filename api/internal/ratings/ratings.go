// Package ratings reads the ratings other sites give to the films on screen and
// stores them, one row per site and per audience, without combining them.
//
// The worker owns everything the sites share: which films are due, matching
// checks, storage, pacing between runs and stopping on trouble. A site is one
// Source, declared in its own file and listed in registry.go. Adding a site
// needs no migration.
package ratings

import (
	"context"
	"errors"
	"time"
)

// Kind separates professional reviews from public ratings.
type Kind string

const (
	Press    Kind = "press"
	Audience Kind = "audience"
)

// Rating is one score as the site publishes it. Scale is the best possible
// score and Count the number of ratings, or of reviews for the press.
type Rating struct {
	Kind  Kind
	Score float64
	Scale int
	Count int
	// What makes up the score, on the sites that tell. A site that stops
	// telling loses the detail, not the score.
	Reviews []Review // Press only.
	// Audience only: how the votes split between the scores, from the lowest to
	// Scale, as counts or percentages. The scores follow from their number:
	// whole ones from 1 or from 0, or every half point.
	Votes []int
}

// Review is the score one press title gave, on the scale of its rating.
type Review struct {
	Outlet string  `json:"outlet"`
	Score  float64 `json:"score"`
}

func (r Rating) valid() bool {
	return (r.Kind == Press || r.Kind == Audience) && r.Scale > 0 && r.Score > 0 && r.Score <= float64(r.Scale) && r.Count > 0
}

// breakdown is the detail to store, nil without any.
func (r Rating) breakdown() any {
	switch {
	case r.Kind == Press && len(r.Reviews) > 0:
		return r.Reviews
	case r.Kind == Audience && (len(r.Votes) == r.Scale || len(r.Votes) == r.Scale+1 || len(r.Votes) == 2*r.Scale):
		return r.Votes
	}
	return nil
}

// Film is a screened film identified on TMDB. SiteIDs are its identifiers on
// the site being read, most films having one.
type Film struct {
	TMDBID        int64
	Title         string
	OriginalTitle string
	ReleaseDate   time.Time // Zero when unknown.
	Runtime       int       // Minutes, 0 when unknown.
	Directors     []string
	SiteIDs       []string

	rated bool // A rating is already stored for this site.
}

// Status is the outcome of the last check of a film on a site.
type Status string

const (
	Rated    Status = "rated"
	Unrated  Status = "unrated"   // The page exists without any rating yet.
	NotFound Status = "not_found" // The site has no such page.
	Mismatch Status = "mismatch"  // The page is about another film.
	Failed   Status = "failed"    // No usable answer; stored ratings are kept.
)

// Result is the answer of a site about one film.
type Result struct {
	TMDBID  int64
	SiteID  string
	Status  Status
	Ratings []Rating
}

// Links finds the site identifiers of films, by TMDB ID.
type Links func(ctx context.Context, tmdbIDs []int64) (map[int64][]string, error)

// Source describes how one site is read.
type Source struct {
	Key string // Stored with each rating; never rename it.
	// Every is the delay between two runs.
	Every time.Duration
	// Refresh is the delay before a film is read again. Nil reads every film at
	// each run, for sites that answer about many films at once.
	Refresh func(film Film, now time.Time) time.Duration
	Links   []Links
	// Extract emits one result per film, in any order. It returns an error to
	// end the run early: what was emitted before is kept.
	Extract func(ctx context.Context, films []Film, emit func(Result) error) error
}

var (
	// ErrBlocked reports that a site refused a request. It ends the run: no
	// other proxy is tried.
	ErrBlocked = errors.New("access refused")
	// ErrNotFound reports a page the site does not have.
	ErrNotFound = errors.New("page not found")
	errFormat   = errors.New("unexpected page format")
)

const day = 24 * time.Hour

// pageRefresh reads recent and coming films daily, last year's weekly and the
// others monthly: old scores hardly move and each film costs one page. The
// daily delay is shorter than a day because runs are hours apart.
func pageRefresh(film Film, now time.Time) time.Duration {
	age := now.Sub(film.ReleaseDate)
	switch {
	case film.ReleaseDate.IsZero():
		return 7 * day
	case age < 60*day:
		return 20 * time.Hour
	case age < 365*day:
		return 7 * day
	}
	return 30 * day
}
