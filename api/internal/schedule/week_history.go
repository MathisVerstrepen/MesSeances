package schedule

import (
	"context"
	"fmt"
	"time"
)

// WeekHistory is the retained cinema-week read model attached to a schedule
// snapshot: counts from From (a Wednesday) through Through (the Paris service
// date of the read).
type WeekHistory struct {
	From    string
	Through string
	Counts  []WeekHistoryCount
}

// WeekHistoryReader optionally supplies week history. The source reads it after
// each snapshot load under its own budget.
type WeekHistoryReader interface {
	LoadWeekHistory(context.Context) (WeekHistory, error)
}

// weekHistoryCount is one retained count keyed like snapshot movies.
type weekHistoryCount struct {
	slug        string
	theaterID   string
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

func buildWeekHistory(data Dataset) []weekHistoryCount {
	counts := make([]weekHistoryCount, len(data.WeekHistory))
	for i, row := range data.WeekHistory {
		counts[i] = weekHistoryCount{slug: publicMovieIDSlug(row.PublicMovieID), theaterID: row.TheaterID, serviceDate: row.ServiceDate, count: row.Count}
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
