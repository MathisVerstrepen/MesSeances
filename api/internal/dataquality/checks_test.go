package dataquality

import (
	"strings"
	"testing"
	"time"
)

// Friday: the programme of the week is known.
var friday = time.Date(2027, 1, 1, 9, 0, 0, 0, paris)

func cinema(change func(*Cinema)) Cinema {
	c := Cinema{
		ID: "scare-1", Provider: "scare", Name: "Cinéma", City: "Ville", Published: true, ReadAt: friday.Add(-time.Hour),
		NextWeek: 70, NextFortnight: 90, Bookable: 90, LastFourWeeks: 276, RestOfWeek: 50, UsualRestOfWeek: 200,
	}
	change(&c)
	return c
}

func found(t *testing.T, c Cinema, now time.Time) map[string]Finding {
	t.Helper()
	results := map[string]Finding{}
	for _, result := range evaluate([]Cinema{c}, now) {
		results[result.check.Key] = result.Finding
	}
	return results
}

func only(t *testing.T, c Cinema, now time.Time, key, message string) Finding {
	t.Helper()
	results := found(t, c, now)
	if len(results) != 1 || results[key].Message != message || results[key].Undetermined {
		t.Fatalf("results=%+v want %s %q", results, key, message)
	}
	return results[key]
}

func TestNormalCinemaHasNoAlert(t *testing.T) {
	if results := found(t, cinema(func(*Cinema) {}), friday); len(results) != 0 {
		t.Fatalf("results=%+v", results)
	}
}

func TestEmptyingCinema(t *testing.T) {
	finding := only(t, cinema(func(c *Cinema) { c.NextWeek = 3 }), friday, "emptying", "3 séances sur 7 jours, contre 69 par semaine d’habitude")
	if finding.Weight != 69 {
		t.Fatalf("weight=%d", finding.Weight)
	}
	only(t, cinema(func(c *Cinema) { c.NextWeek = 1; c.LastFourWeeks = 40 }), friday, "emptying", "1 séance sur 7 jours, contre 10 par semaine d’habitude")
	// Nothing left is already worth it from 20 sessions.
	only(t, cinema(func(c *Cinema) { c.NextWeek = 0; c.LastFourWeeks = 20 }), friday, "emptying", "Aucune séance sur 7 jours, contre 5 par semaine d’habitude")
	only(t, cinema(func(c *Cinema) { c.NextWeek = 0; c.Published = false }), friday, "emptying", "Absent de sa source, contre 69 séances par semaine d’habitude")
	only(t, cinema(func(c *Cinema) { c.NextWeek, c.LastFourWeeks, c.Published = 0, 0, false }), friday, "emptying", "Absent de sa source")

	for name, c := range map[string]Cinema{
		// 30 % of 69 is 20.7.
		"at the limit":       cinema(func(c *Cinema) { c.NextWeek = 21 }),
		"too little history": cinema(func(c *Cinema) { c.NextWeek = 3; c.LastFourWeeks = 39 }),
	} {
		if results := found(t, c, friday); len(results) != 0 {
			t.Errorf("%s: %+v", name, results)
		}
	}
	if _, listed := found(t, cinema(func(c *Cinema) { c.NextWeek = 20 }), friday)["emptying"]; !listed {
		t.Error("just under the limit")
	}
}

// Café des Images in December 2026: its source was frozen since October, and
// published about one session a week, with four in the whole month.
func TestFrozenCinemaIsListedAlthoughItNeverEmptied(t *testing.T) {
	december := time.Date(2026, 12, 11, 9, 0, 0, 0, paris)
	cafe := cinema(func(c *Cinema) {
		c.ID, c.Name, c.ReadAt = "scare-1854", "Café des Images", december.Add(-6*time.Hour)
		c.NextWeek, c.NextFortnight, c.Bookable, c.LastFourWeeks, c.RestOfWeek, c.UsualRestOfWeek = 1, 2, 2, 2, 1, 2
	})
	only(t, cafe, december, "few_showtimes", "1 séance sur 7 jours")
}

func TestFewShowtimes(t *testing.T) {
	small := func(next int) Cinema {
		return cinema(func(c *Cinema) { c.NextWeek = next; c.LastFourWeeks = 12 })
	}
	only(t, small(0), friday, "few_showtimes", "Aucune séance sur 7 jours")
	only(t, small(2), friday, "few_showtimes", "2 séances sur 7 jours")
	if results := found(t, small(3), friday); len(results) != 0 {
		t.Fatalf("3 sessions: %+v", results)
	}
	// A cinema that emptied is listed once.
	if results := found(t, cinema(func(c *Cinema) { c.NextWeek = 0 }), friday); len(results) != 1 {
		t.Fatalf("listed twice: %+v", results)
	}
}

