package enrichment

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
	"messeances/api/internal/tmdb"
)

// TMDB lists a film after its sources were grouped: other sources made its TMDB
// page meanwhile. The group's primary left the schedule and one member was
// rejected, which no single-source decision can bring to that page.
func TestMatchLocalMovieGroupIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)

	const tmdbID int64 = 1862125
	location, _ := time.LoadLocation(schedule.Timezone)
	start := time.Date(2026, 8, 24, 18, 0, 0, 0, location)
	now := time.Date(2026, 8, 23, 12, 0, 0, 123456000, time.UTC)
	dataset := func(ids ...string) schedule.Dataset {
		result := schedule.Dataset{
			SchemaVersion: schedule.SchemaVersion, Provider: schedule.ProviderUGC, Scope: schedule.ScopeAll, GeneratedAt: now, Timezone: schedule.Timezone,
			Window: schedule.Window{From: "2026-08-24", Through: "2026-08-24"},
			Theaters: []schedule.TheaterRecord{{
				Provider: schedule.ProviderUGC, ID: "ugc-1", ProviderID: "1", Slug: "ugc-1", Name: "Cinéma test", Address: "1 rue test", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-24"}, AcceptedPasses: []string{"UGC_ILLIMITE"},
			}},
		}
		for index, id := range ids {
			showingID := "10" + id
			begins := start.Add(time.Duration(index) * time.Hour)
			result.Showtimes = append(result.Showtimes, schedule.ShowtimeRecord{
				Provider: schedule.ProviderUGC, ID: "ugc-showing-" + showingID, ProviderShowingID: showingID, ServiceDate: "2026-08-24", TheaterID: "ugc-1",
				Movie:     schedule.MovieRecord{Provider: schedule.ProviderUGC, ProviderID: id, Slug: "ugc-film-" + id, Title: "Dernier coup de chapeau", RuntimeMinutes: 40},
				StartTime: begins, EndTime: begins.Add(40 * time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: schedule.Format2D, Room: "1", BookingURL: "https://www.ugc.fr/reservationSeances.html?id=" + showingID,
			})
		}
		return result
	}
	pgStore := schedulepg.NewStore(pool)
	if _, err := pgStore.Replace(ctx, []schedule.Dataset{dataset("20", "21", "22", "23", "24")}); err != nil {
		t.Fatalf("publish fixtures failed: %v", err)
	}
	store := NewPostgresStore(pool)
	provider := &reviewProviderStub{details: tmdb.Details{ID: tmdbID, Title: "Dernier coup de chapeau", OriginalTitle: "Dernier coup de chapeau", Runtime: 40, Genres: []string{"Animation"}}}
	clock := now.Add(time.Hour)
	service := NewReviewService(store, provider, func() time.Time { return clock })
	for _, id := range []string{"21", "24"} {
		if err := service.Reject(ctx, SourceUGC, id); err != nil {
			t.Fatalf("reject %s failed: %v", id, err)
		}
	}
	primary := LocalMovieSource{SourceProvider: SourceUGC, SourceMovieID: "20"}
	group, err := store.MergeLocalMovies(ctx, []LocalMovieSource{primary, {SourceProvider: SourceUGC, SourceMovieID: "21"}, {SourceProvider: SourceUGC, SourceMovieID: "22"}}, primary)
	if err != nil {
		t.Fatalf("group fixtures failed: %v", err)
	}
	if err := service.Approve(ctx, SourceUGC, "23", tmdbID); err != nil {
		t.Fatalf("approve fixture failed: %v", err)
	}
	if _, err := pgStore.Replace(ctx, []schedule.Dataset{dataset("21", "22", "23", "24")}); err != nil {
		t.Fatalf("publish without the primary failed: %v", err)
	}
	page := func(id string) (result int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, "SELECT public_movie_id FROM public_movie_sources WHERE source_provider='ugc' AND source_movie_id=$1", id).Scan(&result); err != nil {
			t.Fatalf("read page of %s failed: %v", id, err)
		}
		return result
	}
	groupPage, tmdbPage := page("20"), page("23")
	if groupPage == tmdbPage || page("22") != groupPage {
		t.Fatalf("fixtures share a page group=%d tmdb=%d", groupPage, tmdbPage)
	}

	if err := service.MatchGroup(ctx, "local-film-999999", tmdbID); !errors.Is(err, ErrLocalMovieNotFound) {
		t.Fatalf("missing group err=%v", err)
	}
	if err := service.MatchGroup(ctx, group.LocalMovieID, tmdbID); err != nil {
		t.Fatalf("match group failed: %v", err)
	}
	survivor := page("23")
	for _, id := range []string{"20", "21", "22"} {
		if page(id) != survivor {
			t.Fatalf("source %s page=%d survivor=%d", id, page(id), survivor)
		}
		var status, origin string
		var movieID int64
		if err := pool.QueryRow(ctx, "SELECT status, decision_origin, metadata_movie_id FROM movie_matches WHERE source_provider='ugc' AND source_movie_id=$1", id).Scan(&status, &origin, &movieID); err != nil || status != StatusMatched || origin != DecisionOriginAdmin || movieID != tmdbID {
			t.Fatalf("source %s status=%s origin=%s movie=%d err=%v", id, status, origin, movieID, err)
		}
	}
	for _, former := range []int64{groupPage, tmdbPage} {
		var target int64
		if err := pool.QueryRow(ctx, "SELECT COALESCE(redirect_to_id, id) FROM public_movies WHERE id=$1", former).Scan(&target); err != nil || target != survivor {
			t.Fatalf("page %d leads to %d, want %d err=%v", former, target, survivor, err)
		}
	}
	var groups int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM local_movie_groups WHERE id=$1", group.ID).Scan(&groups); err != nil || groups != 0 {
		t.Fatalf("group remains count=%d err=%v", groups, err)
	}

	// A rejected source outside any group joins the page through a correction.
	items, err := service.Pending(ctx, PendingMatchFilterRejected, "", 20, 0)
	if err != nil || len(items) != 1 || items[0].SourceMovieID != "24" || items[0].UpdatedAt == nil {
		t.Fatalf("rejected items=%+v err=%v", items, err)
	}
	if err := service.Correct(ctx, SourceUGC, "24", tmdbID, items[0].UpdatedAt.Add(-time.Second)); !errors.Is(err, ErrReviewConflict) {
		t.Fatalf("stale correction err=%v", err)
	}
	clock = clock.Add(time.Hour)
	if err := service.Correct(ctx, SourceUGC, "24", tmdbID, *items[0].UpdatedAt); err != nil {
		t.Fatalf("correct rejected source failed: %v", err)
	}
	if page("24") != survivor {
		t.Fatalf("corrected page=%d survivor=%d", page("24"), survivor)
	}
}
