package schedule

import (
	"slices"
	"testing"
)

func TestSpecialFilterKeepsWhatSetsASessionApart(t *testing.T) {
	lecture := SpecialScreening("film_lecture")
	sessions := map[string]Showtime{
		"ordinary": {},
		"advance":  {AdvanceScreening: true},
		"team":     {AdvanceScreening: true, Labels: []SessionLabel{LabelFilmTeam, LabelCineClub}},
		"debate":   {Labels: []SessionLabel{LabelDebate}},
		"house":    {Labels: []SessionLabel{SelectionUGCFamily}},
		"classic":  {Classic: true, Labels: []SessionLabel{SelectionMK2Jeunesse}},
		"lecture":  {Movie: Movie{SpecialScreening: &lecture}},
	}
	for filter, want := range map[SpecialFilter][]string{
		"":               {"advance", "classic", "debate", "house", "lecture", "ordinary", "team"},
		SpecialAny:       {"advance", "debate", "lecture", "team"},
		SpecialAdvance:   {"advance", "team"},
		"film_team":      {"team"},
		"cine_club":      {"team"},
		"debate":         {"debate"},
		"relaxed":        nil,
		"cine_concert":   nil,
		"film_lecture":   {"lecture"},
		"surprise":       nil,
		"classics":       {"classic"},
		"young_audience": {"classic", "house"},
	} {
		if err := validateSpecial(filter); err != nil {
			t.Errorf("%q: %v", filter, err)
		}
		var got []string
		for name, session := range sessions {
			if filter.matches(session) {
				got = append(got, name)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%q: sessions=%v want=%v", filter, got, want)
		}
	}
	for _, invalid := range []SpecialFilter{"ANY", "true", "any,debate", "activity", "ugc_culte"} {
		if validateSpecial(invalid) == nil {
			t.Errorf("%q accepted", invalid)
		}
	}
	for _, label := range specialLabels {
		if validateSpecial(SpecialFilter(label)) != nil {
			t.Errorf("label %q has no filter", label)
		}
	}
}
