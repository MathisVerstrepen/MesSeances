package notrebilletterie

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const seededSources = "../database/migrations/119_notrebilletterie_sources.sql"

var seededRow = regexp.MustCompile(`\('notrebilletterie', '([a-z0-9-]+)', '(?:[^']|'')*', '([^']+)', '[0-9]+', '((?:[^']|'')*)'::jsonb\)`)

func seeded(t *testing.T) []Source {
	t.Helper()
	migration, err := os.ReadFile(seededSources)
	if err != nil {
		t.Fatal("seeded sources migration unavailable")
	}
	var sources []Source
	for _, m := range seededRow.FindAllStringSubmatch(string(migration), -1) {
		var params struct {
			Name       string `json:"name"`
			Address    string `json:"address"`
			PostalCode string `json:"postal_code"`
			City       string `json:"city"`
			Calendar   string `json:"calendar"`
			Hall       string `json:"hall"`
			FilmPages  string `json:"film_pages"`
		}
		if err := json.Unmarshal([]byte(strings.ReplaceAll(m[3], "''", "'")), &params); err != nil {
			t.Fatalf("source %s params: %v", m[1], err)
		}
		if m[2] != schedule.NotreBilletterieWebsite(m[1]) {
			t.Fatalf("source %s website %s", m[1], m[2])
		}
		sources = append(sources, Source{Cinema: m[1], Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City, Calendar: params.Calendar, Hall: params.Hall, FilmPages: params.FilmPages})
	}
	return sources
}

func TestSeededSourcesAreValid(t *testing.T) {
	sources := seeded(t)
	if len(sources) != 6 {
		t.Fatalf("seeded sources=%d", len(sources))
	}
	for _, s := range sources {
		if !validSource(s) {
			t.Fatalf("invalid seeded source %+v", s)
		}
	}
}

// This opt-in contract synchronizes the seeded cinemas through proxies without
// publishing anything.
func TestProxySeededSourcesContractIntegration(t *testing.T) {
	path := os.Getenv("NOTREBILLETTERIE_LIVE_PROXY_FILE")
	if path == "" {
		t.Skip("set NOTREBILLETTERIE_LIVE_PROXY_FILE for the seeded sources proxy contract")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal("proxy file unavailable")
	}
	proxies, parseErr := syncproxy.Parse(f)
	closeErr := f.Close()
	if parseErr != nil || closeErr != nil {
		t.Fatal("invalid proxies")
	}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal("timezone unavailable")
	}
	client, err := NewClient(ClientConfig{Proxies: proxies, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal("client unavailable")
	}
	now := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	dataset, summary, err := Sync(ctx, client, SyncOptions{From: now.In(location).Format(time.DateOnly), Now: now, Sources: seeded(t)})
	if err != nil {
		t.Fatalf("requests=%d: %v", summary.Requests, err)
	}
	if _, err := schedule.PreparePublication(dataset); err != nil {
		t.Fatalf("snapshot cannot be published: %v", err)
	}
	type counts struct{ sessions, booking, version, runtime, directors, labelled int }
	byCinema := map[string]*counts{}
	for _, theater := range dataset.Theaters {
		byCinema[theater.ID] = &counts{}
	}
	for _, s := range dataset.Showtimes {
		c := byCinema[s.TheaterID]
		c.sessions++
		for _, field := range []struct {
			set   bool
			count *int
		}{
			{s.BookingURL != "", &c.booking}, {s.Language != "", &c.version}, {s.Movie.RuntimeMinutes > 0, &c.runtime}, {len(s.Movie.SourceDirectors) > 0, &c.directors}, {len(s.Labels) > 0, &c.labelled},
		} {
			if field.set {
				*field.count++
			}
		}
	}
	for id, c := range byCinema {
		t.Logf("%s %+v", id, *c)
	}
	t.Logf("duration=%s cinemas=%d movies=%d sessions=%d skipped=%d closed=%d film_page_failures=%d requests=%d", time.Since(now).Round(time.Second), summary.Cinemas, summary.Movies, summary.Showtimes, summary.Skipped, summary.Closed, summary.FilmPageFailures, summary.Requests)
}
