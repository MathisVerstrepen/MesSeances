package syncsource

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"messeances/api/internal/schedule"
)

const (
	// PastDays and FutureDays bound DailyShowtimes around today, which is the
	// first future day.
	PastDays   = 14
	FutureDays = 14
)

// Place is the postal address of a cinema.
type Place struct {
	Address    string `json:"address"`
	PostalCode string `json:"postal_code"`
	City       string `json:"city"`
}

func (p Place) String() string {
	return strings.Join(slices.DeleteFunc([]string{p.Address, strings.TrimSpace(p.PostalCode + " " + p.City)}, func(part string) bool { return part == "" }), ", ")
}

// Place reads the address configured for a source. Sources whose provider
// gives the address only name their city, in parentheses after the cinema.
func (s Source) Place() Place {
	var place Place
	if json.Unmarshal(s.Params, &place) != nil {
		place = Place{}
	}
	if place.City == "" && strings.HasSuffix(s.Name, ")") {
		if start := strings.LastIndex(s.Name, " ("); start >= 0 {
			place.City = s.Name[start+2 : len(s.Name)-1]
		}
	}
	return place
}

// Theater is a cinema of the current publication with its showtimes.
type Theater struct {
	ID         string
	Provider   schedule.Provider
	ProviderID string
	Name       string
	Address    string
	City       string
	PostalCode string
	// Upcoming counts the showtimes that have not started.
	Upcoming int
	// FirstDate and LastDate are the service dates of the upcoming showtimes.
	FirstDate *time.Time
	LastDate  *time.Time
	// LastPastDate is the service date of the last started showtime.
	LastPastDate *time.Time
}

// Theaters returns every published cinema. today is the current service date,
// in the timezone of the schedule.
func (s *PostgresStore) Theaters(ctx context.Context, now time.Time, today string) ([]Theater, error) {
	rows, err := s.pool.Query(ctx, `WITH current AS MATERIALIZED (SELECT version FROM schedule_snapshot WHERE singleton),
programme AS (
	SELECT theater_id,count(*) FILTER (WHERE start_time>$1) AS upcoming,
		min(service_date) FILTER (WHERE start_time>$1) AS first_date,max(service_date) FILTER (WHERE start_time>$1) AS last_date,
		max(service_date) FILTER (WHERE start_time<=$1) AS started_date
	FROM showtimes WHERE generation_id=(SELECT version FROM current) AND service_date>=$2::date-1 GROUP BY theater_id)
SELECT t.id,t.provider,t.provider_id,t.name,t.address,t.city,t.postal_code,
	coalesce(p.upcoming,0),p.first_date,p.last_date,greatest(p.started_date,past.service_date)
FROM theaters t LEFT JOIN programme p ON p.theater_id=t.id
LEFT JOIN LATERAL (
	SELECT d.service_date FROM screening_statistics_daily d
	WHERE d.theater_id=t.id AND d.service_date<$2::date AND d.showtime_count>0
	ORDER BY d.service_date DESC LIMIT 1) past ON true
WHERE t.generation_id=(SELECT version FROM current) ORDER BY t.id`, now, today)
	if err != nil {
		return nil, fmt.Errorf("list source theaters failed")
	}
	defer rows.Close()
	theaters := []Theater{}
	for rows.Next() {
		var theater Theater
		var provider string
		if err := rows.Scan(&theater.ID, &provider, &theater.ProviderID, &theater.Name, &theater.Address, &theater.City, &theater.PostalCode,
			&theater.Upcoming, &theater.FirstDate, &theater.LastDate, &theater.LastPastDate); err != nil {
			return nil, fmt.Errorf("read source theater failed")
		}
		theater.Provider = schedule.Provider(provider)
		theaters = append(theaters, theater)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read source theaters failed")
	}
	return theaters, nil
}

// DailyShowtimes counts the showtimes of each cinema per service date.
type DailyShowtimes struct {
	// Today is the service date at index PastDays of the counts.
	Today  string
	Counts map[string][]int
	// version and revision name the publication and statistics it was read from.
	version, revision int64
}

// DailyShowtimes counts showtimes from PastDays before today to FutureDays
// ahead, today included. Past days come from the retained history, the others
// from the current publication. The result is shared: callers must not change it.
func (s *PostgresStore) DailyShowtimes(ctx context.Context, today string) (*DailyShowtimes, error) {
	s.daysMu.Lock()
	defer s.daysMu.Unlock()
	next := &DailyShowtimes{Today: today, Counts: map[string][]int{}}
	if err := s.pool.QueryRow(ctx, `SELECT coalesce((SELECT version FROM schedule_snapshot WHERE singleton),0),
	coalesce((SELECT applied_revision FROM screening_statistics_state WHERE singleton),0)`).Scan(&next.version, &next.revision); err != nil {
		return nil, fmt.Errorf("read showtimes revision failed")
	}
	if s.days != nil && s.days.Today == today && s.days.version == next.version && s.days.revision == next.revision {
		return s.days, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT theater_id,service_date-$2::date+$3::int,sum(showtime_count)::int
FROM screening_statistics_daily WHERE service_date>=$2::date-$3::int AND service_date<$2::date GROUP BY 1,2
UNION ALL
SELECT theater_id,service_date-$2::date+$3::int,count(*)::int
FROM showtimes WHERE generation_id=$1 AND service_date>=$2::date AND service_date<$2::date+$4::int GROUP BY 1,2`, next.version, today, PastDays, FutureDays)
	if err != nil {
		return nil, fmt.Errorf("count daily showtimes failed")
	}
	defer rows.Close()
	for rows.Next() {
		var theater string
		var day, count int
		if err := rows.Scan(&theater, &day, &count); err != nil {
			return nil, fmt.Errorf("read daily showtimes failed")
		}
		counts := next.Counts[theater]
		if counts == nil {
			counts = make([]int, PastDays+FutureDays)
			next.Counts[theater] = counts
		}
		counts[day] = count
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read daily showtimes failed")
	}
	s.days = next
	return next, nil
}
