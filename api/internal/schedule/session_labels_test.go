package schedule

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The wordings come from the programmes published on 2026-12-22.
func TestSessionLabelsFromText(t *testing.T) {
	team, debate, club, relax, concert := LabelFilmTeam, LabelDebate, LabelCineClub, LabelRelaxed, LabelCineConcert
	for _, test := range []struct {
		headline, comment string
		want              []SessionLabel
	}{
		{"", "", nil},
		{"AVEC EQUIPE", "", []SessionLabel{team}},
		{"Avec équipe de film!", "", []SessionLabel{team}},
		{"EQUIPE DE FILM", "", []SessionLabel{team}},
		{"EQUIPE FILM", "", []SessionLabel{team}},
		{"Venue d'équipe", "", []SessionLabel{team}},
		{"Visite d'équipe", "", []SessionLabel{team}},
		{"PRESENCE REALISATEUR", "", []SessionLabel{team}},
		{"AVEC LA RÉALISATRICE", "", []SessionLabel{team}},
		{"Avec équipe Ciné-débat", "", []SessionLabel{team}},
		{"AVPEquipe", "", []SessionLabel{team}},
		{"avant premiere equpe", "", []SessionLabel{team}},
		{"Avant-première : rencontre réalisateur", "", []SessionLabel{team}},
		{"Grande Chamaille + présence équipe du film", "", []SessionLabel{team}},
		{"", "En présence du réalisateur Olivier Besancenot", []SessionLabel{team}},
		{"", "En présence des réalisateurs", []SessionLabel{team}},
		{"", "Présence de l'équipe du film à la fin de la séance pour un débat", []SessionLabel{team}},
		{"", "Présentation du film par la réalisatrice Chloë Jouannet, en présence de la comédienne", []SessionLabel{team}},
		{"", "En présence des acteurs du film", []SessionLabel{team}},
		{"CINE DEBAT", "", []SessionLabel{debate}},
		{"Ciné - Rencontre", "", []SessionLabel{debate}},
		{"SOIREE RENCONTRE", "", []SessionLabel{debate}},
		{"INÉDIT", "La séance sera suivie d'un échange autour du burlesque muet", []SessionLabel{debate}},
		{"", "Échange avec les acteurs du territoire", []SessionLabel{debate}},
		{"Ciné-Club de Laura", "Séance suivie d'une discussion sur le film", []SessionLabel{debate, club}},
		{"CINÉ CLUB #7", "", []SessionLabel{club}},
		{"CINÉRELAX", "", []SessionLabel{relax}},
		{"Ciné Serein", "", []SessionLabel{relax}},
		{"séance Ciné-Relax", "", []SessionLabel{relax}},
		{"TOUS ENSEMBLE AU CINÉM", "", []SessionLabel{relax}},
		{"Cine-concert", "", []SessionLabel{concert}},
		// House programming, prices and warnings.
		{"FESTIVAL TÉLÉRAMA", "", nil},
		{"CINÉ-CULTE - 6,90€", "", nil},
		{"AVANT-PREMIÈRE", "Film en avant-première dans le cadre de la soirée carte blanche à Arte.", nil},
		{"CONCERT AU CINÉMA", "", nil},
		{"ACCÈS PMR", "ACCÈS PMR", nil},
		{"AVEC PRÉSENTATION", "La séance sera présentée par Loïs Argillet, responsable programmation", nil},
		{"", "Suivi d'un atelier", nil},
		// The cinema's own team and mascots are not the film's.
		{"REPRISE COUP DE COEUR", "REPRISE COUP DE COEUR DE L EQUIPE\r\n5 EUROS POUR TOUS", nil},
		{"", "Rencontre avec l'équipe du cinéma", []SessionLabel{debate}},
		{"PRÉSENCE DU PÈRE NOËL", "", nil},
		{"", "Rencontre avec le Père Noël après la séance", nil},
	} {
		if got := SessionLabelsFromText(test.headline, test.comment); !slices.Equal(got, test.want) {
			t.Errorf("%q / %q: labels=%v want=%v", test.headline, test.comment, got, test.want)
		}
	}
}

func TestSessionLabelsKeepOneOrder(t *testing.T) {
	if got := NewSessionLabels(LabelCineConcert, LabelCineClub, LabelCineClub); !slices.Equal(got, []SessionLabel{LabelCineClub, LabelCineConcert}) {
		t.Errorf("labels=%v", got)
	}
	if got := NewSessionLabels(LabelPremiumRoom, SelectionUGCCulte, LabelDebate); !slices.Equal(got, []SessionLabel{LabelDebate, SelectionUGCCulte, LabelPremiumRoom}) {
		t.Errorf("labels=%v", got)
	}
	if NewSessionLabels() != nil {
		t.Error("no label must stay nil")
	}
	for _, invalid := range [][]SessionLabel{{"other"}, {LabelDebate, LabelDebate}, {LabelCineClub, LabelFilmTeam}} {
		data := nonFilmDataset()
		data.Showtimes[0].Labels = invalid
		if err := ValidateDataset(data, true); err == nil || !strings.Contains(err.Error(), "labels") {
			t.Errorf("labels %v: err=%v", invalid, err)
		}
	}
}

func TestSessionLabelsReachTheSessionsOfFilmsOnly(t *testing.T) {
	data := nonFilmDataset()
	for index := range data.Showtimes {
		data.Showtimes[index].Labels = []SessionLabel{LabelFilmTeam, LabelCineClub}
	}
	service := advanceService(t, data)
	slots, err := service.SearchSlot(SlotQuery{TheaterIDs: []string{"ugc-25", "ugc-26"}, Date: "2026-08-15", StartAfter: "08:00", FinishBefore: "23:59", Language: LanguageAll})
	if err != nil || len(slots) == 0 {
		t.Fatalf("slots=%d err=%v", len(slots), err)
	}
	for _, slot := range slots {
		encoded, _ := json.Marshal(slot.Showtime)
		if !strings.Contains(string(encoded), `"labels":["film_team","cine_club"]`) {
			t.Errorf("slot=%s", encoded)
		}
	}
	view := service.CatalogView()
	activities := 0
	for _, record := range view.data.Showtimes {
		showtime := materializeRecord(view, record)
		if showtime.Movie.NonFilm != nil {
			activities++
			if showtime.Labels != nil {
				t.Errorf("%s: labels=%v", showtime.Movie.Slug, showtime.Labels)
			}
		}
	}
	if activities == 0 {
		t.Error("no activity in the programme")
	}
}
