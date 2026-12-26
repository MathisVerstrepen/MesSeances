package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/schedule"
)

// pendingMatchesSQL selects as pending the identity of every source movie of the
// active schedule with review state $1, optionally searched by $2 or by the TMDB
// ID $3, with its canonical public page c.
//
// An undecided movie is left out when its page is settled: another source of
// that page is matched on TMDB or belongs to a local movie group. The event
// grouping of publicmoviepg attached the movie to it, and nothing is left to
// decide. A page shared only by undecided sources is not settled.
const pendingMatchesSQL = `WITH settled AS MATERIALIZED (
    SELECT DISTINCT coalesce(settled_p.redirect_to_id,settled_p.id) AS id
    FROM public_movie_sources settled_s JOIN public_movies settled_p ON settled_p.id=settled_s.public_movie_id
    WHERE EXISTS (SELECT 1 FROM local_movie_group_members settled_l
            WHERE settled_l.source_provider=settled_s.source_provider AND settled_l.source_movie_id=settled_s.source_movie_id)
       OR EXISTS (SELECT 1 FROM movie_matches settled_m
            WHERE settled_m.source_provider=settled_s.source_provider AND settled_m.source_movie_id=settled_s.source_movie_id
              AND settled_m.metadata_provider='tmdb' AND settled_m.status='matched')
), pending AS MATERIALIZED (
    SELECT m.generation_id, m.provider, m.provider_id, m.title, c.id AS movie_id, c.updated_at AS movie_updated_at
    FROM movies m JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
    LEFT JOIN movie_matches mm ON mm.source_provider=m.provider AND mm.source_movie_id=m.provider_id AND mm.metadata_provider='tmdb'
    LEFT JOIN movie_metadata_cache cache ON cache.provider='tmdb' AND cache.provider_movie_id=mm.metadata_movie_id AND cache.locale='fr-FR'
    LEFT JOIN public_movie_sources nf_s ON nf_s.source_provider=m.provider AND nf_s.source_movie_id=m.provider_id
    LEFT JOIN public_movies nf_p ON nf_p.id=nf_s.public_movie_id
    LEFT JOIN public_movies c ON c.id=coalesce(nf_p.redirect_to_id,nf_p.id)` + schedule.NonFilmOverrideJoinSQL + `
    WHERE (($1 IN ('unresolved', 'non_film') AND (mm.status IS NULL OR mm.status IN ('review_required', 'unmatched')))
        OR ($1='rejected' AND mm.status='rejected')
        OR ($1='matched' AND mm.status='matched'))
      AND NOT EXISTS (SELECT 1 FROM local_movie_group_members lmgm WHERE lmgm.source_provider=m.provider AND lmgm.source_movie_id=m.provider_id)
      AND ($1<>'unresolved' OR ` + schedule.TMDBPageSQL + `)
      AND ($1<>'non_film' OR ` + schedule.PublicNonFilmPageSQL + `)
      AND ($1 NOT IN ('unresolved','non_film') OR NOT EXISTS (SELECT 1 FROM settled WHERE settled.id=c.id))
      AND ($2::text='' OR strpos(lower(m.title), lower($2)) > 0
           OR strpos(lower(COALESCE(cache.localized_title, '')), lower($2)) > 0
           OR strpos(lower(COALESCE(cache.provider_title, '')), lower($2)) > 0
           OR strpos(lower(m.provider_id), lower($2)) > 0
           OR ($3::bigint IS NOT NULL AND mm.metadata_movie_id=$3))
)
`

func validPendingMatchSearch(filter PendingMatchFilter, search string) bool {
	return filter.valid() && (search == "" || filter == PendingMatchFilterMatched && strings.TrimSpace(search) == search && utf8.ValidString(search) && utf8.RuneCountInString(search) <= 1024)
}

func pendingMatchArgs(filter PendingMatchFilter, search string) []any {
	var exactTMDBID *int64
	if id, ok := exactTMDBSearchID(search); ok {
		exactTMDBID = &id
	}
	return []any{string(filter), search, exactTMDBID}
}

