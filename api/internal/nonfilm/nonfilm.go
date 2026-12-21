// Package nonfilm recognizes cinema sessions that are not ordinary films:
// room rentals, closures and box-office entries that the public programme
// hides; activities (games, workshops, visits…), talks and on-site shows shown
// apart from films; and special screenings (travel film lectures, surprise
// films) listed with films but unknown to TMDB.
//
// Chains publish these sessions as if they were films. A title is classified
// only when the whole title names the session (LOCATION, SALLE BLOQUEE 1H,
// Kinepolis Play): a film screened with an extra (« Visite d'équipe : Karma »,
// « Dirty Dancing (Version Karaoké) ») stays a film. A title that could also be
// a film's (« Rencontre avec… ») is left to administrators.
package nonfilm

import (
	"slices"
	"strings"

	"messeances/api/internal/liveshow"
)

// Category tells how a non-film session is published.
type Category string

const (
	// CategoryNone is an ordinary film or a live-show broadcast.
	CategoryNone Category = ""
	// CategoryHidden sessions are not open to the public: they never appear.
	CategoryHidden Category = "hidden"
	// CategoryActivity sessions are public but are not screenings.
	CategoryActivity Category = "activity"
	// CategoryTalk sessions are talks given in the cinema, without a film.
	CategoryTalk Category = "talk"
	// CategoryStage sessions are shows performed on site, not broadcast.
	CategoryStage Category = "stage"
	// CategoryScreening sessions screen a film that TMDB cannot identify.
	// They stay listed with films.
	CategoryScreening Category = "screening"
)

// Kind refines a category.
type Kind string

const (
	KindNone Kind = ""

	// KindRental is a rented or privatised room, or a private event.
	KindRental Kind = "rental"
	// KindClosure is a blocked or closed room.
	KindClosure Kind = "closure"
	// KindTechnical is a box-office entry (test, supplement, membership) or
	// a trade screening.
	KindTechnical Kind = "technical"

	// KindGame is a game: video games, virtual reality, quiz, karaoke, bingo.
	KindGame Kind = "game"
	// KindWorkshop is a workshop.
	KindWorkshop Kind = "workshop"
	// KindAnimation is an activity led for the audience, often children.
	KindAnimation Kind = "animation"
	// KindExhibition is an installation or an exhibition.
	KindExhibition Kind = "exhibition"
	// KindVisit is a visit of the cinema.
	KindVisit Kind = "visit"
	// KindMeeting is a public or association meeting.
	KindMeeting Kind = "meeting"

	// KindLecture is a lecture, a debate or a round table.
	KindLecture Kind = "lecture"
	// KindEncounter is an encounter with a guest: masterclass, author.
	KindEncounter Kind = "encounter"

	// KindShow is an on-site show without a more precise kind.
	KindShow Kind = "show"
	// KindComedy is stand-up, improvisation or a comedy played on site.
	KindComedy Kind = "comedy"
	// KindHypnosis is a hypnosis or mentalism show.
	KindHypnosis Kind = "hypnosis"

	// KindFilmLecture is a travel film commented by its author on stage
	// (Connaissance du Monde, Altaïr conférences).
	KindFilmLecture Kind = "film_lecture"
	// KindSurprise is a film whose title is revealed at the screening.
	KindSurprise Kind = "surprise"
)

// kinds lists the kinds of every category in display order.
var kinds = []struct {
	category Category
	kinds    []Kind
}{
	{CategoryHidden, []Kind{KindRental, KindClosure, KindTechnical}},
	{CategoryActivity, []Kind{KindGame, KindWorkshop, KindAnimation, KindExhibition, KindVisit, KindMeeting}},
	{CategoryTalk, []Kind{KindLecture, KindEncounter}},
	{CategoryStage, []Kind{KindShow, KindComedy, KindHypnosis}},
	{CategoryScreening, []Kind{KindFilmLecture, KindSurprise}},
}

// Class is the classification of a session.
type Class struct {
	Category Category
	Kind     Kind
}

// IsFilm reports whether the session is an ordinary film, which TMDB can
// identify.
func (c Class) IsFilm() bool { return c.Category == CategoryNone }

// ListedWithFilms reports whether the page belongs to film listings: the
// catalog, slot search, statistics and cinema activity.
func (c Class) ListedWithFilms() bool {
	return c.Category == CategoryNone || c.Category == CategoryScreening
}

// Valid reports whether the kind belongs to the category.
func (c Class) Valid() bool {
	return c == Class{} || slices.Contains(classes(), c)
}

// Categories lists every category in declaration order.
func Categories() []Category {
	result := make([]Category, 0, len(kinds))
	for _, entry := range kinds {
		result = append(result, entry.category)
	}
	return result
}

// classes lists every class in declaration order.
func classes() []Class {
	result := []Class{}
	for _, entry := range kinds {
		for _, kind := range entry.kinds {
			result = append(result, Class{entry.category, kind})
		}
	}
	return result
}

