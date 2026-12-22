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
)

// specialFilters lists every accepted value in documentation order.
var specialFilters = []SpecialFilter{
	SpecialAny, SpecialAdvance,
	SpecialFilter(LabelFilmTeam), SpecialFilter(LabelDebate), SpecialFilter(LabelCineClub), SpecialFilter(LabelRelaxed), SpecialFilter(LabelCineConcert),
	SpecialFilter(nonfilm.KindFilmLecture), SpecialFilter(nonfilm.KindSurprise),
}

func validateSpecial(filter SpecialFilter) error {
	if filter != "" && !slices.Contains(specialFilters, filter) {
		return invalid("Le paramètre special doit être any, advance_screening, film_team, debate, cine_club, relaxed, cine_concert, film_lecture ou surprise.")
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
	default:
		return slices.Contains(showtime.Labels, SessionLabel(f)) ||
			showtime.Movie.SpecialScreening != nil && string(*showtime.Movie.SpecialScreening) == string(f)
	}
}

func isSpecialLabel(label SessionLabel) bool { return slices.Contains(specialLabels, label) }
