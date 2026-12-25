package schedulepg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/geocoding"
	"messeances/api/internal/schedule"
	"messeances/api/internal/trailer"
)

func (s *Store) Load(ctx context.Context) (schedule.Dataset, schedule.SnapshotRevision, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("begin schedule load failed")
	}
	defer rollbackScheduleTx(tx)
	data, revision, err := loadDataset(ctx, tx)
	if err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("commit schedule load failed")
	}
	return data, revision, nil
}

// The API's schedule source reads week history through this optional interface.
var _ schedule.WeekHistoryReader = (*Store)(nil)

// LoadWeekHistory reads retained showtime counts of the current Paris cinema
// week, from its Wednesday through today. Provider publications only carry
// their sync date onward, so retained history is the only record of the
// week's elapsed days. The schedule source reads it apart from Load, under its
// own budget, so it never delays snapshot freshness.
//
// History keeps every showing ever published, including sessions a provider
// later cancelled or re-issued under a new ID (UGC re-issues presales, often
// in another room: up to ~10% of a day). A retained session is dropped when a
// later publication covered its theater and date before it started without
// listing it. Sighting times prove such a publication: any session of that
// theater and date first or last seen after the session's last sighting and
// before its start. Sessions that only disappeared once started stay counted.
//
// The week grows to about 170,000 sessions by Tuesday. The default work_mem
// then sorts them on disk, which more than doubles the read.
func (s *Store) LoadWeekHistory(ctx context.Context) (schedule.WeekHistory, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return schedule.WeekHistory{}, fmt.Errorf("begin week history read failed")
	}
	defer rollbackScheduleTx(tx)
	var today time.Time
	if err := tx.QueryRow(ctx, `SELECT (clock_timestamp() AT TIME ZONE 'Europe/Paris')::date`).Scan(&today); err != nil {
		return schedule.WeekHistory{}, fmt.Errorf("read week history date failed")
	}
	from := schedule.CinemaWeekStart(today)
	if _, err := tx.Exec(ctx, `SET LOCAL work_mem='64MB'`); err != nil {
		return schedule.WeekHistory{}, fmt.Errorf("prepare week history read failed")
	}
	rows, err := tx.Query(ctx, `WITH week AS MATERIALIZED (
 SELECT provider, theater_id, service_date, movie_provider_id, start_time, first_seen_at, last_seen_at
 FROM screening_history_showtimes WHERE service_date BETWEEN $1 AND $2
), sightings AS MATERIALIZED (
 SELECT DISTINCT theater_id, service_date, seen_at FROM week CROSS JOIN LATERAL (VALUES (first_seen_at), (last_seen_at)) v(seen_at)
)
SELECT w.provider, w.movie_provider_id, w.theater_id, w.service_date, count(*)
FROM week w
WHERE NOT EXISTS (SELECT 1 FROM sightings x WHERE x.theater_id = w.theater_id AND x.service_date = w.service_date AND x.seen_at > w.last_seen_at AND x.seen_at < w.start_time)
GROUP BY 1, 2, 3, 4`, from, today)
	if err != nil {
		return schedule.WeekHistory{}, fmt.Errorf("read week history failed")
	}
	counts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (schedule.WeekHistorySourceCount, error) {
		var count schedule.WeekHistorySourceCount
		var date time.Time
		err := row.Scan(&count.Provider, &count.SourceMovieID, &count.TheaterID, &date, &count.Count)
		count.ServiceDate = schedule.FormatServiceDate(date)
		return count, err
	})
	if err != nil {
		return schedule.WeekHistory{}, fmt.Errorf("read week history failed")
	}
	if err := tx.Commit(ctx); err != nil {
		return schedule.WeekHistory{}, fmt.Errorf("commit week history read failed")
	}
	return schedule.WeekHistory{From: schedule.FormatServiceDate(from), Through: schedule.FormatServiceDate(today), Counts: counts}, nil
}

