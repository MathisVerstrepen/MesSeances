package schedule

import (
	"slices"

	"messeances/api/internal/nonfilm"
)

// SpecialFilter keeps the sessions that something sets apart: one session
// label, one special screening, SpecialAdvance or SpecialAny. Empty keeps all.
// A house selection alone does not set a session apart.
type SpecialFilter string

const (
	SpecialAny     SpecialFilter = "any"
	SpecialAdvance SpecialFilter = "advance_screening"
	// SpecialClassics and SpecialYoungAudience gather the programmes of every
	// chain; SpecialAny leaves them out.
	SpecialClassics      SpecialFilter = "classics"
	SpecialYoungAudience SpecialFilter = "young_audience"
)

// specialFilters lists every accepted value in documentation order.
var specialFilters = []SpecialFilter{
	SpecialAny, SpecialAdvance,
	SpecialFilter(LabelFilmTeam), SpecialFilter(LabelDebate), SpecialFilter(LabelCineClub), SpecialFilter(LabelRelaxed), SpecialFilter(LabelCineConcert),
	SpecialFilter(nonfilm.KindFilmLecture), SpecialFilter(nonfilm.KindSurprise),
	SpecialClassics, SpecialYoungAudience,
}

func validateSpecial(filter SpecialFilter) error {
	if filter != "" && !slices.Contains(specialFilters, filter) {
		return invalid("Le paramètre special doit être any, advance_screening, film_team, debate, cine_club, relaxed, cine_concert, film_lecture, surprise, classics ou young_audience.")
	}
	return nil
}

func (f SpecialFilter) matches(showtime Showtime) bool {
	switch f {
	case "":
		return true
	case SpecialAny:
		return showtime.AdvanceScreening || slices.ContainsFunc(showtime.Labels, isSpecialLabel) || showtime.Movie.SpecialScreening != nil
	case SpecialAdvance:
		return showtime.AdvanceScreening
	case SpecialClassics:
		return showtime.Classic
	case SpecialYoungAudience:
		return slices.ContainsFunc(showtime.Labels, func(label SessionLabel) bool { return slices.Contains(youngAudienceSelections, label) })
	default:
		return slices.Contains(showtime.Labels, SessionLabel(f)) ||
			showtime.Movie.SpecialScreening != nil && string(*showtime.Movie.SpecialScreening) == string(f)
	}
}

// recordMatcher tells which snapshot sessions the filter keeps, without
// materializing them. The sessions of activities, talks and on-site shows are
// for the caller to leave out.
func (f SpecialFilter) recordMatcher(view *SnapshotView) func(movieSlot int32, record *ShowtimeRecord) bool {
	if f == "" {
		return func(int32, *ShowtimeRecord) bool { return true }
	}
	movies := make([]*MovieCatalogItem, len(view.movieBySlug))
	return func(movieSlot int32, record *ShowtimeRecord) bool {
		movie := movies[movieSlot]
		if movie == nil {
			item := materializeCatalogMovie(view, record.Movie)
			movie = &item
			movies[movieSlot] = movie
		}
		return f.matches(Showtime{Movie: Movie{SpecialScreening: movie.SpecialScreening}, AdvanceScreening: isAdvanceScreening(view, *record), Labels: record.Labels, Classic: isClassic(*movie, *record)})
	}
}

func isSpecialLabel(label SessionLabel) bool { return slices.Contains(specialLabels, label) }
