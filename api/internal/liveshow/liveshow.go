// Package liveshow recognizes cinema broadcasts of stage performances (opera,
// ballet, theatre, concerts sold as live viewings) and the event they belong
// to: the institution performing and the work performed.
package liveshow

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Institution identifies the house whose performance is broadcast.
type Institution string

const (
	InstitutionUnknown Institution = ""
	ComedieFrancaise   Institution = "comedie-francaise"
	OperaDeParis       Institution = "opera-de-paris"
	RoyalBalletOpera   Institution = "royal-ballet-opera"
	MetropolitanOpera  Institution = "metropolitan-opera"
	Bolshoi            Institution = "bolshoi"
	Glyndebourne       Institution = "glyndebourne"
	NationalTheatre    Institution = "national-theatre"
)

// Kind is the performing art of a live show.
type Kind string

const (
	KindUnknown Kind = ""
	KindOpera   Kind = "opera"
	KindBallet  Kind = "ballet"
	KindTheatre Kind = "theatre"
)

// Show is what a source title and its provider genres say about a live show.
type Show struct {
	Institution Institution
	// Work is the normalized title of the performed work: le cid, cosi fan
	// tutte. It is empty when the title names no work apart from its labels.
	Work string
	Kind Kind
}

// label is an institution or broadcast label, as normalized words.
type label struct {
	words       string
	institution Institution
	kind        Kind
}

// labels are ordered longest first where one contains another. Distributors
// and broadcast series mark a live show without naming its institution.
var labels = []label{
	{"la comedie francaise au cinema", ComedieFrancaise, KindTheatre},
	{"comedie francaise", ComedieFrancaise, KindTheatre},
	{"opera de paris fra cinema", OperaDeParis, KindUnknown},
	{"opera national de paris", OperaDeParis, KindUnknown},
	{"opera de paris", OperaDeParis, KindUnknown},
	{"opera bastille", OperaDeParis, KindUnknown},
	{"palais garnier", OperaDeParis, KindUnknown},
	{"royal ballet and opera", RoyalBalletOpera, KindUnknown},
	{"royal ballet et opera", RoyalBalletOpera, KindUnknown},
	{"royal opera house", RoyalBalletOpera, KindUnknown},
	{"the royal opera", RoyalBalletOpera, KindOpera},
	{"royal opera", RoyalBalletOpera, KindOpera},
	{"the royal ballet", RoyalBalletOpera, KindBallet},
	{"royal ballet", RoyalBalletOpera, KindBallet},
	{"the metropolitan opera", MetropolitanOpera, KindOpera},
	{"metropolitan opera", MetropolitanOpera, KindOpera},
	{"met opera", MetropolitanOpera, KindOpera},
	{"ballet du bolchoi", Bolshoi, KindBallet},
	{"bolchoi", Bolshoi, KindBallet},
	{"bolshoi", Bolshoi, KindBallet},
	{"glyndebourne", Glyndebourne, KindOpera},
	{"national theatre live", NationalTheatre, KindTheatre},
	{"nt live", NationalTheatre, KindTheatre},
	{"ugc viva l opera fra cinema", InstitutionUnknown, KindUnknown},
	{"ugc viva l opera", InstitutionUnknown, KindUnknown},
	{"viva l opera", InstitutionUnknown, KindUnknown},
	{"fra cinema", InstitutionUnknown, KindUnknown},
	{"pathe live", InstitutionUnknown, KindUnknown},
	{"cote diffusion", InstitutionUnknown, KindUnknown},
	{"live viewing", InstitutionUnknown, KindUnknown},
}

// leadingLabels open a title: RBO 2027 TOSCA, ROH CASSE NOISETTE 2025.
var leadingLabels = map[string]Institution{"rbo": RoyalBalletOpera, "roh": RoyalBalletOpera}

// liveGenres are provider genres only given to stage performances. Concert
// and Show also label concert films and musicals, which TMDB knows well.
var liveGenres = map[string]bool{"opera": true, "ballet": true, "theatre": true, "spectacle": true}

// genreKinds rank the kinds genres give: chains label ballets Opéra too.
var genreKinds = []struct {
	genre string
	kind  Kind
}{{"ballet", KindBallet}, {"danse", KindBallet}, {"theatre", KindTheatre}, {"opera", KindOpera}}

var (
	// metAnnotation is the Metropolitan Opera label of Pathé: Silent Night (MET).
	metAnnotation = regexp.MustCompile(`(?i)\(\s*met\s*\)`)
	// rediffusion is Kinepolis' rerun suffix, truncated with the title:
	// Le Cid - Rediffusion, Les femmes Savantes-Re.
	rediffusion = regexp.MustCompile(`(?i)\s*-\s*re(d(i(f(f(u(s(i(on?)?)?)?)?)?)?)?)?\s*$`)
	// filler words never name a work on their own: De la Comédie-Française is
	// a documentary about the troupe, not a performance.
	filler = map[string]bool{"a": true, "au": true, "aux": true, "d": true, "de": true, "des": true, "du": true, "en": true, "l": true, "la": true, "le": true, "les": true, "the": true, "et": true, "and": true, "saison": true, "live": true, "cinema": true}
)