// PendingMatchCount is the number of movies PendingMatches pages through.
func (s *PostgresStore) PendingMatchCount(ctx context.Context, filter PendingMatchFilter, search string) (int, error) {
	if !validPendingMatchSearch(filter, search) {
		return 0, fmt.Errorf("invalid review search")
	}
	var total int
	if err := s.pool.QueryRow(ctx, pendingMatchesSQL+"SELECT count(*) FROM pending", pendingMatchArgs(filter, search)...).Scan(&total); err != nil {
		return 0, fmt.Errorf("count pending movie matches failed")
	}
	return total, nil
}

func (s *PostgresStore) PendingMatches(ctx context.Context, filter PendingMatchFilter, search string, limit, offset int) ([]PendingMatch, error) {
	if !validPendingMatchSearch(filter, search) || limit < 1 || limit > 100 || offset < 0 {
		return nil, fmt.Errorf("invalid review pagination")
	}
	// The page is cut before its screenings are read: only its movies need them.
	rows, err := s.pool.Query(ctx, pendingMatchesSQL+`, listed AS MATERIALIZED (
    SELECT * FROM pending ORDER BY LOWER(title), provider, provider_id LIMIT $4 OFFSET $5
)
SELECT m.provider, m.provider_id, m.title, m.runtime_minutes, COALESCE(m.poster_url, ''), COALESCE(m.source_overview, ''), m.source_release_date, m.source_genres,
       COALESCE(mm.status, 'review_required'), COALESCE(mm.candidates, '[]'::jsonb), mm.evaluated_at,
       mm.updated_at, mm.metadata_movie_id, mm.score, cache.localized_title, cache.provider_title, cache.runtime_minutes, cache.poster_url,
       COALESCE(screening.booking_url, ''), COALESCE(screening.provider_showing_id, ''), COALESCE(screening.theater_provider_id, ''),
       listed.movie_id, listed.movie_updated_at, upcoming.showtime_count,
       screening.start_time, screening.language, screening.theater_name, screening.city
FROM listed JOIN movies m ON m.generation_id=listed.generation_id AND m.provider=listed.provider AND m.provider_id=listed.provider_id
LEFT JOIN movie_matches mm ON mm.source_provider=m.provider AND mm.source_movie_id=m.provider_id AND mm.metadata_provider='tmdb'
LEFT JOIN movie_metadata_cache cache ON cache.provider='tmdb' AND cache.provider_movie_id=mm.metadata_movie_id AND cache.locale='fr-FR'
LEFT JOIN LATERAL (
    SELECT st.booking_url, st.provider_showing_id, t.provider_id AS theater_provider_id, st.start_time, st.language, t.name AS theater_name, t.city
    FROM showtimes st JOIN theaters t ON t.generation_id=st.generation_id AND t.id=st.theater_id AND t.provider=st.provider
    WHERE st.generation_id=m.generation_id AND st.provider=m.provider AND st.movie_provider_id=m.provider_id
    ORDER BY (st.start_time >= CURRENT_TIMESTAMP) DESC,
             CASE WHEN st.start_time >= CURRENT_TIMESTAMP THEN st.start_time END ASC,
             st.start_time DESC, st.id
    LIMIT 1
) screening ON true
CROSS JOIN LATERAL (
    SELECT count(*) AS showtime_count FROM showtimes st
    WHERE st.generation_id=m.generation_id AND st.provider=m.provider AND st.movie_provider_id=m.provider_id AND st.start_time >= CURRENT_TIMESTAMP
) upcoming
ORDER BY LOWER(m.title), m.provider, m.provider_id`, append(pendingMatchArgs(filter, search), limit, offset)...)
	if err != nil {
		return nil, fmt.Errorf("read pending movie matches failed")
	}
	defer rows.Close()
	items := make([]PendingMatch, 0)
	for rows.Next() {
		var item PendingMatch
		var candidates []byte
		var updatedAt, movieUpdatedAt, startTime *time.Time
		var metadataMovieID, movieID *int64
		var score *float64
		var localizedTitle, providerTitle, posterURL *string
		var language, theaterName, city *string
		var releaseDate *time.Time
		var runtime *int
		if err := rows.Scan(&item.SourceProvider, &item.SourceMovieID, &item.SourceTitle, &item.SourceRuntimeMinutes, &item.SourcePosterURL, &item.SourceOverview, &releaseDate, &item.SourceGenres,
			&item.Status, &candidates, &item.EvaluatedAt, &updatedAt, &metadataMovieID, &score, &localizedTitle, &providerTitle, &runtime, &posterURL,
			&item.SourceDetailURL, &item.sourceShowingID, &item.sourceTheaterID,
			&movieID, &movieUpdatedAt, &item.ShowtimeCount, &startTime, &language, &theaterName, &city); err != nil || json.Unmarshal(candidates, &item.Candidates) != nil {
			return nil, fmt.Errorf("read pending movie matches failed")
		}
		if releaseDate != nil {
			item.SourceReleaseDate = releaseDate.Format(time.DateOnly)
		}
		if movieID != nil && movieUpdatedAt != nil {
			utc := movieUpdatedAt.UTC()
			item.MovieID, item.MovieUpdatedAt = strconv.FormatInt(*movieID, 10), &utc
		}
		// Without an upcoming screening, the last one only gives the booking link.
		if item.ShowtimeCount > 0 && startTime != nil && language != nil && theaterName != nil && city != nil {
			item.NextShowtime = &PendingShowtime{StartTime: startTime.UTC(), Language: *language, TheaterName: *theaterName, City: *city}
		}
		if item.Status == StatusRejected && updatedAt != nil {
			utc := updatedAt.UTC()
			item.UpdatedAt = &utc
		}
		if item.Status == StatusMatched {
			if updatedAt == nil || metadataMovieID == nil || score == nil {
				return nil, fmt.Errorf("read pending movie matches failed")
			}
			utc := updatedAt.UTC()
			item.UpdatedAt = &utc
			current := Candidate{ID: *metadataMovieID, Title: fmt.Sprintf("TMDB #%d", *metadataMovieID)}
			current.Score = *score
			if localizedTitle != nil {
				current.Title = *localizedTitle
			}
			if providerTitle != nil {
				current.OriginalTitle = *providerTitle
			}
			if runtime != nil {
				current.Runtime = *runtime
			}
			if posterURL != nil {
				current.PosterURL = *posterURL
			}
			item.CurrentMatch = &current
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read pending movie matches failed")
	}
	return items, nil
}

// nextPendingMatchesSQL orders the whole list by next screening. A movie without
// any comes last.
const nextPendingMatchesSQL = pendingMatchesSQL + `
SELECT count(*) OVER (), m.provider, m.provider_id, m.title, COALESCE(m.poster_url, ''), screening.start_time, COALESCE(screening.city, '')
FROM pending JOIN movies m ON m.generation_id=pending.generation_id AND m.provider=pending.provider AND m.provider_id=pending.provider_id
LEFT JOIN LATERAL (
    SELECT st.start_time, t.city
    FROM showtimes st JOIN theaters t ON t.generation_id=st.generation_id AND t.id=st.theater_id AND t.provider=st.provider
    WHERE st.generation_id=m.generation_id AND st.provider=m.provider AND st.movie_provider_id=m.provider_id AND st.start_time >= CURRENT_TIMESTAMP
    ORDER BY st.start_time, st.id
    LIMIT 1
) screening ON true
ORDER BY screening.start_time NULLS LAST, LOWER(m.title), m.provider, m.provider_id
LIMIT $4`

func (s *PostgresStore) NextPendingMatches(ctx context.Context, filter PendingMatchFilter, limit int) (PendingMatchQueue, error) {
	if !filter.valid() || limit < 1 || limit > 100 {
		return PendingMatchQueue{}, fmt.Errorf("invalid review pagination")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return PendingMatchQueue{}, fmt.Errorf("begin next pending movie matches failed")
	}
	defer rollback(tx)
	// The planner overestimates the screenings: compiling took half of the read.
	if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		return PendingMatchQueue{}, fmt.Errorf("prepare next pending movie matches failed")
	}
	rows, err := tx.Query(ctx, nextPendingMatchesSQL, append(pendingMatchArgs(filter, ""), limit)...)
	if err != nil {
		return PendingMatchQueue{}, fmt.Errorf("read next pending movie matches failed")
	}
	defer rows.Close()
	queue := PendingMatchQueue{Items: []QueuedMatch{}}
	for rows.Next() {
		var item QueuedMatch
		if err := rows.Scan(&queue.Total, &item.SourceProvider, &item.SourceMovieID, &item.SourceTitle, &item.SourcePosterURL, &item.StartTime, &item.City); err != nil {
			return PendingMatchQueue{}, fmt.Errorf("read next pending movie matches failed")
		}
		if item.StartTime != nil {
			utc := item.StartTime.UTC()
			item.StartTime = &utc
		}
		queue.Items = append(queue.Items, item)
	}
	if rows.Err() != nil {
		return PendingMatchQueue{}, fmt.Errorf("read next pending movie matches failed")
	}
	return queue, nil
}

