package ratings

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	statusRuns     = 15
	statusProblems = 50
)

// Overview tells how the reading of each site goes, for the admin page.
type Overview struct {
	GeneratedAt time.Time `json:"generated_at"`
	// Films is the number of screened films known on TMDB: those to read.
	Films   int              `json:"films"`
	Sources []SourceOverview `json:"sources"`
}

// SourceOverview is one site. Its films are the screened ones only.
type SourceOverview struct {
	Source  string `json:"source"`
	Enabled bool   `json:"enabled"`
	// Running tells that the last run holds the lease of the site.
	Running       bool       `json:"running"`
	NextRunAt     *time.Time `json:"next_run_at"`
	LastSuccessAt *time.Time `json:"last_success_at"`
	// Runs lists the last runs, newest first.
	Runs  []RunOverview `json:"runs"`
	Films FilmCounts    `json:"films"`
	// Ratings counts the audience ratings, Splits those whose votes are split
	// between the scores.
	Ratings int `json:"ratings"`
	Splits  int `json:"splits"`
	// Problems lists the first films whose page could not be used.
	Problems []FilmProblem `json:"problems"`
}

// FilmCounts counts films by the status of their last check.
type FilmCounts struct {
	Rated    int `json:"rated"`
	Unrated  int `json:"unrated"`
	NotFound int `json:"not_found"`
	Mismatch int `json:"mismatch"`
	Failed   int `json:"failed"`
}

// RunOverview is one run. Without an end it is in progress or was interrupted.
type RunOverview struct {
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Outcome    *Outcome   `json:"outcome"`
	Total      int        `json:"total"` // Films to read.
	FilmCounts
}

// FilmProblem is a film whose last check gave no usable page.
type FilmProblem struct {
	TMDBID      int64     `json:"tmdb_id"`
	Title       string    `json:"title"`
	Status      Status    `json:"status"`
	URL         string    `json:"url"`
	CheckedAt   time.Time `json:"checked_at"`
	NextCheckAt time.Time `json:"next_check_at"`
}

// Monitor reads the state the worker leaves in the database. Enabled lists the
// sites the worker of this process reads.
type Monitor struct {
	Store   *Store
	Enabled []string
}

