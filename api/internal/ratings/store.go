package ratings

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store keeps the ratings, the last check of each film and the runs planned.
type Store struct {
	Pool *pgxpool.Pool

	indexLock sync.Mutex
	index     Index
	indexedAt time.Time
}

// claim reserves a due run for this replica until the lease ends, so an
// interrupted run starts again soon and resumes with the films still due.
// It returns the run opened, 0 when none is due.
func (s *Store) claim(ctx context.Context, source string, now time.Time) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `WITH claimed AS (
  INSERT INTO rating_source_state AS state (source, next_run_at) VALUES ($1,$3)
  ON CONFLICT (source) DO UPDATE SET next_run_at=excluded.next_run_at WHERE state.next_run_at<=$2
  RETURNING source
)
INSERT INTO rating_runs (source, started_at) SELECT source, $2 FROM claimed RETURNING id`, source, now, now.Add(leasePeriod)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, errors.New("claim rating run failed")
	}
	return id, nil
}

// progress records how many films a run has to read and what it found so far.
func (s *Store) progress(ctx context.Context, run int64, films int, counts statusCounts) error {
	if _, err := s.Pool.Exec(ctx, progressSQL, run, films, counts[Rated], counts[Unrated], counts[NotFound], counts[Mismatch], counts[Failed]); err != nil {
		return errors.New("save rating run failed")
	}
	return nil
}

const progressSQL = `UPDATE rating_runs SET films=$2, rated=$3, unrated=$4, not_found=$5, mismatch=$6, failed=$7 WHERE id=$1`

// finish closes a run, plans the next one and forgets the oldest.
func (s *Store) finish(ctx context.Context, source string, run int64, now, next time.Time, outcome Outcome, films int, counts statusCounts) error {
	batch := &pgx.Batch{}
	batch.Queue(`UPDATE rating_source_state SET next_run_at=$3, last_success_at=CASE WHEN $4 THEN $2 ELSE last_success_at END WHERE source=$1`, source, now, next, outcome == Succeeded)
	batch.Queue(progressSQL, run, films, counts[Rated], counts[Unrated], counts[NotFound], counts[Mismatch], counts[Failed])
	batch.Queue(`UPDATE rating_runs SET finished_at=GREATEST(started_at,$2), outcome=$3 WHERE id=$1`, run, now, outcome)
	batch.Queue(`DELETE FROM rating_runs WHERE source=$1 AND started_at<$2`, source, now.Add(-runHistory))
	// One implicit transaction: a failure saves nothing.
	if err := s.Pool.SendBatch(ctx, batch).Close(); err != nil {
		return errors.New("plan rating run failed")
	}
	return nil
}

// screenedFilms are the TMDB films of the published schedule.
const screenedFilms = `SELECT source.metadata_movie_id FROM movies movie
    JOIN movie_matches source ON source.source_provider=movie.provider AND source.source_movie_id=movie.provider_id AND source.metadata_provider='tmdb' AND source.status='matched'
    WHERE movie.generation_id=(SELECT version FROM schedule_snapshot)`

// films lists the films of the published schedule to read on a source: all of
// them, or those whose check is due, newest first.
func (s *Store) films(ctx context.Context, source string, now time.Time, all bool) ([]Film, error) {
	failed := errors.New("read films to rate failed")
	rows, err := s.Pool.Query(ctx, `SELECT film.provider_movie_id, film.localized_title, film.provider_title, film.release_date, film.runtime_minutes,
  ARRAY(SELECT director->>'name' FROM jsonb_array_elements(film.directors) director),
  EXISTS(SELECT 1 FROM movie_ratings rating WHERE rating.tmdb_id=film.provider_movie_id AND rating.source=$1)
FROM movie_metadata_cache film
LEFT JOIN movie_rating_checks last ON last.tmdb_id=film.provider_movie_id AND last.source=$1
WHERE film.provider='tmdb' AND film.locale='fr-FR' AND ($3 OR last.next_check_at IS NULL OR last.next_check_at<=$2)
  AND film.provider_movie_id IN (`+screenedFilms+`)
ORDER BY film.release_date DESC NULLS LAST, film.provider_movie_id`, source, now, all)
	if err != nil {
		return nil, failed
	}
	films, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Film, error) {
		var film Film
		var release *time.Time
		err := row.Scan(&film.TMDBID, &film.Title, &film.OriginalTitle, &release, &film.Runtime, &film.Directors, &film.rated)
		if release != nil {
			film.ReleaseDate = *release
		}
		return film, err
	})
	if err != nil {
		return nil, failed
	}
	return films, nil
}

// filmCheck is a result with the date of the next one.
type filmCheck struct {
	Result
	next time.Time
}

// save records checks and extends the lease. A film's ratings are replaced as a
// whole, so a withdrawn one disappears; a failed check changes none. A detail
// that could not be read keeps its previous value.
func (s *Store) save(ctx context.Context, source string, checks []filmCheck, now time.Time) error {
	failed := errors.New("save ratings failed")
	batch := &pgx.Batch{}
	for _, c := range checks {
		batch.Queue(`INSERT INTO movie_rating_checks (tmdb_id, source, site_id, status, checked_at, next_check_at) VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (tmdb_id, source) DO UPDATE SET site_id=excluded.site_id, status=excluded.status, checked_at=excluded.checked_at, next_check_at=excluded.next_check_at`,
			c.TMDBID, source, c.SiteID, c.Status, now, c.next)
		if c.Status == Failed {
			continue
		}
		kinds := []string{}
		for _, rating := range c.Ratings {
			kinds = append(kinds, string(rating.Kind))
			batch.Queue(`INSERT INTO movie_ratings (tmdb_id, source, kind, score, scale, rating_count, breakdown, observed_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
ON CONFLICT (tmdb_id, source, kind) DO UPDATE SET score=excluded.score, scale=excluded.scale, rating_count=excluded.rating_count, breakdown=COALESCE(excluded.breakdown, movie_ratings.breakdown), observed_at=excluded.observed_at`,
				c.TMDBID, source, rating.Kind, rating.Score, rating.Scale, rating.Count, rating.breakdown(), now)
		}
		batch.Queue(`DELETE FROM movie_ratings WHERE tmdb_id=$1 AND source=$2 AND kind<>ALL($3::text[])`, c.TMDBID, source, kinds)
	}
	batch.Queue(`UPDATE rating_source_state SET next_run_at=GREATEST(next_run_at,$2) WHERE source=$1`, source, now.Add(leasePeriod))
	// One implicit transaction: a failure saves nothing.
	if err := s.Pool.SendBatch(ctx, batch).Close(); err != nil {
		return failed
	}
	return nil
}
