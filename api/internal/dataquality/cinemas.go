package dataquality

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	nextWeek      = 7 * 24 * time.Hour
	nextFortnight = 14 * 24 * time.Hour
	lastFourWeeks = usualWeeks * 7 * 24 * time.Hour
)

// enabledSourceSQL keeps the cinemas of a chain, and those of a platform whose
// own source is enabled.
const enabledSourceSQL = `(NOT EXISTS (SELECT 1 FROM sync_sources s WHERE s.provider=t.provider)
	OR EXISTS (SELECT 1 FROM sync_sources s WHERE s.provider=t.provider AND s.source_key=t.provider_id AND s.enabled))`

// loadCinemas reads the programme published now and the sessions of the last
// four weeks, in one read-only snapshot: it waits for no publication and makes
// none wait. It returns the version of that programme, 0 when there is none.
func (s *Store) loadCinemas(ctx context.Context, now time.Time) ([]Cinema, int64, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, errors.New("begin data quality read failed")
	}
	defer rollback(tx)
	var version int64
	if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT version FROM schedule_snapshot WHERE singleton),0)`).Scan(&version); err != nil {
		return nil, 0, errors.New("read data quality version failed")
	}
	if version == 0 {
		return nil, 0, nil
	}
	// The sessions of four weeks would be sorted on disk with the default value.
	if _, err := tx.Exec(ctx, `SET LOCAL work_mem='64MB'`); err != nil {
		return nil, 0, errors.New("prepare data quality read failed")
	}
	cinemas, err := loadPublished(ctx, tx, version, now)
	if err != nil {
		return nil, 0, err
	}
	index := make(map[string]*Cinema, len(cinemas))
	ends := map[string]time.Time{}
	for i := range cinemas {
		index[cinemas[i].ID] = &cinemas[i]
		ends[cinemas[i].Provider] = nextCinemaWeek(cinemas[i].ReadAt)
	}
	providers, weekEnds := make([]string, 0, len(ends)), make([]time.Time, 0, len(ends))
	for provider, end := range ends {
		providers, weekEnds = append(providers, provider), append(weekEnds, end)
	}
	for _, load := range []func() error{
		func() error { return countUpcoming(ctx, tx, index, version, now, providers, weekEnds) },
		func() error { return countPast(ctx, tx, index, now, providers, weekEnds) },
		func() error { return listDoubleBooked(ctx, tx, index, version, now) },
		func() error { return listNight(ctx, tx, index, version, now) },
	} {
		if err := load(); err != nil {
			return nil, 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, errors.New("commit data quality read failed")
	}
	return cinemas, version, nil
}

// loadPublished lists the published cinemas, and those their source dropped
// within four weeks.
func loadPublished(ctx context.Context, tx pgx.Tx, version int64, now time.Time) ([]Cinema, error) {
	rows, err := tx.Query(ctx, `SELECT t.id,t.provider,t.name,t.city,true,p.generated_at
FROM theaters t JOIN provider_snapshots p ON p.generation_id=t.generation_id AND p.provider=t.provider
WHERE t.generation_id=$1 AND `+enabledSourceSQL+`
UNION ALL
SELECT t.id,t.provider,t.name,t.city,false,p.generated_at
FROM screening_history_theaters t JOIN provider_snapshots p ON p.generation_id=$1 AND p.provider=t.provider
WHERE t.last_observed_at>=$2 AND `+enabledSourceSQL+`
	AND NOT EXISTS (SELECT 1 FROM theaters c WHERE c.generation_id=$1 AND c.id=t.id)
ORDER BY 1`, version, now.Add(-lastFourWeeks))
	if err != nil {
		return nil, errors.New("read data quality cinemas failed")
	}
	cinemas, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Cinema, error) {
		var cinema Cinema
		err := row.Scan(&cinema.ID, &cinema.Provider, &cinema.Name, &cinema.City, &cinema.Published, &cinema.ReadAt)
		return cinema, err
	})
	if err != nil {
		return nil, errors.New("read data quality cinemas failed")
	}
	return cinemas, nil
}

func countUpcoming(ctx context.Context, tx pgx.Tx, index map[string]*Cinema, version int64, now time.Time, providers []string, weekEnds []time.Time) error {
	rows, err := tx.Query(ctx, `SELECT x.theater_id,
	count(*) FILTER (WHERE x.start_time<$3),
	count(*) FILTER (WHERE x.start_time<least($3,w.week_end)),
	count(*), count(*) FILTER (WHERE x.booking_url<>'')
FROM showtimes x JOIN unnest($5::text[],$6::timestamptz[]) w(provider,week_end) ON w.provider=x.provider
WHERE x.generation_id=$1 AND x.start_time>=$2 AND x.start_time<$4
	AND x.service_date BETWEEN ($2::timestamptz AT TIME ZONE 'Europe/Paris')::date-1 AND ($4::timestamptz AT TIME ZONE 'Europe/Paris')::date