func exactTMDBSearchID(search string) (int64, bool) {
	if search == "" || search[0] < '1' || search[0] > '9' {
		return 0, false
	}
	id, err := strconv.ParseInt(search, 10, 64)
	if err != nil || strconv.FormatInt(id, 10) != search {
		return 0, false
	}
	return id, true
}

func (s *PostgresStore) CorrectionSource(ctx context.Context, sourceProvider, sourceMovieID string, replacementID int64, expectedUpdatedAt time.Time) (int, error) {
	if replacementID <= 0 || expectedUpdatedAt.IsZero() {
		return 0, ErrReviewConflict
	}
	merged, err := isLocallyMerged(ctx, s.pool, sourceProvider, sourceMovieID)
	if err != nil {
		return 0, err
	}
	if merged {
		return 0, ErrReviewConflict
	}
	var status, normalizedTitle, currentTitle string
	var metadataMovieID int64
	var sourceRuntime, currentRuntime int
	var updatedAt time.Time
	err = s.pool.QueryRow(ctx, `SELECT mm.status, COALESCE(mm.metadata_movie_id, 0), mm.normalized_source_title, mm.source_runtime_minutes, mm.updated_at, m.title, m.runtime_minutes
FROM movie_matches mm JOIN movies m ON m.provider=mm.source_provider AND m.provider_id=mm.source_movie_id
JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
WHERE mm.source_provider=$1 AND mm.source_movie_id=$2 AND mm.metadata_provider='tmdb'`, sourceProvider, sourceMovieID).Scan(&status, &metadataMovieID, &normalizedTitle, &sourceRuntime, &updatedAt, &currentTitle, &currentRuntime)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrReviewNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("read correction source failed")
	}
	if !validCorrectionSource(status, metadataMovieID, replacementID, normalizedTitle, sourceRuntime, updatedAt, currentTitle, currentRuntime, expectedUpdatedAt, 0) {
		return 0, ErrReviewConflict
	}
	return sourceRuntime, nil
}