// rule matches a normalized title: exactly one of the titles, or starting
// with one of the prefixes followed by a word boundary.
type rule struct {
	class    Class
	exact    []string
	prefixes []string
	// leading words start the title but are not all of it.
	leading []string
	// contains matches a phrase anywhere in the title.
	contains []string
}

var (
	hiddenRental    = Class{CategoryHidden, KindRental}
	hiddenClosure   = Class{CategoryHidden, KindClosure}
	hiddenTechnical = Class{CategoryHidden, KindTechnical}
	filmLecture     = Class{CategoryScreening, KindFilmLecture}
)

var rules = []rule{
	// LOCATION, LOCATION DE SALLE, LOCATION 2H, LOCATION - LYCEE NOTRE-DAME.
	{class: hiddenRental, prefixes: []string{"location", "locations", "privatisation", "privatisations", "salle privatisee",
		"seance privatisee", "evenement prive", "evenements prives", "event prive", "seance privee", "seances privees",
		"soiree privee", "projection privee", "screenhire", "screen hire"}},
	{class: hiddenClosure, exact: []string{"maintenance", "travaux", "fermeture", "fermeture exceptionnelle", "salle fermee"},
		prefixes: []string{"salle bloquee", "salles bloquees", "maintenance salle"}},
	{class: hiddenTechnical, exact: []string{"test", "tests", "test web", "seance test", "test billetterie", "supplement",
		"supplements", "adhesion", "adhesions", "carte adhesion", "carte d adhesion"},
		prefixes: []string{"projection de travail", "previsionnement", "pre visionnement"}},

	// Connaissance du Monde : Bolivie, ALTAÏR conférences - Cuba Hasta Siempre,
	// ALTAIR - CANADA, RSM - PEROU. See also worldKnowledge.
	{class: filmLecture, prefixes: []string{"le cercle des voyageurs"}, leading: []string{"altair", "cercle des voyageurs", "rsm"},
		contains: []string{"connaissance du monde", "connaissances du monde", "altair conference", "altair conferences",
			"altar conferences", "conference altair", "conferences altair"}},
	// 2027 01 COUP DE COEUR SURPRISE AFCAE 3, FILM SURPRISE 05 DEC.
	{class: Class{CategoryScreening, KindSurprise}, prefixes: []string{"film surprise", "seance surprise", "la seance surprise",
		"avant premiere surprise", "avp surprise"}, contains: []string{"coup de coeur surprise", "film de patrimoine surprise"}},

	{class: Class{CategoryActivity, KindGame}, exact: []string{"karaoke", "karaoke au cine", "karaoke au cinema",
		"battle karaoke", "soiree karaoke", "soiree ludique", "soiree jeux"},
		prefixes: []string{"kinepolis play", "cinequiz", "cine quiz", "grand quiz", "grand quizz", "quiz cinema", "blind test",
			"tournoi", "le bingo", "competition bowling", "jeux de societe"},
		contains: []string{"cine escape", "escape game", "games night", "game night", "realite virtuelle"}},
	{class: Class{CategoryActivity, KindWorkshop}, prefixes: []string{"atelier", "ateliers"}},
	{class: Class{CategoryActivity, KindAnimation}, prefixes: []string{"animation", "animations"}},
	{class: Class{CategoryActivity, KindExhibition}, prefixes: []string{"installation", "exposition", "expo"}},
	{class: Class{CategoryActivity, KindVisit}, exact: []string{"visite", "visites"},
		prefixes: []string{"visite guidee", "visites guidees", "visite de la cabine", "visite des coulisses", "visite du cinema",
			"visite technique"}},
	{class: Class{CategoryActivity, KindMeeting}, exact: []string{"asso locale", "association locale"},
		prefixes: []string{"reunion publique", "assemblee generale", "conseil municipal"},
		contains: []string{"budget participatif"}},

	{class: Class{CategoryTalk, KindLecture}, prefixes: []string{"table ronde"}, leading: []string{"conference"}},
	{class: Class{CategoryTalk, KindEncounter}, prefixes: []string{"rencontre litteraire", "les rencontres litteraires",
		"rencontres litteraires"}},

	{class: Class{CategoryStage, KindHypnosis}, exact: []string{"alex l hypnotiseur"}, prefixes: []string{"soiree hypnose",
		"soiree mentalisme", "les comediens de l hypnose"}, contains: []string{"hypnose au cinema", "mentalisme et hypnose"}},
	{class: Class{CategoryStage, KindComedy}, prefixes: []string{"theatre comedie", "soiree impro", "improcine",
		"les habites saison"}, leading: []string{"impro"},
		contains: []string{"comedy club", "soiree stand up", "match d impro", "one man show", "one woman show", "seul en scene"}},
	{class: Class{CategoryStage, KindShow}, prefixes: []string{"theatre enfant"}, leading: []string{"spectacle"},
		contains: []string{"piece de theatre"}},
}

