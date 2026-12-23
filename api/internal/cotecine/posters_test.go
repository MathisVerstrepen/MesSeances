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
		if err != nil || poster != test.want || summary.PosterFailures != test.failures || summary.Showtimes != 4 || g.calls[latest] != 1 {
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
	if err != nil || poster != fullPoster || g.calls[latest] != 0 || summary.PosterFailures != 1 {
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
	if err != nil || summary.Showtimes != films || summary.PosterFailures != films {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	if asked := summary.Requests - 1 - 2*films; asked < maxPosterFailures || asked >= maxPosterFailures+workers {
		t.Fatalf("booking pages asked=%d", asked)
	}
}

func TestSyncIgnoresPastSessionsForPosters(t *testing.T) {
	g := funnelFixtures()
	data, summary, err := Sync(t.Context(), g, SyncOptions{From: "2026-11-25", Now: now.Add(72 * time.Hour), Sources: []Source{ticketingSource()}})
	if err != nil || len(data.Showtimes) != 4 || summary.PosterFailures != 0 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}
