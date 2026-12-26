package enrichment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/schedule"
)

// The metadata cache holds what a public movie does not: its directors.
const upcomingReviewFrom = ` FROM tmdb_upcoming_movies upcoming
JOIN public_movies movie ON movie.id=upcoming.public_movie_id AND movie.redirect_to_id IS NULL
LEFT JOIN public_movie_metadata_overrides override ON override.public_movie_id=movie.id
LEFT JOIN movie_metadata_cache cached ON cached.provider='tmdb' AND cached.locale='fr-FR' AND cached.provider_movie_id=upcoming.tmdb_id `

// Match canonical movie reads, including an explicitly cleared override.
const (
	upcomingReviewTitle    = `CASE WHEN override.title_overridden THEN override.title ELSE movie.title END`
	upcomingReviewPoster   = `CASE WHEN override.poster_url_overridden THEN override.poster_url ELSE movie.poster_url END`
	upcomingReviewRuntime  = `CASE WHEN override.runtime_minutes_overridden THEN override.runtime_minutes ELSE movie.runtime_minutes END`
	upcomingReviewGenres   = `CASE WHEN override.genres_overridden THEN override.genres ELSE movie.genres END`
	upcomingReviewOverview = `CASE WHEN override.overview_overridden THEN override.overview ELSE movie.overview END`
)

// An unknown runtime is zero, so it is never short.
const upcomingReviewShort = `(` + upcomingReviewRuntime + `) BETWEEN 1 AND 59`

const upcomingReviewNeedsReview = `(upcoming.assessed_at IS NOT NULL AND cardinality(upcoming.reason_codes)>0 AND upcoming.decision='unreviewed')`

const upcomingReviewScreenings = `public_movie_sources source
JOIN screening_history_showtimes screening ON screening.provider=source.source_provider AND screening.movie_provider_id=source.source_movie_id AND NOT screening.withdrawn
WHERE source.public_movie_id=upcoming.public_movie_id`

// upcomingReviewGroup needs the Paris date as a parameter. A released film is
// screened as soon as one of its screenings is retained, even a past one.
func upcomingReviewGroup(today string) string {
	return `CASE WHEN upcoming.french_release_date IS NULL THEN 'undated'
WHEN upcoming.french_release_date>` + today + `::date THEN 'upcoming'
WHEN EXISTS(SELECT 1 FROM ` + upcomingReviewScreenings + `) THEN 'screened' ELSE 'unscreened' END`
}

// upcomingReviewSelect reads whole review items: $1 is the Paris date, $2 the
// current time. The screenings are counted for the rows of the page only.
var upcomingReviewSelect = `SELECT upcoming.tmdb_id,movie.id::text,` + upcomingReviewTitle + `,` + upcomingReviewPoster + `,upcoming.french_release_date::text,upcoming.active,upcoming.assessed_at,upcoming.french_releases,upcoming.reason_codes,upcoming.decision,upcoming.review_revision,
` + upcomingReviewGroup("$1") + `,` + upcomingReviewRuntime + `,` + upcomingReviewGenres + `,
ARRAY(SELECT director->>'name' FROM jsonb_array_elements(COALESCE(cached.directors,'[]'::jsonb)) WITH ORDINALITY AS named(director,position) ORDER BY position),
movie.original_language,` + upcomingReviewOverview + `,
screenings.total,screenings.theaters,screenings.upcoming,screenings.advance,screenings.first_date::text,screenings.last_date::text` + upcomingReviewFrom + `
CROSS JOIN LATERAL (SELECT count(*)::int AS total,count(DISTINCT screening.theater_id)::int AS theaters,
 (count(*) FILTER (WHERE screening.start_time>$2))::int AS upcoming,
 (count(*) FILTER (WHERE screening.start_time>$2 AND screening.service_date<upcoming.french_release_date))::int AS advance,
 min(screening.service_date) AS first_date,max(screening.service_date) AS last_date
 FROM ` + upcomingReviewScreenings + `) screenings `

func parisDate(now time.Time) string {
	location, _ := time.LoadLocation(schedule.Timezone)
	return now.In(location).Format(time.DateOnly)
}

func scanUpcomingReview(row pgx.Row, now time.Time) (AdminUpcomingMovie, error) {
	var item AdminUpcomingMovie
	screenings := &item.Screenings
	if err := row.Scan(&item.TMDBID, &item.PublicMovieID, &item.Title, &item.PosterURL, &item.FrenchReleaseDate, &item.Active, &item.AssessedAt, &item.FrenchReleases, &item.ReasonCodes, &item.Decision, &item.Revision,
		&item.Group, &item.RuntimeMinutes, &item.Genres, &item.Directors, &item.OriginalLanguage, &item.Overview,
		&screenings.Total, &screenings.Theaters, &screenings.Upcoming, &screenings.UpcomingAdvance, &screenings.FirstDate, &screenings.LastDate); err != nil {
		return item, err
	}
	completeUpcomingReview(&item, now)
	return item, nil
}

