package enrichment

import (
	"maps"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
	"messeances/api/internal/tmdb"
)

func TestPublicationBatchIntegration(t *testing.T) {
	pool := upcomingIntegrationPool(t)
	ctx := t.Context()
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	if _, err := schedulepg.NewStore(pool).Replace(ctx, []schedule.Dataset{upcomingProviderDataset(now)}); err != nil {
		t.Fatal(err)
	}
	store := NewPostgresStore(pool)
	version := func() (value int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT version FROM movie_enrichment_state`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	publication := func(provider, id string, tmdbID int64, evaluated time.Time) Publication {
		match := upcomingMatch(evaluated, tmdbID)
		match.SourceProvider, match.SourceMovieID = provider, id
		return Publication{Match: match, Metadata: metadataFromDetails(tmdb.Details{ID: tmdbID, Title: "Film", OriginalTitle: "Film", Runtime: 90}, 0, evaluated)}
	}
	matched := func(provider, id string) (tmdbID int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT coalesce(max(metadata_movie_id),0) FROM movie_matches WHERE source_provider=$1 AND source_movie_id=$2`, provider, id).Scan(&tmdbID); err != nil {
			t.Fatal(err)
		}
		return tmdbID
	}

	// A refused match cancels the whole batch.
	before := version()
	invalid := publication(SourceCGR, "20", 42, now)
	invalid.Metadata.LocalizedTitle = ""
	if err := store.Publish(ctx, publication(SourceUGC, "10", 42, now), invalid); err == nil || matched(SourceUGC, "10") != 0 || version() != before {
		t.Fatalf("err=%v version=%d want=%d", err, version(), before)
	}

	// A batch reconciles the public pages and advances the revision once.
	if err := store.Publish(ctx, publication(SourceUGC, "10", 42, now), publication(SourceCGR, "20", 42, now), publication(SourceWebedia, "20", 42, now), publication(SourceCGR, "21", 42, now), publication(SourceWebedia, "21", 43, now), publication(SourceUGC, "22", 42, now)); err != nil {
		t.Fatal(err)
	}
	var confirmed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public_movie_sources s JOIN public_movies p ON p.id=s.public_movie_id WHERE s.source_provider='ugc' AND s.source_movie_id='10' AND p.confirmed_tmdb_id=42`).Scan(&confirmed); err != nil || confirmed != 1 || version() != before+1 {
		t.Fatalf("confirmed=%d version=%d want=%d err=%v", confirmed, version(), before+1, err)
	}

	// Only the providers using AlloCiné IDs name a film by such an ID, and
	// never when they disagree.
	if ids, err := store.AllocineMatches(ctx, []string{"20", "21", "22", "23"}); err != nil || !maps.Equal(ids, map[string]int64{"20": 42}) {
		t.Fatalf("ids=%v err=%v", ids, err)
	}

	// An administrator's decision taken while a match waited is kept.
	if err := store.UnmatchReview(ctx, SourceUGC, "10", now, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	waiting := publication(SourceUGC, "10", 42, now.Add(30*time.Second))
	waiting.Match.SourceRuntimeMinutes++
	before = version()
	if err := store.Publish(ctx, waiting); err != nil || matched(SourceUGC, "10") != 0 || version() != before {
		t.Fatalf("matched=%d version=%d want=%d err=%v", matched(SourceUGC, "10"), version(), before, err)
	}
	waiting.Match.EvaluatedAt = now.Add(2 * time.Minute)
	if err := store.Publish(ctx, waiting); err != nil || matched(SourceUGC, "10") != 42 {
		t.Fatalf("matched=%d err=%v", matched(SourceUGC, "10"), err)
	}
}
