package schedule

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// ArinaSoft cinemas run the same ticketing site on "<name>.webticket.fr" or on
// a domain of their own, and are configured as sync sources: a short key and the
// site URL. Film and session ids are local to each site, so identities are
// scoped by that key, in the same form as Notre-Billetterie's.

var arinasoftBooking = regexp.MustCompile(`^film_detail\.php\?id_film=([1-9][0-9]{0,18})#acheter$`)

var errArinasoftBinding = errors.New("invalid ArinaSoft cinema binding")

// ValidArinasoftIdentity validates ArinaSoft theater, movie and showing
// identities.
func ValidArinasoftIdentity(kind, value string) bool {
	return ValidNotreBilletterieIdentity(kind, value)
}

// ValidArinasoftWebsite accepts the root of a public HTTPS site.
func ValidArinasoftWebsite(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && ValidPublicHTTPSURL(raw) && u.Path == "/" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
}

// ArinasoftBookingURL is the page of a film where its sessions are sold; the
// site has no address per session.
func ArinasoftBookingURL(website, movie string) string {
	return website + "film_detail.php?id_film=" + movie + "#acheter"
}

// arinasoftBookingMovie reads the local film id of a booking page.
func arinasoftBookingMovie(raw string) (string, bool) {
	i := strings.LastIndexByte(raw, '/') + 1
	m := arinasoftBooking.FindStringSubmatch(raw[i:])
	if m == nil || !ValidArinasoftWebsite(raw[:i]) {
		return "", false
	}
	return m[1], true
}

func validArinasoftBooking(raw, showingID, theaterID string) bool {
	_, ok := arinasoftBookingMovie(raw)
	return ok && strings.HasPrefix(showingID, theaterID+"-")
}

// ValidArinasoftPosterURL accepts the AlloCiné posters the sites show. Those a
// cinema uploads itself are not used.
func ValidArinasoftPosterURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && ValidPublicHTTPSURL(raw) && u.RawQuery == "" && u.Fragment == "" && strings.HasSuffix(u.Host, ".acsta.net")
}

func arinasoftShowingRule(s ShowtimeRecord, t TheaterRecord, _ bool) (bool, error) {
	movie, ok := strings.CutPrefix(s.Movie.ProviderID, t.ProviderID+"-")
	booked, okBooking := arinasoftBookingMovie(s.BookingURL)
	if !ok || !okBooking || booked != movie || !strings.HasPrefix(s.ProviderShowingID, t.ProviderID+"-") {
		return false, errArinasoftBinding
	}
	return endNotBeforeStart(s), nil
}
