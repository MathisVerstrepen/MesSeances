package noecinemas

import (
	"encoding/json"
	"messeances/api/internal/schedule"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParserBoundaries(t *testing.T) {
	l, _ := time.LoadLocation(schedule.Timezone)
	for _, raw := range []string{`{}`, `{"data":{"allTheater":{"nodes":[]}}}`, string(fixture(t).cinemas) + ` {}`} {
		if _, err := parseCinemas([]byte(raw)); err == nil {
			t.Fatal("bad discovery accepted")
		}
	}
	for _, raw := range []string{`{"scheduledDays":{"0":["2026-09-14"]}}`, `{"scheduledDays":{"1":["2026-02-30"]}}`, `{"movieIds":["1"],"scheduledDays":{"2":["2026-09-14"]}}`} {
		if _, err := parseProgram([]byte(raw), "2026-09-14", l); err == nil {
			t.Fatal("invalid program")
		}
	}
	for _, runtime := range []string{"-1", "1", "59", "1.5", "\"120\""} {
		raw := `[{"id":"1","title":"Test","runtime":` + runtime + `}]`
		if _, err := parseMovies([]byte(raw)); err == nil {
			t.Fatalf("runtime %s accepted", runtime)
		}
	}
	for _, raw := range []string{"2026-03-29T02:30:00", "2026-09-14T20:00:00Z", "2026-02-30T20:00:00", "invalid"} {
		if _, ok := parseStartTime(raw, l); ok {
			t.Fatalf("bad time %s", raw)
		}
	}
	for _, raw := range []string{"2026-10-25T02:30:00+02:00", "2026-10-25T02:30:00+01:00", "2026-09-15T03:00:00"} {
		if _, ok := parseStartTime(raw, l); !ok {
			t.Fatalf("valid time %s rejected", raw)
		}
	}
}

func TestUnknownRuntimePreservesMovieAndShowing(t *testing.T) {
	for _, runtime := range []string{"null", "0"} {
		t.Run(runtime, func(t *testing.T) {
			f := fixture(t)
			var movies []map[string]any
			if err := json.Unmarshal(f.movies, &movies); err != nil {
				t.Fatal(err)
			}
			for _, movie := range movies {
				if runtime == "null" {
					movie["runtime"] = nil
				} else {
					movie["runtime"] = 0
				}
			}
			var err error
			f.movies, err = json.Marshal(movies)
			if err != nil {
				t.Fatal(err)
			}
			d, _, err := Sync(t.Context(), f, SyncOptions{From: "2026-09-14", Now: time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatal(err)
			}
			if len(d.Showtimes) == 0 {
				t.Fatal("sessions lost")
			}
			for _, row := range d.Showtimes {
				if row.Movie.RuntimeMinutes != 0 || !row.EndTime.Equal(row.StartTime) {
					t.Fatal("unknown runtime/end invented")
				}
			}
		})
	}
}
func TestScheduleDuplicatesIdentityAndUnsafeRecords(t *testing.T) {
	f := fixture(t)
	cinemas, _ := parseCinemas(f.cinemas)
	var c cinema
	for _, item := range cinemas {
		if item.ID == "P8088" {
			c = item
		}
	}
	l, _ := time.LoadLocation(schedule.Timezone)
	p, _ := parseProgram(f.programs[c.ID], "2026-09-14", l)
	movies, _ := parseMovies(f.movies)
	for _, mode := range []string{"equal", "conflict", "blank-id", "nul-id", "long-id", "wrong-host", "wrong-cinema", "unknown-version", "duplicate-default", "03-boundary"} {
		t.Run(mode, func(t *testing.T) {
			var raw scheduleResponse
			if err := json.Unmarshal(f.schedules[c.ID], &raw); err != nil {
				t.Fatal(err)
			}
			r := raw[c.ID].Schedule["1"]["2026-09-14"][0]
			switch mode {
			case "equal", "conflict":
				raw[c.ID].Schedule["1"]["2026-09-14"] = append(raw[c.ID].Schedule["1"]["2026-09-14"], r)
				if mode == "conflict" {
					r.StartsAt = "2026-09-15T02:00:00"
				}
			case "blank-id":
				r.ID = " "
			case "nul-id":
				r.ID = "a\x00b"
			case "long-id":
				r.ID = strings.Repeat("x", 4097)
			case "wrong-host":
				r.Data.Ticketing[1].URLs = []string{"https://evil.test/reserver/r/123"}
			case "wrong-cinema":
				r.Data.Ticketing[1].URLs = []string{"https://achat.cinepal.fr/reserver/r/123"}
			case "unknown-version":
				r.Tags = []string{"Laser", "4k"}
			case "duplicate-default":
				r.Data.Ticketing = append(r.Data.Ticketing, r.Data.Ticketing[1])
			case "03-boundary":
				r.StartsAt = "2026-09-15T03:00:00"
			}
			raw[c.ID].Schedule["1"]["2026-09-14"][0] = r
			b, err := json.Marshal(raw)
			if err != nil {
				t.Fatal(err)
			}
			records, err := parseSchedule(b, c, p, movies, l, "")
			if mode == "equal" {
				if err != nil || len(records) != 2 {
					t.Fatal("equal duplicate rejected")
				}
				return
			}
			if err == nil {
				t.Fatal("invalid schedule accepted")
			}
		})
	}
}

func TestScheduleSharedSourceIdentityAcrossRooms(t *testing.T) {
	f := fixture(t)
	cinemas, _ := parseCinemas(f.cinemas)
	var c cinema
	for _, item := range cinemas {
		if item.ID == "P8088" {
			c = item
		}
	}
	l, _ := time.LoadLocation(schedule.Timezone)
	p, _ := parseProgram(f.programs[c.ID], "2026-09-14", l)
	movies, _ := parseMovies(f.movies)
	var raw scheduleResponse
	if err := json.Unmarshal(f.schedules[c.ID], &raw); err != nil {
		t.Fatal(err)
	}
	base := raw[c.ID].Schedule["1"]["2026-09-14"]
	parse := func(extra ...showtimeResponse) ([]schedule.ShowtimeRecord, error) {
		raw[c.ID].Schedule["1"]["2026-09-14"] = append(append([]showtimeResponse(nil), base...), extra...)
		b, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		return parseSchedule(b, c, p, movies, l, "")
	}
	original, err := parse()
	if err != nil {
		t.Fatal(err)
	}
	first := base[0]
	plain := showingID(c.ID, first.ID)
	room := func(session string) showtimeResponse {
		s := first
		s.Data.Ticketing = slices.Clone(first.Data.Ticketing)
		for i, entry := range s.Data.Ticketing {
			if entry.Provider == "default" && entry.Type == "DESKTOP" {
				s.Data.Ticketing[i].URLs = []string{"https://achat.cinema-laigle.com/reserver/r/" + session}
			}
		}
		return s
	}
	// A second room at the same time shares the source identity; the earlier
	// booking session keeps the published one.
	added := room("99999999")
	rows, err := parse(added, added)
	if err != nil || len(rows) != len(original)+1 {
		t.Fatal("rooms sharing a source identity not both kept", err)
	}
	var extra schedule.ShowtimeRecord
	kept := 0
	for _, r := range rows {
		if r.BookingURL == added.Data.Ticketing[1].URLs[0] {
			extra = r
		}
		if r.ProviderShowingID == plain {
			kept++
			if r.BookingURL != first.Data.Ticketing[1].URLs[0] {
				t.Fatal("earlier booking session lost its published identity")
			}
		}
	}
	if kept != 1 {
		t.Fatal("published identity not kept exactly once")
	}
	if extra.ProviderShowingID == plain || extra.ID != "noecinemas-showing-"+extra.ProviderShowingID || !schedule.ValidNoeCinemasIdentity("showing", extra.ProviderShowingID) {
		t.Fatal("shared source identity not disambiguated by booking session", extra)
	}
	for _, mutate := range []func(*showtimeResponse){
		func(s *showtimeResponse) { s.StartsAt = "2026-09-15T02:00:00" },
		func(s *showtimeResponse) { s.Tags = []string{"Localization.Version.Original"} },
	} {
		conflict := room("99999999")
		mutate(&conflict)
		if _, err := parse(conflict); err == nil {
			t.Fatal("conflicting shared source identity accepted")
		}
	}
}
