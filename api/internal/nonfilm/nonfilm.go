// Package nonfilm recognizes cinema sessions that are not screenings: room
// rentals, closures and box-office entries that the public programme hides,
// and activities (games, workshops, visits…) shown apart from films.
//
// Chains publish these sessions as if they were films. A title is classified
// only when the whole title names the session (LOCATION, SALLE BLOQUEE 1H,
// Kinepolis Play): a film screened with an extra (« Visite d'équipe : Karma »,
// « Dirty Dancing (Version Karaoké) ») stays a film.
package nonfilm

import (
	"slices"
	"strings"

	"messeances/api/internal/liveshow"
)

// Category tells how a non-film session is published.
type Category string

const (
	// CategoryNone is a film or any other screening.
	CategoryNone Category = ""
	// CategoryHidden sessions are not open to the public: they never appear.
	CategoryHidden Category = "hidden"
	// CategoryActivity sessions are public but are not screenings.
	CategoryActivity Category = "activity"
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
)

// Class is the classification of a session.
type Class struct {
	Category Category
	Kind     Kind
}

// IsFilm reports whether the session is a screening.
func (c Class) IsFilm() bool { return c.Category == CategoryNone }

// Valid reports whether the kind belongs to the category.
func (c Class) Valid() bool {
	switch c.Category {
	case CategoryNone:
		return c.Kind == KindNone
	case CategoryHidden:
		return c.Kind == KindRental || c.Kind == KindClosure || c.Kind == KindTechnical
	case CategoryActivity:
		return slices.Contains(ActivityKinds(), c.Kind)
	}
	return false
}

// ActivityKinds lists the activity kinds in display order.
func ActivityKinds() []Kind {
	return []Kind{KindGame, KindWorkshop, KindAnimation, KindExhibition, KindVisit, KindMeeting}
}

// rule matches a normalized title: exactly one of the titles, or starting
// with one of the prefixes followed by a word boundary.
type rule struct {
	class    Class
	exact    []string
	prefixes []string
	// contains matches a phrase anywhere in the title.
	contains []string
}

var (
	hiddenRental    = Class{CategoryHidden, KindRental}
	hiddenClosure   = Class{CategoryHidden, KindClosure}
	hiddenTechnical = Class{CategoryHidden, KindTechnical}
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
}

// Classify tells from a source's title whether a session is a screening.
func Classify(title string) Class {
	normalized := liveshow.Normalize(title)
	if normalized == "" {
		return Class{}
	}
	for _, rule := range rules {
		if rule.matches(normalized) {
			return rule.class
		}
	}
	if virtualReality(normalized) {
		return Class{CategoryActivity, KindGame}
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
func virtualReality(title string) bool {
	words := strings.Fields(title)
	return slices.Contains(words, "vr") && !slices.Contains(words, "concert")
}

// Source is what a public movie page knows of one of its sources.
type Source struct {
	Title string
}

// ClassifyPage classifies a public movie page from its sources. A page with a
// confirmed TMDB movie is a film. Otherwise most of its sources must be the
// same kind of non-film session; ties go to the first category, then kind, in
// declaration order.
func ClassifyPage(tmdbID int64, sources []Source) Class {
	if tmdbID > 0 || len(sources) == 0 {
		return Class{}
	}
	counts := make(map[Class]int)
	nonFilm := 0
	for _, source := range sources {
		class := Classify(source.Title)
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
	for _, candidate := range orderedClasses() {
		if counts[candidate] > counts[best] {
			best = candidate
		}
	}
	return best
}

func orderedClasses() []Class {
	classes := []Class{hiddenRental, hiddenClosure, hiddenTechnical}
	for _, kind := range ActivityKinds() {
		classes = append(classes, Class{CategoryActivity, kind})
	}
	return classes
}

// Token writes a non-film class as category:kind (activity:game); a film has
// no token.
func (c Class) Token() string {
	if c.IsFilm() {
		return ""
	}
	return string(c.Category) + ":" + string(c.Kind)
}

// ParseToken reads a category:kind token of a valid non-film class.
func ParseToken(token string) (Class, bool) {
	category, kind, found := strings.Cut(token, ":")
	class := Class{Category: Category(category), Kind: Kind(kind)}
	if !found || class.IsFilm() || !class.Valid() {
		return Class{}, false
	}
	return class, true
}

// Tokens lists every non-film class token in declaration order.
func Tokens() []string {
	tokens := []string{}
	for _, class := range orderedClasses() {
		tokens = append(tokens, class.Token())
	}
	return tokens
}
