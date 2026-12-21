package nonfilm

import "testing"

func TestClassifyRecognizesNonFilmSessions(t *testing.T) {
	// Titles seen in production on 2026-12-21.
	tests := map[string]Class{
		"LOCATION":                    {CategoryHidden, KindRental},
		"LOCATION DE SALLE":           {CategoryHidden, KindRental},
		"LOCATIONS SALLE":             {CategoryHidden, KindRental},
		"LOCATION 2H":                 {CategoryHidden, KindRental},
		"LOCATION - LYCEE NOTRE-DAME": {CategoryHidden, KindRental},
		"location cpts":               {CategoryHidden, KindRental},
		"PRIVATISATION SALLE":         {CategoryHidden, KindRental},
		"EVENEMENT PRIVE":             {CategoryHidden, KindRental},
		"SEANCE PRIVEE":               {CategoryHidden, KindRental},
		"ScreenHire":                  {CategoryHidden, KindRental},
		"SALLE BLOQUEE 1H":            {CategoryHidden, KindClosure},
		"Maintenance":                 {CategoryHidden, KindClosure},
		"TEST WEB":                    {CategoryHidden, KindTechnical},
		"Supplément":                  {CategoryHidden, KindTechnical},
		"ADHESION":                    {CategoryHidden, KindTechnical},
		"PREVISIONNEMENT ACRIF":       {CategoryHidden, KindTechnical},
		"Projection de travail - Il faut brûler Maman": {CategoryHidden, KindTechnical},
		"Kinepolis Play": {CategoryActivity, KindGame},
		"VR ACTION OU VR BARTHES ST ETIENNE D ORTHE":                      {CategoryActivity, KindGame},
		"LA SALAMANDRE IMMERSIVE VR INTERACTIVE 2 OTO'S PLANET / SPHERES": {CategoryActivity, KindGame},
		"VR 360 : STATIONS INTERACTIVES":                                  {CategoryActivity, KindGame},
		"CINEQUIZ #7":                                                     {CategoryActivity, KindGame},
		"CINÉ QUIZ TEEN MOVIES DES ANNÉES 1990-2000":                      {CategoryActivity, KindGame},
		"GRAND QUIZZ MARVEL":                                              {CategoryActivity, KindGame},
		"Karaoké au ciné":                                                 {CategoryActivity, KindGame},
		"BATTLE KARAOKE":                                                  {CategoryActivity, KindGame},
		"LE BINGO DE NOEL DU COSMOS":                                      {CategoryActivity, KindGame},
		"TOURNOI SUPER MARIO":                                             {CategoryActivity, KindGame},
		"Le Rendez-vous Ciné Escape : Avengers Doomsday":                  {CategoryActivity, KindGame},
		"LE CAM GAMES NIGHT FEVER - 4EME EDITION":                         {CategoryActivity, KindGame},
		"SOIREE LUDIQUE":                                                  {CategoryActivity, KindGame},
		"COMPÉTITION BOWLING DÉC 2026":                                    {CategoryActivity, KindGame},
		"Atelier bruitage":                                                {CategoryActivity, KindWorkshop},
		"ATELIER CITROUILLE HALLOWEEN":                                    {CategoryActivity, KindWorkshop},
		"*ANIMATION":                                                      {CategoryActivity, KindAnimation},
		"ANIMATION DE NOEL":                                               {CategoryActivity, KindAnimation},
		"installation Comed'heric":                                        {CategoryActivity, KindExhibition},
		"VISITE":                                                          {CategoryActivity, KindVisit},
		"RESTIT BUDGET PARTICIPATIF":                                      {CategoryActivity, KindMeeting},
		"ASSO LOCALE":                                                     {CategoryActivity, KindMeeting},
	}
	for title, want := range tests {
		if got := Classify(title); got != want {
			t.Errorf("Classify(%q) = %+v, want %+v", title, got, want)
		}
		if !want.Valid() {
			t.Errorf("%+v is not a valid class", want)
		}
	}
}

func TestClassifyKeepsFilmsWithSimilarWords(t *testing.T) {
	// Films and screenings with an extra, all matched to TMDB in production.
	films := []string{
		"Visite d'équipe : Karma",
		"Visite d'équipe : Les Profs 3",
		"Dirty Dancing (Version Karaoké)",
		"Bohemian Rhapsody (Version Karaoké) : Festival Tous en Scène",
		"KARAOKE MURDER",
		"ENHYPEN VR CONCERT : DESTINY",
		"Bowling",
		"Escape From the 21st Century",
		"La ferme des animaux",
		"La Vie privée de Sherlock Holmes",
		"Her Private Hell",
		"Stand Up",
		"La Règle du jeu",
		"L ATELIER PAYSAN LA COMMUNAUTE DE L ECROU",
		"L'ATELIER DES SONGES",
		"Faut-il avoir peur des jeux vidéo ?",
		"Le Tournoi",
		"Quiz Show",
		"Masterclass Affichistes de Cinéma",
		"Ma mini-séance : Peppa fête Noël",
		"",
	}
	for _, title := range films {
		if got := Classify(title); !got.IsFilm() {
			t.Errorf("Classify(%q) = %+v, want a film", title, got)
		}
	}
}

func TestClassifyPage(t *testing.T) {
	location := Source{Title: "LOCATION"}
	film := Source{Title: "Karma"}
	tests := []struct {
		name    string
		tmdbID  int64
		sources []Source
		want    Class
	}{
		{"no source", 0, nil, Class{}},
		{"confirmed TMDB movie wins", 42, []Source{location}, Class{}},
		{"every source", 0, []Source{location, {Title: "LOCATION DE SALLE"}}, Class{CategoryHidden, KindRental}},
		{"half the sources", 0, []Source{location, film}, Class{CategoryHidden, KindRental}},
		{"a minority", 0, []Source{location, film, film}, Class{}},
		{"most common class", 0, []Source{{Title: "VISITE"}, {Title: "Atelier bruitage"}, {Title: "ATELIER TOUT-PETITS"}}, Class{CategoryActivity, KindWorkshop}},
		{"tie goes to hidden", 0, []Source{{Title: "VISITE"}, {Title: "Maintenance"}}, Class{CategoryHidden, KindClosure}},
	}
	for _, test := range tests {
		if got := ClassifyPage(test.tmdbID, test.sources); got != test.want {
			t.Errorf("%s: ClassifyPage = %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestClassValid(t *testing.T) {
	invalid := []Class{
		{CategoryNone, KindGame},
		{CategoryHidden, KindGame},
		{CategoryActivity, KindRental},
		{CategoryActivity, KindNone},
		{"talk", KindNone},
	}
	for _, class := range invalid {
		if class.Valid() {
			t.Errorf("%+v is valid", class)
		}
	}
	if !(Class{}).Valid() {
		t.Error("the film class is invalid")
	}
}

func TestTokens(t *testing.T) {
	for _, token := range Tokens() {
		class, ok := ParseToken(token)
		if !ok || class.Token() != token {
			t.Errorf("token %q parses to %+v %v", token, class, ok)
		}
	}
	if len(Tokens()) != 9 || Tokens()[0] != "hidden:rental" || Tokens()[3] != "activity:game" {
		t.Errorf("tokens=%v", Tokens())
	}
	for _, invalid := range []string{"", "film", "activity", "activity:", ":game", "activity:rental", "talk:game", "activity:game:x"} {
		if class, ok := ParseToken(invalid); ok {
			t.Errorf("%q parses to %+v", invalid, class)
		}
	}
	if (Class{}).Token() != "" {
		t.Error("a film has a token")
	}
}
