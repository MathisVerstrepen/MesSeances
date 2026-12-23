package cotecine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

func bookingPage(theater, images string) string {
	return `<html><head><script>dataLayer.push({"theaterID":"` + theater + `","theaterName":"Le Grand Écran"});</script></head><body><span class="film_aff">` + images + `</span></body></html>`
}

const (
	resizedPoster = `<img src="https://fr.web.img6.acsta.net/r_340_453/pictures/23/01/10/3053678.jpg" alt="Film" class="affiche"/>`
	fullPoster    = "https://fr.web.img6.acsta.net/pictures/23/01/10/3053678.jpg"
)

// posterOf runs a funnel and returns the poster of its main film, whose latest
// session is on the night of 26 November.
func posterOf(t *testing.T, g *fixtureGetter, stored func(context.Context) (map[string]string, error)) (string, SyncSummary, error) {
	t.Helper()
	data, summary, err := Sync(t.Context(), g, SyncOptions{From: "2026-11-25", Now: now, Sources: []Source{ticketingSource()}, StoredPosters: stored})
	if err != nil {
		return "", summary, err
	}
	if _, err := schedule.PreparePublication(data); err != nil {
		t.Fatal(err)
	}
	for _, s := range data.Showtimes {
		if s.Movie.ProviderID == "614278" {
			return s.Movie.PosterURL, summary, nil
		}
	}
	t.Fatal("film missing")
	return "", summary, nil
}

func TestSyncReadsPosterOfBookingPage(t *testing.T) {
	latest := funnel + "reserver/F614278/D" + key(27, 0, 15, "VO", "12") + "/"
	for name, test := range map[string]struct {
		page, want string
		failures   int
	}{
		"poster":         {bookingPage("577", resizedPoster), fullPoster, 1},
		"local poster":   {bookingPage("577", `<img class="affiche" src="https://static.cotecine.fr/tb/Affiches/340x453/3054_639701.JPG"/>`), "https://static.cotecine.fr/tb/Affiches/340x453/3054_639701.JPG", 1},
		"missing poster": {bookingPage("577", `<img class="affiche" src="https://static.cotecine.fr/tb/Affiches/340x453/SPHERES.JPG"/>`), "", 1},
		"no poster":      {bookingPage("577", ""), "", 1},
		"other host":     {bookingPage("577", `<img class="affiche" src="https://evil.example/a.jpg"/>`), "", 1},
		"two posters":    {bookingPage("577", resizedPoster+resizedPoster), "", 1},
		"other theater":  {bookingPage("578", resizedPoster), "", 1},
		"unreadable":     {"", "", 2},
	} {
		g := funnelFixtures()
		g.pages["https://static.cotecine.fr/tb/Affiches/340x453/3054_639701.JPG"] = []string{"image"}
		if test.page != "" {
			g.pages[latest] = []string{test.page}
		}
		// The booking page of the VIP film is never served.
		poster, summary, err := posterOf(t, g, nil)
		if err != nil || poster != test.want || summary.BookingFailures != test.failures || summary.Showtimes != 4 || g.calls[latest] != 1 {
			t.Fatalf("%s: poster=%q summary=%+v calls=%d err=%v", name, poster, summary, g.calls[latest], err)
		}
	}
}

func TestSyncReusesStoredPosters(t *testing.T) {
	latest := funnel + "reserver/F614278/D" + key(27, 0, 15, "VO", "12") + "/"
	g := funnelFixtures()
	poster, summary, err := posterOf(t, g, func(context.Context) (map[string]string, error) {
		return map[string]string{"614278": fullPoster, "638426": "https://evil.example/a.jpg"}, nil
	})
	// The page is still read for the runtime.
	if err != nil || poster != fullPoster || g.calls[latest] != 1 || summary.BookingFailures != 2 {
		t.Fatalf("poster=%q summary=%+v calls=%d err=%v", poster, summary, g.calls[latest], err)
	}
	// Publishing without the stored posters would drop them.
	failure := errors.New("database down")
	if _, _, err := posterOf(t, funnelFixtures(), func(context.Context) (map[string]string, error) { return nil, failure }); !errors.Is(err, failure) {
		t.Fatalf("err=%v", err)
	}
}

