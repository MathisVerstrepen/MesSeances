package cinedigital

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

// seededSources are the migrations that seed the disabled Ciné Digital sources.
var seededSources = []string{
	"../database/migrations/113_cinedigital_sources.sql",
	"../database/migrations/114_cinedigital_regional_sources.sql",
	"../database/migrations/115_missing_provider_cinemas.sql",
	"../database/migrations/121_vendor_lookup_sources.sql",
}

var seededRow = regexp.MustCompile(`\('cinedigital', '([a-z0-9]+)', '(?:[^']|'')*', '([^']+)', (?:'[0-9]+'|NULL), '((?:[^']|'')*)'::jsonb\)`)

func seeded(t *testing.T) []Source {
	t.Helper()
	var migrations strings.Builder
	for _, path := range seededSources {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("seeded sources migration unavailable")
		}
		migrations.Write(migration)
	}
	var sources []Source
	for _, m := range seededRow.FindAllStringSubmatch(migrations.String(), -1) {
		var params struct {
			Name       string `json:"name"`
			Address    string `json:"address"`
			PostalCode string `json:"postal_code"`
			City       string `json:"city"`
		}
		if err := json.Unmarshal([]byte(strings.ReplaceAll(m[3], "''", "'")), &params); err != nil {
			t.Fatalf("source %s params: %v", m[1], err)
		}
		if m[2] != schedule.CinedigitalWebsite(m[1]) {
			t.Fatalf("source %s website %s", m[1], m[2])
		}
		sources = append(sources, Source{Cinema: m[1], Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City})
	}
	return sources
}

func TestSeededSourcesAreValid(t *testing.T) {
	sources := seeded(t)
	if len(sources) != 4+89+7+14 {
		t.Fatalf("seeded sources=%d", len(sources))
	}
	seen := map[string]bool{}
	for _, s := range sources {
		if !validSource(s) || seen[s.Cinema] {
			t.Fatalf("invalid seeded source %+v", s)
		}
		seen[s.Cinema] = true
	}
}

// This opt-in contract synchronizes the seeded cinemas through proxies without
// publishing anything.
func TestProxySeededSourcesContractIntegration(t *testing.T) {
	path := os.Getenv("CINEDIGITAL_LIVE_PROXY_FILE")
	if path == "" {
		t.Skip("set CINEDIGITAL_LIVE_PROXY_FILE for the seeded sources proxy contract")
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
	ctx, cancel := context.WithTimeout(t.Context(), 9*time.Minute)
	defer cancel()
	dataset, summary, err := Sync(ctx, client, SyncOptions{From: now.In(location).Format(time.DateOnly), Now: now, Sources: seeded(t)})
	if err != nil {
		t.Fatalf("requests=%d: %v", summary.Requests, err)
	}
	if _, err := schedule.PreparePublication(dataset); err != nil {
		t.Fatalf("snapshot cannot be published: %v", err)
	}
	type counts struct{ sessions, booking, posters, silent, labelled int }
	byCinema := map[string]*counts{}
	for _, theater := range dataset.Theaters {
		byCinema[theater.ID] = &counts{}
	}
	rooms := map[string]bool{}
	for _, s := range dataset.Showtimes {
		c := byCinema[s.TheaterID]
		c.sessions++
		if s.BookingURL != "" {
			c.booking++
		}
		if s.Movie.PosterURL != "" {
			c.posters++
		}
		if s.Language == "" {
			c.silent++
		}
		if len(s.Labels) > 0 {
			c.labelled++
		}
		rooms[s.TheaterID+"/"+s.Room] = true
	}
	for id, c := range byCinema {
		t.Logf("%s sessions=%d booking=%d posters=%d silent=%d labelled=%d", id, c.sessions, c.booking, c.posters, c.silent, c.labelled)
	}
	t.Logf("duration=%s cinemas=%d movies=%d sessions=%d skipped=%d requests=%d rooms=%d", time.Since(now).Round(time.Second), summary.Cinemas, summary.Movies, summary.Showtimes, summary.Skipped, summary.Requests, len(rooms))
}