// Overview reads every known site, enabled or not.
func (m *Monitor) Overview(ctx context.Context, now time.Time) (Overview, error) {
	overview := Overview{GeneratedAt: now.UTC(), Sources: []SourceOverview{}}
	index := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(registry)) {
		index[key] = len(overview.Sources)
		overview.Sources = append(overview.Sources, SourceOverview{Source: key, Enabled: slices.Contains(m.Enabled, key), Runs: []RunOverview{}, Problems: []FilmProblem{}})
	}
	// source finds a site; one that left the registry is ignored.
	source := func(key string) *SourceOverview {
		if i, known := index[key]; known {
			return &overview.Sources[i]
		}
		return &SourceOverview{}
	}
	batch := &pgx.Batch{}
	batch.Queue(`SELECT count(DISTINCT film.provider_movie_id) FROM movie_metadata_cache film
WHERE film.provider='tmdb' AND film.locale='fr-FR' AND film.provider_movie_id IN (` + screenedFilms + `)`).QueryRow(func(row pgx.Row) error {
		return row.Scan(&overview.Films)
	})
	batch.Queue(`SELECT source, next_run_at, last_success_at FROM rating_source_state`).Query(func(rows pgx.Rows) error {
		var key string
		var next time.Time
		var success *time.Time
		_, err := pgx.ForEachRow(rows, []any{&key, &next, &success}, func() error {
			state, planned := source(key), next.UTC()
			state.NextRunAt = &planned
			if success != nil {
				at := success.UTC()
				state.LastSuccessAt = &at
			}
			return nil
		})
		return err
	})
	batch.Queue(`SELECT run.source, run.started_at, run.finished_at, run.outcome, run.films, run.rated, run.unrated, run.not_found, run.mismatch, run.failed
FROM (SELECT DISTINCT source FROM rating_source_state) site
CROSS JOIN LATERAL (SELECT * FROM rating_runs WHERE source=site.source ORDER BY started_at DESC, id DESC LIMIT $1) run
ORDER BY run.source, run.started_at DESC, run.id DESC`, statusRuns).Query(func(rows pgx.Rows) error {
		var key string
		var run RunOverview
		_, err := pgx.ForEachRow(rows, []any{&key, &run.StartedAt, &run.FinishedAt, &run.Outcome, &run.Total, &run.Rated, &run.Unrated, &run.NotFound, &run.Mismatch, &run.Failed}, func() error {
			item := run
			item.StartedAt = item.StartedAt.UTC()
			if run.FinishedAt != nil {
				at, outcome := run.FinishedAt.UTC(), *run.Outcome
				item.FinishedAt, item.Outcome = &at, &outcome
			}
			state := source(key)
			state.Runs = append(state.Runs, item)
			return nil
		})
		return err
	})
	batch.Queue(`SELECT source, count(*) FILTER (WHERE status='rated'), count(*) FILTER (WHERE status='unrated'), count(*) FILTER (WHERE status='not_found'),
  count(*) FILTER (WHERE status='mismatch'), count(*) FILTER (WHERE status='failed')
FROM movie_rating_checks WHERE tmdb_id IN (` + screenedFilms + `) GROUP BY source`).Query(func(rows pgx.Rows) error {
		var key string
		var films FilmCounts
		_, err := pgx.ForEachRow(rows, []any{&key, &films.Rated, &films.Unrated, &films.NotFound, &films.Mismatch, &films.Failed}, func() error {
			source(key).Films = films
			return nil
		})
		return err
	})
	batch.Queue(`SELECT source, count(*), count(breakdown) FROM movie_ratings
WHERE kind='audience' AND tmdb_id IN (` + screenedFilms + `) GROUP BY source`).Query(func(rows pgx.Rows) error {
		var key string
		var ratings, splits int
		_, err := pgx.ForEachRow(rows, []any{&key, &ratings, &splits}, func() error {
			state := source(key)
			state.Ratings, state.Splits = ratings, splits
			return nil
		})
		return err
	})
	batch.Queue(`SELECT source, tmdb_id, title, status, site_id, checked_at, next_check_at FROM (
  SELECT last.*, film.localized_title AS title, row_number() OVER (PARTITION BY last.source ORDER BY last.status='not_found', last.checked_at DESC, last.tmdb_id) AS position
  FROM movie_rating_checks last
  JOIN movie_metadata_cache film ON film.provider='tmdb' AND film.locale='fr-FR' AND film.provider_movie_id=last.tmdb_id
  WHERE last.status IN ('failed','mismatch','not_found') AND last.tmdb_id IN (`+screenedFilms+`)
) problem WHERE position<=$1 ORDER BY source, position`, statusProblems).Query(func(rows pgx.Rows) error {
		var key, siteID string
		var film FilmProblem
		_, err := pgx.ForEachRow(rows, []any{&key, &film.TMDBID, &film.Title, &film.Status, &siteID, &film.CheckedAt, &film.NextCheckAt}, func() error {
			item := film
			item.URL, item.CheckedAt, item.NextCheckAt = pageURL(key, siteID, item.TMDBID), item.CheckedAt.UTC(), item.NextCheckAt.UTC()
			state := source(key)
			state.Problems = append(state.Problems, item)
			return nil
		})
		return err
	})
	if err := m.Store.Pool.SendBatch(ctx, batch).Close(); err != nil {
		return Overview{}, errors.New("read rating overview failed")
	}
	for i := range overview.Sources {
		state := &overview.Sources[i]
		state.Running = len(state.Runs) > 0 && state.Runs[0].FinishedAt == nil && state.NextRunAt != nil && state.NextRunAt.After(now)
	}
	return overview, nil
}

// pageURL is the address of a film on a site. A Letterboxd page that was never
// read is only known by its TMDB ID.
func pageURL(source, siteID string, tmdbID int64) string {
	if source == "letterboxd" && siteID == strconv.FormatInt(tmdbID, 10) {
		return "https://letterboxd.com/tmdb/" + siteID + "/"
	}
	for _, rating := range publishedRatings {
		if rating.source == source {
			return strings.Replace(rating.page, "%s", siteID, 1)
		}
	}
	return ""
}
