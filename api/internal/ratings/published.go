package ratings

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// The website averages the ratings listed here, in this order. Its thresholds
// and default weights are in web/app/utils/movieRatings.ts.

// publishedRating is one rating of one site, by the key the website and the
// account weights use.
type publishedRating struct {
	key    string
	source string
	kind   Kind
	page   string // Address of the film's page, with the site's identifier.
}

var publishedRatings = []publishedRating{
	{"allocine_press", "allocine", Press, "https://www.allocine.fr/film/fichefilm_gen_cfilm=%s.html"},
	{"allocine_audience", "allocine", Audience, "https://www.allocine.fr/film/fichefilm_gen_cfilm=%s.html"},
	{"ugc", "ugc", Audience, "https://www.ugc.fr/film.html?id=%s"},
	{"senscritique", "senscritique", Audience, "https://www.senscritique.com/film/-/%s"},
	{"imdb", "imdb", Audience, "https://www.imdb.com/title/%s/"},
	{"letterboxd", "letterboxd", Audience, "https://letterboxd.com/film/%s/"},
}

// Keys lists the ratings the website averages, in display order.
func Keys() []string {
	keys := make([]string, len(publishedRatings))
	for i, rating := range publishedRatings {
		keys[i] = rating.key
	}
	return keys
}

// Published is a stored rating with what the website shows beside it.
type Published struct {
	Key        string    `json:"key"`
	Kind       Kind      `json:"kind"`
	Score      float64   `json:"score"`
	Scale      int       `json:"scale"`
	Count      int       `json:"count"`
	URL        string    `json:"url"`
	ObservedAt time.Time `json:"observed_at"`
	Reviews    []Review  `json:"reviews,omitempty"`
	// Votes holds the votes for each score, from 1 to Scale.
	Votes []int `json:"votes,omitempty"`
}

// Movie reads the ratings of a film, in display order.
func (s *Store) Movie(ctx context.Context, tmdbID int64) ([]Published, error) {
	found, err := s.published(ctx, []int64{tmdbID}, true)
	if err != nil {
		return nil, err
	}
	if found[tmdbID] == nil {
		return []Published{}, nil
	}
	return found[tmdbID], nil
}

// published reads the ratings of films, with or without their breakdown.
func (s *Store) published(ctx context.Context, tmdbIDs []int64, details bool) (map[int64][]Published, error) {
	failed := errors.New("read ratings failed")
	rows, err := s.Pool.Query(ctx, `SELECT rating.tmdb_id, rating.source, rating.kind, rating.score::float8, rating.scale, rating.rating_count, rating.observed_at, page.site_id,
  CASE WHEN $2 THEN rating.breakdown END
FROM movie_ratings rating
JOIN movie_rating_checks page ON page.tmdb_id=rating.tmdb_id AND page.source=rating.source
WHERE rating.tmdb_id=ANY($1)`, tmdbIDs, details)
	if err != nil {
		return nil, failed
	}
	type stored struct {
		Published
		tmdbID int64
		order  int
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stored, error) {
		var item stored
		var source, siteID string
		var breakdown []byte
		if err := row.Scan(&item.tmdbID, &source, &item.Kind, &item.Score, &item.Scale, &item.Count, &item.ObservedAt, &siteID, &breakdown); err != nil {
			return item, err
		}
		item.ObservedAt = item.ObservedAt.UTC()
		item.order = slices.IndexFunc(publishedRatings, func(rating publishedRating) bool {
			return rating.source == source && rating.kind == item.Kind
		})
		if item.order < 0 {
			return item, nil // A site no longer shown.
		}
		item.Key = publishedRatings[item.order].key
		item.URL = fmt.Sprintf(publishedRatings[item.order].page, siteID)
		if breakdown == nil {
			return item, nil
		}
		if item.Kind == Press {
			return item, json.Unmarshal(breakdown, &item.Reviews)
		}
		return item, json.Unmarshal(breakdown, &item.Votes)
	})
	if err != nil {
		return nil, failed
	}
	slices.SortFunc(all, func(a, b stored) int { return a.order - b.order })
	films := map[int64][]Published{}
	for _, item := range all {
		if item.order >= 0 {
			films[item.tmdbID] = append(films[item.tmdbID], item.Published)
		}
	}
	return films, nil
}

// Example is a film that shows what the weights of an account change.
type Example struct {
	TMDBID  int64
	Ratings []Published
}

const (
	recentExamples    = 2
	exampleCandidates = 12
	exampleRecentDays = 180
	exampleOldDays    = 3650
	exampleMinVotes   = 100
)

// Examples picks films on screen that people are likely to know: the recent
// ones whose sites disagree the most, then an old one, which has fewer ratings.
func (s *Store) Examples(ctx context.Context, now time.Time) ([]Example, error) {
	failed := errors.New("read rating examples failed")
	rows, err := s.Pool.Query(ctx, `WITH rated AS (
  SELECT film.provider_movie_id AS tmdb_id, film.release_date, count(*) AS ratings, sum(ln(rating.rating_count)) AS known,
    max(rating.rating_count) FILTER (WHERE rating.source='imdb') AS imdb_votes
  FROM movie_ratings rating
  JOIN movie_metadata_cache film ON film.provider='tmdb' AND film.locale='fr-FR' AND film.provider_movie_id=rating.tmdb_id
  WHERE (rating.kind='press' OR rating.rating_count>=$2) AND film.provider_movie_id IN (SELECT source.metadata_movie_id FROM movies movie
    JOIN movie_matches source ON source.source_provider=movie.provider AND source.source_movie_id=movie.provider_id AND source.metadata_provider='tmdb' AND source.status='matched'
    WHERE movie.generation_id=(SELECT version FROM schedule_snapshot))
  GROUP BY film.provider_movie_id, film.release_date
)
(SELECT tmdb_id, false FROM rated WHERE release_date BETWEEN $1::date-$3::int AND $1::date AND ratings>=5 ORDER BY known DESC, tmdb_id LIMIT $5)
UNION ALL
(SELECT tmdb_id, true FROM rated WHERE release_date<$1::date-$4::int AND ratings>=2 AND imdb_votes IS NOT NULL ORDER BY imdb_votes DESC, tmdb_id LIMIT 1)`,
		now, exampleMinVotes, exampleRecentDays, exampleOldDays, exampleCandidates)
	if err != nil {
		return nil, failed
	}
	type candidate struct {
		TMDBID int64
		Old    bool
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
	if err != nil {
		return nil, failed
	}
	ids := make([]int64, len(candidates))
	for i, film := range candidates {
		ids[i] = film.TMDBID
	}
	found, err := s.published(ctx, ids, false)
	if err != nil {
		return nil, failed
	}
	recent, old := []Example{}, []Example{}
	for _, film := range candidates {
		example := Example{TMDBID: film.TMDBID, Ratings: found[film.TMDBID]}
		if film.Old {
			old = append(old, example)
		} else {
			recent = append(recent, example)
		}
	}
	// Stable: the best known film first among equals.
	slices.SortStableFunc(recent, func(a, b Example) int {
		return cmp.Compare(spread(b.Ratings), spread(a.Ratings))
	})
	return append(recent[:min(len(recent), recentExamples)], old...), nil
}

// spread is the distance between the lowest and the highest rating, out of 10.
func spread(ratings []Published) float64 {
	low, high := 10.0, 0.0
	for _, rating := range ratings {
		score := rating.Score * 10 / float64(rating.Scale)
		low, high = min(low, score), max(high, score)
	}
	return math.Round((high-low)*100) / 100
}
