package schedule

import (
	"errors"
	"slices"
)

// ErrPlanningShowtimeNotFound means the published schedule does not list the
// requested showtime in the requested cinema.
var ErrPlanningShowtimeNotFound = errors.New("planning showtime not found")

// PlanningTheater identifies the cinema of a planned showtime.
type PlanningTheater struct {
	Provider Provider
	ID       string
	Slug     string
	Name     string
	City     string
	CitySlug string
}

// PlanningShowtime is a published showtime as the personal planning copies
// it: everything the showtime details panel shows, from one snapshot.
type PlanningShowtime struct {
	Showtime
	ServiceDate   string
	Theater       PlanningTheater
	PublicMovieID int64
	PosterURL     *string
	BackdropURL   *string
}

// PlanningKey identifies one showtime of one cinema on its service date.
type PlanningKey struct {
	TheaterID   string
	ShowtimeID  string
	ServiceDate string
}

// PlanningShowtime finds one showtime of the published schedule.
func (s *Service) PlanningShowtime(theaterID, showtimeID string) (PlanningShowtime, error) {
	if s == nil {
		return PlanningShowtime{}, ErrNoCompleteSnapshot
	}
	view := s.source.Snapshot()
	if view == nil || view.catalogOnly {
		return PlanningShowtime{}, ErrNoCompleteSnapshot
	}
	position, ok := view.theaterByID[theaterID]
	if !ok {
		return PlanningShowtime{}, ErrPlanningShowtimeNotFound
	}
	for _, showing := range view.theaterShowtimes[position] {
		if view.data.Showtimes[showing].ID == showtimeID {
			return planningShowtime(view, position, view.data.Showtimes[showing]), nil
		}
	}
	return PlanningShowtime{}, ErrPlanningShowtimeNotFound
}

// PlanningListings looks planned showtimes up in the published schedule. A
// showtime is present with its current data when listed, and absent when
// its cinema publishes that date without it. Showtimes whose cinema or date
// the schedule does not publish (past days, a cinema missing from the last
// synchronization) are left out of both results: their state is unknown.
func (s *Service) PlanningListings(keys []PlanningKey) (listed map[PlanningKey]PlanningShowtime, missing map[PlanningKey]bool) {
	listed, missing = map[PlanningKey]PlanningShowtime{}, map[PlanningKey]bool{}
	if s == nil || len(keys) == 0 {
		return listed, missing
	}
	view := s.source.Snapshot()
	if view == nil || view.catalogOnly {
		return listed, missing
	}
	for _, key := range keys {
		position, ok := view.theaterByID[key.TheaterID]
		if !ok || !slices.Contains(view.data.Theaters[position].AvailableDates, key.ServiceDate) {
			continue
		}
		found := false
		for _, showing := range view.theaterDate[theaterDateKey{theaterID: key.TheaterID, date: key.ServiceDate}] {
			if record := view.data.Showtimes[showing]; record.ID == key.ShowtimeID {
				listed[key], found = planningShowtime(view, position, record), true
				break
			}
		}
		// A showtime moved to another day keeps its identity.
		for _, showing := range view.theaterShowtimes[position] {
			if found {
				break
			}
			if record := view.data.Showtimes[showing]; record.ID == key.ShowtimeID {
				listed[key], found = planningShowtime(view, position, record), true
			}
		}
		if !found {
			missing[key] = true
		}
	}
	return listed, missing
}

func planningShowtime(view *SnapshotView, theaterPosition int, record ShowtimeRecord) PlanningShowtime {
	theater := view.data.Theaters[theaterPosition]
	poster, backdrop := materializeMovieMedia(view, record.Movie)
	return PlanningShowtime{
		Showtime:    materializeRecord(view, record),
		ServiceDate: record.ServiceDate,
		Theater: PlanningTheater{
			Provider: recordProvider(theater.Provider, theater.ID), ID: theater.ID, Slug: theater.Slug,
			Name: theater.Name, City: theater.City, CitySlug: view.cityBuckets[view.theaterCity[theaterPosition]].slug,
		},
		PublicMovieID: record.Movie.PublicMovieID,
		PosterURL:     poster,
		BackdropURL:   backdrop,
	}
}
