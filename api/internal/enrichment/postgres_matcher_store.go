package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/tmdb"
)

func (s *PostgresStore) Match(ctx context.Context, sourceProvider, sourceMovieID, metadataProvider string) (Match, bool, error) {
	var match Match
	var metadataID *int64
	var score *float64
	var candidates []byte
	err := s.pool.QueryRow(ctx, `SELECT source_provider, source_movie_id, metadata_provider, status, metadata_movie_id, score, normalized_source_title, source_runtime_minutes, candidates, evaluated_at, retry_after, decision_origin
FROM movie_matches WHERE source_provider=$1 AND source_movie_id=$2 AND metadata_provider=$3`, sourceProvider, sourceMovieID, metadataProvider).Scan(&match.SourceProvider, &match.SourceMovieID, &match.MetadataProvider, &match.Status, &metadataID, &score, &match.NormalizedSourceTitle, &match.SourceRuntimeMinutes, &candidates, &match.EvaluatedAt, &match.RetryAfter, &match.DecisionOrigin)
	if errors.Is(err, pgx.ErrNoRows) {
		return Match{}, false, nil
	}
	if err != nil || json.Unmarshal(candidates, &match.Candidates) != nil {
		return Match{}, false, fmt.Errorf("read movie match failed")
	}
	if metadataID != nil {
		match.MetadataMovieID = *metadataID
	}
	if score != nil {
		match.Score = *score
	}
	return match, true, nil
}

func (s *PostgresStore) ConfirmedMatches(ctx context.Context, excludeSourceProvider, metadataProvider string, minRuntimeMinutes, maxRuntimeMinutes int) ([]ReusableMetadataMatch, error) {
	rows, err := s.pool.Query(ctx, `SELECT source_provider, normalized_source_title, source_runtime_minutes, metadata_movie_id, score
FROM movie_matches
WHERE source_provider<>$1 AND metadata_provider=$2 AND status='matched'
AND source_runtime_minutes BETWEEN $3 AND $4
ORDER BY source_provider, source_movie_id`, excludeSourceProvider, metadataProvider, minRuntimeMinutes, maxRuntimeMinutes)
	if err != nil {
		return nil, fmt.Errorf("read confirmed movie matches failed")
	}
	defer rows.Close()
	matches := []ReusableMetadataMatch{}
	for rows.Next() {
		var match ReusableMetadataMatch
		if err := rows.Scan(&match.SourceProvider, &match.NormalizedSourceTitle, &match.SourceRuntimeMinutes, &match.MetadataMovieID, &match.Score); err != nil {
			return nil, fmt.Errorf("read confirmed movie matches failed")
		}
		matches = append(matches, match)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read confirmed movie matches failed")
	}
	return matches, nil
}

// RecentConfirmedMatches returns the matches with a known source runtime of
// source movies listed since the given time.
func (s *PostgresStore) RecentConfirmedMatches(ctx context.Context, since time.Time) ([]ReusableMetadataMatch, error) {
	rows, err := s.pool.Query(ctx, `SELECT mm.source_provider, mm.normalized_source_title, mm.source_runtime_minutes, mm.metadata_movie_id, mm.score
FROM movie_matches mm
JOIN public_movie_sources source ON source.source_provider=mm.source_provider AND source.source_movie_id=mm.source_movie_id
WHERE mm.metadata_provider='tmdb' AND mm.status='matched' AND mm.source_runtime_minutes > 0 AND source.last_seen_at >= $1
ORDER BY mm.source_provider, mm.source_movie_id`, since)
	if err != nil {
		return nil, fmt.Errorf("read recent movie matches failed")
	}
	matches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReusableMetadataMatch, error) {
		var match ReusableMetadataMatch
		err := row.Scan(&match.SourceProvider, &match.NormalizedSourceTitle, &match.SourceRuntimeMinutes, &match.MetadataMovieID, &match.Score)
		return match, err
	})
	if err != nil {
		return nil, fmt.Errorf("read recent movie matches failed")
	}
	return matches, nil
}

// RecentUpcomingTitles returns TMDB movies released in France since the given
// day or announced for later, unless an administrator excluded them.
func (s *PostgresStore) RecentUpcomingTitles(ctx context.Context, since time.Time) ([]UpcomingTitle, error) {
	rows, err := s.pool.Query(ctx, `SELECT upcoming.tmdb_id, cache.localized_title, cache.provider_title, upcoming.french_release_date::text
FROM tmdb_upcoming_movies upcoming
JOIN movie_metadata_cache cache ON cache.provider='tmdb' AND cache.locale='fr-FR' AND cache.provider_movie_id=upcoming.tmdb_id
WHERE upcoming.decision<>'excluded' AND upcoming.french_release_date >= $1::date
ORDER BY upcoming.tmdb_id`, since.UTC().Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("read upcoming titles failed")
	}
	titles, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (UpcomingTitle, error) {
		var title UpcomingTitle
		err := row.Scan(&title.TMDBID, &title.Title, &title.OriginalTitle, &title.FrenchReleaseDate)
		return title, err
	})
	if err != nil {
		return nil, fmt.Errorf("read upcoming titles failed")
	}
	return titles, nil
}