// loadDataset reuses the caller's transaction snapshot, including catalog and
// locations. Callers validate it with schedule.NewValidatedSnapshotView.
func loadDataset(ctx context.Context, tx pgx.Tx) (schedule.Dataset, schedule.SnapshotRevision, error) {
	data, revision, err := loadMetadata(ctx, tx)
	if err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT version FROM theater_technology_state WHERE singleton`).Scan(&revision.TheaterTechnologyVersion); err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("read theater technology revision failed")
	}
	if revision.ScheduleVersion > 0 {
		data.Theaters, err = loadTheaterAggregate(ctx, tx, revision.ScheduleVersion)
		if err != nil {
			return schedule.Dataset{}, schedule.SnapshotRevision{}, err
		}
		movies, err := loadMovieAggregate(ctx, tx, revision.ScheduleVersion)
		if err != nil {
			return schedule.Dataset{}, schedule.SnapshotRevision{}, err
		}
		data.Showtimes, err = loadShowtimeAggregate(ctx, tx, revision.ScheduleVersion, movies)
		if err != nil {
			return schedule.Dataset{}, schedule.SnapshotRevision{}, err
		}
	} else {
		data.Theaters = []schedule.TheaterRecord{}
		data.Showtimes = []schedule.ShowtimeRecord{}
	}
	data.PublicMovies, data.MovieSources, data.MovieAliases, err = loadPublicMovieCatalog(ctx, tx)
	if err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, err
	}
	if revision.ScheduleVersion < 0 || revision.EnrichmentVersion < 0 || revision.TheaterLocationVersion < 0 || revision.TheaterTechnologyVersion < 0 {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("invalid schedule snapshot revision")
	}
	return data, revision, nil
}

func loadMetadata(ctx context.Context, tx pgx.Tx) (schedule.Dataset, schedule.SnapshotRevision, error) {
	var data schedule.Dataset
	var revision schedule.SnapshotRevision
	var from, through time.Time
	var provider, scope string
	err := tx.QueryRow(ctx, `SELECT s.version, e.version, l.version, s.schema_version, s.provider, s.scope, s.generated_at, s.timezone, s.window_from, s.window_through FROM schedule_snapshot s CROSS JOIN movie_enrichment_state e CROSS JOIN theater_location_state l WHERE s.singleton=true AND e.singleton=true AND l.singleton=true`).Scan(&revision.ScheduleVersion, &revision.EnrichmentVersion, &revision.TheaterLocationVersion, &data.SchemaVersion, &provider, &scope, &data.GeneratedAt, &data.Timezone, &from, &through)
	if errors.Is(err, pgx.ErrNoRows) {
		var upcoming *time.Time
		err = tx.QueryRow(ctx, `SELECT p.published_at,u.completed_at,e.version,l.version
FROM (SELECT max(published_at) AS published_at FROM (
 SELECT completed_at AS published_at FROM tmdb_upcoming_state WHERE singleton
 UNION ALL SELECT published_at FROM tmdb_catalog_imports
) publications) p CROSS JOIN movie_enrichment_state e CROSS JOIN theater_location_state l
LEFT JOIN tmdb_upcoming_state u ON u.singleton
WHERE p.published_at IS NOT NULL AND e.singleton AND l.singleton`).Scan(&data.CatalogPublishedAt, &upcoming, &revision.EnrichmentVersion, &revision.TheaterLocationVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return schedule.Dataset{}, schedule.SnapshotRevision{}, schedule.ErrNoCompleteSnapshot
		}
		if err != nil {
			return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("read catalog metadata failed")
		}
		if upcoming != nil {
			data.UpcomingCompletedAt = upcoming.UTC()
		}
		data.CatalogPublishedAt = data.CatalogPublishedAt.UTC()
		data.GeneratedAt, data.SchemaVersion, data.Timezone = data.CatalogPublishedAt, schedule.SchemaVersion, schedule.Timezone
		return data, revision, nil
	}
	if err != nil {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("read schedule snapshot metadata failed")
	}
	data.GeneratedAt = data.GeneratedAt.UTC()
	data.Provider, data.Scope = schedule.Provider(provider), schedule.Scope(scope)
	data.Window = schedule.Window{From: schedule.FormatServiceDate(from), Through: schedule.FormatServiceDate(through)}
	data.Showtimes = []schedule.ShowtimeRecord{}
	err = tx.QueryRow(ctx, "SELECT completed_at FROM tmdb_upcoming_state WHERE singleton").Scan(&data.UpcomingCompletedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return schedule.Dataset{}, schedule.SnapshotRevision{}, fmt.Errorf("read upcoming publication failed")
	}
	data.UpcomingCompletedAt = data.UpcomingCompletedAt.UTC()
	return data, revision, nil
}

func loadShowtimeAggregate(ctx context.Context, tx pgx.Tx, version int64, movies map[string]schedule.MovieRecord) ([]schedule.ShowtimeRecord, error) {
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return nil, fmt.Errorf("load schedule timezone failed")
	}
	showtimes := []schedule.ShowtimeRecord{}
	referencedMovies := map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT provider, id, provider_showing_id, service_date, theater_id, movie_provider_id, start_time, end_time, language, provider_version, format, room, booking_url, first_part_duration_minutes, labels FROM showtimes WHERE generation_id=$1 ORDER BY theater_id, service_date, start_time, id`, version)
	if err != nil {
		return nil, fmt.Errorf("read showtimes failed")
	}
	for rows.Next() {
		var showing schedule.ShowtimeRecord
		var date time.Time
		var movieID string
		var provider, language, format string
		var labels []string
		if err := rows.Scan(&provider, &showing.ID, &showing.ProviderShowingID, &date, &showing.TheaterID, &movieID, &showing.StartTime, &showing.EndTime, &language, &showing.ProviderVersion, &format, &showing.Room, &showing.BookingURL, &showing.FirstPartDurationMinutes, &labels); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read showtimes failed")
		}
		showing.Provider, showing.Language, showing.Format = schedule.Provider(provider), schedule.Language(language), schedule.Format(format)
		for _, label := range labels {
			showing.Labels = append(showing.Labels, schedule.SessionLabel(label))
		}
		movieKey := string(showing.Provider) + "\x00" + movieID
		movie, ok := movies[movieKey]
		if !ok {
			rows.Close()
			return nil, fmt.Errorf("showtime references missing movie")
		}
		showing.ServiceDate = schedule.FormatServiceDate(date)
		showing.Movie = movie
		showing.StartTime = showing.StartTime.In(location)
		showing.EndTime = showing.EndTime.In(location)
		referencedMovies[movieKey] = true
		showtimes = append(showtimes, showing)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read showtimes failed")
	}
	rows.Close()
	if len(referencedMovies) != len(movies) {
		return nil, fmt.Errorf("unreferenced movie row")
	}
	return showtimes, nil
}