GROUP BY 1`, version, now, now.Add(nextWeek), now.Add(nextFortnight), providers, weekEnds)
	if err != nil {
		return errors.New("count upcoming sessions failed")
	}
	var id string
	var week, rest, fortnight, bookable int
	if _, err := pgx.ForEachRow(rows, []any{&id, &week, &rest, &fortnight, &bookable}, func() error {
		if cinema := index[id]; cinema != nil {
			cinema.NextWeek, cinema.RestOfWeek, cinema.NextFortnight, cinema.Bookable = week, rest, fortnight, bookable
		}
		return nil
	}); err != nil {
		return errors.New("count upcoming sessions failed")
	}
	return nil
}

// countPast counts the sessions of the last four weeks that took place. History
// also keeps those the source withdrew, and those of a cinema or a date it
// stopped listing: a session counts when no later publication of its source came
// before it started. Every publication is the last sighting of some session, so
// the next one of each is found without a search per session.
func countPast(ctx context.Context, tx pgx.Tx, index map[string]*Cinema, now time.Time, providers []string, weekEnds []time.Time) error {
	rows, err := tx.Query(ctx, `WITH past AS MATERIALIZED (
	SELECT provider,theater_id,start_time,last_seen_at FROM screening_history_showtimes
	WHERE service_date BETWEEN ($2::timestamptz AT TIME ZONE 'Europe/Paris')::date-1 AND ($1::timestamptz AT TIME ZONE 'Europe/Paris')::date
		AND NOT withdrawn
), publications AS (
	SELECT provider,seen_at,lead(seen_at) OVER (PARTITION BY provider ORDER BY seen_at) AS next_at
	FROM (SELECT DISTINCT provider,last_seen_at AS seen_at FROM past) d
)
SELECT h.theater_id,count(*),
	count(*) FILTER (WHERE mod(extract(epoch FROM h.start_time-$2::timestamptz),604800)<extract(epoch FROM w.week_end-$1::timestamptz))
FROM past h
JOIN publications p ON p.provider=h.provider AND p.seen_at=h.last_seen_at
JOIN unnest($3::text[],$4::timestamptz[]) w(provider,week_end) ON w.provider=h.provider
WHERE h.start_time>=$2 AND h.start_time<$1 AND (p.next_at IS NULL OR p.next_at>=h.start_time)
GROUP BY 1`, now, now.Add(-lastFourWeeks), providers, weekEnds)
	if err != nil {
		return errors.New("count past sessions failed")
	}
	var id string
	var total, rest int
	if _, err := pgx.ForEachRow(rows, []any{&id, &total, &rest}, func() error {
		if cinema := index[id]; cinema != nil {
			cinema.LastFourWeeks, cinema.UsualRestOfWeek = total, rest
		}
		return nil
	}); err != nil {
		return errors.New("count past sessions failed")
	}
	return nil
}

// upcomingFilmsSQL names the films of the next 14 days. The same film under two
// identities of its source, one per version for instance, is one film.
const upcomingFilmsSQL = `SELECT x.theater_id,x.start_time,x.room,coalesce(f.public_movie_id::text,x.movie_provider_id) AS film,m.title
FROM showtimes x
JOIN movies m ON m.generation_id=x.generation_id AND m.provider=x.provider AND m.provider_id=x.movie_provider_id
LEFT JOIN public_movie_sources f ON f.source_provider=x.provider AND f.source_movie_id=x.movie_provider_id
WHERE x.generation_id=$1 AND x.start_time>=$2 AND x.start_time<$3
	AND x.service_date BETWEEN ($2::timestamptz AT TIME ZONE 'Europe/Paris')::date-1 AND ($3::timestamptz AT TIME ZONE 'Europe/Paris')::date`

func listDoubleBooked(ctx context.Context, tx pgx.Tx, index map[string]*Cinema, version int64, now time.Time) error {
	// Titles are only needed for the few rooms that hold two films.
	rows, err := tx.Query(ctx, `WITH booked AS MATERIALIZED (`+upcomingFilmsSQL+` AND x.room<>'')
SELECT theater_id,start_time,room,array_agg(DISTINCT title) FROM booked
GROUP BY 1,2,3 HAVING count(DISTINCT film)>1 ORDER BY 2,1,3`, version, now, now.Add(nextFortnight))
	if err != nil {
		return errors.New("read double bookings failed")
	}
	var id string
	var booking DoubleBooking
	if _, err := pgx.ForEachRow(rows, []any{&id, &booking.Start, &booking.Room, &booking.Titles}, func() error {
		if cinema := index[id]; cinema != nil {
			cinema.DoubleBooked = append(cinema.DoubleBooked, booking)
		}
		booking.Titles = nil
		return nil
	}); err != nil {
		return errors.New("read double bookings failed")
	}
	return nil
}

func listNight(ctx context.Context, tx pgx.Tx, index map[string]*Cinema, version int64, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT theater_id,start_time,title FROM (`+upcomingFilmsSQL+`) films
WHERE (start_time AT TIME ZONE 'Europe/Paris')::time>='01:30' AND (start_time AT TIME ZONE 'Europe/Paris')::time<'08:00'
ORDER BY 2,1,3`, version, now, now.Add(nextFortnight))
	if err != nil {
		return errors.New("read night sessions failed")
	}
	var id string
	var night NightShowtime
	if _, err := pgx.ForEachRow(rows, []any{&id, &night.Start, &night.Title}, func() error {
		if cinema := index[id]; cinema != nil {
			cinema.Night = append(cinema.Night, night)
		}
		return nil
	}); err != nil {
		return errors.New("read night sessions failed")
	}
	return nil
}

func rollback(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}