// upcomingReviewMatches computes every criterion once per film: whether it
// passes each one, and which group it belongs to. $1 is the Paris date.
func upcomingReviewMatches(q UpcomingReviewQuery) (string, []any) {
	filter := map[string]string{
		"all":                "true",
		"needs_review":       upcomingReviewNeedsReview,
		"pending_assessment": "upcoming.assessed_at IS NULL",
		"approved":           "upcoming.decision='approved'",
		"excluded":           "upcoming.decision='excluded'",
	}[q.Filter]
	// strpos is literal substring matching, so %, _ and backslash are not LIKE patterns.
	return `WITH film AS (SELECT upcoming.tmdb_id,upcoming.public_movie_id,upcoming.french_release_date,upcoming.reason_codes,lower(` + upcomingReviewTitle + `) AS title,
 upcoming.decision,upcoming.assessed_at IS NULL AS pending,` + upcomingReviewNeedsReview + ` AS needs_review,
 ` + upcomingReviewGroup("$1") + ` AS review_group,` + upcomingReviewShort + ` AS short,
 ` + filter + ` AND ($2='' OR strpos(lower(` + upcomingReviewTitle + `),lower($2))>0 OR upcoming.tmdb_id::text=$2) AS listed` + upcomingReviewFrom + `),
matched AS (SELECT film.*,($3='' OR review_group=$3) AS in_group,(NOT $4 OR short) AS in_short,($5='' OR $5=ANY(reason_codes)) AS in_reason FROM film)
`, []any{q.Search, q.Group, q.Short, q.Reason}
}

func (s *PostgresStore) UpcomingReviews(ctx context.Context, q UpcomingReviewQuery, now time.Time) (UpcomingReviewList, error) {
	if !ValidUpcomingReviewQuery(q) {
		return UpcomingReviewList{}, ErrUpcomingReviewInvalid
	}
	// Counts and page share one snapshot, including out-of-range pages.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return UpcomingReviewList{}, fmt.Errorf("begin upcoming reviews failed")
	}
	defer rollback(tx)
	// The planner overestimates the screenings: compiling took longer than reading them.
	if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		return UpcomingReviewList{}, fmt.Errorf("prepare upcoming reviews failed")
	}
	result := UpcomingReviewList{Items: []AdminUpcomingMovie{}, Limit: q.Limit, Offset: q.Offset}
	matches, criteria := upcomingReviewMatches(q)
	today := parisDate(now)
	if err := tx.QueryRow(ctx, matches+"SELECT count(*) FROM matched WHERE listed AND in_group AND in_short AND in_reason", append([]any{today}, criteria...)...).Scan(&result.Total); err != nil {
		return result, fmt.Errorf("count upcoming reviews failed")
	}
	if q.Summary {
		if result.Summary, err = readUpcomingReviewSummary(ctx, tx, matches, append([]any{today}, criteria...)); err != nil {
			return result, err
		}
	}
	order := `('non_theatrical_before_or_same_day'=ANY(reason_codes)) DESC,french_release_date ASC NULLS LAST,title,tmdb_id`
	if q.ByGroup {
		// The next releases first, then the latest ones.
		order = `array_position(ARRAY['upcoming','screened','unscreened','undated'],review_group),
 CASE WHEN review_group='upcoming' THEN french_release_date END,french_release_date DESC,title,tmdb_id`
	}
	ids := []int64{}
	rows, err := tx.Query(ctx, matches+"SELECT tmdb_id FROM matched WHERE listed AND in_group AND in_short AND in_reason ORDER BY "+order+" LIMIT $6 OFFSET $7", append(append([]any{today}, criteria...), q.Limit, q.Offset)...)
	if err != nil {
		return result, fmt.Errorf("read upcoming review page failed")
	}
	if ids, err = pgx.AppendRows(ids, rows, pgx.RowTo[int64]); err != nil {
		return result, fmt.Errorf("read upcoming review page failed")
	}
	rows, err = tx.Query(ctx, upcomingReviewSelect+"WHERE upcoming.tmdb_id=ANY($3) ORDER BY array_position($3,upcoming.tmdb_id)", today, now, ids)
	if err != nil {
		return result, fmt.Errorf("read upcoming reviews failed")
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanUpcomingReview(rows, now)
		if err != nil {
			return result, fmt.Errorf("read upcoming review failed")
		}
		result.Items = append(result.Items, item)
	}
	if rows.Err() != nil {
		return result, fmt.Errorf("read upcoming reviews failed")
	}
	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("finish upcoming reviews failed")
	}
	return result, nil
}