func loadTheaterAggregate(ctx context.Context, tx pgx.Tx, version int64) ([]schedule.TheaterRecord, error) {
	theaters := []schedule.TheaterRecord{}
	indexByID := map[string]int{}
	rows, err := tx.Query(ctx, `SELECT t.provider, t.id, t.provider_id, t.slug, t.name, t.address, t.city, t.postal_code,
       l.latitude, l.longitude, l.status, l.address_hash
FROM theaters t
LEFT JOIN theater_locations l ON l.provider=t.provider AND l.provider_theater_id=t.provider_id
WHERE t.generation_id=$1
ORDER BY t.provider, t.provider_id, t.id`, version)
	if err != nil {
		return nil, fmt.Errorf("read theaters failed")
	}
	for rows.Next() {
		var theater schedule.TheaterRecord
		var provider string
		var latitude, longitude *float64
		var status, addressHash *string
		if err := rows.Scan(&provider, &theater.ID, &theater.ProviderID, &theater.Slug, &theater.Name, &theater.Address, &theater.City, &theater.PostalCode, &latitude, &longitude, &status, &addressHash); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read theaters failed")
		}
		theater.Provider = schedule.Provider(provider)
		if status != nil && (*status == string(geocoding.StatusManual) || *status == string(geocoding.StatusMatched) && addressHash != nil && *addressHash == geocoding.AddressHash(theater.Address, theater.PostalCode, theater.City)) {
			theater.Latitude, theater.Longitude = latitude, longitude
		}
		if _, exists := indexByID[theater.ID]; exists {
			rows.Close()
			return nil, fmt.Errorf("duplicate theater row")
		}
		theater.AvailableDates = []string{}
		theater.AcceptedPasses = []string{}
		indexByID[theater.ID] = len(theaters)
		theaters = append(theaters, theater)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read theaters failed")
	}
	rows.Close()
	rows, err = tx.Query(ctx, `SELECT theater_id, service_date FROM theater_dates WHERE generation_id=$1 ORDER BY theater_id, service_date`, version)
	if err != nil {
		return nil, fmt.Errorf("read theater dates failed")
	}
	for rows.Next() {
		var theaterID string
		var date time.Time
		if err := rows.Scan(&theaterID, &date); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read theater dates failed")
		}
		index, ok := indexByID[theaterID]
		if !ok {
			rows.Close()
			return nil, fmt.Errorf("unrepresentable theater date row")
		}
		theaters[index].AvailableDates = append(theaters[index].AvailableDates, schedule.FormatServiceDate(date))
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read theater dates failed")
	}
	rows.Close()
	rows, err = tx.Query(ctx, `SELECT tp.theater_id, tp.pass_code FROM theater_passes tp WHERE tp.generation_id=$1 ORDER BY tp.theater_id, tp.pass_code`, version)
	if err != nil {
		return nil, fmt.Errorf("read theater passes failed")
	}
	linkedPasses := 0
	for rows.Next() {
		var theaterID, code string
		if err := rows.Scan(&theaterID, &code); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read theater passes failed")
		}
		index, ok := indexByID[theaterID]
		if !ok || code != "UGC_ILLIMITE" || theaters[index].Provider != schedule.ProviderUGC || len(theaters[index].AcceptedPasses) != 0 {
			rows.Close()
			return nil, fmt.Errorf("unrepresentable theater pass row")
		}
		theaters[index].AcceptedPasses = append(theaters[index].AcceptedPasses, code)
		linkedPasses++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read theater passes failed")
	}
	rows.Close()
	var passCount int
	ugcTheaters := 0
	for _, theater := range theaters {
		if theater.Provider == schedule.ProviderUGC {
			ugcTheaters++
		}
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM passes").Scan(&passCount); err != nil || passCount != 1 || linkedPasses != ugcTheaters {
		return nil, fmt.Errorf("unrepresentable pass rows")
	}
	rows, err = tx.Query(ctx, `SELECT s.theater_id,s.format FROM theater_technology_summary s
JOIN theaters t ON t.id=s.theater_id AND t.generation_id=$1
CROSS JOIN theater_technology_state state WHERE state.singleton AND state.ready
ORDER BY s.theater_id,s.format`, version)
	if err != nil {
		return nil, fmt.Errorf("read theater technologies failed")
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var format schedule.Format
		if err := rows.Scan(&id, &format); err != nil {
			return nil, fmt.Errorf("read theater technologies failed")
		}
		position, ok := indexByID[id]
		if !ok || !schedule.IsTechnologyFormat(format) {
			return nil, fmt.Errorf("invalid theater technology")
		}
		theaters[position].Technologies = append(theaters[position].Technologies, format)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read theater technologies failed")
	}
	return theaters, nil
}

