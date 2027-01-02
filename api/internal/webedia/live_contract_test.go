package webedia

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

// seededSources are the migrations that seed the disabled Webedia sources.
var seededSources = []string{
	"../database/migrations/087_webedia_sources.sql",
	"../database/migrations/102_cotecine_moved_cinemas.sql",
	"../database/migrations/111_paris_area_sources.sql",
	"../database/migrations/115_missing_provider_cinemas.sql",
	"../database/migrations/122_vendor_lookup_sources.sql",
	"../database/migrations/135_star_cinesar_webedia.sql",
	"../database/migrations/136_luxor_webedia.sql",
}

// This opt-in contract synchronizes every seeded cinema through proxies, one
// snapshot per cinema then combined, without publishing anything.
func TestProxySeededSourcesContractIntegration(t *testing.T) {
	path := os.Getenv("WEBEDIA_LIVE_PROXY_FILE")
	if path == "" {
		t.Skip("set WEBEDIA_LIVE_PROXY_FILE for the seeded sources proxy contract")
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
	var sources []Source
	for _, path := range seededSources {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("seeded sources migration unavailable")
		}
		for _, m := range regexp.MustCompile(`\('webedia', '([A-Z0-9]{5})', '(?:[^']|'')*', '([^']+)'`).FindAllStringSubmatch(string(migration), -1) {
			sources = append(sources, Source{TheaterID: m[1], Origin: m[2]})
		}
	}
	if len(sources) == 0 {
		t.Fatal("no seeded cinema")
	}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal("timezone unavailable")
	}
	now := time.Now()
	from := now.In(location).Format(time.DateOnly)
	var failed, empty atomic.Int32
	_, err = parallel.MapOrdered(t.Context(), sources, parallel.Options{Workers: 8}, func(ctx context.Context, source Source) (struct{}, error) {
		client, err := NewClient(ClientConfig{Proxies: proxies, Timeout: 30 * time.Second})
		if err != nil {
			return struct{}{}, err
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		_, summary, err := Sync(ctx, client, SyncOptions{From: from, Now: now, Sources: []Source{source}})
		if errors.Is(err, schedule.ErrDatasetValidation) {
			// A cinema without any programme cannot form a snapshot alone.
			if st, fetchErr := fetchSite(ctx, client, source, from, now.AddDate(0, 0, maxWindowDays).Format(time.DateOnly), location); fetchErr == nil && len(st.program) == 0 {
				empty.Add(1)
				return struct{}{}, nil
			}
		}
		if err != nil {
			failed.Add(1)
			t.Errorf("site %s requests=%d: %v", source.TheaterID, summary.Requests, err)
			return struct{}{}, nil
		}
		t.Logf("site %s movies=%d sessions=%d skipped=%d", source.TheaterID, summary.Movies, summary.Showtimes, summary.Skipped)
		return struct{}{}, nil
	})
	if err != nil {
		t.Fatal("client unavailable")
	}
	t.Logf("sites=%d failed=%d empty=%d", len(sources), failed.Load(), empty.Load())
	if failed.Load() > 0 {
		return
	}
	client, err := NewClient(ClientConfig{Proxies: proxies, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal("client unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	dataset, summary, err := Sync(ctx, client, SyncOptions{From: from, Now: now, Sources: sources})
	if err != nil {
		t.Fatalf("combined requests=%d: %v", summary.Requests, err)
	}
	if _, err := schedule.PreparePublication(dataset); err != nil {
		t.Fatalf("combined snapshot cannot be published: %v", err)
	}
	t.Logf("combined cinemas=%d movies=%d conflicts=%d sessions=%d skipped=%d requests=%d", summary.Cinemas, summary.Movies, summary.MovieConflicts, summary.Showtimes, summary.Skipped, summary.Requests)
}
