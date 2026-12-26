package schedule

import (
	"sort"
	"time"
)

func (s *Service) Timeline(query TimelineQuery) (Timeline, error) {
	date, err := s.parseDate(query.Date)
	if err != nil {
		return Timeline{}, err
	}
	if err := validateLanguage(query.Language); err != nil {
		return Timeline{}, err
	}
	// Without theaters or a configured default city, one timeline would hold
	// every theater in the country.
	if len(query.TheaterIDs) == 0 && query.Near == nil && s.options.DefaultCity == "" {
		return Timeline{}, invalid("Le paramètre theaters ou near est requis.")
	}
	if len(query.TheaterIDs) > 0 && query.Near != nil {
		return Timeline{}, invalid("Les paramètres theaters et near sont mutuellement exclusifs.")
	}
	if err := boundedTheaterIDs(query.TheaterIDs); err != nil {
		return Timeline{}, err
	}
	view := s.source.Snapshot()
	var selected []int
	var distances theaterDistances
	if query.Near != nil {
		selected, distances, err = view.boundedNearbyTheaters(*query.Near)
	} else {
		selected, err = s.selectedTheaters(view, query.TheaterIDs)
	}
	if err != nil {
		return Timeline{}, err
	}
	timeline := Timeline{Date: query.Date, Timezone: Timezone, WindowStartTime: localTime(date, 8, 0).UTC(), WindowEndTime: localTime(date.AddDate(0, 0, 1), 2, 0).UTC(), Theaters: make([]TimelineTheater, 0), UnknownTheaters: view.unknownTheaters(query.TheaterIDs)}
	for _, theaterPosition := range selected {
		theater := view.data.Theaters[theaterPosition]
		result := TimelineTheater{Provider: recordProvider(theater.Provider, theater.ID), ID: theater.ID, Slug: theater.Slug, Name: theater.Name, City: theater.City, CitySlug: view.cityBuckets[view.theaterCity[theaterPosition]].slug, AcceptedPasses: append([]string(nil), theater.AcceptedPasses...), DistanceKM: distances.rounded(theaterPosition), Showtimes: []TimelineShowtime{}}
		for _, showingPosition := range view.theaterDate[theaterDateKey{theaterID: theater.ID, date: query.Date}] {
			record := view.data.Showtimes[showingPosition]
			if !matchesLanguage(record.Language, query.Language, movieOriginalLanguage(view, record.Movie)) {
				continue
			}
			showtime := materializeRecord(view, record)
			offset := int(showtime.StartTime.Sub(timeline.WindowStartTime) / time.Minute)
			poster, backdrop := materializeMovieMedia(view, record.Movie)
			result.Showtimes = append(result.Showtimes, TimelineShowtime{Showtime: showtime, StartOffsetMinutes: offset, DurationMinutes: showtimeDurationMinutes(showtime), PosterURL: poster, BackdropURL: backdrop})
		}
		sort.Slice(result.Showtimes, func(i, j int) bool { return result.Showtimes[i].StartTime.Before(result.Showtimes[j].StartTime) })
		timeline.Theaters = append(timeline.Theaters, result)
	}
	return timeline, nil
}