func loadMovieAggregate(ctx context.Context, tx pgx.Tx, version int64) (map[string]schedule.MovieRecord, error) {
	movies := map[string]schedule.MovieRecord{}
	rows, err := tx.Query(ctx, `SELECT m.provider, m.provider_id, m.slug, m.title, m.runtime_minutes, COALESCE(m.poster_url, ''), COALESCE(m.source_overview,''), COALESCE(m.source_release_date::text,''), m.source_genres, source.public_movie_id, COALESCE(m.source_page_url,'')
FROM movies m
JOIN public_movie_sources source ON source.source_provider=m.provider AND source.source_movie_id=m.provider_id
WHERE m.generation_id=$1
ORDER BY m.provider, m.provider_id`, version)
	if err != nil {
		return nil, fmt.Errorf("read movies failed")
	}
	for rows.Next() {
		var movie schedule.MovieRecord
		var provider string
		var sourceOverview, sourceReleaseDate string
		var sourceGenres []string
		if err := rows.Scan(&provider, &movie.ProviderID, &movie.Slug, &movie.Title, &movie.RuntimeMinutes, &movie.PosterURL, &sourceOverview, &sourceReleaseDate, &sourceGenres, &movie.PublicMovieID, &movie.SourcePageURL); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read movies failed")
		}
		movie.Provider = schedule.Provider(provider)
		movie.Overview, movie.ReleaseDate, movie.Genres = sourceOverview, sourceReleaseDate, append([]string(nil), sourceGenres...)
		movieKey := string(movie.Provider) + "\x00" + movie.ProviderID
		if _, exists := movies[movieKey]; exists {
			rows.Close()
			return nil, fmt.Errorf("duplicate movie row")
		}
		movies[movieKey] = movie
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read movies failed")
	}
	rows.Close()
	return movies, nil
}