func readUpcomingReviewSummary(ctx context.Context, tx pgx.Tx, matches string, args []any) (*UpcomingReviewSummary, error) {
	var filters, groups, reasons [5]int64
	summary := UpcomingReviewSummary{Filters: map[string]int64{}, Groups: map[string]int64{}, Reasons: map[string]int64{}}
	if err := tx.QueryRow(ctx, matches+`SELECT (SELECT completed_at FROM tmdb_upcoming_state WHERE singleton),
 count(*) FILTER (WHERE needs_review),count(*) FILTER (WHERE pending),count(*) FILTER (WHERE decision='approved'),count(*) FILTER (WHERE decision='excluded'),count(*),
 count(*) FILTER (WHERE listed AND in_short AND in_reason AND review_group='upcoming'),
 count(*) FILTER (WHERE listed AND in_short AND in_reason AND review_group='screened'),
 count(*) FILTER (WHERE listed AND in_short AND in_reason AND review_group='unscreened'),
 count(*) FILTER (WHERE listed AND in_short AND in_reason AND review_group='undated'),
 count(*) FILTER (WHERE listed AND in_group AND in_reason AND short),
 count(*) FILTER (WHERE listed AND in_group AND in_short AND 'limited_only'=ANY(reason_codes)),
 count(*) FILTER (WHERE listed AND in_group AND in_short AND 'non_theatrical_before_or_same_day'=ANY(reason_codes)),
 count(*) FILTER (WHERE listed AND in_group AND in_short AND 'broadcaster_theatrical_note'=ANY(reason_codes)),
 count(*) FILTER (WHERE listed AND in_group AND in_short AND 'single_screening_note'=ANY(reason_codes))
FROM matched`, args...).Scan(&summary.LastSyncAt, &filters[0], &filters[1], &filters[2], &filters[3], &filters[4],
		&groups[0], &groups[1], &groups[2], &groups[3], &summary.Short,
		&reasons[0], &reasons[1], &reasons[2], &reasons[3]); err != nil {
		return nil, fmt.Errorf("summarize upcoming reviews failed")
	}
	if summary.LastSyncAt != nil {
		at := summary.LastSyncAt.UTC()
		summary.LastSyncAt = &at
	}
	for index, filter := range upcomingReviewFilters {
		summary.Filters[filter] = filters[index]
	}
	for index, group := range upcomingReviewGroups {
		summary.Groups[group] = groups[index]
	}
	for index, reason := range upcomingReviewReasons {
		summary.Reasons[reason] = reasons[index]
	}
	return &summary, nil
}

func (s *PostgresStore) SetUpcomingDecision(ctx context.Context, id int64, input UpcomingDecisionUpdate, now time.Time) (AdminUpcomingMovie, error) {
	var result AdminUpcomingMovie
	if !ValidUpcomingDecision(id, input) {
		return result, ErrUpcomingReviewInvalid
	}
	err := s.withWriteTransaction(ctx, "begin upcoming decision failed", func(ctx context.Context, tx pgx.Tx, _ int64) (*writeFinalization, error) {
		item, err := scanUpcomingReview(tx.QueryRow(ctx, upcomingReviewSelect+"WHERE upcoming.tmdb_id=$3 FOR UPDATE OF upcoming", parisDate(now), now, id), now)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUpcomingReviewNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("read upcoming decision failed")
		}
		if item.Revision != input.ExpectedRevision {
			return nil, ErrUpcomingReviewConflict
		}
		result = item
		if item.Decision == input.Decision {
			return nil, nil
		}
		if _, err := tx.Exec(ctx, "UPDATE tmdb_upcoming_movies SET decision=$2,review_revision=review_revision+1 WHERE tmdb_id=$1", id, input.Decision); err != nil {
			return nil, fmt.Errorf("write upcoming decision failed")
		}
		result.Decision = input.Decision
		result.Revision++
		completeUpcomingReview(&result, now)
		return &writeFinalization{advanceVersion: true, mapCommitError: func(error) error { return fmt.Errorf("commit upcoming decision failed") }}, nil
	})
	if err != nil {
		return AdminUpcomingMovie{}, err
	}
	return result, nil
}
