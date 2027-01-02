// Package dataquality looks for published programmes that are probably wrong
// although every synchronization succeeded: a cinema that empties, two films in
// one room, sessions in the middle of the night.
//
// To add a check, append a Check to checks, and what it reads to Cinema and
// loadCinemas when it is not there yet. The store, the admin page, the summary
// and the notification take it from that list.
package dataquality

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"messeances/api/internal/schedule"
)

type Severity string

const (
	SeverityImportant Severity = "important"
	SeverityToCheck   Severity = "to_check"
	SeverityInfo      Severity = "info"
)

// Check is one rule, applied to one cinema at a time.
type Check struct {
	Key      string
	Title    string
	Severity Severity
	// Topic groups the checks that describe the same problem at different
	// degrees: a cinema only has the first that applies, and one dismissal
	// covers them all.
	Topic string
	// Notify sends new alerts to the configured webhook.
	Notify bool
	// Find returns the problem of a cinema at now, nil when it has none.
	Find func(cinema Cinema, now time.Time) *Finding
}

// Finding is what a check says of a cinema.
type Finding struct {
	// Message is a French sentence with the numbers, without a final stop.
	Message string
	// Weight sorts the alerts of a check: the showtimes concerned.
	Weight int
	// Undetermined findings neither open nor close an alert: the programme read
	// last may simply be incomplete.
	Undetermined bool
}

const topicProgramme = "programme"

const (
	emptyingShare         = 0.3
	emptyingMinShowtimes  = 40
	vanishedMinShowtimes  = 20
	fewShowtimes          = 2
	unbookableMin         = 20
	usualWeeks            = 4
	minimumUsualRemaining = 3
)

// checks is in order of seriousness, which is also the order of the page.
var checks = []Check{
	{Key: "emptying", Title: "Cinéma qui se vide", Severity: SeverityImportant, Topic: topicProgramme, Notify: true, Find: findEmptying},
	{Key: "few_showtimes", Title: "Presque aucune séance", Severity: SeverityToCheck, Topic: topicProgramme, Notify: true, Find: findFewShowtimes},
	{Key: "double_booked_room", Title: "Deux films dans la même salle à la même heure", Severity: SeverityToCheck, Topic: "double_booked_room", Notify: true, Find: findDoubleBookedRoom},
	{Key: "night_showtimes", Title: "Séance entre 1 h 30 et 8 h", Severity: SeverityToCheck, Topic: "night_showtimes", Notify: true, Find: findNightShowtimes},
	{Key: "no_booking_link", Title: "Aucun lien de réservation", Severity: SeverityInfo, Topic: "no_booking_link", Find: findNoBookingLink},
}

// Checks returns every check, the most serious first.
func Checks() []Check { return append([]Check(nil), checks...) }

// Cinema is what the published programme says of one cinema. Counts start at
// the time of the evaluation.
type Cinema struct {
	ID, Provider, Name, City string
	// Published is false once its source, still enabled, no longer lists it.
	Published bool
	// ReadAt is when its source was last read.
	ReadAt time.Time

	NextWeek      int
	NextFortnight int
	// Bookable is the part of NextFortnight with a booking link.
	Bookable int
	// LastFourWeeks counts the sessions that took place in the last 28 days.
	LastFourWeeks int

	// RestOfWeek is the part of NextWeek before the cinema week that follows
	// ReadAt, and UsualRestOfWeek the sessions of the same hours over the last
	// four weeks together.
	RestOfWeek      int
	UsualRestOfWeek int

	// DoubleBooked and Night cover the next 14 days, soonest first.
	DoubleBooked []DoubleBooking
	Night        []NightShowtime
}

type DoubleBooking struct {
	Start  time.Time
	Room   string
	Titles []string
}

type NightShowtime struct {
	Start time.Time
	Title string
}

// usualWeek is the weekly average of the last four weeks.
func (c Cinema) usualWeek() float64 { return float64(c.LastFourWeeks) / usualWeeks }

// programmeWeekPublished tells whether the low number of the next 7 days can be
// trusted. French cinemas publish each programme, from Wednesday to Tuesday, in
// the two or three days before it starts: until then most of the next 7 days is
// empty, for up to a cinema in four. From Saturday noon to Tuesday, a programme
// is therefore judged on the sessions left before Wednesday only.
func (c Cinema) programmeWeekPublished(now time.Time) bool {
	end := nextCinemaWeek(c.ReadAt)
	// A source not read again a day after Wednesday is late: count what we have.
	if end.Sub(now) > incompleteProgramme || now.Sub(end) >= 24*time.Hour {
		return true
	}
	usual := float64(c.UsualRestOfWeek) / usualWeeks
	return usual >= minimumUsualRemaining && float64(c.RestOfWeek) < emptyingShare*usual
}

