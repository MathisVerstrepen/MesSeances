package schedulepg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"messeances/api/internal/schedule"
)

// HistoryCacheTimeout bounds background all-time aggregation, including pool
// acquisition. Foreground reads retain their shorter budgets.
const HistoryCacheTimeout = 2 * time.Minute

// Statistics may hold a connection for seconds. Cinema activity takes
// milliseconds and backs public pages: its own admission keeps a running
// aggregation from refusing it.
const (
	maxHistoryCalls  = 2
	maxActivityCalls = 4
)

func (s *Store) historyRead(ctx context.Context, read func(context.Context, pgx.Tx) error) error {
	return s.historyReadWithTimeout(ctx, 3*time.Second, "2s", read)
}

func (s *Store) historyReadWithTimeout(ctx context.Context, timeout time.Duration, statementTimeout string, read func(context.Context, pgx.Tx) error) error {
	if s == nil || s.pool == nil {
		return schedule.ErrHistoryUnavailable
	}
	return s.admittedRead(ctx, &s.historyCalls, maxHistoryCalls, timeout, statementTimeout, read)
}

func (s *Store) activityRead(ctx context.Context, read func(context.Context, pgx.Tx) error) error {
	if s == nil || s.pool == nil {
		return schedule.ErrHistoryUnavailable
	}
	return s.admittedRead(ctx, &s.activityCalls, maxActivityCalls, 3*time.Second, "2s", read)
}

// Every entry point has one deadline, including pool acquisition. There is no
// waiting queue and no independently timed subqueries.
func (s *Store) admittedRead(ctx context.Context, calls *atomic.Int32, limit int32, timeout time.Duration, statementTimeout string, read func(context.Context, pgx.Tx) error) error {
	for {
		active := calls.Load()
		if active >= limit {
			return schedule.ErrHistoryBusy
		}
		if calls.CompareAndSwap(active, active+1) {
			break
		}
	}
	defer calls.Add(-1)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		if ctx.Err() != nil {
			return historyReadError(ctx.Err())
		}
		return schedule.ErrHistoryUnavailable
	}
	defer rollbackScheduleTx(tx)
	// Filter selectivity varies widely. A cached generic plan can turn these
	// bounded reads into nested-loop scans after repeated prepared executions.
	// Materialized CTE estimates are also far below real row counts, which can
	// push plan costs past the JIT thresholds: compiling then took seconds for
	// sub-second executions. Replan without JIT within this transaction only;
	// do not alter pooled session defaults.
	if _, err = tx.Exec(ctx, `SELECT set_config('statement_timeout',$1,true),set_config('timezone','UTC',true),set_config('plan_cache_mode','force_custom_plan',true),set_config('jit','off',true)`, statementTimeout); err == nil {
		err = read(ctx, tx)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if ctx.Err() != nil {
		return historyReadError(ctx.Err())
	}
	return historyReadError(err)
}

func historyReadError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return schedule.ErrHistoryQueryTimeout
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "57014" {
			return schedule.ErrHistoryQueryTimeout
		}
		if len(pgErr.Code) >= 2 && pgErr.Code[:2] == "08" || pgErr.Code == "57P01" {
			return schedule.ErrHistoryUnavailable
		}
	}
	return err
}

// SQL JSON contains bounded aggregate rows only. Decode all SQL numeric values
// as int64 and reject unsafe JSON integers before decoding shared Go row types.
func decodeHistoryJSON(data []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	if err := checkHistoryNumbers(value); err != nil {
		return err
	}
	return json.Unmarshal(data, destination)
}

