package schedule

import (
	"errors"
	"regexp"
	"strings"
)

// Cinema sites are the programmes a cinema publishes on its own website,
// outside any shared platform. Each cinema is a sync source whose key selects
// its reader. Film and session ids are local to each site, so identities are
// scoped by that key.

// Keys of the cinemas with a reader.
const (
	CinemaSiteCosmograph = "cosmograph"
	CinemaSiteLePalace   = "lepalace-martigues"
)

const maxCinemaSiteFilm = 80

var (
	cinemaSiteTheater = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	cinemaSiteFilm    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	cinemaSiteShowing = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*-[1-9][0-9]{0,18}$`)
)

var errCinemaSiteBinding = errors.New("invalid cinema site binding")

// ValidCinemaSiteFilm accepts the slug of a film on a cinema site.
func ValidCinemaSiteFilm(slug string) bool {
	return len(slug) <= maxCinemaSiteFilm && cinemaSiteFilm.MatchString(slug)
}

// ValidCinemaSiteIdentity validates cinema site theater, movie and showing
// identities.
func ValidCinemaSiteIdentity(kind, value string) bool {
	switch kind {
	case "theater":
		return len(value) <= 32 && cinemaSiteTheater.MatchString(value)
	case "movie":
		return len(value) <= 32+1+maxCinemaSiteFilm && strings.Contains(value, "-") && cinemaSiteTheater.MatchString(value)
	case "showing":
		return cinemaSiteShowing.MatchString(value)
	default:
		return false
	}
}

// CinemaSiteBookingURL is the booking page of a session, from its id local to
// the site. It is empty for the American Cosmograph, which has no page per
// session.
func CinemaSiteBookingURL(theater, showing string) string {
	if theater == CinemaSiteLePalace {
		return "https://www.cinema-lepalace.com/reservation/" + showing
	}
	return ""
}

func validCinemaSiteBooking(raw, showingID, theaterID string) bool {
	id, ok := strings.CutPrefix(showingID, theaterID+"-")
	return ok && raw == CinemaSiteBookingURL(theaterID, id)
}

func cinemaSiteShowingRule(s ShowtimeRecord, t TheaterRecord, _ bool) (bool, error) {
	if !strings.HasPrefix(s.Movie.ProviderID, t.ProviderID+"-") || !strings.HasPrefix(s.ProviderShowingID, t.ProviderID+"-") {
		return false, errCinemaSiteBinding
	}
	return endNotBeforeStart(s), nil
}
