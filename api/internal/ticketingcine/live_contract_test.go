package ticketingcine

import (
	"context"
	"errors"
	"os"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

// seededSources are the migrations that seed the disabled TicketingCiné sources.
var seededSources = []string{
	"../database/migrations/085_ticketingcine_sources.sql",
	"../database/migrations/097_ticketingcine_enumerated_sources.sql",
	"../database/migrations/102_cotecine_moved_cinemas.sql",
	"../database/migrations/115_missing_provider_cinemas.sql",
}

// This opt-in contract synchronizes every seeded site through proxies, one
// snapshot per site, without publishing anything. It reports each site that
// would fail once enabled.
func TestProxySeededSourcesContractIntegration(t *testing.T) {
	path := os.Getenv("TICKETINGCINE_LIVE_PROXY_FILE")
	if path == "" {
		t.Skip("set TICKETINGCINE_LIVE_PROXY_FILE for the seeded sources proxy contract")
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
	var sites [][]string
	for _, path := range seededSources {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("seeded sources migration unavailable")
		}
		for _, site := range regexp.MustCompile(`'(EMS[0-9]{4})'`).FindAllStringSubmatch(string(migration), -1) {
			// Migration 110 dropped this duplicate of a Cinéode cinema.
			if site[1] != "EMS0791" {
				sites = append(sites, site)
			}
		}
	}
	if len(sites) == 0 {
		t.Fatal("no seeded site")
	}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal("timezone unavailable")
	}
	now := time.Now()
	var failed, empty atomic.Int32
	_, err = parallel.MapOrdered(t.Context(), sites, parallel.Options{Workers: 4}, func(ctx context.Context, match []string) (struct{}, error) {
		site := match[1]
		client, err := NewClient(ClientConfig{Proxies: proxies, Timeout: 20 * time.Second})
		if err != nil {
			return struct{}{}, err
		}
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		dataset, summary, err := Sync(ctx, client, SyncOptions{From: now.In(location).Format(time.DateOnly), Now: now, Sources: []Source{{SiteID: site}}})
		if errors.Is(err, schedule.ErrDatasetValidation) && summary.Movies == 0 {
			// A cinema without any programme cannot form a snapshot alone.
			empty.Add(1)
			t.Logf("site %s has no programme", site)
			return struct{}{}, nil
		}
		if err != nil {
			failed.Add(1)
			t.Errorf("site %s requests=%d: %v", site, summary.Requests, err)
			return struct{}{}, nil
		}
		t.Logf("site %s movies=%d sessions=%d", site, summary.Movies, len(dataset.Showtimes))
		return struct{}{}, nil
	})
	if err != nil {
		t.Fatal("client unavailable")
	}
	t.Logf("sites=%d failed=%d empty=%d", len(sites), failed.Load(), empty.Load())
	if failed.Load() > 0 {
		return
	}
	// National films are shared across sites, so the combined snapshot also
	// checks that their metadata agree.
	sources := make([]Source, len(sites))
	for i, match := range sites {
		sources[i] = Source{SiteID: match[1]}
	}
	client, err := NewClient(ClientConfig{Proxies: proxies, Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal("client unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	_, summary, err := Sync(ctx, client, SyncOptions{From: now.In(location).Format(time.DateOnly), Now: now, Sources: sources})
	if err != nil {
		t.Fatalf("combined requests=%d: %v", summary.Requests, err)
	}
	t.Logf("combined cinemas=%d movies=%d conflicts=%d sessions=%d requests=%d", summary.Cinemas, summary.Movies, summary.MovieConflicts, summary.Showtimes, summary.Requests)
}
