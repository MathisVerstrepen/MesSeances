package enrichment

import (
	"context"
	"fmt"
	"time"
)

// UnresolvedMovies lists the active schedule's movies without a confirmed or
// rejected TMDB decision, then the public movie sources no matcher run ever
// evaluated. A sync only offers its own dataset to the matcher, so a movie
// that left the schedule before its first evaluation (a run stopped by its
// deadline, a single showing) is otherwise never matched and keeps a public
// page of its own. Its title, runtime, genres and showing times come from the
// public source and the screening history.
func (s *PostgresStore) UnresolvedMovies(ctx context.Context) ([]Movie, error) {
	rows, err := s.pool.Query(ctx, `WITH active AS (
    SELECT m.provider, m.provider_id, m.title, m.runtime_minutes, m.source_genres, MIN(st.start_time) AS first_showing, MAX(st.start_time) AS last_showing
    FROM movies m
    JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
    LEFT JOIN movie_matches mm ON mm.source_provider=m.provider AND mm.source_movie_id=m.provider_id AND mm.metadata_provider='tmdb'
    JOIN showtimes st ON st.generation_id=m.generation_id AND st.provider=m.provider AND st.movie_provider_id=m.provider_id
    WHERE (mm.status IS NULL OR mm.status IN ('unmatched', 'review_required'))
      AND NOT EXISTS (SELECT 1 FROM local_movie_group_members lmgm WHERE lmgm.source_provider=m.provider AND lmgm.source_movie_id=m.provider_id)
    GROUP BY m.provider, m.provider_id, m.title, m.runtime_minutes, m.source_genres
), never_evaluated AS (
    SELECT source.source_provider, source.source_movie_id, source.title, source.runtime_minutes, source.genres, MIN(history.start_time), MAX(history.start_time)
    FROM public_movie_sources source
    LEFT JOIN screening_history_showtimes history ON history.provider=source.source_provider AND history.movie_provider_id=source.source_movie_id
    WHERE NOT EXISTS (SELECT 1 FROM movie_matches mm WHERE mm.source_provider=source.source_provider AND mm.source_movie_id=source.source_movie_id AND mm.metadata_provider='tmdb')
      AND NOT EXISTS (SELECT 1 FROM local_movie_group_members lmgm WHERE lmgm.source_provider=source.source_provider AND lmgm.source_movie_id=source.source_movie_id)
      AND NOT EXISTS (SELECT 1 FROM active WHERE active.provider=source.source_provider AND active.provider_id=source.source_movie_id)
    GROUP BY source.source_provider, source.source_movie_id, source.title, source.runtime_minutes, source.genres
)
SELECT * FROM active
UNION ALL
SELECT * FROM never_evaluated
ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("read unresolved movies failed")
	}
	defer rows.Close()
	movies := make([]Movie, 0)
	for rows.Next() {
		var movie Movie
		var first, last *time.Time
		if err := rows.Scan(&movie.SourceProvider, &movie.ProviderID, &movie.Title, &movie.RuntimeMinutes, &movie.Genres, &first, &last); err != nil {
			return nil, fmt.Errorf("read unresolved movies failed")
		}
		if first != nil {
			movie.FirstShowingAt = *first
		}
		if last != nil {
			movie.LastShowingAt = *last
		}
		movies = append(movies, movie)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read unresolved movies failed")
	}
	return movies, nil
}
