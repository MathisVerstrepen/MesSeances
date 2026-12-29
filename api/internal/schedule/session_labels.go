package schedule

import (
	"regexp"
	"slices"
	"strings"

	"messeances/api/internal/liveshow"
)

// SessionLabel tells what a cinema adds to one session of a film, the house
// selection it shows the film in, or that the room is a premium one.
type SessionLabel string

const (
	LabelFilmTeam    SessionLabel = "film_team"
	LabelDebate      SessionLabel = "debate"
	LabelCineClub    SessionLabel = "cine_club"
	LabelRelaxed     SessionLabel = "relaxed"
	LabelCineConcert SessionLabel = "cine_concert"

	// LabelPremiumRoom describes the room, not the session: wider reclining
	// seats, sold above the ordinary price. The special session filter ignores
	// it.
	LabelPremiumRoom SessionLabel = "premium_room"
)

// specialLabels are the labels that make a session special.
var specialLabels = []SessionLabel{LabelFilmTeam, LabelDebate, LabelCineClub, LabelRelaxed, LabelCineConcert}

// sessionLabels lists every label in the order sessions carry them.
var sessionLabels = slices.Concat(specialLabels, houseSelections, []SessionLabel{LabelPremiumRoom})

// validSessionLabels accepts known labels, each once, in canonical order.
func validSessionLabels(labels []SessionLabel) bool {
	previous := -1
	for _, label := range labels {
		position := slices.Index(sessionLabels, label)
		if position <= previous {
			return false
		}
		previous = position
	}
	return true
}

// NewSessionLabels orders and deduplicates labels; nil when there are none. A
// film team visit already implies a discussion, so it replaces the debate.
func NewSessionLabels(labels ...SessionLabel) []SessionLabel {
	var result []SessionLabel
	for _, label := range sessionLabels {
		if slices.Contains(labels, label) && (label != LabelDebate || !slices.Contains(labels, LabelFilmTeam)) {
			result = append(result, label)
		}
	}
	return result
}

// The patterns read text normalized by liveshow.Normalize: lowercase words
// without accents, separated by single spaces.
var (
	// AVEC EQUIPE, VENUE D'EQUIPE, Visite d'équipe, PRESENCE DE L'EQUIPE, AVPEquipe
	// and the misspelt « avant premiere equpe » of a Cinéville cinema.
	teamVisit = regexp.MustCompile(`\b(?:avec|venue|visite|presence|rencontre|avp|avant premiere)(?: avec| de)?(?: l| d| une partie de l)? ?equi?pe\b`)
	filmTeam  = regexp.MustCompile(`\bequipe (?:du |de )?(?:film|tournage)\b`)
	// Reprise coup de coeur avec l'équipe du cinéma: another team.
	otherTeam  = regexp.MustCompile(`^ (?:d|de|des|du|municipale|pedagogique|educative|soignante|medicale)\b`)
	directors  = `(?:co )?(?:realisat(?:eur|rice)s?|cineastes?)\b`
	article    = `(?: avec)?(?: du| de la| des| de| le| la| les| l| un| une| d un| d une| son| sa| ses)?(?: \w+)? `
	teamMember = []*regexp.Regexp{
		regexp.MustCompile(`\b(?:presence|venue)(?: exceptionnelle)?` + article + `(?:` + directors + `|(?:acteurs?|actrices?|comediens?|comediennes?|scenaristes?)\b)`),
		regexp.MustCompile(`\b(?:rencontre|echange|debat|discussion)` + article + directors),
		regexp.MustCompile(`\bavec (?:le|la|les|son|sa|ses) ` + directors),
		regexp.MustCompile(`\bpresent\w+\b.{0,30}\bpar (?:le|la|les|son|sa|ses) ` + directors),
	}
	// Les acteurs locaux, du territoire: not the cast.
	localActors = regexp.MustCompile(`\bacteurs? (?:loca(?:l|ux)|associatifs?|economiques?|institutionnels?|du (?:territoire|secteur|monde)|de (?:la|l|terrain))\b`)

	debateAnywhere = []*regexp.Regexp{
		regexp.MustCompile(`\bcine ?(?:debat|rencontre|echange|discussion)s?\b`),
		regexp.MustCompile(`\b(?:un|avec|film|seance|soiree|projection) debats?\b`),
		regexp.MustCompile(`\bsuivie?s? (?:d un|d une|par un|par une|de)(?: \w+)? (?:debat|echange|discussion|rencontre|conversation)s?\b`),
		regexp.MustCompile(`\b(?:echange|discussion|rencontre)s? (?:avec|autour)\b`),
	}
	debateHeadline = regexp.MustCompile(`\bdebats?\b|^(?:soiree |seance )?(?:rencontre|echange|discussion)$`)
	// Rencontre avec le Père Noël.
	mascot = regexp.MustCompile(`\b(?:pere noel|mascottes?)\b`)

	cineClub    = regexp.MustCompile(`\bcine ?clubs?\b`)
	relaxed     = regexp.MustCompile(`\b(?:cine ?relax|cine ?serein|seances? relax|cine ma difference|tous ensemble au cinem\w*)\b`)
	cineConcert = regexp.MustCompile(`\bcine ?concerts?\b`)
)

// SessionLabelsFromText reads what a cinema writes next to one session: a
// short headline, « AVEC EQUIPE » or « CINE-DEBAT », and an optional free
// comment. Film titles must not be passed. Wording that is not recognized
// gives no label, and house selections are read by HouseSelection.
func SessionLabelsFromText(headline, comment string) []SessionLabel {
	if headline == "" && comment == "" {
		return nil
	}
	var labels []SessionLabel
	for index, text := range []string{headline, comment} {
		text = strings.TrimSpace(liveshow.Normalize(text))
		if text == "" {
			continue
		}
		if announcesFilmTeam(text) {
			labels = append(labels, LabelFilmTeam)
		}
		if !mascot.MatchString(text) && (matchesAny(debateAnywhere, text) || index == 0 && debateHeadline.MatchString(text)) {
			labels = append(labels, LabelDebate)
		}
		if cineClub.MatchString(text) {
			labels = append(labels, LabelCineClub)
		}
		if relaxed.MatchString(text) {
			labels = append(labels, LabelRelaxed)
		}
		if cineConcert.MatchString(text) {
			labels = append(labels, LabelCineConcert)
		}
	}
	return NewSessionLabels(labels...)
}

func announcesFilmTeam(text string) bool {
	if filmTeam.MatchString(text) {
		return true
	}
	for _, match := range teamVisit.FindAllStringIndex(text, -1) {
		if !otherTeam.MatchString(text[match[1]:]) {
			return true
		}
	}
	return matchesAny(teamMember, localActors.ReplaceAllString(text, ""))
}

func matchesAny(patterns []*regexp.Regexp, text string) bool {
	return slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return pattern.MatchString(text) })
}
