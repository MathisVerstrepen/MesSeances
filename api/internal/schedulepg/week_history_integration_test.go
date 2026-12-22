package schedulepg

import (
	"cmp"
	"reflect"
	"slices"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

// LoadWeekHistory returns retained counts of the current Paris cinema week
// through today, keyed by provider movie, and nothing outside that week.
func TestLoadWeekHistoryIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	if _, err := store.Replace(t.Context(), []Dataset{cotecineTestDataset(t)}); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := store.Load(t.Context())
	if err != nil || len(loaded.Showtimes) != 2 || loaded.Showtimes[0].Movie.PublicMovieID == loaded.Showtimes[1].Movie.PublicMovieID {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	local := time.Now().In(location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	from := schedule.CinemaWeekStart(today)
	first, second := loaded.Showtimes[0], loaded.Showtimes[1]
	move := func(firstDate, secondDate time.Time) {
		t.Helper()
		historyExec(t, pool, `UPDATE screening_history_showtimes SET service_date=CASE provider_showing_id WHEN $1 THEN $2::date ELSE $3::date END`,
			first.ProviderShowingID, schedule.FormatServiceDate(firstDate), schedule.FormatServiceDate(secondDate))
	}
	move(from, today)
	// Today's session is re-issued under a new ID ("9") five days before it
	// starts: the original, last seen before that publication, no longer
	// counts. Another session ("8") only disappeared once started: it counts.
	historyExec(t, pool, `INSERT INTO screening_history_showtimes (id,provider,provider_showing_id,theater_id,movie_provider_id,service_date,start_time,end_time,first_part_duration_minutes,language,provider_version,format,room,booking_url,first_seen_at,last_seen_at,source_generated_at,last_generation)
SELECT h.provider||'-showing-'||h.provider_showing_id||v.suffix,h.provider,h.provider_showing_id||v.suffix,h.theater_id,h.movie_provider_id,h.service_date,h.start_time,h.end_time,h.first_part_duration_minutes,h.language,h.provider_version,h.format,
	h.room,h.booking_url,h.first_seen_at,h.last_seen_at,h.source_generated_at,h.last_generation
FROM screening_history_showtimes h CROSS JOIN (VALUES ('9'),('8')) v(suffix) WHERE h.provider_showing_id=$1`, second.ProviderShowingID)
	for suffix, seen := range map[string][2]string{"": {"-10 days", "-10 days"}, "9": {"-5 days", "1 hour"}, "8": {"-5 days", "-1 hour"}} {
		historyExec(t, pool, `UPDATE screening_history_showtimes SET first_seen_at=start_time+$2::interval,last_seen_at=start_time+$3::interval WHERE provider_showing_id=$1`, second.ProviderShowingID+suffix, seen[0], seen[1])
	}
	history, err := store.LoadWeekHistory(t.Context())
	want := []schedule.WeekHistorySourceCount{
		{Provider: first.Provider, SourceMovieID: first.Movie.ProviderID, TheaterID: first.TheaterID, ServiceDate: schedule.FormatServiceDate(from), Count: 1},
		{Provider: second.Provider, SourceMovieID: second.Movie.ProviderID, TheaterID: second.TheaterID, ServiceDate: schedule.FormatServiceDate(today), Count: 2},
	}
	slices.SortFunc(history.Counts, func(a, b schedule.WeekHistorySourceCount) int { return cmp.Compare(a.Count, b.Count) })
	if err != nil || history.From != schedule.FormatServiceDate(from) || history.Through != schedule.FormatServiceDate(today) || !reflect.DeepEqual(history.Counts, want) {
		t.Fatalf("history=%+v want=%+v err=%v", history, want, err)
	}
	// The read raises work_mem for its own transaction only.
	var workMem string
	if err := pool.QueryRow(t.Context(), `SHOW work_mem`).Scan(&workMem); err != nil || workMem != "4MB" {
		t.Fatalf("work_mem=%s err=%v", workMem, err)
	}
	// The snapshot load itself stays free of history reads.
	if loaded, _, err = store.Load(t.Context()); err != nil || loaded.WeekHistory != nil || loaded.WeekHistoryThrough != "" {
		t.Fatalf("snapshot load read history: %+v err=%v", loaded.WeekHistory, err)
	}
	move(from.AddDate(0, 0, -1), today.AddDate(0, 0, 1))
	history, err = store.LoadWeekHistory(t.Context())
	if err != nil || len(history.Counts) != 0 || history.Through != schedule.FormatServiceDate(today) {
		t.Fatalf("outside week loaded: %+v err=%v", history, err)
	}
}