// From Saturday noon to Tuesday, most cinemas have not published the week that starts
// on Wednesday: their next 7 days are half empty without any problem.
func TestUnpublishedWeekIsNotAnAlert(t *testing.T) {
	monday := time.Date(2026, 12, 28, 18, 0, 0, 0, paris)
	waiting := cinema(func(c *Cinema) {
		c.ReadAt = monday.Add(-time.Hour)
		c.NextWeek, c.RestOfWeek, c.UsualRestOfWeek = 15, 15, 60
	})
	if finding := found(t, waiting, monday)["emptying"]; !finding.Undetermined {
		t.Fatalf("normal Monday=%+v", finding)
	}
	// On Saturday too, from noon, even when its source was read before.
	saturday := time.Date(2026, 12, 26, 11, 0, 0, 0, paris)
	waiting.ReadAt = saturday
	only(t, waiting, saturday, "emptying", "15 séances sur 7 jours, contre 69 par semaine d’habitude")
	if finding := found(t, waiting, saturday.Add(time.Hour))["emptying"]; !finding.Undetermined {
		t.Fatalf("Saturday afternoon=%+v", finding)
	}
	// Before Wednesday too, a cinema that emptied has fewer sessions than usual.
	emptied := waiting
	emptied.NextWeek, emptied.RestOfWeek = 1, 1
	only(t, emptied, monday, "emptying", "1 séance sur 7 jours, contre 69 par semaine d’habitude")
	// One that hardly opens on those days cannot be judged yet.
	quiet := emptied
	quiet.NextWeek, quiet.RestOfWeek, quiet.UsualRestOfWeek = 0, 0, 11
	if finding := found(t, quiet, monday)["emptying"]; !finding.Undetermined {
		t.Fatalf("usually closed=%+v", finding)
	}
	// The same answers once Wednesday has started, until its source is read.
	wednesday := time.Date(2026, 12, 30, 1, 0, 0, 0, paris)
	if finding := found(t, quiet, wednesday)["emptying"]; !finding.Undetermined {
		t.Fatalf("not read since Tuesday=%+v", finding)
	}
	quiet.ReadAt = wednesday.Add(-time.Minute)
	only(t, quiet, wednesday, "emptying", "Aucune séance sur 7 jours, contre 69 par semaine d’habitude")
	// A source that fails for days does not hide its cinemas.
	quiet.ReadAt = monday
	only(t, quiet, time.Date(2026, 12, 31, 1, 0, 0, 0, paris), "emptying", "Aucune séance sur 7 jours, contre 69 par semaine d’habitude")
}

func TestNextCinemaWeek(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-29T23:30:00+01:00": "2026-12-30T00:00:00+01:00",
		"2026-12-29T23:30:00Z":      "2027-01-06T00:00:00+01:00", // Already Wednesday in Paris.
		"2026-12-30T00:00:00+01:00": "2027-01-06T00:00:00+01:00",
		"2027-03-27T12:00:00+01:00": "2027-03-31T00:00:00+02:00",
	} {
		instant, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		if got := nextCinemaWeek(instant).Format(time.RFC3339); got != want {
			t.Errorf("%s: %s want %s", at, got, want)
		}
	}
}

func TestDoubleBookedRoom(t *testing.T) {
	booking := DoubleBooking{Start: time.Date(2027, 1, 4, 13, 30, 0, 0, paris), Room: "Salle Premium", Titles: []string{"Dune : Troisième partie", "Hunger Games"}}
	only(t, cinema(func(c *Cinema) { c.DoubleBooked = []DoubleBooking{booking} }), friday, "double_booked_room",
		"Salle Premium le 4 janvier à 13:30 : Dune : Troisième partie et Hunger Games")
	finding := only(t, cinema(func(c *Cinema) {
		c.DoubleBooked = []DoubleBooking{booking, booking, booking, booking, booking, booking}
	}), friday, "double_booked_room",
		"Salle Premium le 4 janvier à 13:30 : Dune : Troisième partie et Hunger Games, et 5 autres cas")
	if finding.Weight != 6 {
		t.Fatalf("weight=%d", finding.Weight)
	}
}

func TestNightShowtimes(t *testing.T) {
	night := NightShowtime{Start: time.Date(2027, 2, 1, 2, 30, 0, 0, time.UTC), Title: strings.Repeat("Long titre ", 10)}
	only(t, cinema(func(c *Cinema) { c.Night = []NightShowtime{night, night} }), friday, "night_showtimes",
		"Long titre Long titre Long titre Long titre Long titre Long… le 1er février à 03:30, et 1 autre séance")
}

func TestNoBookingLink(t *testing.T) {
	without := func(sessions, bookable int) Cinema {
		return cinema(func(c *Cinema) { c.NextFortnight, c.Bookable = sessions, bookable })
	}
	only(t, without(1234, 0), friday, "no_booking_link", "1\u202f234 séances sur 14 jours, sans lien de réservation")
	for name, c := range map[string]Cinema{"few sessions": without(19, 0), "one link": without(90, 1)} {
		if results := found(t, c, friday); len(results) != 0 {
			t.Errorf("%s: %+v", name, results)
		}
	}
}

// The keys are stored and the topics shared: neither can change unnoticed.
func TestChecksAreConsistent(t *testing.T) {
	seen := map[string]bool{}
	previous := 0
	order := map[Severity]int{SeverityImportant: 1, SeverityToCheck: 2, SeverityInfo: 3}
	for _, check := range Checks() {
		if seen[check.Key] || check.Title == "" || check.Topic == "" || check.Find == nil || order[check.Severity] < previous {
			t.Errorf("check=%+v", check)
		}
		if check.Notify == (check.Severity == SeverityInfo) {
			t.Errorf("%s: an information is never notified", check.Key)
		}
		seen[check.Key], previous = true, order[check.Severity]
	}
}