func decisionOrigin(match Match) string {
	if match.DecisionOrigin == "" {
		return DecisionOriginAutomatic
	}
	return match.DecisionOrigin
}

func (s *PostgresStore) Metadata(ctx context.Context, provider string, movieID int64, locale string) (Metadata, bool, error) {
	var metadata Metadata
	var imdbID, overview, releaseDate, poster, backdrop, trailerVFYouTubeKey, trailerVOYouTubeKey *string
	err := s.pool.QueryRow(ctx, `SELECT provider, provider_movie_id, imdb_id, locale, provider_title, localized_title, overview, release_date::text, poster_url, backdrop_url, trailer_vf_youtube_key, trailer_vo_youtube_key, runtime_minutes, genres, fetched_at, refresh_after, COALESCE(original_language,''), COALESCE(metacritic_id,''), directors, spoken_languages
FROM movie_metadata_cache WHERE provider=$1 AND provider_movie_id=$2 AND locale=$3`, provider, movieID, locale).Scan(&metadata.Provider, &metadata.ProviderMovieID, &imdbID, &metadata.Locale, &metadata.ProviderTitle, &metadata.LocalizedTitle, &overview, &releaseDate, &poster, &backdrop, &trailerVFYouTubeKey, &trailerVOYouTubeKey, &metadata.RuntimeMinutes, &metadata.Genres, &metadata.FetchedAt, &metadata.RefreshAfter, &metadata.OriginalLanguage, &metadata.MetacriticID, &metadata.Directors, &metadata.SpokenLanguages)
	if errors.Is(err, pgx.ErrNoRows) {
		return Metadata{}, false, nil
	}
	if err != nil {
		return Metadata{}, false, fmt.Errorf("read movie metadata failed")
	}
	if overview != nil {
		metadata.Overview = *overview
	}
	if imdbID != nil {
		metadata.IMDBID = *imdbID
	}
	if releaseDate != nil {
		metadata.ReleaseDate = *releaseDate
	}
	if poster != nil {
		metadata.PosterURL = *poster
	}
	if backdrop != nil {
		metadata.BackdropURL = *backdrop
	}
	if trailerVFYouTubeKey != nil {
		metadata.TrailerVFYouTubeKey = *trailerVFYouTubeKey
	}
	if trailerVOYouTubeKey != nil {
		metadata.TrailerVOYouTubeKey = *trailerVOYouTubeKey
	}
	if metadata.Genres == nil {
		metadata.Genres = []string{}
	}
	if metadata.Directors == nil {
		metadata.Directors = []tmdb.Person{}
	}
	return metadata, true, nil
}

func (s *PostgresStore) SaveDecision(ctx context.Context, match Match) error {
	if err := validateMatch(match); err != nil {
		return err
	}
	candidates, err := json.Marshal(match.Candidates)
	if err != nil {
		return fmt.Errorf("encode movie candidates failed")
	}
	var metadataID, score any
	if match.Status == StatusMatched {
		metadataID, score = match.MetadataMovieID, match.Score
	}
	return s.withWriteTransaction(ctx, "begin movie decision failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		if merged, err := isLocallyMerged(ctx, tx, match.SourceProvider, match.SourceMovieID); err != nil {
			return nil, err
		} else if merged {
			return nil, ErrLocalMovieConflict
		}
		var priorStatus string
		priorErr := tx.QueryRow(ctx, `SELECT status FROM movie_matches
WHERE source_provider=$1 AND source_movie_id=$2 AND metadata_provider=$3 FOR UPDATE`, match.SourceProvider, match.SourceMovieID, match.MetadataProvider).Scan(&priorStatus)
		if priorErr != nil && !errors.Is(priorErr, pgx.ErrNoRows) {
			return nil, fmt.Errorf("lock prior movie decision failed")
		}
		command, err := tx.Exec(ctx, `INSERT INTO movie_matches (source_provider, source_movie_id, metadata_provider, status, metadata_movie_id, score, normalized_source_title, source_runtime_minutes, candidates, evaluated_at, retry_after, updated_at, decision_origin)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$10,$12)
ON CONFLICT (source_provider, source_movie_id, metadata_provider) DO UPDATE SET status=EXCLUDED.status, metadata_movie_id=EXCLUDED.metadata_movie_id, score=EXCLUDED.score, normalized_source_title=EXCLUDED.normalized_source_title, source_runtime_minutes=EXCLUDED.source_runtime_minutes, candidates=EXCLUDED.candidates, evaluated_at=EXCLUDED.evaluated_at, retry_after=EXCLUDED.retry_after, updated_at=EXCLUDED.updated_at, decision_origin=EXCLUDED.decision_origin
WHERE NOT (movie_matches.status='rejected' AND movie_matches.normalized_source_title=EXCLUDED.normalized_source_title AND movie_matches.source_runtime_minutes=EXCLUDED.source_runtime_minutes)`, match.SourceProvider, match.SourceMovieID, match.MetadataProvider, match.Status, metadataID, score, match.NormalizedSourceTitle, match.SourceRuntimeMinutes, candidates, match.EvaluatedAt, match.RetryAfter, decisionOrigin(match))
		if err != nil {
			return nil, fmt.Errorf("write movie decision failed")
		}
		if command.RowsAffected() == 0 {
			return nil, nil
		}
		finalization := &writeFinalization{
			mapCommitError: func(error) error { return fmt.Errorf("commit movie decision failed") },
		}
		if priorStatus == StatusMatched {
			finalization.reconcileError = "reconcile public movies after matched decision change"
			finalization.advanceVersion = true
		}
		return finalization, nil
	})
}