func (s *PostgresStore) CorrectReview(ctx context.Context, sourceProvider, sourceMovieID string, replacementID int64, expectedUpdatedAt time.Time, metadata Metadata, fallbackRuntime int, now time.Time) error {
	if !validCorrectionRequest(replacementID, expectedUpdatedAt, metadata, fallbackRuntime, now) {
		return fmt.Errorf("invalid review correction")
	}
	return s.withWriteTransaction(ctx, "begin review correction failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		if merged, err := isLocallyMerged(ctx, tx, sourceProvider, sourceMovieID); err != nil {
			return nil, err
		} else if merged {
			return nil, ErrReviewConflict
		}
		var status, normalizedTitle, currentTitle string
		var metadataMovieID int64
		var sourceRuntime, currentRuntime int
		var updatedAt time.Time
		err := tx.QueryRow(ctx, `SELECT mm.status, COALESCE(mm.metadata_movie_id, 0), mm.normalized_source_title, mm.source_runtime_minutes, mm.updated_at, m.title, m.runtime_minutes
FROM movie_matches mm JOIN movies m ON m.provider=mm.source_provider AND m.provider_id=mm.source_movie_id
JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
WHERE mm.source_provider=$1 AND mm.source_movie_id=$2 AND mm.metadata_provider='tmdb' FOR UPDATE OF mm, m`, sourceProvider, sourceMovieID).Scan(&status, &metadataMovieID, &normalizedTitle, &sourceRuntime, &updatedAt, &currentTitle, &currentRuntime)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrReviewNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("lock correction source failed")
		}
		if !validCorrectionSource(status, metadataMovieID, replacementID, normalizedTitle, sourceRuntime, updatedAt, currentTitle, currentRuntime, expectedUpdatedAt, fallbackRuntime) {
			return nil, ErrReviewConflict
		}
		if err := writeMetadata(ctx, tx, metadata); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE movie_matches SET status='matched', metadata_movie_id=$3, score=1, evaluated_at=$4, retry_after=$5, updated_at=$4, decision_origin='admin'
