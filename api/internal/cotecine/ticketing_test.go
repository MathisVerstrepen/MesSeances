package cotecine

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

const funnel = "https://cinema-vad.cotecine.fr/"

func ticketingSource() Source {
	return Source{TheaterID: "577", Website: funnel, Address: "1 rue C", PostalCode: "75002", City: "Paris", Mode: ModeTicketing, ExcludedFilms: []string{"900"}}
}

func funnelPage(options string) string {
	return `<html><head><script>dataLayer.push({"theaterID":"577","theaterName":"Le Grand \u00c9cran  Paris "});</script></head><body><form><select name="modresa_film"><option value="">S&#233;lectionner un film</option>` +
		options + `</select><select name="modresa_jour"></select></form></body></html>`
}

// key is a session key at a Paris wall clock of November 2026.
func key(day, hour, minute int, version, hall string) string {
	return fmt.Sprintf("%d/%s/%s", time.Date(2026, 11, day, hour, minute, 0, 0, paris).Unix(), version, hall)
}

func funnelFixtures() *fixtureGetter {
	return &fixtureGetter{calls: map[string]int{}, pages: map[string][]string{
		funnel + "reserver/": {funnelPage(`<option value="614278"> L'&#202;tre Aim&#233;</option>
			<option value="638426">L'&#202;tre Aim&#233; VIP</option><option value="100">Sans séance</option><option value="900">Visite guidée</option>`)},
		funnel + "614278": {`{"2026-11-24":"mardi 24 novembre","2026-11-25":"mercredi 25 novembre","2026-11-26":"jeudi 26 novembre"}`},
		funnel + "614278/2026-11-25": {fmt.Sprintf(`{"%s":"20h00 - VOST - 4K 7.1 Grand Large","%s":"09h45 - VF - 3D","%s":"22h00 - XX","%s":"23h00 - VF"}`,
			key(25, 20, 0, "VOST", "9980"), key(25, 9, 45, "VF", "12"), key(25, 22, 0, "XX", "12"), key(25, 22, 30, "VF", "12"))},
		funnel + "614278/2026-11-26": {fmt.Sprintf(`{"%s":"0h15 - VO"}`, key(27, 0, 15, "VO", "12"))},
		funnel + "638426":            {`{"2026-11-25":"mercredi 25 novembre"}`},
		funnel + "638426/2026-11-25": {fmt.Sprintf(`{"%s":"20h00 - VOST - 4K 7.1 Grand Large","%s":"21h00 - VF"}`, key(25, 20, 0, "VOST", "9980"), key(25, 21, 0, "VF", "77"))},
		funnel + "100":               {"oups"},
	}}
}

func TestSyncReadsTicketingFunnel(t *testing.T) {
	g := funnelFixtures()
	data, summary, err := run(g, ticketingSource())
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Theaters) != 1 || data.Theaters[0].Name != "Le Grand Écran" || data.Window.Through != "2026-11-26" {
		t.Fatalf("theaters=%+v window=%+v", data.Theaters, data.Window)
	}
	// The unknown version and the contradictory clock are skipped; the VIP entry
	// only adds the screening its film does not list.
	if summary.Showtimes != 4 || summary.Skipped != 2 || summary.Movies != 2 {
		t.Fatalf("summary=%+v", summary)
	}
	if g.calls[funnel+"900"] != 0 || g.calls[funnel+"614278/2026-11-24"] != 0 {
		t.Fatal("excluded film or past day requested")
	}
	if g.calls[funnel+"100"] != 2 {
		t.Fatalf("film without session asked %d times", g.calls[funnel+"100"])
	}
	byID := map[string]schedule.ShowtimeRecord{}
	for _, s := range data.Showtimes {
		byID[s.ProviderShowingID] = s
	}
	evening := time.Date(2026, 11, 25, 20, 0, 0, 0, paris)
	s := byID[schedule.CotecineShowingID("577", "614278", evening)]
	if s.Movie.Title != "L'Être Aimé" || s.Language != schedule.LanguageVOSTFR || s.Format != schedule.Format2D || s.ServiceDate != "2026-11-25" ||
		s.BookingURL != fmt.Sprintf("%sreserver/F614278/D%d/VOST/9980/", funnel, evening.Unix()) {
		t.Fatalf("evening=%+v", s)
	}
	if s := byID[schedule.CotecineShowingID("577", "614278", time.Date(2026, 11, 25, 9, 45, 0, 0, paris))]; s.Language != schedule.LanguageVF || s.Format != schedule.Format3D {
		t.Fatalf("morning=%+v", s)
	}
	if s := byID[schedule.CotecineShowingID("577", "614278", time.Date(2026, 11, 27, 0, 15, 0, 0, paris))]; s.ServiceDate != "2026-11-26" || s.Language != schedule.LanguageVOSTFR {
		t.Fatalf("overnight=%+v", s)
	}
	if _, ok := byID[schedule.CotecineShowingID("577", "638426", evening)]; ok {
		t.Fatal("ticket category published as a screening")
	}
	if _, err := schedule.PreparePublication(data); err != nil {
		t.Fatal(err)
	}
}

