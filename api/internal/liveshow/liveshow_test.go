package liveshow

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		provider, title string
		genres          []string
		want            Show
	}{
		{"ugc", "LE CID (COMEDIE-FRANCAISE)", nil, Show{ComedieFrancaise, "le cid", KindTheatre}},
		{"kinepolis", "Comédie Française 2027 : Le Cid - Rediffusion", nil, Show{ComedieFrancaise, "le cid", KindTheatre}},
		{"kinepolis", "Comédie Française 2027 : Les femmes Savantes-Re", nil, Show{ComedieFrancaise, "les femmes savantes", KindTheatre}},
		{"kinepolis", "Comédie Française 2027 :Les Fausses confidences", nil, Show{ComedieFrancaise, "les fausses confidences", KindTheatre}},
		{"pathe", "RUY BLAS – La Comédie-Française au cinéma", nil, Show{ComedieFrancaise, "ruy blas", KindTheatre}},
		{"pathe", "EUGÈNE ONÉGUINE (Opéra National de Paris)", []string{"Opera"}, Show{OperaDeParis, "eugene oneguine", KindOpera}},
		{"cgr", "Carmen (Opéra de Paris-FRA Cinéma)", nil, Show{OperaDeParis, "carmen", KindUnknown}},
		{"scare", "NOTRE DAME DE PARIS OPERA BASTILLE 2025", nil, Show{OperaDeParis, "notre dame de paris", KindUnknown}},
		{"ticketingcine", "Opéra de Paris : La Belle au bois dormant (2025)", nil, Show{OperaDeParis, "la belle au bois dormant", KindUnknown}},
		{"cineville", "Le lac des cygnes (Opera de Paris)", []string{"Opéra", "Ballet"}, Show{OperaDeParis, "le lac des cygnes", KindBallet}},
		{"ugc", "TOSCA (THE ROYAL OPERA)", nil, Show{RoyalBalletOpera, "tosca", KindOpera}},
		{"ugc", "CASSE-NOISETTE (THE ROYAL BALLET)", []string{"Opéra"}, Show{RoyalBalletOpera, "casse noisette", KindBallet}},
		{"cinewest", "RBO 2027 TOSCA", nil, Show{RoyalBalletOpera, "tosca", KindUnknown}},
		{"cinewest", "RBO CASSE-NOISETTE 2026", nil, Show{RoyalBalletOpera, "casse noisette", KindUnknown}},
		{"cinewest", "ROH CASSE NOISETTE 2025", []string{"Ballet"}, Show{RoyalBalletOpera, "casse noisette", KindBallet}},
		{"cineville", "Alice aux Pays des Merveilles (Royal Opera House)", nil, Show{RoyalBalletOpera, "alice aux pays des merveilles", KindUnknown}},
		{"pathe", "Silent Night (MET)", nil, Show{MetropolitanOpera, "silent night", KindOpera}},
		{"noecinemas", "Samson & Dalila (Metropolitan Opera)", nil, Show{MetropolitanOpera, "samson et dalila", KindOpera}},
		{"cinewest", "The Metropolitan Opera: Così fan tutte", nil, Show{MetropolitanOpera, "cosi fan tutte", KindOpera}},
		{"cineville", "La fille du Far-West\u00c2\u00a0(Metropolitan Opera)", nil, Show{MetropolitanOpera, "la fille du far west", KindOpera}},
		{"kinepolis", "Saison 26/27 : Macbeth", nil, Show{InstitutionUnknown, "macbeth", KindUnknown}},
		{"kinepolis", "Saison 2027 : Don Giovanni", nil, Show{InstitutionUnknown, "don giovanni", KindUnknown}},
		{"veo", "Cosi Fan Tutte (Pathé Live)", nil, Show{InstitutionUnknown, "cosi fan tutte", KindUnknown}},
		{"cinewest", "Cosi Fan Tutte (UGC VIVA L'OPERA-FRA CINEMA)", nil, Show{InstitutionUnknown, "cosi fan tutte", KindUnknown}},
		{"cineville", "DON GIOVANNI", []string{"Opéra"}, Show{InstitutionUnknown, "don giovanni", KindOpera}},
		{"ugc", "BTS WORLD TOUR 'ARIRANG' IN JAKARTA: LIVE VIEWING", nil, Show{InstitutionUnknown, "bts world tour arirang in jakarta", KindUnknown}},
		// A documentary about the troupe names no work.
		{"ugc", "DE LA COMÉDIE-FRANÇAISE", nil, Show{ComedieFrancaise, "", KindTheatre}},
	}
	for _, test := range tests {
		got, ok := Parse(test.provider, test.title, test.genres)
		if !ok || got != test.want {
			t.Errorf("Parse(%q, %q, %q)=%+v,%v want %+v", test.provider, test.title, test.genres, got, ok, test.want)
		}
	}
}

func TestParseRejectsFilmsAndKeepsRerunSuffixesOutsideKinepolis(t *testing.T) {
	for _, test := range []struct {
		provider, title string
		genres          []string
	}{
		{"ugc", "DON GIOVANNI", nil},
		{"pathe", "Peking Opera Blues", nil},
		{"ugc", "Le Fantôme de l'Opéra", nil},
		{"ugc", "Il met les voiles", nil},
		{"ugc", "RBO", nil},
		{"ugc", "Saison 2027 : Don Giovanni", nil},
		{"kinepolis", "Saison 2", nil},
		{"pathe", "Queen Budapest", []string{"Concert"}},
		{"cgr", "Grease", []string{"Comédie musicale", "Danse"}},
	} {
		if show, ok := Parse(test.provider, test.title, test.genres); ok || Detect(test.provider, test.title, test.genres) {
			t.Errorf("Parse(%q, %q, %q)=%+v, want no live show", test.provider, test.title, test.genres, show)
		}
	}
	if show, _ := Parse("ugc", "MISSION - RED (COMEDIE-FRANCAISE)", nil); show.Work != "mission red" {
		t.Errorf("work=%q", show.Work)
	}
}

func TestNormalize(t *testing.T) {
	for raw, want := range map[string]string{
		"Così fan tutte":        "cosi fan tutte",
		"Samson & Dalila":       "samson et dalila",
		"Sœurs de cœur":         "soeurs de coeur",
		"L’Histoire de Manon":   "l histoire de manon",
		"Far-West\u00c2\u00a0(": "far west",
	} {
		if got := Normalize(raw); got != want {
			t.Errorf("Normalize(%q)=%q want %q", raw, got, want)
		}
	}
}
