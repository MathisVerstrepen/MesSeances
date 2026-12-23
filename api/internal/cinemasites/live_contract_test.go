package cinemasites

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

const seededSources = "../database/migrations/123_cinema_sites_sources.sql"

var seededRow = regexp.MustCompile(`\('cinemasites', '([a-z0-9-]+)', '(?:[^']|'')*', '([^']+)', '[0-9]+', '((?:[^']|'')*)'::jsonb\)`)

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
		}
		if err := json.Unmarshal([]byte(strings.ReplaceAll(m[3], "''", "'")), &params); err != nil {
			t.Fatalf("source %s params: %v", m[1], err)
		}
		sources = append(sources, Source{Cinema: m[1], Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City})
	}
	return sources
}

// Every reader has a seeded cinema, and every seeded cinema a reader.
func TestSeededSourcesAreValid(t *testing.T) {
	sources := seeded(t)
	if len(sources) != len(readers) {
		t.Fatalf("seeded sources=%d readers=%d", len(sources), len(readers))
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
	path := os.Getenv("CINEMASITES_LIVE_PROXY_FILE")
	if path == "" {
		t.Skip("set CINEMASITES_LIVE_PROXY_FILE for the seeded sources proxy contract")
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
	type counts struct{ sessions, booking, version, runtime, directors, year, overview, labelled int }
	byCinema, formats, versions := map[string]*counts{}, map[schedule.Format]int{}, map[string]int{}
	for _, theater := range dataset.Theaters {
		byCinema[theater.ID] = &counts{}
	}
	for _, s := range dataset.Showtimes {
		c := byCinema[s.TheaterID]
		c.sessions++
		formats[s.Format]++
		versions[s.ProviderVersion]++
		for _, field := range []struct {
			set   bool
			count *int
		}{
			{s.BookingURL != "", &c.booking}, {s.Language != "", &c.version}, {s.Movie.RuntimeMinutes > 0, &c.runtime}, {len(s.Movie.SourceDirectors) > 0, &c.directors},
			{s.Movie.SourceYear > 0, &c.year}, {s.Movie.Overview != "", &c.overview}, {len(s.Labels) > 0, &c.labelled},
		} {
			if field.set {
				*field.count++
			}
		}
	}
	for id, c := range byCinema {
		t.Logf("%s %+v", id, *c)
	}
	t.Logf("formats=%v versions=%v", formats, versions)
	t.Logf("duration=%s cinemas=%d movies=%d sessions=%d film_page_failures=%d requests=%d", time.Since(now).Round(time.Second), summary.Cinemas, summary.Movies, summary.Showtimes, summary.FilmPageFailures, summary.Requests)
}
