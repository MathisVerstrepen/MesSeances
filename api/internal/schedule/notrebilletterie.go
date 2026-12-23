package schedule

import (
	"errors"
	"regexp"
	"strings"
)

// Notre-Billetterie (Forum Sirius) venues sell on
// "<cinema>.notre-billetterie.fr" and are configured as sync sources. Film and
// session ids are local to each venue, so identities are scoped by its host
// name.

const maxNotreBilletterieHost = 63

var (
	notreBilletterieTheater  = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	notreBilletterieLocalID  = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	notreBilletterieCalendar = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	notreBilletterieBooking  = regexp.MustCompile(`^\?kld=([A-Za-z0-9_-]{1,32})&spec=([1-9][0-9]{0,18})&seance=([1-9][0-9]{0,18})$`)
)

var errNotreBilletterieBinding = errors.New("invalid Notre-Billetterie cinema binding")

// ValidNotreBilletterieIdentity validates Notre-Billetterie theater, movie and
// showing identities.
func ValidNotreBilletterieIdentity(kind, value string) bool {
	switch kind {
	case "theater":
		return len(value) <= maxNotreBilletterieHost && notreBilletterieTheater.MatchString(value)
	case "movie", "showing":
		separator := strings.LastIndexByte(value, '-')
		return separator > 0 && ValidNotreBilletterieIdentity("theater", value[:separator]) && notreBilletterieLocalID.MatchString(value[separator+1:])
	default:
		return false
	}
}

// ValidNotreBilletterieCalendar accepts the code of a venue's sales calendar.
func ValidNotreBilletterieCalendar(code string) bool {
	return notreBilletterieCalendar.MatchString(code)
}

// NotreBilletterieWebsite is the ticketing site of a venue.
func NotreBilletterieWebsite(theater string) string {
	return "https://" + theater + ".notre-billetterie.fr/"
}

// NotreBilletterieBookingURL is the booking page of a session, from the ids
// local to the venue. A session is only found in its own calendar.
func NotreBilletterieBookingURL(theater, calendar, movie, showing string) string {
	return NotreBilletterieWebsite(theater) + "billets?kld=" + calendar + "&spec=" + movie + "&seance=" + showing
}

// notreBilletterieBookingIDs reads the local film and session ids of a booking
// page of the venue.
func notreBilletterieBookingIDs(raw, theater string) (movie, showing string, ok bool) {
	query, ok := strings.CutPrefix(raw, NotreBilletterieWebsite(theater)+"billets")
	m := notreBilletterieBooking.FindStringSubmatch(query)
	if !ok || m == nil {
		return "", "", false
	}
	return m[2], m[3], true
}

func validNotreBilletterieBooking(raw, showingID, theaterID string) bool {
	id, ok := strings.CutPrefix(showingID, theaterID+"-")
	if !ok || raw == "" {
		return ok
	}
	_, showing, ok := notreBilletterieBookingIDs(raw, theaterID)
	return ok && showing == id
}

// noPoster refuses every image: the ticketing sites only publish stills.
func noPoster(string) bool { return false }

func notreBilletterieShowingRule(s ShowtimeRecord, t TheaterRecord, _ bool) (bool, error) {
	movie, okMovie := strings.CutPrefix(s.Movie.ProviderID, t.ProviderID+"-")
	if !okMovie || !strings.HasPrefix(s.ProviderShowingID, t.ProviderID+"-") {
		return false, errNotreBilletterieBinding
	}
	if s.BookingURL != "" {
		if booked, _, ok := notreBilletterieBookingIDs(s.BookingURL, t.ProviderID); !ok || booked != movie {
			return false, errNotreBilletterieBinding
		}
	}
	return endNotBeforeStart(s), nil
}

// notreBilletterieVersionRule: the ticketing sites do not tell the version, so
// a session carries both its language and provider version, or neither.
func notreBilletterieVersionRule(s ShowtimeRecord) (bool, bool, error) {
	if (s.Language == "") != (s.ProviderVersion == "") {
		return false, false, errors.New("invalid Notre-Billetterie version")
	}
	return false, s.Language == "", nil
}
