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

		"CONFERENCE LAICITE":                                    {CategoryTalk, KindLecture},
		"Conférence : écrans et enfants":                        {CategoryTalk, KindLecture},
		"TABLE RONDE : DES MEDIAS SOUS INFLUENCES ?":            {CategoryTalk, KindLecture},
		"Rencontre Littéraire : Axel Auriant":                   {CategoryTalk, KindEncounter},
		"Les Rencontres Littéraires : Olivier Assayas":          {CategoryTalk, KindEncounter},
		"MASTERCLASS CALI BERTHET":                              {CategoryTalk, KindEncounter},
		"Masterclass Affichistes de Cinéma":                     {CategoryTalk, KindEncounter},
		"Hypnose au cinéma avec Alex":                           {CategoryStage, KindHypnosis},
		"Kinepolis Live : Hypnose au cinéma":                    {CategoryStage, KindHypnosis},
		"ALEX L'HYPNOTISEUR":                                    {CategoryStage, KindHypnosis},
		"Spectacle Mentalisme et Hypnose":                       {CategoryStage, KindHypnosis},
		"Soirée Mentalisme & Hypnose by Allane":                 {CategoryStage, KindHypnosis},
		"COMEDY CLUB AU MEGARAMA : DU STAND UP DANS TON CINEMA": {CategoryStage, KindComedy},
		"La Soirée Stand-Up":                                    {CategoryStage, KindComedy},
		"Les Habités font leur match d'impro":                   {CategoryStage, KindComedy},
		"Impro Les ELLES : STORY":                               {CategoryStage, KindComedy},
		"Théâtre comédie : Mars & Vénus":                        {CategoryStage, KindComedy},
		"SPECTACLE DE NOEL":                                     {CategoryStage, KindShow},
		"8 FEMMES | PIECE DE THEATRE":                           {CategoryStage, KindShow},
		"Connaissance du monde : Bolivie, Les rêves du désert":  {CategoryScreening, KindFilmLecture},
		"CONNAISSANCES DU MONDE - AUSTRALIE":                    {CategoryScreening, KindFilmLecture},
		"ALTAÏR conférences - Cuba Hasta Siempre":               {CategoryScreening, KindFilmLecture},
		"ALTAR conférences - Maroc Version Vanlife":             {CategoryScreening, KindFilmLecture},
		"CONFERENCE ALTAIR CUBA":                                {CategoryScreening, KindFilmLecture},
		"ALTAIR - CANADA":                                       {CategoryScreening, KindFilmLecture},
		"CDM TERRE NEUVE \"AU LARGE DU CANADA\"":                {CategoryScreening, KindFilmLecture},
		"2026-2027 : CDM - Asie centrale":                       {CategoryScreening, KindFilmLecture},
		"JAPON CDM 2026":                                        {CategoryScreening, KindFilmLecture},
		"RSM - PEROU":                                           {CategoryScreening, KindFilmLecture},
		"Le Cercle des Voyageurs":                               {CategoryScreening, KindFilmLecture},
		"2027 01 COUP DE COEUR SURPRISE AFCAE 3":                {CategoryScreening, KindSurprise},
		"Coup de cœur surprise 1 AFCAE Janvier 2027":            {CategoryScreening, KindSurprise},
		"FILM SURPRISE 05 DEC.":                                 {CategoryScreening, KindSurprise},
		"La Séance Surprise":                                    {CategoryScreening, KindSurprise},
		"AVANT-PREMIERE SURPRISE JANViER 2026":                  {CategoryScreening, KindSurprise},
	}
	for title, want := range tests {
		if got := Classify(Source{Provider: "ticketingcine", Title: title}); got != want {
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
		"MasterClass : Dune : Troisième partie",
		"Rencontre avec Joe Black",
		"RENCONTRE AVEC MON AGRESSEUR",
		"Une surprise pour Noël",
		"Surprise!",
		"La Conférence",
		"Ciné Débat : Soudain",
		"L'Hypnose",
		"Nimrods, a Green Day Comedy",
		"Que le spectacle commence",
		"Michel Sardou - Bercy 98 au cinéma",
		"Le Cid (Comédie-Française)",
		"FINALE CDM 2026",
		"Le Roi Arthur et les chevaliers de la table ronde",
		"Ma mini-séance : Peppa fête Noël",
		"",
	}
	for _, title := range films {
		if got := Classify(Source{Provider: "ticketingcine", Title: title}); !got.IsFilm() {
			t.Errorf("Classify(%q) = %+v, want a film", title, got)
		}
	}
}

func TestClassifyInstituteTalks(t *testing.T) {
	lecture := Class{CategoryTalk, KindLecture}
	tests := []struct {
		name   string
		source Source
		want   Class
	}{
		{"theme", Source{"mk2", "Peut-on vivre sa pensée ?", []string{"Philosophie"}}, lecture},
		{"family lecture", Source{"mk2", "Les dragons : Dracarys ! Le pouvoir du feu", []string{"Famille", "Histoire"}}, lecture},
		{"accented themes", Source{"mk2", "Faire de la santé un enjeu politique", []string{"Santé", "Politique"}}, lecture},
		{"film", Source{"mk2", "Camembert", []string{"Comédie"}}, Class{}},
		{"family film", Source{"mk2", "L'équipe de secours", []string{"Animation", "Famille"}}, Class{}},
		{"family alone", Source{"mk2", "Un film", []string{"Famille"}}, Class{}},
		{"documentary on society", Source{"mk2", "Un film", []string{"Documentaire", "Société"}}, Class{}},
		{"film club", Source{"mk2", "Mousecast Ciné-Club: Le dernier Samaritain", []string{"Discussion"}}, Class{}},
		{"no genre", Source{"mk2", "Un film", nil}, Class{}},
		{"another chain", Source{"pathe", "Un film", []string{"Histoire"}}, Class{}},
	}
	for _, test := range tests {
		if got := Classify(test.source); got != test.want {
			t.Errorf("%s: Classify = %+v, want %+v", test.name, got, test.want)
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
		{CategoryTalk, KindNone},
		{CategoryScreening, KindLecture},
		{"meeting", KindMeeting},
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

func TestListedWithFilms(t *testing.T) {
	for class, want := range map[Class]bool{
		{}:                                   true,
		{CategoryScreening, KindFilmLecture}: true,
		{CategoryScreening, KindSurprise}:    true,
		{CategoryHidden, KindRental}:         false,
		{CategoryActivity, KindGame}:         false,
		{CategoryTalk, KindLecture}:          false,
		{CategoryStage, KindComedy}:          false,
	} {
		if got := class.ListedWithFilms(); got != want {
			t.Errorf("%+v listed with films = %v, want %v", class, got, want)
		}
	}
}

func TestTokens(t *testing.T) {
	for _, token := range Tokens() {
		class, ok := ParseToken(token)
		if !ok || class.Token() != token {
			t.Errorf("token %q parses to %+v %v", token, class, ok)
		}
	}
	if len(Tokens()) != 16 || Tokens()[0] != "hidden:rental" || Tokens()[3] != "activity:game" || Tokens()[15] != "screening:surprise" {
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