func TestSyncDropsPassesSoldOnFilmSessions(t *testing.T) {
	g := funnelFixtures()
	g.pages[funnel+"reserver/"] = []string{funnelPage(`<option value="639543">1-PASS Hanabi 2027</option><option value="614278">Fujiko</option>`)}
	g.pages[funnel+"639543"] = []string{`{"2026-11-25":"mercredi 25 novembre"}`}
	g.pages[funnel+"639543/2026-11-25"] = []string{fmt.Sprintf(`{"%s":"20h00 - VOST"}`, key(25, 20, 0, "VOST", "9980"))}
	data, summary, err := run(g, ticketingSource())
	if err != nil || summary.Movies != 1 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	for _, s := range data.Showtimes {
		if s.Movie.Title != "Fujiko" {
			t.Fatalf("pass published as a screening: %+v", s)
		}
	}
}

func TestSyncPrefersConfiguredName(t *testing.T) {
	source := ticketingSource()
	source.Name = "Petit Écran"
	data, _, err := run(funnelFixtures(), source)
	if err != nil || len(data.Theaters) != 1 || data.Theaters[0].Name != "Petit Écran" {
		t.Fatalf("theaters=%+v err=%v", data.Theaters, err)
	}
}

func TestSyncMergesFunnelWithProgrammePages(t *testing.T) {
	g := fixtures()
	for k, v := range funnelFixtures().pages {
		g.pages[k] = v
	}
	g.pages[funnel+"reserver/"] = []string{funnelPage(`<option value="628177">Moulin</option>`)}
	g.pages[funnel+"628177"] = []string{`{"2026-11-25":"mercredi 25 novembre"}`}
	g.pages[funnel+"628177/2026-11-25"] = []string{fmt.Sprintf(`{"%s":"20h00 - VF"}`, key(25, 20, 0, "VF", "1"))}
	data, summary, err := run(g, append([]Source{ticketingSource()}, sources()...)...)
	if err != nil || summary.Cinemas != 3 || summary.MovieConflicts != 0 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	for _, s := range data.Showtimes {
		if s.TheaterID == "cotecine-577" && (s.Movie.RuntimeMinutes != 107 || s.Movie.PosterURL == "" || !s.EndTime.Equal(s.StartTime.Add(107*time.Minute))) {
			t.Fatalf("film details not shared: %+v", s)
		}
	}
}

func TestSyncRejectsBrokenTicketingFunnel(t *testing.T) {
	film := `<option value="614278">Film</option>`
	for name, change := range map[string]func(*fixtureGetter){
		"foreign theater": func(g *fixtureGetter) { replacePage(g, "reserver/", `"577"`, `"578"`) },
		"no film list":    func(g *fixtureGetter) { replacePage(g, "reserver/", "modresa_film", "other") },
		"repeated film":   func(g *fixtureGetter) { g.pages[funnel+"reserver/"] = []string{funnelPage(film + film)} },
		"invalid film id": func(g *fixtureGetter) {
			g.pages[funnel+"reserver/"] = []string{funnelPage(`<option value="a">A</option>`)}
		},
		"invalid day":     func(g *fixtureGetter) { g.pages[funnel+"614278"] = []string{`{"2026-11-31":"x"}`} },
		"not an object":   func(g *fixtureGetter) { g.pages[funnel+"614278"] = []string{`<html>maintenance</html>`} },
		"invalid session": func(g *fixtureGetter) { g.pages[funnel+"614278/2026-11-26"] = []string{`{"soon":"20h00 - VF"}`} },
		"no session left": func(g *fixtureGetter) {
			g.pages[funnel+"614278"], g.pages[funnel+"638426"] = []string{"oups"}, []string{"[]"}
		},
		"transport on day": func(g *fixtureGetter) { g.failOn = funnel + "614278/2026-11-26" },
	} {
		g := funnelFixtures()
		change(g)
		data, _, err := run(g, ticketingSource())
		if err == nil || !strings.Contains(err.Error(), "577") || len(data.Showtimes) != 0 || g.failOn == "" && !errors.Is(err, ErrShape) {
			t.Fatalf("%s: sessions=%d err=%v", name, len(data.Showtimes), err)
		}
	}
}

func replacePage(g *fixtureGetter, route, old, updated string) {
	g.pages[funnel+route][0] = strings.Replace(g.pages[funnel+route][0], old, updated, 1)
}

func TestSyncConfirmsEmptyTicketingFunnel(t *testing.T) {
	g := fixtures()
	g.pages[funnel+"reserver/"] = []string{funnelPage("")}
	data, summary, err := run(g, append(sources(), ticketingSource())...)
	if err != nil || g.calls[funnel+"reserver/"] != 2 || len(data.Theaters) != 3 || summary.Showtimes != 5 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	// Films stay listed after their last session: the funnel answers "false".
	for _, answer := range []string{"false", "[]", "oups"} {
		g = fixtures()
		g.pages[funnel+"reserver/"] = []string{funnelPage(`<option value="1">Film</option>`)}
		g.pages[funnel+"1"] = []string{answer}
		if _, summary, err := run(g, append(sources(), ticketingSource())...); err != nil || g.calls[funnel+"1"] != 2 || summary.Cinemas != 3 || summary.Showtimes != 5 {
			t.Fatalf("%s summary=%+v err=%v", answer, summary, err)
		}
	}
	// A transient answer is replaced by the second one.
	g = funnelFixtures()
	g.pages[funnel+"638426"] = []string{"oups", g.pages[funnel+"638426"][0]}
	if _, summary, err := run(g, ticketingSource()); err != nil || summary.Showtimes != 4 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}
