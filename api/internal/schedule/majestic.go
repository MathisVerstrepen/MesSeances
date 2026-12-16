package schedule

import (
	"net/url"
	"strings"
)

// MajesticWebsite fixes the seven source identities and their official roots.
func MajesticWebsite(id string) string {
	switch id {
	case "EMS0700":
		return "https://majestic-compiegne.fr/"
	case "EMS0654":
		return "https://majestic-douai.com/"
	case "EMS1333":
		return "https://dole.majestic-cinemas.com/"
	case "EMS1212":
		return "https://vesoul.majestic-cinemas.com/"
	case "EMS1299":
		return "https://cinelaon.fr/"
	case "EMS1211":
		return "https://remiremont.majestic-cinemas.com/"
	case "EMS0957":
		return "https://cinevendome.fr/"
	default:
		return ""
	}
}

func ValidMajesticIdentity(kind, value string) bool {
	switch kind {
	case "theater":
		return MajesticWebsite(value) != ""
	case "movie":
		return megaramaGlobalIdentity.MatchString(value) || validMegaramaIdentity(kind, value) && MajesticWebsite(value[:7]) != ""
	case "showing":
		return megaramaShowingIdentity.MatchString(value) && MajesticWebsite("EMS"+value[4:8]) != ""
	default:
		return false
	}
}

// ValidMajesticBookingURL accepts only exact source spellings. Event binding is
// checked during acquisition and by ValidateDataset, not inferred from host.
func ValidMajesticBookingURL(raw, theater, showing string) bool {
	root := MajesticWebsite(theater)
	if root == "" || len(raw) > maxURLLength {
		return false
	}
	if raw == root {
		return true
	}
	return ValidMajesticIdentity("showing", showing) && megaramaShowingMatchesTheater(showing, theater) &&
		(ticketingcineSessionURL(raw, theater, showing) || majesticSiteSessionURL(raw, theater, showing))
}

// majesticSiteSessionURL accepts the cinema's own website session widget,
// first observed on 2026-12-02 for Vesoul (published without the root slash).
func majesticSiteSessionURL(raw, theater, showing string) bool {
	root := MajesticWebsite(theater)
	if root == "" {
		return false
	}
	fragment := "#showsession?id=" + showing
	for _, site := range []string{root, majesticWidgetAlias(theater)} {
		if site != "" && (raw == site+fragment || raw == strings.TrimSuffix(site, "/")+fragment) {
			return true
		}
	}
	return false
}

// majesticWidgetAlias is another host a cinema publishes its session widget
// on. Compiègne's root has redirected to www since 2026-12-16, when every
// session moved to that host.
func majesticWidgetAlias(theater string) string {
	if theater == "EMS0700" {
		return "https://www.majestic-compiegne.fr/"
	}
	return ""
}

func MajesticBookingMatchesMovie(raw, theater, showing, movie string) bool {
	if !ValidMajesticBookingURL(raw, theater, showing) || !ValidMajesticIdentity("movie", movie) {
		return false
	}
	if !megaramaGlobalIdentity.MatchString(movie) && !strings.HasPrefix(movie, theater+"-") {
		return false
	}
	// The website root and its session widget serve global films and local events alike.
	if raw == MajesticWebsite(theater) || majesticSiteSessionURL(raw, theater, showing) {
		return true
	}
	return TicketingcineBookingMatchesMovie(raw, theater, movie)
}

func ValidMajesticPosterURL(raw string) bool {
	if !ValidMegaramaPosterURL(raw) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.String() == raw
}