func TestSyncStopsSearchingPostersOfFailingSites(t *testing.T) {
	const films = 60
	g := &fixtureGetter{calls: map[string]int{}, pages: map[string][]string{}}
	var options strings.Builder
	for i := 1; i <= films; i++ {
		id := fmt.Sprint(i)
		fmt.Fprintf(&options, `<option value="%s">Film %s</option>`, id, id)
		g.pages[funnel+id] = []string{`{"2026-11-26":"jeudi 26 novembre"}`}
		g.pages[funnel+id+"/2026-11-26"] = []string{fmt.Sprintf(`{"%s":"20h00 - VF"}`, key(26, 20, 0, "VF", id))}
	}
	g.pages[funnel+"reserver/"] = []string{funnelPage(options.String())}
	_, summary, err := run(g, ticketingSource())
	if err != nil || summary.Showtimes != films || summary.BookingFailures != films {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	if asked := summary.Requests - 1 - 2*films; asked < maxBookingFailures || asked >= maxBookingFailures+workers {
		t.Fatalf("booking pages asked=%d", asked)
	}
}

func TestSyncIgnoresPastSessionsForPosters(t *testing.T) {
	g := funnelFixtures()
	data, summary, err := Sync(t.Context(), g, SyncOptions{From: "2026-11-25", Now: now.Add(72 * time.Hour), Sources: []Source{ticketingSource()}})
	if err != nil || len(data.Showtimes) != 4 || summary.BookingFailures != 0 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}

// timedPage is the booking page of a session at 20:00 announced to end at end.
func timedPage(end string) string {
	return strings.Replace(bookingPage("577", resizedPoster), "<body>", `<body><p class="date-resa"><strong class="s_heure">20h00</strong><span class="s_fin"> (fin prévue à `+end+`)</span></p>`, 1)
}

// timedFunnel sells one film per end time, films 1, 2, 3… at 20:00.
func timedFunnel(ends ...string) *fixtureGetter {
	g := &fixtureGetter{calls: map[string]int{}, pages: map[string][]string{}}
	var options strings.Builder
	for i, end := range ends {
		id := fmt.Sprint(i + 1)
		fmt.Fprintf(&options, `<option value="%s">Film %s</option>`, id, id)
		g.pages[funnel+id] = []string{`{"2026-11-26":"jeudi 26 novembre"}`}
		g.pages[funnel+id+"/2026-11-26"] = []string{fmt.Sprintf(`{"%s":"20h00 - VF"}`, key(26, 20, 0, "VF", id))}
		g.pages[timedBooking(id)] = []string{timedPage(end)}
	}
	g.pages[funnel+"reserver/"] = []string{funnelPage(options.String())}
	return g
}

func timedBooking(id string) string {
	return funnel + "reserver/F" + id + "/D" + key(26, 20, 0, "VF", id) + "/"
}

func runtimesOf(t *testing.T, g *fixtureGetter, known map[string]schedule.KnownRuntime) map[string]int {
	t.Helper()
	data, _, err := Sync(t.Context(), g, SyncOptions{From: "2026-11-25", Now: now, Sources: []Source{ticketingSource()},
		StoredPosters: func(context.Context) (map[string]string, error) {
			posters := map[string]string{}
			for i := range 20 {
				posters[fmt.Sprint(i)] = fullPoster
			}
			return posters, nil
		},
		KnownRuntimes: func(context.Context) (map[string]schedule.KnownRuntime, error) { return known, nil }})
	if err != nil {
		t.Fatal(err)
	}
	runtimes := map[string]int{}
	for _, s := range data.Showtimes {
		runtimes[s.Movie.ProviderID] = s.Movie.RuntimeMinutes
		if want := s.StartTime.Add(time.Duration(s.Movie.RuntimeMinutes) * time.Minute); !s.EndTime.Equal(want) {
			t.Fatalf("end=%s want=%s", s.EndTime, want)
		}
	}
	return runtimes
}

func TestSyncDeducesRuntimeFromAnnouncedEnd(t *testing.T) {
	matched := func(minutes int) schedule.KnownRuntime {
		return schedule.KnownRuntime{Reference: minutes, Settled: true}
	}
	// Films 2 to 4 are matched and last 15 minutes less than announced.
	known := map[string]schedule.KnownRuntime{"2": matched(105), "3": matched(90), "4": matched(120)}
	for name, test := range map[string]struct {
		end    string
		others []string
		change map[string]schedule.KnownRuntime
		want   int
	}{
		"same gap":            {"22h00", []string{"22h00", "21h45", "22h15"}, nil, 105},
		"after midnight":      {"0h15", []string{"22h00", "21h45", "22h15"}, nil, 240},
		"whole hour":          {"22h", []string{"22h00", "21h45", "22h15"}, nil, 105},
		"one outlier":         {"22h00", []string{"22h00", "21h46", "23h00"}, nil, 105},
		"too few samples":     {"22h00", []string{"22h00", "21h45"}, nil, 0},
		"gaps that disagree":  {"22h00", []string{"22h00", "21h55", "22h30"}, nil, 0},
		"impossible gap":      {"22h00", []string{"23h00", "22h45", "23h15"}, nil, 0},
		"shorter than gap":    {"20h10", []string{"22h00", "21h45", "22h15"}, nil, 0},
		"no end":              {"", []string{"22h00", "21h45", "22h15"}, nil, 0},
		"already deduced":     {"22h00", []string{"22h00", "21h45", "22h15"}, map[string]schedule.KnownRuntime{"1": {Source: 98}}, 98},
		"matched without one": {"22h00", []string{"22h00", "21h45", "22h15"}, map[string]schedule.KnownRuntime{"1": matched(107)}, 0},
	} {
		all := map[string]schedule.KnownRuntime{}
		for _, source := range []map[string]schedule.KnownRuntime{known, test.change} {
			for id, k := range source {
				all[id] = k
			}
		}
		g := timedFunnel(append([]string{test.end}, test.others...)...)
		runtimes := runtimesOf(t, g, all)
		if runtimes["1"] != test.want {
			t.Errorf("%s: runtime=%d want=%d", name, runtimes["1"], test.want)
		}
		// Matched films keep the source runtime of their decision.
		if runtimes["2"] != 0 {
			t.Errorf("%s: matched film runtime=%d", name, runtimes["2"])
		}
		if test.change != nil && g.calls[timedBooking("1")]+g.calls[timedBooking("2")] != 0 {
			t.Errorf("%s: booking pages read without need", name)
		}
	}
}

func TestSyncBoundsGapSamples(t *testing.T) {
	ends, known := []string{"22h00"}, map[string]schedule.KnownRuntime{}
	for i := 2; i <= 15; i++ {
		ends = append(ends, "21h45")
		known[fmt.Sprint(i)] = schedule.KnownRuntime{Reference: 90, Settled: true}
	}
	g := timedFunnel(ends...)
	if runtimes := runtimesOf(t, g, known); runtimes["1"] != 105 {
		t.Fatalf("runtimes=%v", runtimes)
	}
	pages := 0
	for i := range ends {
		pages += g.calls[timedBooking(fmt.Sprint(i+1))]
	}
	if pages != 1+gapSamples {
		t.Fatalf("booking pages read=%d", pages)
	}
}

func TestParseBookingChecksTheSession(t *testing.T) {
	start := time.Date(2026, 11, 26, 20, 0, 0, 0, paris)
	if d := parseBooking([]byte(timedPage("22h00")), ticketingSource(), start); d.length != 120 || d.poster != fullPoster {
		t.Fatalf("details=%+v", d)
	}
	if d := parseBooking([]byte(timedPage("22h00")), ticketingSource(), start.Add(time.Hour)); d.length != 0 {
		t.Fatalf("length of another session=%d", d.length)
	}
}

func TestSyncFailsWithoutKnownRuntimes(t *testing.T) {
	failure := errors.New("database down")
	_, _, err := Sync(t.Context(), funnelFixtures(), SyncOptions{From: "2026-11-25", Now: now, Sources: []Source{ticketingSource()},
		KnownRuntimes: func(context.Context) (map[string]schedule.KnownRuntime, error) { return nil, failure }})
	if !errors.Is(err, failure) {
		t.Fatalf("err=%v", err)
	}
}