WHERE source_provider=$1 AND source_movie_id=$2 AND metadata_provider='tmdb'`, sourceProvider, sourceMovieID, replacementID, now, metadata.RefreshAfter); err != nil {
			return nil, fmt.Errorf("write corrected match failed")
		}
		return &writeFinalization{
			reconcileError: "reconcile public movies after review correction",
			advanceVersion: true,
			mapCommitError: func(error) error { return fmt.Errorf("commit reviewed match failed") },
		}, nil
	})
}

// UnmatchReview marks an already matched source movie as non-TMDB, such as a
// live show matched to an older production. Like any rejection, the
// administrator's decision sticks while the source title and runtime last.
func (s *PostgresStore) UnmatchReview(ctx context.Context, sourceProvider, sourceMovieID string, expectedUpdatedAt, now time.Time) error {
	if expectedUpdatedAt.IsZero() || now.IsZero() {
		return fmt.Errorf("invalid review unmatch")
	}
	return s.withWriteTransaction(ctx, "begin review unmatch failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		if merged, err := isLocallyMerged(ctx, tx, sourceProvider, sourceMovieID); err != nil {
			return nil, err
		} else if merged {
			return nil, ErrReviewConflict
		}
		var status, normalizedTitle, currentTitle string
		var sourceRuntime, currentRuntime int
		var updatedAt time.Time
		err := tx.QueryRow(ctx, `SELECT mm.status, mm.normalized_source_title, mm.source_runtime_minutes, mm.updated_at, m.title, m.runtime_minutes
FROM movie_matches mm JOIN movies m ON m.provider=mm.source_provider AND m.provider_id=mm.source_movie_id
JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
WHERE mm.source_provider=$1 AND mm.source_movie_id=$2 AND mm.metadata_provider='tmdb' FOR UPDATE OF mm, m`, sourceProvider, sourceMovieID).Scan(&status, &normalizedTitle, &sourceRuntime, &updatedAt, &currentTitle, &currentRuntime)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrReviewNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("lock unmatched source failed")
		}
		if !validUnmatchSource(status, normalizedTitle, sourceRuntime, updatedAt, currentTitle, currentRuntime, expectedUpdatedAt) {
			return nil, ErrReviewConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE movie_matches SET status='rejected', metadata_movie_id=NULL, score=NULL, evaluated_at=$3, retry_after=$3, updated_at=$3, decision_origin='admin'
WHERE source_provider=$1 AND source_movie_id=$2 AND metadata_provider='tmdb'`, sourceProvider, sourceMovieID, now); err != nil {
			return nil, fmt.Errorf("write unmatched source failed")
		}
		return &writeFinalization{
			reconcileError: "reconcile public movies after review unmatch",
			advanceVersion: true,
			mapCommitError: func(error) error { return fmt.Errorf("commit reviewed match failed") },
		}, nil
	})
}

