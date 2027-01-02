package cotecine

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

// seededSources are the migrations that seed the disabled Cotecine sources.
var seededSources = []string{
	"../database/migrations/088_cotecine_sources.sql",
	"../database/migrations/111_paris_area_sources.sql",
	"../database/migrations/112_cotecine_ticketing_sources.sql",
	"../database/migrations/115_missing_provider_cinemas.sql",
	"../database/migrations/122_vendor_lookup_sources.sql",
	"../database/migrations/134_cafe_des_images_cotecine.sql",
}

// movedSources moves the cinemas that left Cotecine to another provider.
const movedSources = "../database/migrations/102_cotecine_moved_cinemas.sql"

var (
	seededRow = regexp.MustCompile(`\('cotecine', '([0-9]+)', '(?:[^']|'')*', '([^']+)', '[0-9]+', '((?:[^']|'')*)'::jsonb\)`)
	movedRow  = regexp.MustCompile(`\('(?:webedia|ticketingcine)', '[A-Z0-9]+', '(?:[^']|'')*', '[^']+', '[0-9]+', '([0-9]+)'\)`)
)

// seeded reads the seeded sources still served by Cotecine.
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
	moves, err := os.ReadFile(movedSources)
	if err != nil {
		t.Fatal("moved sources migration unavailable")
	}
	moved := map[string]bool{}
	for _, m := range movedRow.FindAllStringSubmatch(string(moves), -1) {
		moved[m[1]] = true
	}
	if len(moved) != 5 {
		t.Fatalf("moved sources=%d", len(moved))
	}
	var sources []Source
	for _, m := range seededRow.FindAllStringSubmatch(migrations.String(), -1) {
		if moved[m[1]] {
			delete(moved, m[1])
			continue
		}
		var params struct {
			Name          string   `json:"name"`
			Address       string   `json:"address"`
			PostalCode    string   `json:"postal_code"`
			City          string   `json:"city"`
			Mode          string   `json:"mode"`
			ExcludedFilms []string `json:"excluded_films"`
			ProgrammePage bool     `json:"programme_page"`
		}
		if err := json.Unmarshal([]byte(strings.ReplaceAll(m[3], "''", "'")), &params); err != nil {
			t.Fatalf("source %s params: %v", m[1], err)
		}
		// Migration 128 makes the connector read the page of Le Grand Rex.
		params.ProgrammePage = m[1] == "577"
		sources = append(sources, Source{TheaterID: m[1], Website: m[2], Name: params.Name, Address: params.Address, PostalCode: params.PostalCode, City: params.City, Mode: params.Mode, ExcludedFilms: params.ExcludedFilms, ProgrammePage: params.ProgrammePage})
	}
	if len(moved) != 0 {
		t.Fatal("a moved source was never seeded")
	}
	return sources
}

func TestSeededSourcesAreValid(t *testing.T) {
	sources := seeded(t)
	if len(sources) != 24-5+1+8+19+4+1 {
		t.Fatalf("seeded sources=%d", len(sources))
	}
	for i, s := range sources {
		if !validSource(s) {
			t.Fatalf("invalid seeded source %+v", s)
		}
		for _, o := range sources[:i] {
			if o.TheaterID == s.TheaterID || o.Website == s.Website {
				t.Fatalf("duplicate seeded source %s", s.TheaterID)
			}
		}
	}
}

// cachingGetter answers a repeated request from memory, so that the combined
// snapshot does not fetch every cinema a second time.
type cachingGetter struct {
	Getter
	answers sync.Map
}

func (g *cachingGetter) get(key string, fetch func() ([]byte, error)) ([]byte, error) {
	if body, ok := g.answers.Load(key); ok {
		return body.([]byte), nil
	}
	body, err := fetch()
	if err == nil {
		g.answers.Store(key, body)
	}
	return body, err
}