// loadPublicMovieCatalog reads cached TMDB directors, spoken languages, SensCritique IDs and the
// non-film classification through the rows' JSON form so that a schema predating
// migration 093 loads with no directors, one predating 104 with films only and
// one predating 119 or 127 with no SensCritique IDs or spoken languages. OFFSET 0 converts each cached row
// once instead of once per field.
// An administrator's non-film class (migration 105) wins over reconciliation's.
func loadPublicMovieCatalog(ctx context.Context, tx pgx.Tx) ([]schedule.PublicMovieRecord, []schedule.PublicMovieSourceRecord, []schedule.MovieSlugAliasRecord, error) {
	movies := []schedule.PublicMovieRecord{}
	rows, err := tx.Query(ctx, `SELECT movie.id, COALESCE(movie.redirect_to_id,0), COALESCE(movie.identity_anchor_provider,''), COALESCE(movie.identity_anchor_source_movie_id,''),
	       CASE WHEN override.title_overridden THEN override.title ELSE movie.title END,
	       COALESCE(tmdb.provider_title,''), COALESCE(cached.document->'directors','[]'::jsonb), COALESCE(cached.document->'spoken_languages','[]'::jsonb), COALESCE((cached.document->>'senscritique_id')::bigint,0),
	       CASE WHEN override.runtime_minutes_overridden THEN override.runtime_minutes ELSE movie.runtime_minutes END,
	       COALESCE(CASE WHEN override.poster_url_overridden THEN override.poster_url ELSE movie.poster_url END,''),
	       COALESCE(CASE WHEN override.backdrop_url_overridden THEN override.backdrop_url ELSE movie.backdrop_url END,''),
	       COALESCE(CASE WHEN override.overview_overridden THEN override.overview ELSE movie.overview END,''),
	       COALESCE((CASE WHEN override.release_date_overridden THEN override.release_date ELSE movie.release_date END)::text,''),
	       CASE WHEN override.genres_overridden THEN override.genres ELSE movie.genres END,
	       COALESCE(movie.confirmed_tmdb_id,0), COALESCE(movie.imdb_id,''), COALESCE(movie.original_language,''), COALESCE(movie.metacritic_id,''),
	       COALESCE(CASE WHEN override.trailer_vf_youtube_key_overridden THEN override.trailer_vf_youtube_key ELSE movie.trailer_vf_youtube_key END,''),
	       COALESCE(CASE WHEN override.trailer_vo_youtube_key_overridden THEN override.trailer_vo_youtube_key ELSE movie.trailer_vo_youtube_key END,''),
	       movie.updated_at, COALESCE(tmdb.runtime_minutes, 0), COALESCE(movie.identity_anchor_tmdb_id,0), COALESCE(upcoming.french_release_date::text,''), upcoming.tmdb_id IS NOT NULL, COALESCE(upcoming.active,false), COALESCE(upcoming.decision='excluded',false), CASE WHEN COALESCE((to_jsonb(override)->>'non_film_overridden')::boolean,false) THEN COALESCE(to_jsonb(override)->>'non_film_category','') ELSE COALESCE(to_jsonb(movie)->>'non_film_category','') END,
	       CASE WHEN COALESCE((to_jsonb(override)->>'non_film_overridden')::boolean,false) THEN COALESCE(to_jsonb(override)->>'non_film_kind','') ELSE COALESCE(to_jsonb(movie)->>'non_film_kind','') END, CASE WHEN COALESCE(CASE WHEN override.trailer_vf_youtube_key_overridden THEN override.trailer_vf_youtube_key ELSE movie.trailer_vf_youtube_key END,'')<>'' THEN CASE WHEN coalesce(override.trailer_vf_youtube_key_overridden,false) THEN 'admin' ELSE 'tmdb' END WHEN coalesce(override.trailer_vo_youtube_key_overridden,false) THEN 'admin' ELSE 'tmdb' END
FROM public_movies movie
LEFT JOIN tmdb_upcoming_movies upcoming ON upcoming.public_movie_id=movie.id
LEFT JOIN public_movie_metadata_overrides override ON override.public_movie_id=movie.id
LEFT JOIN movie_metadata_cache tmdb ON tmdb.provider='tmdb' AND tmdb.locale='fr-FR' AND tmdb.provider_movie_id=movie.confirmed_tmdb_id
LEFT JOIN LATERAL (SELECT to_jsonb(tmdb) AS document OFFSET 0) cached ON true
ORDER BY movie.id`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read public movies failed")
	}
	for rows.Next() {
		var movie schedule.PublicMovieRecord
		var provider string
		if err := rows.Scan(&movie.ID, &movie.RedirectToID, &provider, &movie.IdentityAnchorSourceID, &movie.Title, &movie.OriginalTitle, &movie.Directors, &movie.SpokenLanguages, &movie.SensCritiqueID, &movie.RuntimeMinutes, &movie.PosterURL, &movie.BackdropURL, &movie.Overview, &movie.ReleaseDate, &movie.Genres, &movie.TMDBID, &movie.IMDBID, &movie.OriginalLanguage, &movie.MetacriticID, &movie.TrailerVFYouTubeKey, &movie.TrailerVOYouTubeKey, &movie.UpdatedAt, &movie.TMDBRuntimeMinutes, &movie.IdentityAnchorTMDBID, &movie.FrenchReleaseDate, &movie.HasUpcomingRelease, &movie.UpcomingActive, &movie.UpcomingExcluded, &movie.NonFilmCategory, &movie.NonFilmKind, &movie.TrailerSource); err != nil {
			rows.Close()
			return nil, nil, nil, fmt.Errorf("read public movies failed")
		}
		movie.IdentityAnchorProvider = schedule.Provider(provider)
		movie.UpdatedAt = movie.UpdatedAt.UTC()
		movies = append(movies, movie)
	}
	if rows.Err() != nil {
		rows.Close()
		return nil, nil, nil, fmt.Errorf("read public movies failed")
	}
	rows.Close()

	fallbacks, err := trailer.Fallbacks(ctx, tx)
	if err != nil {
		return nil, nil, nil, err
	}
	for i := range movies {
		movies[i].Trailer = fallbacks[movies[i].ID]
	}
	sources := []schedule.PublicMovieSourceRecord{}
	rows, err = tx.Query(ctx, `SELECT source_provider, source_movie_id, public_movie_id, source_slug, title, runtime_minutes,
       COALESCE(poster_url,''), COALESCE(overview,''), COALESCE(release_date::text,''), genres
FROM public_movie_sources ORDER BY source_provider, source_movie_id`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read public movie sources failed")
	}
	for rows.Next() {
		var source schedule.PublicMovieSourceRecord
		var provider string
		if err := rows.Scan(&provider, &source.SourceMovieID, &source.PublicMovieID, &source.SourceSlug, &source.Title, &source.RuntimeMinutes, &source.PosterURL, &source.Overview, &source.ReleaseDate, &source.Genres); err != nil {
			rows.Close()
			return nil, nil, nil, fmt.Errorf("read public movie sources failed")
		}
		source.Provider = schedule.Provider(provider)
		sources = append(sources, source)
	}
	if rows.Err() != nil {
		rows.Close()
		return nil, nil, nil, fmt.Errorf("read public movie sources failed")
	}
	rows.Close()

	aliases := []schedule.MovieSlugAliasRecord{}
	rows, err = tx.Query(ctx, `SELECT slug, public_movie_id, alias_kind, COALESCE(source_provider,''), COALESCE(source_movie_id,'') FROM movie_slug_aliases ORDER BY slug`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read movie aliases failed")
	}
	for rows.Next() {
		var alias schedule.MovieSlugAliasRecord
		var provider string
		if err := rows.Scan(&alias.Slug, &alias.PublicMovieID, &alias.Kind, &provider, &alias.SourceMovieID); err != nil {
			rows.Close()
			return nil, nil, nil, fmt.Errorf("read movie aliases failed")
		}
		alias.Provider = schedule.Provider(provider)
		aliases = append(aliases, alias)
	}
	if rows.Err() != nil {
		rows.Close()
		return nil, nil, nil, fmt.Errorf("read movie aliases failed")
	}
	rows.Close()
	return movies, sources, aliases, nil
}
