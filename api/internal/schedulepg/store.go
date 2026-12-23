package schedulepg

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/schedule"
)

const snapshotWriterLockID int64 = 6211428337968315

type Store struct {
	pool            *pgxpool.Pool
	historyCalls    atomic.Int32
	activityCalls   atomic.Int32
	historyVerified atomic.Pointer[historyVerified]
}

var _ schedule.SnapshotReader = (*Store)(nil)
var _ schedule.SnapshotWriter = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) CurrentRevision(ctx context.Context) (schedule.SnapshotRevision, error) {
	return readSnapshotRevision(ctx, s.pool)
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readSnapshotRevision(ctx context.Context, db rowQuerier) (schedule.SnapshotRevision, error) {
	var revision schedule.SnapshotRevision
	err := db.QueryRow(ctx, `SELECT COALESCE(s.version,0), e.version, l.version, t.version FROM movie_enrichment_state e CROSS JOIN theater_location_state l CROSS JOIN theater_technology_state t LEFT JOIN schedule_snapshot s ON s.singleton WHERE e.singleton AND l.singleton AND (s.version IS NOT NULL OR EXISTS(SELECT 1 FROM tmdb_upcoming_state WHERE singleton) OR EXISTS(SELECT 1 FROM tmdb_catalog_imports))`).Scan(&revision.ScheduleVersion, &revision.EnrichmentVersion, &revision.TheaterLocationVersion, &revision.TheaterTechnologyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return schedule.SnapshotRevision{}, schedule.ErrNoCompleteSnapshot
	}
	if err != nil {
		return schedule.SnapshotRevision{}, fmt.Errorf("read schedule snapshot revision failed")
	}
	if revision.ScheduleVersion < 0 || revision.EnrichmentVersion < 0 || revision.TheaterLocationVersion < 0 || revision.TheaterTechnologyVersion < 0 || revision.ScheduleVersion == 0 && revision.EnrichmentVersion == 0 {
		return schedule.SnapshotRevision{}, fmt.Errorf("invalid schedule snapshot revision")
	}
	return revision, nil
}

func (s *Store) CurrentVersion(ctx context.Context) (int64, error) {
	revision, err := s.CurrentRevision(ctx)
	return revision.ScheduleVersion, err
}

// MoviePosters returns the posters of a provider's published movies by movie ID.
func (s *Store) MoviePosters(ctx context.Context, provider schedule.Provider) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT m.provider_id, m.poster_url FROM movies m JOIN schedule_snapshot s ON s.singleton AND s.version=m.generation_id WHERE m.provider=$1 AND m.poster_url<>''`, string(provider))
	if err != nil {
		return nil, fmt.Errorf("read movie posters failed")
	}
	defer rows.Close()
	posters := map[string]string{}
	for rows.Next() {
		var id, poster string
		if rows.Scan(&id, &poster) != nil {
			return nil, fmt.Errorf("read movie posters failed")
		}
		posters[id] = poster
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read movie posters failed")
	}
	return posters, nil
}

func rollbackScheduleTx(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}