func validUnmatchSource(status, normalizedTitle string, sourceRuntime int, updatedAt time.Time, currentTitle string, currentRuntime int, expectedUpdatedAt time.Time) bool {
	return status == StatusMatched &&
		NormalizeTitle(currentTitle) == normalizedTitle &&
		currentRuntime == sourceRuntime &&
		updatedAt.Equal(expectedUpdatedAt)
}

func (s *PostgresStore) ReviewCandidate(ctx context.Context, sourceProvider, sourceMovieID string, candidateID int64) (Candidate, int, error) {
	merged, err := s.IsLocallyMerged(ctx, sourceProvider, sourceMovieID)
	if err != nil {
		return Candidate{}, 0, err
	}
	if merged {
		return Candidate{}, 0, ErrReviewConflict
	}
	var status, normalizedTitle, currentTitle string
	var sourceRuntime, currentRuntime int
	var raw []byte
	err = s.pool.QueryRow(ctx, `SELECT mm.status, mm.normalized_source_title, mm.source_runtime_minutes, mm.candidates, m.title, m.runtime_minutes
FROM movie_matches mm JOIN movies m ON m.provider=mm.source_provider AND m.provider_id=mm.source_movie_id
JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
WHERE mm.source_provider=$1 AND mm.source_movie_id=$2 AND mm.metadata_provider='tmdb'`, sourceProvider, sourceMovieID).Scan(&status, &normalizedTitle, &sourceRuntime, &raw, &currentTitle, &currentRuntime)
	if errors.Is(err, pgx.ErrNoRows) {
		if candidateID <= 0 {
			return Candidate{}, 0, ErrReviewConflict
		}
		if movieErr := s.pool.QueryRow(ctx, `SELECT m.title, m.runtime_minutes FROM movies m JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version WHERE m.provider=$1 AND m.provider_id=$2`, sourceProvider, sourceMovieID).Scan(&currentTitle, &currentRuntime); errors.Is(movieErr, pgx.ErrNoRows) {
			return Candidate{}, 0, ErrReviewNotFound
		} else if movieErr != nil {
			return Candidate{}, 0, fmt.Errorf("read review candidate failed")
		}
		return Candidate{ID: candidateID, Score: 1}, currentRuntime, nil
	}
	if err != nil {
		return Candidate{}, 0, fmt.Errorf("read review candidate failed")
	}
	candidate, ok := validReviewCandidate(status, normalizedTitle, sourceRuntime, raw, currentTitle, currentRuntime, candidateID)
	if !ok {
		return Candidate{}, 0, ErrReviewConflict
	}
	return candidate, sourceRuntime, nil
}

func (s *PostgresStore) ApproveReview(ctx context.Context, sourceProvider, sourceMovieID string, candidateID int64, metadata Metadata, fallbackRuntime int, now time.Time) error {
	if !validApprovalRequest(candidateID, metadata, fallbackRuntime, now) {
		return fmt.Errorf("invalid review approval")
	}
	return s.withWriteTransaction(ctx, "begin review approval failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		if merged, err := isLocallyMerged(ctx, tx, sourceProvider, sourceMovieID); err != nil {
			return nil, err
		} else if merged {
			return nil, ErrReviewConflict
		}
		status, normalizedTitle, sourceRuntime, raw, currentTitle, currentRuntime, persisted, err := lockReview(ctx, tx, sourceProvider, sourceMovieID)
		if err != nil {
			return nil, err
		}
		candidate, ok := validReviewCandidate(status, normalizedTitle, sourceRuntime, raw, currentTitle, currentRuntime, candidateID)
		if !ok {
			return nil, ErrReviewConflict
		}
		if fallbackRuntime != 0 && sourceRuntime != fallbackRuntime {
			return nil, ErrReviewConflict
		}
		if err := writeMetadata(ctx, tx, metadata); err != nil {
			return nil, err
		}
		if persisted {
			if _, err := tx.Exec(ctx, `UPDATE movie_matches SET status='matched', metadata_movie_id=$3, score=$4, evaluated_at=$5, retry_after=$6, updated_at=$5, decision_origin='admin'
WHERE source_provider=$1 AND source_movie_id=$2 AND metadata_provider='tmdb'`, sourceProvider, sourceMovieID, candidateID, candidate.Score, now, metadata.RefreshAfter); err != nil {
				return nil, fmt.Errorf("write reviewed match failed")
			}
		} else {
			command, err := tx.Exec(ctx, `INSERT INTO movie_matches (source_provider, source_movie_id, metadata_provider, status, metadata_movie_id, score, normalized_source_title, source_runtime_minutes, candidates, evaluated_at, retry_after, updated_at, decision_origin)
VALUES ($1,$2,'tmdb','matched',$3,$4,$5,$6,$7,$8,$9,$8,'admin') ON CONFLICT DO NOTHING`, sourceProvider, sourceMovieID, candidateID, candidate.Score, normalizedTitle, sourceRuntime, raw, now, metadata.RefreshAfter)
			if err != nil {
				return nil, fmt.Errorf("write reviewed match failed")
			}
			if command.RowsAffected() == 0 {
				return nil, ErrReviewConflict
			}
		}
		return &writeFinalization{
			reconcileError: "reconcile public movies after review approval",
			advanceVersion: true,
			mapCommitError: func(error) error { return fmt.Errorf("commit reviewed match failed") },
		}, nil
	})
}

