package senscritique

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store keeps the resolved IDs with the cached TMDB metadata.
type Store struct{ Pool *pgxpool.Pool }

// claim reserves a due run for this replica. The reservation expires, so an
// interrupted run starts again later.
func (s *Store) claim(ctx context.Context, now time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE senscritique_sync_state SET next_run_at=$2 WHERE singleton AND next_run_at<=$1`, now, now.Add(claimPeriod))
	if err != nil {
		return false, errors.New("claim SensCritique run failed")
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) postpone(ctx context.Context, until time.Time) error {
	if _, err := s.Pool.Exec(ctx, `UPDATE senscritique_sync_state SET next_run_at=$1 WHERE singleton`, until); err != nil {
		return errors.New("postpone SensCritique run failed")
	}
	return nil
}

func (s *Store) films(ctx context.Context) ([]Film, error) {
	rows, err := s.Pool.Query(ctx, `SELECT provider_movie_id, localized_title FROM movie_metadata_cache WHERE provider='tmdb' AND locale='fr-FR'`)
	if err != nil {
		return nil, errors.New("read SensCritique films failed")
	}
	films, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Film])
	if err != nil {
		return nil, errors.New("read SensCritique films failed")
	}
	return films, nil
}

// publish replaces the ID of every film read by the run. An ID that no longer
// resolves is cleared: a new homonym means the earlier match may be wrong.
func (s *Store) publish(ctx context.Context, films []Film, resolved map[int64]int64, now time.Time) (int64, error) {
	failed := errors.New("publish SensCritique IDs failed")
	tmdbIDs := make([]int64, len(films))
	ids := make([]int64, len(films))
	for i, film := range films {
		tmdbIDs[i], ids[i] = film.TMDBID, resolved[film.TMDBID]
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, failed
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// Same lock, taken first, as every other schedule and enrichment writer.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(6211428337968315)`); err != nil {
		return 0, failed
	}
	tag, err := tx.Exec(ctx, `UPDATE movie_metadata_cache cache SET senscritique_id=NULLIF(film.senscritique_id,0)
FROM unnest($1::bigint[],$2::bigint[]) AS film(tmdb_id,senscritique_id)
WHERE cache.provider='tmdb' AND cache.locale='fr-FR' AND cache.provider_movie_id=film.tmdb_id
  AND cache.senscritique_id IS DISTINCT FROM NULLIF(film.senscritique_id,0)`, tmdbIDs, ids)
	if err != nil {
		return 0, failed
	}
	if tag.RowsAffected() > 0 {
		if _, err := tx.Exec(ctx, `UPDATE movie_enrichment_state SET version=version+1 WHERE singleton`); err != nil {
			return 0, failed
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE senscritique_sync_state SET next_run_at=$2, last_success_at=$1 WHERE singleton`, now, now.Add(runPeriod)); err != nil {
		return 0, failed
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, failed
	}
	return tag.RowsAffected(), nil
}
