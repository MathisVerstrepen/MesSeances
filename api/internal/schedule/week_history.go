package schedule

import (
	"context"
	"fmt"
	"time"
)

// WeekHistory is the retained cinema-week read model attached to a schedule
// snapshot: counts from From (a Wednesday) through Through (the Paris service
// date of the read). Counts keep their provider identity: a new match or merge
// moves them between public movies without another read.
type WeekHistory struct {
	From    string
	Through string
	Counts  []WeekHistorySourceCount
}

// WeekHistorySourceCount is the number of retained showtimes of one provider
// movie in one theater on one service date.
type WeekHistorySourceCount struct {
	Provider      Provider
	SourceMovieID string
	TheaterID     string
	ServiceDate   string
	Count         int
}

// attach replaces the week history of data with the counts of its public
// movies, adding up merged sources. Counts of unknown sources are left out.
// Invalid counts leave data unchanged.
func (h WeekHistory) attach(data *Dataset) error {
	type source struct {
		provider Provider
		id       string
	}
	movies := make(map[source]int64, len(data.MovieSources))
	for _, record := range data.MovieSources {
		movies[source{record.Provider, record.SourceMovieID}] = record.PublicMovieID
	}
	type key struct {
		movie   int64
		theater string
		date    string
	}
	positions := make(map[key]int, len(h.Counts))
	counts := make([]WeekHistoryCount, 0, len(h.Counts))
	for _, row := range h.Counts {
		if row.Count <= 0 {
			return fmt.Errorf("invalid week history count")
		}
		movie, ok := movies[source{row.Provider, row.SourceMovieID}]
		if !ok {
			continue
		}
		identity := key{movie, row.TheaterID, row.ServiceDate}
		if position, ok := positions[identity]; ok {
			counts[position].Count += row.Count
			continue
		}
		positions[identity] = len(counts)
		counts = append(counts, WeekHistoryCount{PublicMovieID: movie, TheaterID: row.TheaterID, ServiceDate: row.ServiceDate, Count: row.Count})
	}
	if err := ValidateWeekHistory(Dataset{WeekHistory: counts, WeekHistoryFrom: h.From, WeekHistoryThrough: h.Through}); err != nil {
		return err
	}
	data.WeekHistory, data.WeekHistoryFrom, data.WeekHistoryThrough = counts, h.From, h.Through
	return nil
}

// WeekHistoryReader optionally supplies week history. The source reads it after
// a snapshot load under its own budget, once per schedule version and day.
type WeekHistoryReader interface {
	LoadWeekHistory(context.Context) (WeekHistory, error)
}

// weekHistoryCount is one retained count, keyed by movie slot and by theater
// position, -1 for a theater that left the schedule.
type weekHistoryCount struct {
	movie       int
	theater     int
	serviceDate string
	count       int
}

// CinemaWeekStart returns the Wednesday that opens the cinema week (Wednesday
// to Tuesday) containing day.
func CinemaWeekStart(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) - int(time.Wednesday) + 7) % 7))
}

// ValidateWeekHistory checks the retained cinema-week counts of a dataset.
func ValidateWeekHistory(data Dataset) error {
	if data.WeekHistoryFrom == "" && data.WeekHistoryThrough == "" {
		if len(data.WeekHistory) != 0 {
			return fmt.Errorf("week history without window")
		}
		return nil
	}
	from, fromErr := time.Parse(dateLayout, data.WeekHistoryFrom)
	through, throughErr := time.Parse(dateLayout, data.WeekHistoryThrough)
	if fromErr != nil || throughErr != nil || FormatServiceDate(from) != data.WeekHistoryFrom || FormatServiceDate(through) != data.WeekHistoryThrough ||
		!CinemaWeekStart(through).Equal(from) {
		return fmt.Errorf("invalid week history window")
	}
	type key struct {
		movie   int64
		theater string
		date    string
	}
	seen := make(map[key]bool, len(data.WeekHistory))
	for _, row := range data.WeekHistory {
		identity := key{row.PublicMovieID, row.TheaterID, row.ServiceDate}
		date, err := time.Parse(dateLayout, row.ServiceDate)
		if err != nil || FormatServiceDate(date) != row.ServiceDate || row.ServiceDate < data.WeekHistoryFrom || row.ServiceDate > data.WeekHistoryThrough ||
			row.PublicMovieID <= 0 || row.TheaterID == "" || row.Count <= 0 || seen[identity] {
			return fmt.Errorf("invalid week history count")
		}
		seen[identity] = true
	}
	return nil
}

// buildWeekHistory leaves out the counts of movies without a page.
func buildWeekHistory(view *SnapshotView) []weekHistoryCount {
	counts := make([]weekHistoryCount, 0, len(view.data.WeekHistory))
	for _, row := range view.data.WeekHistory {
		movie, ok := view.movieBySlug[publicMovieIDSlug(row.PublicMovieID)]
		if !ok {
			continue
		}
		theater, ok := view.theaterByID[row.TheaterID]
		if !ok {
			theater = -1
		}
		counts = append(counts, weekHistoryCount{movie: movie.slot, theater: theater, serviceDate: row.ServiceDate, count: row.Count})
	}
	return counts
}

// catalogWeek splits the current cinema week between retained history and the
// snapshot, one source per day. History serves every day through the date it
// was read, since publications no longer carry elapsed days. The snapshot
// serves the following days, including days elapsed since that read, because
// it keeps their sessions until the next publication.
type catalogWeek struct {
	from         string
	snapshotFrom string
	through      string
}

func newCatalogWeek(view *SnapshotView, today time.Time, through string) catalogWeek {
	week := catalogWeek{from: FormatServiceDate(CinemaWeekStart(today)), through: through}
	week.snapshotFrom = week.from
	if loaded, err := time.Parse(dateLayout, view.data.WeekHistoryThrough); err == nil {
		week.snapshotFrom = max(week.from, FormatServiceDate(loaded.AddDate(0, 0, 1)))
	}
	return week
}

func (w catalogWeek) snapshotIncludes(serviceDate string) bool {
	return serviceDate >= w.snapshotFrom && serviceDate <= w.through
}

func (w catalogWeek) historyIncludes(serviceDate string) bool {
	return serviceDate >= w.from && serviceDate < w.snapshotFrom && serviceDate <= w.through
}