func validCorrectionRequest(replacementID int64, expectedUpdatedAt time.Time, metadata Metadata, fallbackRuntime int, now time.Time) bool {
	return replacementID > 0 &&
		!expectedUpdatedAt.IsZero() &&
		metadata.ProviderMovieID == replacementID &&
		validReviewRuntime(metadata.RuntimeMinutes, fallbackRuntime) &&
		!now.IsZero() &&
		validateMetadata(metadata) == nil
}

func validApprovalRequest(candidateID int64, metadata Metadata, fallbackRuntime int, now time.Time) bool {
	return metadata.ProviderMovieID == candidateID &&
		validReviewRuntime(metadata.RuntimeMinutes, fallbackRuntime) &&
		!now.IsZero() &&
		validateMetadata(metadata) == nil
}

func validReviewRuntime(metadataRuntime, fallbackRuntime int) bool {
	return fallbackRuntime >= 0 &&
		(fallbackRuntime == 0 || validRuntimeMinutes(fallbackRuntime) && metadataRuntime == fallbackRuntime)
}

// validCorrectionSource accepts the two settled decisions: a match, and a
// rejection taken before TMDB listed the film.
func validCorrectionSource(status string, metadataMovieID, replacementID int64, normalizedTitle string, sourceRuntime int, updatedAt time.Time, currentTitle string, currentRuntime int, expectedUpdatedAt time.Time, fallbackRuntime int) bool {
	return (status == StatusMatched || status == StatusRejected) &&
		metadataMovieID != replacementID &&
		NormalizeTitle(currentTitle) == normalizedTitle &&
		currentRuntime == sourceRuntime &&
		updatedAt.Equal(expectedUpdatedAt) &&
		(fallbackRuntime == 0 || sourceRuntime == fallbackRuntime)
}