func (g *cachingGetter) Programme(ctx context.Context, website string) ([]byte, error) {
	return g.get("programme "+website, func() ([]byte, error) { return g.Getter.Programme(ctx, website) })
}

func (g *cachingGetter) Ticketing(ctx context.Context, website string) ([]byte, error) {
	return g.get("ticketing "+website, func() ([]byte, error) { return g.Getter.Ticketing(ctx, website) })
}

func (g *cachingGetter) Booking(ctx context.Context, website, booking string) ([]byte, error) {
	return g.get(booking, func() ([]byte, error) { return g.Getter.Booking(ctx, website, booking) })
}

func (g *cachingGetter) Poster(ctx context.Context, poster string) error {
	_, err := g.get(poster, func() ([]byte, error) { return nil, g.Getter.Poster(ctx, poster) })
	return err
}

func (g *cachingGetter) TicketingDays(ctx context.Context, website, film string) ([]byte, error) {
	return g.get(website+" "+film, func() ([]byte, error) { return g.Getter.TicketingDays(ctx, website, film) })
}

func (g *cachingGetter) TicketingSessions(ctx context.Context, website, film, day string) ([]byte, error) {
	return g.get(website+" "+film+" "+day, func() ([]byte, error) { return g.Getter.TicketingSessions(ctx, website, film, day) })
}

// This opt-in contract synchronizes every seeded cinema through proxies, one
// snapshot per cinema then a combined one, without publishing anything.
func TestProxySeededSourcesContractIntegration(t *testing.T) {
	path := os.Getenv("COTECINE_LIVE_PROXY_FILE")
	if path == "" {
		t.Skip("set COTECINE_LIVE_PROXY_FILE for the seeded sources proxy contract")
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
	sources := seeded(t)
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal("timezone unavailable")
	}
	now := time.Now()
	from := now.In(location).Format(time.DateOnly)
	client, err := NewClient(ClientConfig{Proxies: proxies, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal("client unavailable")
	}
	getter := &cachingGetter{Getter: client}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Minute)
	defer cancel()
	results, err := parallel.MapOrdered(ctx, sources, parallel.Options{Workers: workers}, func(ctx context.Context, source Source) (bool, error) {
		started := time.Now()
		dataset, summary, err := Sync(ctx, getter, SyncOptions{From: from, Now: now, Sources: []Source{source}})
		if err != nil {
			t.Errorf("cinema %s: %v", source.TheaterID, err)
			return false, nil
		}
		rooms, formats := map[string]int{}, map[schedule.Format]int{}
		for _, x := range dataset.Showtimes {
			rooms[x.Room]++
			formats[x.Format]++
		}
		if source.ProgrammePage && (summary.ProgrammePageFailures != 0 || len(rooms) < 2) {
			t.Errorf("cinema %s: programme page failures=%d rooms=%v", source.TheaterID, summary.ProgrammePageFailures, rooms)
		}
		t.Logf("cinema %s (%s) movies=%d sessions=%d skipped=%d rooms=%v formats=%v in %s", source.TheaterID, dataset.Theaters[0].Name, summary.Movies, summary.Showtimes, summary.Skipped, rooms, formats, time.Since(started).Round(time.Second))
		return true, nil
	})
	if err != nil || slices.Contains(results, false) {
		t.Fatalf("a cinema failed: %v", err)
	}
	dataset, summary, err := Sync(ctx, getter, SyncOptions{From: from, Now: now, Sources: sources})
	if err != nil {
		t.Fatalf("combined requests=%d: %v", summary.Requests, err)
	}
	if _, err := schedule.PreparePublication(dataset); err != nil {
		t.Fatalf("combined snapshot cannot be published: %v", err)
	}
	t.Logf("combined cinemas=%d movies=%d conflicts=%d sessions=%d skipped=%d requests=%d", summary.Cinemas, summary.Movies, summary.MovieConflicts, summary.Showtimes, summary.Skipped, summary.Requests)
}
