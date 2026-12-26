package ratings

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Weights tells which ratings count differently in the average an account sees.
// The others count once.
type Weights struct {
	Ignored []string `json:"ignored"`
	Half    []string `json:"half"`
	Double  []string `json:"double"`
}

// Valid accepts known ratings, each listed at most once, one of them at least
// being kept.
func (w Weights) Valid() bool {
	seen := map[string]bool{}
	for _, key := range slices.Concat(w.Ignored, w.Half, w.Double) {
		if seen[key] || !slices.Contains(Keys(), key) {
			return false
		}
		seen[key] = true
	}
	return len(w.Ignored) < len(publishedRatings)
}

func (w Weights) factor(key string) float64 {
	switch {
	case slices.Contains(w.Ignored, key):
		return 0
	case slices.Contains(w.Half, key):
		return 0.5
	case slices.Contains(w.Double, key):
		return 2
	}
	return 1
}

// Below these counts a rating does not count. Same thresholds as
// web/app/utils/movieRatings.ts, which averages the ratings on film pages.
const (
	minPressReviews  = 5
	minAudienceVotes = 20
)

// The best films are not those with the best averages: a film with one generous
// site, or with thirty votes, would come first. The rank compares each site
// with its own habits, and draws a film towards an ordinary score the less its
// ratings tell.
const (
	ordinaryScore  = 6.8
	ordinaryWeight = 1.5
	// Counts that give a rating half its weight.
	halfPressReviews  = 10
	halfAudienceVotes = 150
)

// Score is the average of a film out of 10, as the website shows it, and its
// place among others, the highest first.
type Score struct {
	Average float64 `json:"average"`
	Rank    float64 `json:"rank"`
}

// indexedRating is a rating that counts, out of 10.
type indexedRating struct {
	rating int // Position in publishedRatings.
	score  float64
	trust  float64
}

// Index holds the ratings of every film, by TMDB identifier.
type Index map[int64][]indexedRating

// Add records a rating of a film. One with too few votes does not count.
func (x Index) Add(tmdbID int64, source string, kind Kind, score float64, scale, count int) {
	rating := slices.IndexFunc(publishedRatings, func(rating publishedRating) bool { return rating.source == source && rating.kind == kind })
	least, half := minAudienceVotes, halfAudienceVotes
	if kind == Press {
		least, half = minPressReviews, halfPressReviews
	}
	if rating < 0 || count < least {
		return
	}
	x[tmdbID] = append(x[tmdbID], indexedRating{rating: rating, score: score / float64(scale) * 10, trust: float64(count) / float64(count+half)})
}

// Scores gives the score of a film under these weights, and false without one.
func (x Index) Scores(weights Weights) func(tmdbID int64) (Score, bool) {
	factors, total := make([]float64, len(publishedRatings)), 0.0
	for i, rating := range publishedRatings {
		factors[i] = weights.factor(rating.key)
		total += factors[i]
	}
	// Halving every rating changes nothing.
	usual := float64(len(factors)) / total
	return func(tmdbID int64) (Score, bool) {
		var sum, weight float64
		rank, trust := ordinaryScore*ordinaryWeight, ordinaryWeight
		for _, rating := range x[tmdbID] {
			factor := factors[rating.rating]
			sum += factor * rating.score
			weight += factor
			rank += factor * usual * rating.trust * (rating.score - publishedRatings[rating.rating].habit)
			trust += factor * usual * rating.trust
		}
		if weight == 0 {
			return Score{}, false
		}
		// The tiny margin keeps a half such as 6.65 from rounding down.
		return Score{Average: math.Floor(sum/weight*10+0.5+1e-9) / 10, Rank: math.Round(rank/trust*1000) / 1000}, true
	}
}

// The ratings change once a day at most.
const indexLifetime = 5 * time.Minute

// Index reads the ratings of every film, kept for a few minutes. While the
// database fails, the previous ones stay.
func (s *Store) Index(ctx context.Context, now time.Time) (Index, error) {
	s.indexLock.Lock()
	defer s.indexLock.Unlock()
	if s.index != nil && now.Sub(s.indexedAt) < indexLifetime {
		return s.index, nil
	}
	index, err := s.readIndex(ctx)
	if err != nil {
		if s.index != nil {
			return s.index, nil
		}
		return nil, errors.New("read ratings index failed")
	}
	s.index, s.indexedAt = index, now
	return index, nil
}

func (s *Store) readIndex(ctx context.Context) (Index, error) {
	rows, err := s.Pool.Query(ctx, `SELECT tmdb_id, source, kind, score::float8, scale, rating_count FROM movie_ratings`)
	if err != nil {
		return nil, err
	}
	index := Index{}
	var tmdbID int64
	var source string
	var kind Kind
	var score float64
	var scale, count int
	_, err = pgx.ForEachRow(rows, []any{&tmdbID, &source, &kind, &score, &scale, &count}, func() error {
		index.Add(tmdbID, source, kind, score, scale, count)
		return nil
	})
	return index, err
}
