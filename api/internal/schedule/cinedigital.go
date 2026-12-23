package schedule

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

// Ciné Digital (Cine Office) cinemas sell on "<cinema>.cine.boutique", backed
// by a "<host>.cineoffice.fr" API that several cinemas of one operator can share,
// and are configured as sync sources. Film and session ids are local to each API
// host, so identities are scoped by the cinema name of the ticketing site.

var (
	cinedigitalTheater = regexp.MustCompile(`^[a-z][a-z0-9]{2,62}$`)
	cinedigitalScoped  = regexp.MustCompile(`^([a-z][a-z0-9]{2,62})-([1-9][0-9]{0,18})$`)
	cinedigitalPoster  = regexp.MustCompile(`^https://(?:cinemedia\.cine\.digital/medias/[0-9]+|[a-z][a-z0-9]{2,62}\.cineoffice\.fr/img)/[a-f0-9]{2}/[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.(?:jpeg|jpg|png|webp)$`)
)

var errCinedigitalBinding = errors.New("invalid Ciné Digital cinema binding")

// ValidCinedigitalIdentity validates Ciné Digital theater, movie and showing
// identities.
func ValidCinedigitalIdentity(kind, value string) bool {
	switch kind {
	case "theater":
		return cinedigitalTheater.MatchString(value)
	case "movie", "showing":
		return cinedigitalScoped.MatchString(value)
	default:
		return false
	}
}

// CinedigitalWebsite is the ticketing site of a cinema.
func CinedigitalWebsite(theater string) string { return "https://" + theater + ".cine.boutique/" }

// CinedigitalBookingURL is the booking page of a session, from the ids local to
// the cinema.
func CinedigitalBookingURL(theater, movie, showing string) string {
	return CinedigitalWebsite(theater) + "media/" + movie + "?showId=" + showing
}

// ValidCinedigitalPosterURL accepts the shared Ciné Digital library and the
// posters a cinema uploads itself.
func ValidCinedigitalPosterURL(raw string) bool { return cinedigitalPoster.MatchString(raw) }

func cinedigitalBooking(raw, showingID, theaterID string) bool {
	id, ok := strings.CutPrefix(showingID, theaterID+"-")
	if !ok || raw == "" {
		return ok
	}
	movie, ok := strings.CutPrefix(raw, CinedigitalWebsite(theaterID)+"media/")
	movie, okShowing := strings.CutSuffix(movie, "?showId="+id)
	return ok && okShowing && ValidCinedigitalIdentity("movie", theaterID+"-"+movie)
}

func cinedigitalShowingRule(s ShowtimeRecord, t TheaterRecord, _ bool) (bool, error) {
	movie, ok := strings.CutPrefix(s.Movie.ProviderID, t.ProviderID+"-")
	showing, okShowing := strings.CutPrefix(s.ProviderShowingID, t.ProviderID+"-")
	if !ok || !okShowing || s.BookingURL != "" && s.BookingURL != CinedigitalBookingURL(t.ProviderID, movie, showing) {
		return false, errCinedigitalBinding
	}
	return !s.EndTime.Before(s.StartTime.Add(time.Duration(s.FirstPartDurationMinutes) * time.Minute)), nil
}

// cinedigitalVersionRule: silent films carry VERSION_MUET without language.
func cinedigitalVersionRule(s ShowtimeRecord) (bool, bool, error) {
	silent := s.Language == "" && s.ProviderVersion == "VERSION_MUET"
	if s.Language == "" && !silent {
		return false, false, errors.New("invalid Ciné Digital version")
	}
	return silent, false, nil
}