func checkHistoryNumbers(value any) error {
	switch value := value.(type) {
	case json.Number:
		n, err := value.Int64()
		if err != nil || n < 0 || n > 9007199254740991 {
			return fmt.Errorf("history count exceeds safe integer range")
		}
	case []any:
		for _, item := range value {
			if err := checkHistoryNumbers(item); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, item := range value {
			if err := checkHistoryNumbers(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// Same Unicode White_Space boundary set as strings.TrimSpace; lower() uses
// pg_c_utf8's Unicode simple case mapping matches strings.ToLower independently
// of database locale and UNION-derived C collations. Sorting remains bytewise.
const historyWhitespace = `U&'\0009\000A\000B\000C\000D\0020\0085\00A0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200A\2028\2029\202F\205F\3000'`

// Statistics count film screenings: non-film sessions (room rentals,
// activities) are left out of source_movies and so of every figure.
// Genre expansion and aliases come from schedule.StatisticsGenreAliases, the
// table behind schedule.statisticsGenreParents and schedule.statisticsGenre,
// and apply before per-film deduplication. This read-only projection also
// supplies history options/filters. OFFSET 0 lists raw genres once, so aliases
// are hashed once instead of being compared again for every movie.
var historyCanonicalCTE = `WITH genre_aliases(alias,labels) AS (VALUES ` + historyGenreAliasValues() + `
), retained_sources AS MATERIALIZED (
 SELECT DISTINCT provider,movie_provider_id FROM screening_statistics_memberships
), source_movies AS MATERIALIZED (
 SELECT s.source_provider provider,s.source_movie_id movie_provider_id,c.id movie_id,c.original_language,
  c.original_language='fr' AND EXISTS (SELECT 1 FROM movie_metadata_cache m WHERE m.provider='tmdb' AND m.locale='fr-FR' AND m.provider_movie_id=c.confirmed_tmdb_id AND m.spoken_languages=ARRAY['fr']) french_only
 FROM retained_sources h JOIN public_movie_sources s ON (s.source_provider,s.source_movie_id)=(h.provider,h.movie_provider_id)
 JOIN public_movies p ON p.id=s.public_movie_id JOIN public_movies c ON c.id=coalesce(p.redirect_to_id,p.id)` + schedule.NonFilmOverrideJoinSQL + `
 WHERE ` + schedule.FilmPageSQL + `
), movies AS MATERIALIZED (
 SELECT DISTINCT c.id,CASE WHEN o.title_overridden THEN o.title ELSE c.title END title,
 CASE WHEN o.runtime_minutes_overridden THEN o.runtime_minutes ELSE c.runtime_minutes END runtime,
 CASE WHEN o.genres_overridden THEN o.genres ELSE c.genres END genres
 FROM source_movies s JOIN public_movies c ON c.id=s.movie_id LEFT JOIN public_movie_metadata_overrides o ON o.public_movie_id=c.id
), movie_genres AS MATERIALIZED (
 SELECT m.id,coalesce(lower(g.label COLLATE pg_catalog.pg_c_utf8),'unknown') value,coalesce(min(g.label COLLATE "C"),'Non renseigné') label
  FROM movies m LEFT JOIN (
   SELECT raw.id,unnest(coalesce(a.labels,ARRAY[raw.label])) label
   FROM (SELECT m.id,btrim(genre,` + historyWhitespace + `) label FROM movies m CROSS JOIN LATERAL unnest(m.genres) genre OFFSET 0) raw
   LEFT JOIN genre_aliases a ON a.alias=lower(raw.label COLLATE pg_catalog.pg_c_utf8)
   WHERE raw.label<>''
  ) g ON g.id=m.id
 GROUP BY m.id,lower(g.label COLLATE pg_catalog.pg_c_utf8)
), theaters AS MATERIALIZED (
 SELECT t.* FROM screening_history_theaters t WHERE EXISTS (SELECT 1 FROM screening_statistics_memberships h WHERE h.theater_id=t.id)
)`

// historyGenreAliasValues renders the genre alias table as SQL VALUES rows.
func historyGenreAliasValues() string {
	aliases := schedule.StatisticsGenreAliases()
	rows := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		labels := make([]string, 0, len(alias.Labels))
		for _, label := range alias.Labels {
			labels = append(labels, historySQLLiteral(label))
		}
		rows = append(rows, "("+historySQLLiteral(alias.Alias)+"::text,ARRAY["+strings.Join(labels, ",")+"]::text[])")
	}
	return strings.Join(rows, ",")
}

func historySQLLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// Validate each retained association once rather than joining every screening.
// Source and movie keys are unique, so absence of a valid one-hop canonical
// target is equivalent to any broken association in the original screening set.
const historyIntegritySQL = `SELECT EXISTS (
 SELECT 1 FROM (SELECT DISTINCT provider,theater_id FROM screening_statistics_memberships) h
 WHERE NOT EXISTS (SELECT 1 FROM screening_history_theaters t WHERE (t.provider,t.id)=(h.provider,h.theater_id))
) OR EXISTS (
 SELECT 1 FROM (SELECT DISTINCT provider,movie_provider_id FROM screening_statistics_memberships) h
 WHERE NOT EXISTS (
  SELECT 1 FROM public_movie_sources s
  JOIN public_movies p ON p.id=s.public_movie_id
  JOIN public_movies c ON c.id=coalesce(p.redirect_to_id,p.id)
  WHERE (s.source_provider,s.source_movie_id)=(h.provider,h.movie_provider_id) AND c.redirect_to_id IS NULL
 )
)`

// historyVerified is what one history revision proved or produced, whatever
// the request filters: its associations are valid and, once read, its filter
// options. Both scan every retained association, for longer than a filtered
// aggregation itself.
type historyVerified struct {
	revision schedule.HistoryRevision
	options  *historyOptionInventory
}

// verifiedHistory checks the associations behind the revision visible in tx,
// once per revision. A failed check is never kept. Concurrent readers may
// repeat the work or replace each other's revision; neither can match a
// revision it did not read.
func (s *Store) verifiedHistory(ctx context.Context, tx pgx.Tx) (historyVerified, error) {
	revision, err := readHistoryRevision(ctx, tx)
	if err != nil {
		return historyVerified{}, err
	}
	if verified := s.historyVerified.Load(); verified != nil && verified.revision == revision {
		return *verified, nil
	}
	var broken bool
	if err := tx.QueryRow(ctx, historyIntegritySQL).Scan(&broken); err != nil {
		return historyVerified{}, err
	}
	if broken {
		return historyVerified{}, fmt.Errorf("history canonical association is invalid")
	}
	verified := historyVerified{revision: revision}
	s.historyVerified.Store(&verified)
	return verified, nil
}

func (s *Store) HistoryStatistics(ctx context.Context, query schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
	return s.historyStatistics(ctx, query, 3*time.Second, "2s")
}

// BackgroundHistoryStatistics uses the same aggregation and admission as live
// reads, but with a longer bounded budget for the background cache worker.
func (s *Store) BackgroundHistoryStatistics(ctx context.Context, query schedule.StatisticsQuery) (schedule.HistoryStatistics, error) {
	return s.historyStatistics(ctx, query, HistoryCacheTimeout, "120s")
}

func (s *Store) historyStatistics(ctx context.Context, query schedule.StatisticsQuery, timeout time.Duration, statementTimeout string) (schedule.HistoryStatistics, error) {
	query, err := schedule.NormalizeHistoryQuery(query)
	if err != nil {
		return schedule.HistoryStatistics{}, err
	}
	result := schedule.HistoryStatistics{Mode: "history", Timezone: schedule.Timezone}
	err = s.historyReadWithTimeout(ctx, timeout, statementTimeout, func(ctx context.Context, tx pgx.Tx) error {
		verified, err := s.verifiedHistory(ctx, tx)
		if err != nil {
			return err
		}
		var data []byte
		if err := tx.QueryRow(ctx, historyCoverageSQL).Scan(&result.GeneratedAt, &result.StatisticsRevision, &result.StatisticsUpdatedAt, &data); err != nil {
			return err
		}
		if err := decodeHistoryJSON(data, &result.Coverage); err != nil {
			return err
		}
		result.Range = result.Coverage.RecordedWindow
		if query.Date != "" {
			result.Range = &schedule.Window{From: query.Date, Through: query.DateTo}
		}
		filmID, err := historyFilmID(ctx, tx, query.Film)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, historyStatisticsSQL, query.Date, query.DateTo, query.City, query.Theater, query.Chain, query.Language, query.Format, query.Genre, query.Pass, filmID).Scan(&data); err != nil {
			return err
		}
		// Unmarshal only aggregate fields, preserving coverage and request range.
		if err := decodeHistoryJSON(data, &result); err != nil {
			return err
		}
		inventory, err := s.historyOptionInventory(ctx, tx, verified)
		if err != nil {
			return err
		}
		result.Options, result.Limits.Options = inventory.selection(query)
		return nil
	})
	if err != nil {
		return schedule.HistoryStatistics{}, err
	}
	return result, nil
}

// HistoryRevision identifies the data behind history aggregates: the applied
// counters, plus the schedule and enrichment versions that every change of
// movie identity, metadata or theater publishes.
func (s *Store) HistoryRevision(ctx context.Context) (schedule.HistoryRevision, error) {
	revision, err := readHistoryRevision(ctx, s.pool)
	if err != nil && !errors.Is(err, schedule.ErrHistoryUnavailable) {
		return schedule.HistoryRevision{}, fmt.Errorf("read history revision failed")
	}
	return revision, err
}

func readHistoryRevision(ctx context.Context, db rowQuerier) (schedule.HistoryRevision, error) {
	var revision schedule.HistoryRevision
	err := db.QueryRow(ctx, `SELECT h.applied_revision,h.processed_at,coalesce(s.version,0),e.version
 FROM screening_statistics_state h CROSS JOIN movie_enrichment_state e LEFT JOIN schedule_snapshot s ON s.singleton
 WHERE h.singleton AND h.ready AND e.singleton`).Scan(&revision.Statistics, &revision.ProcessedAt, &revision.Schedule, &revision.Enrichment)
	if errors.Is(err, pgx.ErrNoRows) {
		return schedule.HistoryRevision{}, schedule.ErrHistoryUnavailable
	}
	if err != nil {
		return schedule.HistoryRevision{}, err
	}
	revision.ProcessedAt = revision.ProcessedAt.UTC()
	return revision, nil
}

// NULL means no filter; zero means an unknown identity, never an unrestricted read.
// Registered aliases target only nonredirecting rows and take precedence, just
// like SnapshotView.movieAlias. Canonical IDs follow at most one redirect.
func historyFilmID(ctx context.Context, tx pgx.Tx, slug string) (*int64, error) {
	if slug == "" {
		return nil, nil
	}
	var lookupID int64
	if id, err := strconv.ParseInt(strings.TrimPrefix(slug, "film-"), 10, 64); err == nil && id > 0 && slug == "film-"+strconv.FormatInt(id, 10) {
		lookupID = id
	}
	var id int64
	err := tx.QueryRow(ctx, `SELECT coalesce(
 (SELECT p.id FROM movie_slug_aliases a JOIN public_movies p ON p.id=a.public_movie_id WHERE a.slug=$1 AND p.redirect_to_id IS NULL),
 (SELECT c.id FROM public_movies p JOIN public_movies c ON c.id=coalesce(p.redirect_to_id,p.id) WHERE p.id=$2 AND c.redirect_to_id IS NULL),
 0)::bigint`, slug, lookupID).Scan(&id)
	return &id, err
}

// historyPublicChainSQL mirrors schedule.PublicChain for a theaters row t. Its
// literals come from static schedule tables, never from a request.
var historyPublicChainSQL = func() string {
	quoted := func(values []string) string { return "('" + strings.Join(values, "','") + "')" }
	var providers []string
	for _, provider := range schedule.IndependentProviders() {
		providers = append(providers, string(provider))
	}
	var sql strings.Builder
	sql.WriteString("CASE WHEN t.provider NOT IN " + quoted(providers) + " THEN t.provider")
	for _, brand := range schedule.BrandChains() {
		sql.WriteString(" WHEN t.id IN " + quoted(brand.TheaterIDs) + " THEN '" + string(brand.Chain) + "'")
	}
	sql.WriteString(" ELSE '" + string(schedule.ChainIndependent) + "' END")
	return sql.String()
}()

const historyCoverageSQL = `SELECT transaction_timestamp(),applied_revision,processed_at,coverage
 FROM screening_statistics_state WHERE singleton AND ready`

// Mirror schedule.correctFrenchVersions, then schedule.statisticsEffectiveLanguage, using current canonical metadata,
// never the redirected movie or source cache, even when canonical language is NULL.
const historyEffectiveLanguageSQL = `CASE WHEN h.language='VF' AND s.original_language='fr' THEN 'VOF'
 WHEN h.language='VOSTFR' AND s.french_only THEN CASE WHEN s.provider='cgr' THEN 'VFSTF' ELSE 'VOF' END
 WHEN h.language IN ('VF','VOSTFR','VO','VF_SME','VFSTF') THEN h.language ELSE 'unknown' END`

// historyLocatedSQL is true when a city, theater, chain or pass filter
// restricts theaters. Custom plans fold it to a constant.
const historyLocatedSQL = `(coalesce(cardinality($3::text[]),0)>0 OR coalesce(cardinality($4::text[]),0)>0 OR $5<>'' OR $9<>'')`

// Select theater keys once and semi-join them. Joining the materialized theater
// inventory here can rescan it for every screening when combined filters are
// underestimated; membership preserves the same unique-theater semantics.
// Without a location filter the membership test is skipped: every counter row
// has a membership row with the same dimensions, and the integrity check in
// the same snapshot proves each membership theater exists. Underestimated, the
// test still became a nested loop rescanning every theater for each row.
// Count narrow canonical movie/theater pairs before joining display metadata.
// Reuse their weights for rankings without multiplying screenings by genres,
// passes or the number of source identities mapped to one public movie.
// Shared predicates preserve exact cross-filter semantics for both time grains.
const historyMatchedFiltersSQL = `(NOT ` + historyLocatedSQL + ` OR h.theater_id IN (SELECT id FROM matched_theaters))
 AND ` + historyMovieFiltersSQL

const historyMatchedColumnsSQL = `h.service_date,h.weekday,h.hour,h.theater_id,s.movie_id,h.showtime_count,
 ` + historyEffectiveLanguageSQL + ` language,
 CASE WHEN h.format IN ('2D','3D','IMAX','DOLBY','SCREENX','LASER_ULTRA','4DX','ICE','INFINITY_VISION') THEN h.format ELSE 'unknown' END format`

const historyMovieFiltersSQL = `($10::bigint IS NULL OR s.movie_id=$10)
 AND ($6='' OR ` + historyEffectiveLanguageSQL + `=$6)
 AND ($7='' OR CASE WHEN h.format IN ('2D','3D','IMAX','DOLBY','SCREENX','LASER_ULTRA','4DX','ICE','INFINITY_VISION') THEN h.format ELSE 'unknown' END=$7)
 AND ($8='' OR EXISTS (SELECT 1 FROM movie_genres g WHERE g.id=s.movie_id AND g.value=$8))`

// All-time daily counts with a location filter start from the selected
// theaters through the theater/date index. OFFSET 0 keeps the planner, misled
// by tiny CTE estimates, from reading every movie's daily counters before
// filtering theaters.
//
// Genre counts test movie membership through one array, which PostgreSQL
// hashes: joining the two underestimated CTEs compared every movie genre with
// every movie.
//
// All-time counters of one film are read by source identity: joining them to
// source_movies would scan the counters of every film first.
var historyStatisticsSQL = historyCanonicalCTE + `, matched_theaters AS MATERIALIZED (
 SELECT t.id FROM theaters t
 WHERE (coalesce(cardinality($3::text[]),0)=0 OR t.city_slug=ANY($3)) AND (coalesce(cardinality($4::text[]),0)=0 OR t.id=ANY($4))
 AND ($5='' OR t.provider=$5 OR ` + historyPublicChainSQL + `=$5) AND ($9='' OR $9=ANY(t.passes))
), facts AS NOT MATERIALIZED (
 SELECT NULL::date service_date,weekday,hour,provider,movie_provider_id,theater_id,language,format,showtime_count FROM screening_statistics_all_time WHERE $1::text='' AND $10::bigint IS NULL
 UNION ALL
 SELECT service_date,extract(isodow FROM service_date)::smallint AS weekday,hour,provider,movie_provider_id,theater_id,language,format,showtime_count
 FROM screening_statistics_hourly WHERE $1::text<>'' AND service_date>=nullif($1,'')::date AND service_date<=nullif($2,'')::date
), matched AS MATERIALIZED (
 SELECT ` + historyMatchedColumnsSQL + `
 FROM facts h JOIN source_movies s USING(provider,movie_provider_id)
 WHERE ` + historyMatchedFiltersSQL + `
 UNION ALL
 SELECT ` + historyMatchedColumnsSQL + `
 FROM source_movies s
 CROSS JOIN LATERAL (SELECT NULL::date service_date,a.weekday,a.hour,a.theater_id,a.language,a.format,a.showtime_count FROM screening_statistics_all_time a WHERE (a.provider,a.movie_provider_id)=(s.provider,s.movie_provider_id) OFFSET 0) h
 WHERE $1::text='' AND $10::bigint IS NOT NULL AND ` + historyMatchedFiltersSQL + `
), daily_counts AS MATERIALIZED (
 SELECT service_date,sum(showtime_count) showtime_count FROM matched WHERE $1::text<>'' GROUP BY service_date
 UNION ALL
 SELECT h.service_date,sum(h.showtime_count) showtime_count FROM screening_statistics_daily h JOIN source_movies s USING(provider,movie_provider_id)
 WHERE $1::text='' AND NOT ` + historyLocatedSQL + ` AND ` + historyMovieFiltersSQL + ` GROUP BY h.service_date
 UNION ALL
 SELECT h.service_date,sum(h.showtime_count) showtime_count FROM matched_theaters mt
 CROSS JOIN LATERAL (SELECT d.provider,d.movie_provider_id,d.language,d.format,d.service_date,d.showtime_count FROM screening_statistics_daily d WHERE d.theater_id=mt.id OFFSET 0) h
 JOIN source_movies s USING(provider,movie_provider_id)
 WHERE $1::text='' AND ` + historyLocatedSQL + ` AND ` + historyMovieFiltersSQL + ` GROUP BY h.service_date
), daily_showtimes AS (
 SELECT (b.first_date+d.day_offset)::text date,coalesce(c.showtime_count,0) showtime_count
 FROM (SELECT min(service_date) first_date,max(service_date) last_date FROM daily_counts) b
 CROSS JOIN LATERAL generate_series(0,b.last_date-b.first_date) d(day_offset)
 LEFT JOIN daily_counts c ON c.service_date=b.first_date+d.day_offset
), movie_theaters AS MATERIALIZED (
 SELECT movie_id,theater_id,sum(showtime_count) showtime_count FROM matched GROUP BY movie_id,theater_id
), chain_counts AS (
 SELECT ` + historyPublicChainSQL + ` chain,sum(h.showtime_count) showtime_count,count(DISTINCT h.movie_id) movie_count,count(DISTINCT h.theater_id) theater_count
 FROM movie_theaters h JOIN theaters t ON t.id=h.theater_id GROUP BY 1
), movie_counts AS MATERIALIZED (
 SELECT 'film-'||m.id slug,m.id,m.title,m.runtime,c.showtime_count,c.theater_count
 FROM (SELECT movie_id,sum(showtime_count) showtime_count,count(*) theater_count FROM movie_theaters GROUP BY movie_id) c
 JOIN movies m ON m.id=c.movie_id
), top_showtimes AS (
 SELECT slug,title,showtime_count,theater_count FROM movie_counts ORDER BY showtime_count DESC,theater_count DESC,lower(btrim(title,` + historyWhitespace + `) COLLATE pg_catalog.pg_c_utf8) COLLATE "C",slug COLLATE "C" LIMIT 10
), top_theaters AS (
 SELECT slug,title,showtime_count,theater_count FROM movie_counts ORDER BY theater_count DESC,showtime_count DESC,lower(btrim(title,` + historyWhitespace + `) COLLATE pg_catalog.pg_c_utf8) COLLATE "C",slug COLLATE "C" LIMIT 10
), city_counts AS MATERIALIZED (
 SELECT t.city_slug slug,min(t.city_name COLLATE "C") name,sum(h.showtime_count) showtime_count,count(DISTINCT h.movie_id) movie_count,count(DISTINCT t.id) theater_count
 FROM movie_theaters h JOIN theaters t ON t.id=h.theater_id GROUP BY t.city_slug
), city_ranks AS (
 SELECT * FROM city_counts ORDER BY showtime_count DESC,movie_count DESC,lower(btrim(name,` + historyWhitespace + `) COLLATE pg_catalog.pg_c_utf8) COLLATE "C",slug COLLATE "C" LIMIT 100
), theater_counts AS MATERIALIZED (
 SELECT t.id,t.slug,t.name,t.city_name city,t.city_slug,t.provider chain,c.showtime_count,c.movie_count
 FROM (SELECT theater_id,sum(showtime_count) showtime_count,count(*) movie_count FROM movie_theaters GROUP BY theater_id) c
 JOIN theaters t ON t.id=c.theater_id
), theater_ranks AS (
 SELECT * FROM theater_counts ORDER BY showtime_count DESC,movie_count DESC,lower(btrim(name,` + historyWhitespace + `) COLLATE pg_catalog.pg_c_utf8) COLLATE "C",id COLLATE "C" LIMIT 100
), genre_counts AS MATERIALIZED (
 SELECT g.value,CASE WHEN g.value='unknown' THEN 'Non renseigné' ELSE (SELECT min(all_genres.label COLLATE "C") FROM movie_genres all_genres WHERE all_genres.value=g.value) END label,count(DISTINCT g.id) count
 FROM movie_genres g WHERE g.id=ANY(ARRAY(SELECT id FROM movie_counts)) GROUP BY g.value
), genre_ranks AS (
 SELECT * FROM genre_counts ORDER BY count DESC,lower(btrim(label,` + historyWhitespace + `) COLLATE pg_catalog.pg_c_utf8) COLLATE "C",value COLLATE "C" LIMIT 100
), heat AS (
 SELECT weekday,hour,sum(showtime_count) showtime_count FROM matched GROUP BY weekday,hour
), versions AS (
 SELECT language value,CASE WHEN language='unknown' THEN 'Non renseigné' ELSE language END label,sum(showtime_count) count FROM matched GROUP BY language ORDER BY count DESC,lower(CASE WHEN language='unknown' THEN 'Non renseigné' ELSE language END) COLLATE "C",language COLLATE "C"
), formats AS (
 SELECT format value,CASE WHEN format='unknown' THEN 'Non renseigné' ELSE format END label,sum(showtime_count) count FROM matched GROUP BY format ORDER BY count DESC,lower(CASE WHEN format='unknown' THEN 'Non renseigné' ELSE format END) COLLATE "C",format COLLATE "C"
), runtime_counts AS (
 SELECT CASE WHEN runtime<=0 OR runtime>153722867 THEN 'unknown' WHEN runtime<90 THEN 'short' WHEN runtime<=120 THEN 'medium' ELSE 'long' END value,count(*) count FROM movie_counts GROUP BY 1
)
SELECT jsonb_build_object(
 'totals',jsonb_build_object('showtimes',(SELECT coalesce(sum(showtime_count),0) FROM matched),'movies',(SELECT count(*) FROM movie_counts),'cities',(SELECT count(*) FROM city_counts),'theaters',(SELECT count(*) FROM theater_counts)),
 'daily_showtimes',coalesce((SELECT jsonb_agg(d ORDER BY d.date) FROM daily_showtimes d),'[]'),
 'chains',coalesce((SELECT jsonb_agg(c ORDER BY c.showtime_count DESC,c.movie_count DESC,c.chain COLLATE "C" ASC) FROM chain_counts c),'[]'),
 'top_movies',jsonb_build_object('by_showtimes',coalesce((SELECT jsonb_agg(t) FROM top_showtimes t),'[]'),'by_theaters',coalesce((SELECT jsonb_agg(t) FROM top_theaters t),'[]')),
 'heatmap',(SELECT jsonb_agg(jsonb_build_object('weekday',d,'hour',h,'showtime_count',coalesce(x.showtime_count,0)) ORDER BY d,h) FROM generate_series(1,7) d CROSS JOIN generate_series(0,23) h LEFT JOIN heat x ON x.weekday=d AND x.hour=h),
 'versions',coalesce((SELECT jsonb_agg(v) FROM versions v),'[]'),'formats',coalesce((SELECT jsonb_agg(f) FROM formats f),'[]'),
 'genres',coalesce((SELECT jsonb_agg(g) FROM genre_ranks g),'[]'),
 'runtimes',(SELECT jsonb_agg(jsonb_build_object('value',r.value,'label',r.label,'count',coalesce(c.count,0)) ORDER BY r.position) FROM (VALUES (1,'short','Moins de 1h30'),(2,'medium','De 1h30 à 2h'),(3,'long','Plus de 2h'),(4,'unknown','Non renseignée')) r(position,value,label) LEFT JOIN runtime_counts c USING(value)),
 'local',jsonb_build_object('cities',coalesce((SELECT jsonb_agg(c) FROM city_ranks c),'[]'),'theaters',coalesce((SELECT jsonb_agg(t) FROM theater_ranks t),'[]')),
 'concentration',jsonb_build_object('top_movie_count',(SELECT count(*) FROM top_showtimes),'top_showtime_count',coalesce((SELECT sum(showtime_count) FROM top_showtimes),0),'other_showtime_count',(SELECT coalesce(sum(showtime_count),0) FROM matched)-coalesce((SELECT sum(showtime_count) FROM top_showtimes),0)),
 'limits',jsonb_build_object('genres',(SELECT count(*)>100 FROM genre_counts),'local',jsonb_build_object('cities',(SELECT count(*)>100 FROM city_counts),'theaters',(SELECT count(*)>100 FROM theater_counts)))
)`
