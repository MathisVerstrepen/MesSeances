package enrichment

import (
	"context"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
	"messeances/api/internal/tmdb"
)

func TestDecisionOriginAndUpcomingHomonymsIntegration(t *testing.T) {
	pool := upcomingIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := NewPostgresStore(pool)
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	if _, err := schedulepg.NewStore(pool).Replace(ctx, []schedule.Dataset{upcomingProviderDataset(now)}); err != nil {
		t.Fatal(err)
	}

	metadata := metadataFromDetails(tmdb.Details{ID: 42, Title: "Provider title", OriginalTitle: "Provider title", ReleaseDate: "2010-01-01", Runtime: 90, Genres: []string{}}, 0, now)
	origin := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, "SELECT decision_origin FROM movie_matches WHERE source_provider='ugc' AND source_movie_id='10'").Scan(&value); err != nil {
			t.Fatal(err)
		}
		loaded, found, err := store.Match(ctx, SourceUGC, "10", ProviderTMDB)
		if err != nil || !found || loaded.DecisionOrigin != value {
			t.Fatalf("loaded=%+v found=%v err=%v column=%s", loaded, found, err, value)
		}
		return value
	}
	match := upcomingMatch(now, 42)
	if err := store.Publish(ctx, Publication{Match: match, Metadata: metadata}); err != nil || origin() != DecisionOriginAutomatic {
		t.Fatalf("automatic publication err=%v", err)
	}
	// A metadata refresh republishes the loaded decision and keeps its origin.
	match.DecisionOrigin, match.EvaluatedAt = DecisionOriginAdmin, now.Add(time.Minute)
	if err := store.Publish(ctx, Publication{Match: match, Metadata: metadata}); err != nil || origin() != DecisionOriginAdmin {
		t.Fatalf("refreshed admin decision err=%v", err)
	}
	match.DecisionOrigin, match.EvaluatedAt = DecisionOriginAutomatic, now.Add(2*time.Minute)
	if err := store.Publish(ctx, Publication{Match: match, Metadata: metadata}); err != nil || origin() != DecisionOriginAutomatic {
		t.Fatalf("re-evaluated decision err=%v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE movie_matches SET decision_origin='reviewer'"); err == nil {
		t.Fatal("unknown decision origin accepted")
	}

	release := func(id int64, title string) Metadata {
		return metadataFromDetails(tmdb.Details{ID: id, Title: title, OriginalTitle: title + " (VO)", Runtime: 95, Genres: []string{}}, 0, now)
	}
	publication := UpcomingPublication{CompletedAt: now, Window: schedule.UpcomingWindow(now),
		Metadata: []Metadata{release(51, "Sortie d'octobre"), release(52, "Sortie de novembre"), release(53, "Sortie exclue")},
		Releases: []UpcomingRelease{upcomingTestRelease(51, "2026-10-07", true), upcomingTestRelease(52, "2026-11-04", true), upcomingTestRelease(53, "2026-11-11", true)}}
	if err := store.PublishUpcoming(ctx, publication); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetUpcomingDecision(ctx, 53, UpcomingDecisionUpdate{Decision: "excluded", ExpectedRevision: 1}, now); err != nil {
		t.Fatal(err)
	}
	titles, err := store.RecentUpcomingTitles(ctx, time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC))
	want := []UpcomingTitle{{TMDBID: 51, Title: "Sortie d'octobre", OriginalTitle: "Sortie d'octobre (VO)", FrenchReleaseDate: "2026-10-07"}, {TMDBID: 52, Title: "Sortie de novembre", OriginalTitle: "Sortie de novembre (VO)", FrenchReleaseDate: "2026-11-04"}}
	if err != nil || len(titles) != len(want) || titles[0] != want[0] || titles[1] != want[1] {
		t.Fatalf("titles=%+v err=%v", titles, err)
	}
	if titles, err := store.RecentUpcomingTitles(ctx, time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC)); err != nil || len(titles) != 1 || titles[0].TMDBID != 52 {
		t.Fatalf("recent titles=%+v err=%v", titles, err)
	}
}

func TestRecentConfirmedMatchesIntegration(t *testing.T) {
	pool := upcomingIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := NewPostgresStore(pool)
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	if _, err := schedulepg.NewStore(pool).Replace(ctx, []schedule.Dataset{upcomingProviderDataset(now)}); err != nil {
		t.Fatal(err)
	}
	metadata := metadataFromDetails(tmdb.Details{ID: 42, Title: "Provider title", OriginalTitle: "Provider title", Runtime: 90, Genres: []string{}}, 0, now)
	if err := store.Publish(ctx, Publication{Match: upcomingMatch(now, 42), Metadata: metadata}); err != nil {
		t.Fatal(err)
	}
	// Source sightings use the database clock.
	var seen time.Time
	if err := pool.QueryRow(ctx, "SELECT last_seen_at FROM public_movie_sources WHERE source_provider='ugc' AND source_movie_id='10'").Scan(&seen); err != nil {
		t.Fatal(err)
	}
	matches, err := store.RecentConfirmedMatches(ctx, seen)
	want := ReusableMetadataMatch{SourceProvider: SourceUGC, NormalizedSourceTitle: NormalizeTitle("Provider title"), SourceRuntimeMinutes: 90, MetadataMovieID: 42, Score: 1}
	if err != nil || len(matches) != 1 || matches[0] != want {
		t.Fatalf("matches=%+v err=%v", matches, err)
	}
	if matches, err := store.RecentConfirmedMatches(ctx, seen.Add(time.Microsecond)); err != nil || len(matches) != 0 {
		t.Fatalf("stale matches=%+v err=%v", matches, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE movie_matches SET source_runtime_minutes=0"); err != nil {
		t.Fatal(err)
	}
	if matches, err := store.RecentConfirmedMatches(ctx, seen); err != nil || len(matches) != 0 {
		t.Fatalf("runtime-less matches=%+v err=%v", matches, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE movie_matches SET source_runtime_minutes=90, status='review_required', metadata_movie_id=NULL, score=NULL"); err != nil {
		t.Fatal(err)
	}
	if matches, err := store.RecentConfirmedMatches(ctx, seen); err != nil || len(matches) != 0 {
		t.Fatalf("unresolved matches=%+v err=%v", matches, err)
	}
}
