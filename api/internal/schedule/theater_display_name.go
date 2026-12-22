package schedule

import (
	"regexp"
	"strings"
)

// brandOnlyTheaterName mirrors web/app/utils/theaterDisplayName.ts: several
// cinemas are named only by their chain, such as eight "Megarama".
var brandOnlyTheaterName = regexp.MustCompile(`(?i)^(UGC|CGR|Megarama|IMAX|Kinepolis|Pathé|Pathe|Cinéville|Cineville|MK2|Cinewest|Grand [EÉ]cran|No[eé]\x{0301}?\s+Cin[eé]\x{0301}?mas|V[eé]\x{0301}?o(?:\s+Cin[eé]\x{0301}?mas)?|Utopia|Cin[eé]\x{0301}?paradis)$`)

// TheaterDisplayName adds the city to a chain-only cinema name, as the site
// shows it, so texts such as notifications name one cinema unambiguously.
func TheaterDisplayName(name, city string) string {
	trimmedName, trimmedCity := strings.TrimSpace(name), strings.TrimSpace(city)
	if trimmedCity != "" && brandOnlyTheaterName.MatchString(trimmedName) {
		return trimmedName + " " + trimmedCity
	}
	return name
}
