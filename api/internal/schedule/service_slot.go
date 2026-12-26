package schedule

import (
	"sort"
	"strings"
	"time"
)

func (s *Service) SearchSlot(query SlotQuery) ([]SlotResult, error) {
	city := strings.TrimSpace(query.City)
	if exclusiveScopes(city, query.TheaterIDs, query.Near) {
		return nil, invalid(exclusiveScopesMessage)
	}
	// Without a scope, one search would return every matching session in the country.
	if city == "" && len(query.TheaterIDs) == 0 && query.Near == nil {
		return nil, invalid("Le paramètre city, theaters ou near est requis.")
	}
	if err := boundedTheaterIDs(query.TheaterIDs); err != nil {
		return nil, err
	}
	date, err := s.parseDate(query.Date)
	if err != nil {
		return nil, err
	}
	start, err := s.parseServiceClock(date, query.StartAfter, "start_after")
	if err != nil {
		return nil, err
	}
	finish, err := s.parseServiceClock(date, query.FinishBefore, "finish_before")
	if err != nil {
		return nil, err
	}
	if !finish.After(start) {
		return nil, invalid("Le paramètre finish_before doit être postérieur à start_after.")
	}
	if query.BufferAds < 0 || query.BufferAds > 120 {
		return nil, invalid("Le paramètre buffer_ads doit être un entier compris entre 0 et 120.")
	}
	if err := validateLanguage(query.Language); err != nil {
		return nil, err
	}
	if err := validateSlotFormat(query.Format); err != nil {
		return nil, err
	}
	if err := validateSpecial(query.Special); err != nil {
		return nil, err
	}
	view := s.source.Snapshot()
	var selected []int
	var distances theaterDistances
	if query.Near != nil {
		selected, distances, err = view.boundedNearbyTheaters(*query.Near)
	} else {
		selected, err = s.selectTheaters(view, query.TheaterIDs, city, false)
	}
	if err != nil {
		return nil, err
	}
	results := []SlotResult{}
	for _, theaterPosition := range selected {
		theater := view.data.Theaters[theaterPosition]
		for _, showingPosition := range view.theaterDate[theaterDateKey{theaterID: theater.ID, date: query.Date}] {
			record := view.data.Showtimes[showingPosition]
			// Slot search proposes screenings, not activities, talks or on-site shows.
			if view.isNonFilm(view.publicMovieSlug(record.Movie)) || !matchesLanguage(record.Language, query.Language, movieOriginalLanguage(view, record.Movie)) || !matchesFormat(record.Format, query.Format) {
				continue
			}
			showtime := materializeRecordWithAds(view, record, query.BufferAds)
			if !query.Special.matches(showtime) {
				continue
			}
			effectiveEnd, usable := usableShowtimeEnd(showtime)
			if !usable {
				continue
			}
			effectiveStart := showtime.StartTime
			if !query.IncludeAds {
				effectiveStart = effectiveStart.Add(time.Duration(query.BufferAds) * time.Minute)
			}
			if !effectiveEnd.After(effectiveStart) || effectiveStart.Before(start) || effectiveEnd.After(finish) {
				continue
			}
			poster, backdrop := materializeMovieMedia(view, record.Movie)
			results = append(results, SlotResult{Showtime: showtime, Theater: SlotTheater{Provider: recordProvider(theater.Provider, theater.ID), ID: theater.ID, Slug: theater.Slug, Name: theater.Name, City: theater.City, CitySlug: view.cityBuckets[view.theaterCity[theaterPosition]].slug, DistanceKM: distances.rounded(theaterPosition)}, EffectiveStartTime: effectiveStart, EffectiveEndTime: effectiveEnd, BufferAdsMinutes: query.BufferAds, SlackBeforeMinutes: int(effectiveStart.Sub(start) / time.Minute), SlackAfterMinutes: int(finish.Sub(effectiveEnd) / time.Minute), PosterURL: poster, BackdropURL: backdrop})
		}
	}
	sort.Slice(results, func(i, j int) bool {
		if !results[i].Showtime.StartTime.Equal(results[j].Showtime.StartTime) {
			return results[i].Showtime.StartTime.Before(results[j].Showtime.StartTime)
		}
		if results[i].Theater.Name != results[j].Theater.Name {
			return results[i].Theater.Name < results[j].Theater.Name
		}
		return results[i].Showtime.ID < results[j].Showtime.ID
	})
	return results, nil
}