// Publish saves confirmed matches with their metadata, then reconciles the
// public pages once. A decision written after a match was evaluated, such as an
// administrator's, is kept.
func (s *PostgresStore) Publish(ctx context.Context, publications ...Publication) error {
	for _, item := range publications {
		if item.Match.Status != StatusMatched || item.Match.MetadataMovieID != item.Metadata.ProviderMovieID {
			return fmt.Errorf("match and metadata disagree")
		}
		if err := validateMatch(item.Match); err != nil {
			return err
		}
		if err := validateMetadata(item.Metadata); err != nil {
			return err
		}
	}
	return s.withWriteTransaction(ctx, "begin enrichment publication failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		written := false
		for _, item := range publications {
			saved, err := writeMatched(ctx, tx, item)
			if err != nil {
				return nil, err
			}
			written = written || saved
		}
		if !written {
			return nil, nil
		}
		return &writeFinalization{
			reconcileError: "reconcile public movies after enrichment publication",
			advanceVersion: true,
			mapCommitError: func(error) error { return fmt.Errorf("commit enrichment publication failed") },
		}, nil
	})
}

// writeMatched saves one confirmed match and reports whether it did.
func writeMatched(ctx context.Context, tx pgx.Tx, item Publication) (bool, error) {
	match := item.Match
	if merged, err := isLocallyMerged(ctx, tx, match.SourceProvider, match.SourceMovieID); err != nil {
		return false, err
	} else if merged {
		return false, ErrLocalMovieConflict
	}
	candidates, err := json.Marshal(match.Candidates)
	if err != nil {
		return false, fmt.Errorf("encode movie candidates failed")
	}
	command, err := tx.Exec(ctx, `INSERT INTO movie_matches (source_provider, source_movie_id, metadata_provider, status, metadata_movie_id, score, normalized_source_title, source_runtime_minutes, candidates, evaluated_at, retry_after, updated_at, decision_origin)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$10,$12)
ON CONFLICT (source_provider, source_movie_id, metadata_provider) DO UPDATE SET status=EXCLUDED.status, metadata_movie_id=EXCLUDED.metadata_movie_id, score=EXCLUDED.score, normalized_source_title=EXCLUDED.normalized_source_title, source_runtime_minutes=EXCLUDED.source_runtime_minutes, candidates=EXCLUDED.candidates, evaluated_at=EXCLUDED.evaluated_at, retry_after=EXCLUDED.retry_after, updated_at=EXCLUDED.updated_at, decision_origin=EXCLUDED.decision_origin
WHERE NOT (movie_matches.status='rejected' AND movie_matches.normalized_source_title=EXCLUDED.normalized_source_title AND movie_matches.source_runtime_minutes=EXCLUDED.source_runtime_minutes)
  AND movie_matches.updated_at <= EXCLUDED.evaluated_at`, match.SourceProvider, match.SourceMovieID, match.MetadataProvider, match.Status, match.MetadataMovieID, match.Score, match.NormalizedSourceTitle, match.SourceRuntimeMinutes, candidates, match.EvaluatedAt, match.RetryAfter, decisionOrigin(match))
	if err != nil {
		return false, fmt.Errorf("write matched decision failed")
	}
	if command.RowsAffected() == 0 {
		return false, nil
	}
	return true, writeMetadata(ctx, tx, item.Metadata)
}

// AllocineMatches returns the TMDB movie matched to each AlloCiné film ID by the
// providers using these IDs. An ID they match to several movies is left out.
func (s *PostgresStore) AllocineMatches(ctx context.Context, ids []string) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT source_movie_id, min(metadata_movie_id)
FROM movie_matches
WHERE source_provider=ANY($1) AND source_movie_id=ANY($2) AND metadata_provider='tmdb' AND status='matched'
GROUP BY source_movie_id HAVING count(DISTINCT metadata_movie_id)=1`, allocineProviders, ids)
	if err != nil {
		return nil, fmt.Errorf("read AlloCiné movie matches failed")
	}
	matches := map[string]int64{}
	var id string
	var tmdbID int64
	if _, err := pgx.ForEachRow(rows, []any{&id, &tmdbID}, func() error {
		matches[id] = tmdbID
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read AlloCiné movie matches failed")
	}
	return matches, nil
}