// talkGenres are the themes MK2 gives the talks of its institute instead of
// film genres; schedule groups the same ones under « Conférence / Rencontre ».
var talkGenres = []string{"philosophie", "histoire", "discussion", "societe", "litterature", "neurosciences", "economie",
	"podcast live", "feminisme", "politique", "astrophysique", "cinema", "sante", "food", "divertissement"}

// footballWords tell a World Cup match (CDM) from Connaissance du Monde.
var footballWords = []string{"match", "finale", "demi", "quart", "foot", "football", "fifa"}

// Classify tells from what a chain publishes about one source whether it is an
// ordinary film.
func Classify(source Source) Class {
	normalized := liveshow.Normalize(source.Title)
	if normalized == "" {
		return Class{}
	}
	for _, rule := range rules {
		if rule.matches(normalized) {
			return rule.class
		}
	}
	words := strings.Fields(normalized)
	switch {
	case worldKnowledge(words):
		return filmLecture
	case virtualReality(words):
		return Class{CategoryActivity, KindGame}
	case masterclass(source.Title, words):
		return Class{CategoryTalk, KindEncounter}
	case instituteTalk(source, normalized):
		return Class{CategoryTalk, KindLecture}
	}
	return Class{}
}

func (r rule) matches(title string) bool {
	if slices.Contains(r.exact, title) {
		return true
	}
	for _, prefix := range r.prefixes {
		if title == prefix || strings.HasPrefix(title, prefix+" ") {
			return true
		}
	}
	for _, prefix := range r.leading {
		if strings.HasPrefix(title, prefix+" ") {
			return true
		}
	}
	padded := " " + title + " "
	for _, phrase := range r.contains {
		if strings.Contains(padded, " "+phrase+" ") {
			return true
		}
	}
	return false
}

// virtualReality matches VR experiences (VR 360 : STATIONS INTERACTIVES), not
// concert films sold as VR concerts.
func virtualReality(words []string) bool {
	return slices.Contains(words, "vr") && !slices.Contains(words, "concert")
}

// worldKnowledge matches Connaissance du Monde under its initials (CDM
// BOLIVIE, « 26/27 CDM : Le Levant », JAPON CDM 2026), not World Cup matches.
func worldKnowledge(words []string) bool {
	return len(words) > 1 && slices.Contains(words, "cdm") &&
		!slices.ContainsFunc(words, func(word string) bool { return slices.Contains(footballWords, word) })
}

// masterclass matches MASTERCLASS CALI BERTHET, not a film screened with one:
// « MasterClass : Dune : Troisième partie ».
func masterclass(title string, words []string) bool {
	return len(words) > 1 && words[0] == "masterclass" && !strings.Contains(title, ":")
}

// instituteTalk matches MK2 sources whose genres are all talk themes. The talk
// titles say nothing (« Peut-on vivre sa pensée ? »). A film shown by a film
// club can carry such a theme.
func instituteTalk(source Source, title string) bool {
	if source.Provider != "mk2" || strings.Contains(" "+title+" ", " cine club ") {
		return false
	}
	talk := false
	for _, genre := range source.Genres {
		switch genre = liveshow.Normalize(genre); {
		case slices.Contains(talkGenres, genre):
			talk = true
		case genre != "famille":
			return false
		}
	}
	return talk
}

// Source is what a chain publishes about a film or session.
type Source struct {
	Provider string
	Title    string
	Genres   []string
}

// ClassifyPage classifies a public movie page from its sources. A page with a
// confirmed TMDB movie is a film. Otherwise most of its sources must be the
// same class; ties go to the first category, then kind, in
// declaration order.
func ClassifyPage(tmdbID int64, sources []Source) Class {
	if tmdbID > 0 || len(sources) == 0 {
		return Class{}
	}
	counts := make(map[Class]int)
	nonFilm := 0
	for _, source := range sources {
		class := Classify(source)
		if class.IsFilm() {
			continue
		}
		counts[class]++
		nonFilm++
	}
	if nonFilm == 0 || nonFilm*2 < len(sources) {
		return Class{}
	}
	var best Class
	for _, candidate := range classes() {
		if counts[candidate] > counts[best] {
			best = candidate
		}
	}
	return best
}

// Token writes a class as category:kind (activity:game); a film has
// no token.
func (c Class) Token() string {
	if c.IsFilm() {
		return ""
	}
	return string(c.Category) + ":" + string(c.Kind)
}

// ParseToken reads a category:kind token of a valid class.
func ParseToken(token string) (Class, bool) {
	category, kind, found := strings.Cut(token, ":")
	class := Class{Category: Category(category), Kind: Kind(kind)}
	if !found || class.IsFilm() || !class.Valid() {
		return Class{}, false
	}
	return class, true
}

// Tokens lists every class token in declaration order.
func Tokens() []string {
	tokens := []string{}
	for _, class := range classes() {
		tokens = append(tokens, class.Token())
	}
	return tokens
}