// Detect reports whether a source movie is the broadcast of a stage
// performance, from its raw title and provider genres.
func Detect(provider, title string, genres []string) bool {
	_, live := parse(provider, title, genres)
	return live
}

// Parse returns the live show a source movie broadcasts. ok is false for
// anything else.
func Parse(provider, title string, genres []string) (show Show, ok bool) {
	return parse(provider, title, genres)
}

func parse(provider, title string, genres []string) (Show, bool) {
	show := Show{}
	live := false
	normalized := make(map[string]bool, len(genres))
	for _, genre := range genres {
		genre = Normalize(genre)
		normalized[genre] = true
		live = live || liveGenres[genre]
	}
	for _, item := range genreKinds {
		if normalized[item.genre] {
			show.Kind = item.kind
			break
		}
	}
	raw := strings.TrimSpace(title)
	if provider == "kinepolis" {
		raw = rediffusion.ReplaceAllString(raw, "")
	}
	if metAnnotation.MatchString(raw) {
		live = true
		show.Institution, show.Kind = MetropolitanOpera, KindOpera
		raw = metAnnotation.ReplaceAllString(raw, " ")
	}
	tokens := strings.Fields(Normalize(raw))
	work := tokens
	switch {
	case len(tokens) > 1 && leadingLabels[tokens[0]] != InstitutionUnknown:
		live = true
		show.Institution = leadingLabels[tokens[0]]
		work = skipYears(tokens[1:])
	case provider == "kinepolis" && kinepolisSeason(tokens) > 0:
		// Saison 26/27 : Macbeth, Saison 2027 : Don Giovanni.
		live = true
		work = tokens[kinepolisSeason(tokens):]
	default:
		if index, length, found := findLabel(tokens); found != nil {
			live = true
			if found.institution != InstitutionUnknown && show.Institution == InstitutionUnknown {
				show.Institution = found.institution
			}
			if found.kind != KindUnknown && show.Kind != KindBallet {
				show.Kind = found.kind
			}
			if index == 0 {
				// Comédie Française 2027 : Le Cid, Opéra de Paris : Giselle.
				work = skipYears(tokens[length:])
			} else {
				work = tokens[:index]
			}
		}
	}
	if !live {
		return Show{}, false
	}
	if show.Institution == ComedieFrancaise && show.Kind == KindUnknown {
		show.Kind = KindTheatre
	}
	show.Work = workTitle(work)
	return show, true
}

// findLabel returns the first label in a title, the longest at a position.
func findLabel(tokens []string) (int, int, *label) {
	for index := range tokens {
		for labelIndex := range labels {
			words := strings.Fields(labels[labelIndex].words)
			if index+len(words) <= len(tokens) && strings.Join(tokens[index:index+len(words)], " ") == labels[labelIndex].words {
				return index, len(words), &labels[labelIndex]
			}
		}
	}
	return 0, 0, nil
}

func kinepolisSeason(tokens []string) int {
	if len(tokens) > 2 && tokens[0] == "saison" && fourDigits(tokens[1]) {
		return 2
	}
	if len(tokens) > 3 && tokens[0] == "saison" && twoDigits(tokens[1]) && twoDigits(tokens[2]) {
		return 3
	}
	return 0
}

// skipYears drops the year or season that follows a leading label.
func skipYears(tokens []string) []string {
	for len(tokens) > 1 && (fourDigits(tokens[0]) || twoDigits(tokens[0])) {
		tokens = tokens[1:]
	}
	return tokens
}

// workTitle drops a trailing year from a work's words: Notre-Dame de Paris
// Opéra Bastille 2025. Filler words alone name no work.
func workTitle(tokens []string) string {
	for len(tokens) > 1 && fourDigits(tokens[len(tokens)-1]) {
		tokens = tokens[:len(tokens)-1]
	}
	for _, token := range tokens {
		if !filler[token] {
			return strings.Join(tokens, " ")
		}
	}
	return ""
}

// Normalize compares titles regardless of case, accents, ligatures and
// punctuation; & reads et.
func Normalize(title string) string {
	// Cineville decodes its no-break spaces as Â: La fille du Far-WestÂ (Metropolitan Opera).
	title = strings.ReplaceAll(title, "Â\u00a0", " ")
	title = strings.NewReplacer("œ", "oe", "Œ", "OE", "æ", "ae", "Æ", "AE", "&", " et ").Replace(title)
	var builder strings.Builder
	space := true
	for _, r := range norm.NFKD.String(strings.ToLower(title)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			space = false
		case !space:
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

func twoDigits(value string) bool {
	return len(value) == 2 && value[0] >= '0' && value[0] <= '9' && value[1] >= '0' && value[1] <= '9'
}

func fourDigits(value string) bool {
	return len(value) == 4 && twoDigits(value[:2]) && twoDigits(value[2:])
}