func (s *PostgresStore) RejectReview(ctx context.Context, sourceProvider, sourceMovieID string, now time.Time) error {
	if now.IsZero() {
		return fmt.Errorf("invalid review rejection")
	}
	return s.withWriteTransaction(ctx, "begin review rejection failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		if merged, err := isLocallyMerged(ctx, tx, sourceProvider, sourceMovieID); err != nil {
			return nil, err
		} else if merged {
			return nil, ErrReviewConflict
		}
		status, normalizedTitle, sourceRuntime, raw, currentTitle, currentRuntime, persisted, err := lockReview(ctx, tx, sourceProvider, sourceMovieID)
		if err != nil {
			return nil, err
		}
		if _, ok := validReviewCandidate(status, normalizedTitle, sourceRuntime, raw, currentTitle, currentRuntime, 0); !ok {
			return nil, ErrReviewConflict
		}
		if persisted {
			if _, err := tx.Exec(ctx, `UPDATE movie_matches SET status='rejected', metadata_movie_id=NULL, score=NULL, evaluated_at=$3, retry_after=$3, updated_at=$3, decision_origin='admin'
WHERE source_provider=$1 AND source_movie_id=$2 AND metadata_provider='tmdb'`, sourceProvider, sourceMovieID, now); err != nil {
				return nil, fmt.Errorf("write rejected match failed")
			}
		} else {
			command, err := tx.Exec(ctx, `INSERT INTO movie_matches (source_provider, source_movie_id, metadata_provider, status, metadata_movie_id, score, normalized_source_title, source_runtime_minutes, candidates, evaluated_at, retry_after, updated_at, decision_origin)
VALUES ($1,$2,'tmdb','rejected',NULL,NULL,$3,$4,$5,$6,$6,$6,'admin') ON CONFLICT DO NOTHING`, sourceProvider, sourceMovieID, normalizedTitle, sourceRuntime, raw, now)
			if err != nil {
				return nil, fmt.Errorf("write rejected match failed")
			}
			if command.RowsAffected() == 0 {
				return nil, ErrReviewConflict
			}
		}
		return &writeFinalization{
			reconcileError: "reconcile public movies after review rejection",
			advanceVersion: true,
			mapCommitError: func(error) error { return fmt.Errorf("commit reviewed match failed") },
		}, nil
	})
}

func validReviewCandidate(status, normalizedTitle string, sourceRuntime int, raw []byte, currentTitle string, currentRuntime int, candidateID int64) (Candidate, bool) {
	assignable := status == StatusReviewRequired || status == StatusUnmatched
	if !assignable || !validRuntimeMinutes(sourceRuntime) || NormalizeTitle(currentTitle) != normalizedTitle || currentRuntime != sourceRuntime {
		return Candidate{}, false
	}
	var candidates []Candidate
	if json.Unmarshal(raw, &candidates) != nil {
		return Candidate{}, false
	}
	if candidateID == 0 {
		return Candidate{}, true
	}
	if candidateID < 0 {
		return Candidate{}, false
	}
	for _, candidate := range candidates {
		if candidate.ID == candidateID {
			return candidate, true
		}
	}
	return Candidate{ID: candidateID, Score: 1}, true
}

func lockReview(ctx context.Context, tx pgx.Tx, sourceProvider, sourceMovieID string) (string, string, int, []byte, string, int, bool, error) {
	var status, normalizedTitle, currentTitle string
	var sourceRuntime, currentRuntime int
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT mm.status, mm.normalized_source_title, mm.source_runtime_minutes, mm.candidates, m.title, m.runtime_minutes
FROM movie_matches mm JOIN movies m ON m.provider=mm.source_provider AND m.provider_id=mm.source_movie_id
JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version
WHERE mm.source_provider=$1 AND mm.source_movie_id=$2 AND mm.metadata_provider='tmdb' FOR UPDATE OF mm, m`, sourceProvider, sourceMovieID).Scan(&status, &normalizedTitle, &sourceRuntime, &raw, &currentTitle, &currentRuntime)
	if errors.Is(err, pgx.ErrNoRows) {
		if movieErr := tx.QueryRow(ctx, `SELECT m.title, m.runtime_minutes FROM movies m JOIN schedule_snapshot ss ON ss.singleton=true AND m.generation_id=ss.version WHERE m.provider=$1 AND m.provider_id=$2 FOR SHARE OF m`, sourceProvider, sourceMovieID).Scan(&currentTitle, &currentRuntime); errors.Is(movieErr, pgx.ErrNoRows) {
			return "", "", 0, nil, "", 0, false, ErrReviewNotFound
		} else if movieErr != nil {
			return "", "", 0, nil, "", 0, false, fmt.Errorf("lock reviewed match failed")
		}
		return StatusReviewRequired, NormalizeTitle(currentTitle), currentRuntime, []byte("[]"), currentTitle, currentRuntime, false, nil
	}
	if err != nil {
		return "", "", 0, nil, "", 0, false, fmt.Errorf("lock reviewed match failed")
	}
	return status, normalizedTitle, sourceRuntime, raw, currentTitle, currentRuntime, true, nil
}