func findEmptying(c Cinema, now time.Time) *Finding {
	gone := !c.Published || c.NextWeek == 0 && c.LastFourWeeks >= vanishedMinShowtimes
	if !gone && (c.LastFourWeeks < emptyingMinShowtimes || float64(c.NextWeek) >= emptyingShare*c.usualWeek()) {
		return nil
	}
	usual := int(math.Round(c.usualWeek()))
	message := fmt.Sprintf("%s sur 7 jours, contre %s par semaine d’habitude", showtimes(c.NextWeek), number(usual))
	if !c.Published {
		message = "Absent de sa source"
		if usual > 0 {
			message += fmt.Sprintf(", contre %s par semaine d’habitude", showtimes(usual))
		}
	}
	return &Finding{Message: message, Weight: usual, Undetermined: !c.programmeWeekPublished(now)}
}

func findFewShowtimes(c Cinema, now time.Time) *Finding {
	if c.NextWeek > fewShowtimes {
		return nil
	}
	return &Finding{Message: showtimes(c.NextWeek) + " sur 7 jours", Weight: int(math.Round(c.usualWeek())), Undetermined: !c.programmeWeekPublished(now)}
}

func findDoubleBookedRoom(c Cinema, _ time.Time) *Finding {
	if len(c.DoubleBooked) == 0 {
		return nil
	}
	first := c.DoubleBooked[0]
	titles := make([]string, 0, len(first.Titles))
	for _, title := range first.Titles {
		titles = append(titles, short(title))
	}
	message := fmt.Sprintf("%s le %s : %s", short(first.Room), day(first.Start), strings.Join(titles, " et "))
	if others := len(c.DoubleBooked) - 1; others > 0 {
		message += fmt.Sprintf(", et %s", plural(others, "autre cas", "autres cas"))
	}
	return &Finding{Message: message, Weight: len(c.DoubleBooked)}
}

func findNightShowtimes(c Cinema, _ time.Time) *Finding {
	if len(c.Night) == 0 {
		return nil
	}
	first := c.Night[0]
	message := fmt.Sprintf("%s le %s", short(first.Title), day(first.Start))
	if others := len(c.Night) - 1; others > 0 {
		message += fmt.Sprintf(", et %s", plural(others, "autre séance", "autres séances"))
	}
	return &Finding{Message: message, Weight: len(c.Night)}
}

func findNoBookingLink(c Cinema, _ time.Time) *Finding {
	if c.NextFortnight < unbookableMin || c.Bookable > 0 {
		return nil
	}
	return &Finding{Message: showtimes(c.NextFortnight) + " sur 14 jours, sans lien de réservation", Weight: c.NextFortnight}
}

// evaluated is the result of one check for one cinema.
type evaluated struct {
	check  Check
	cinema Cinema
	Finding
}

// evaluate applies every check. A cinema has at most one result per topic.
func evaluate(cinemas []Cinema, now time.Time) []evaluated {
	var results []evaluated
	for _, cinema := range cinemas {
		found := map[string]bool{}
		for _, check := range checks {
			if found[check.Topic] {
				continue
			}
			if finding := check.Find(cinema, now); finding != nil {
				found[check.Topic] = true
				results = append(results, evaluated{check: check, cinema: cinema, Finding: *finding})
			}
		}
	}
	return results
}

// incompleteProgramme is how long before Wednesday the next 7 days are
// incomplete: from Saturday noon, when few sessions are left before Wednesday.
const incompleteProgramme = 84 * time.Hour

var paris = mustLoadParis()

func mustLoadParis() *time.Location {
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		panic("dataquality: schedule timezone is unavailable")
	}
	return location
}

// nextCinemaWeek is the Wednesday that follows at, at midnight in Paris.
func nextCinemaWeek(at time.Time) time.Time {
	year, month, date := at.In(paris).Date()
	start := schedule.CinemaWeekStart(time.Date(year, month, date, 0, 0, 0, 0, paris))
	return start.AddDate(0, 0, 7)
}

func number(value int) string {
	digits := strconv.Itoa(value)
	if len(digits) > 3 {
		return digits[:len(digits)-3] + "\u202f" + digits[len(digits)-3:]
	}
	return digits
}

func plural(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return number(count) + " " + many
}

func showtimes(count int) string {
	if count == 0 {
		return "Aucune séance"
	}
	return plural(count, "séance", "séances")
}

// short keeps the names given by sources within a line.
func short(name string) string {
	if letters := []rune(name); len(letters) > 60 {
		return strings.TrimSpace(string(letters[:59])) + "…"
	}
	return name
}

var months = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

// day reads « 4 janvier à 13:30 ».
func day(at time.Time) string {
	at = at.In(paris)
	date := strconv.Itoa(at.Day())
	if at.Day() == 1 {
		date = "1er"
	}
	return fmt.Sprintf("%s %s à %s", date, months[at.Month()-1], at.Format("15:04"))
}
