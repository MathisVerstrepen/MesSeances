package boxoffice

import (
	"slices"
	"testing"

	"messeances/api/internal/schedule"
)

func TestSessionLabelsReadTheTagsOfTheCinema(t *testing.T) {
	for _, test := range []struct {
		tags []string
		want []schedule.SessionLabel
	}{
		{[]string{"BoostPos.XpEtLabels.CineRencontre"}, []schedule.SessionLabel{schedule.LabelDebate}},
		{[]string{"BoostPos.Autres.Debat"}, []schedule.SessionLabel{schedule.LabelDebate}},
		{[]string{"BoostPos.XpEtLabels.CineClub", "BoostPos.XpEtLabels.Cineconcert"}, []schedule.SessionLabel{schedule.LabelCineClub, schedule.LabelCineConcert}},
		{[]string{"BoostPos.Accessibilite.CineRelax"}, []schedule.SessionLabel{schedule.LabelRelaxed}},
		{[]string{"BoostPos.XpEtLabels.CineSerein"}, []schedule.SessionLabel{schedule.LabelRelaxed}},
		{[]string{"BoostPos.XpEtLabels.Debat", "BoostPos.XpEtLabels.AvantPremiereEquipe"}, []schedule.SessionLabel{schedule.LabelFilmTeam}},
		{[]string{"BoostPos.XpEtLabels.AvantPremiere", "BoostPos.Autres.Soiree", "BoostPos.XpEtLabels.Aurore", "BoostPos.XpEtLabels.CinePoussette"}, nil},
		{[]string{"BoostPos.XpEtLabels.KidsClub", "BoostPos.XpEtLabels.CineGouter"}, []schedule.SessionLabel{schedule.SelectionYoungAudience}},
		{[]string{"BoostPos.XpEtLabels.LenfanceDeLart"}, []schedule.SessionLabel{schedule.SelectionYoungAudience}},
		{[]string{"BoostPos.XpEtLabels.LeCinemaDesEnfants"}, []schedule.SessionLabel{schedule.SelectionYoungAudience}},
		{[]string{"BoostPos.XpEtLabels.Classique", "BoostPos.XpEtLabels.Telerama"}, []schedule.SessionLabel{schedule.SelectionTelerama}},
		{[]string{"Showtime.Event.CineClub", "Localization.Language.French"}, nil},
	} {
		if got := SessionLabels(test.tags); !slices.Equal(got, test.want) {
			t.Errorf("%v: labels=%v", test.tags, got)
		}
	}
}
