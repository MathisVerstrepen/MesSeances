package enrichment

import (
	"context"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

// A source that left the schedule before any matcher run evaluated it kept a
// public page of its own. The rerun matches it, and reconciliation merges its
// page into the page of the same TMDB movie.
func TestRerunMatchesSourceThatLeftTheScheduleIntegration(t *testing.T) {
	pool := upcomingIntegrationPool(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	store := NewPostgresStore(pool)
	now := matcherNow
	if _, err := pool.Exec(ctx, `
INSERT INTO public_movies(identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes)
VALUES('megarama','XOT7T','Hunger Games 2 : l''embrasement',146),('ticketingcine','XOT7T','Hunger Games 2 : l''embrasement',146);
INSERT INTO public_movie_sources(source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes)
SELECT identity_anchor_provider,identity_anchor_source_movie_id,id,identity_anchor_provider||'-film-'||identity_anchor_source_movie_id,title,runtime_minutes FROM public_movies;
INSERT INTO screening_history_theaters(id,provider,provider_id,slug,name,address,city,postal_code,city_slug,city_name,passes,last_observed_at)
VALUES('ticketingcine-EMS1','ticketingcine','EMS1','ticketingcine-EMS1','Cinema','Address','Lille','59000','lille','Lille','{}','2026-08-10T10:00:00Z');
INSERT INTO screening_history_showtimes(id,provider_showing_id,service_date,theater_id,movie_provider_id,start_time,end_time,language,provider_version,format,room,booking_url,provider,first_part_duration_minutes,first_seen_at,last_seen_at,source_generated_at,last_generation)
VALUES('ticketingcine-showing-h1','h1','2026-08-10','ticketingcine-EMS1','XOT7T','2026-08-10T16:00:00Z','2026-08-10T18:26:00Z','VF','VF','2D','1','','ticketingcine',0,'2026-08-10T10:00:00Z','2026-08-10T10:00:00Z','2026-08-10T10:00:00Z',1)`); err != nil {
		t.Fatal(err)
	}
	details := tmdb.Details{ID: 101299, Title: "Hunger Games : L'Embrasement", OriginalTitle: "The Hunger Games: Catching Fire", Runtime: 146}
	peer := Match{SourceProvider: SourceMegarama, SourceMovieID: "XOT7T", MetadataProvider: ProviderTMDB, Status: StatusMatched, MetadataMovieID: details.ID, Score: 1, NormalizedSourceTitle: NormalizeTitle("Hunger Games 2 : l'embrasement"), SourceRuntimeMinutes: 146, Candidates: []Candidate{}, EvaluatedAt: now, RetryAfter: now.Add(metadataTTL)}
	if err := store.Publish(ctx, Publication{Match: peer, Metadata: metadataFromDetails(details, 146, now)}); err != nil {
		t.Fatal(err)
	}

	provider := &fakeProvider{}
	summary, err := NewRerunService(store, NewMatcher(store, provider, func() time.Time { return now }), nil).Rerun(ctx)
	if err != nil || summary != (RerunSummary{Processed: 1, Matched: 1}) || provider.searches != 0 || provider.detailCalls != 0 {
		t.Fatalf("summary=%+v err=%v searches=%d details=%d", summary, err, provider.searches, provider.detailCalls)
	}
	var status string
	var tmdbID int64
	if err := pool.QueryRow(ctx, `SELECT status, metadata_movie_id FROM movie_matches WHERE source_provider='ticketingcine' AND source_movie_id='XOT7T'`).Scan(&status, &tmdbID); err != nil || status != StatusMatched || tmdbID != details.ID {
		t.Fatalf("status=%q tmdb=%d err=%v", status, tmdbID, err)
	}
	var page int64
	if err := pool.QueryRow(ctx, `SELECT id FROM public_movies WHERE redirect_to_id IS NULL AND confirmed_tmdb_id=$1`, details.ID).Scan(&page); err != nil {
		t.Fatal(err)
	}
	var sourcePages, activePages, redirected int
	if err := pool.QueryRow(ctx, `SELECT
    (SELECT count(*) FROM public_movie_sources WHERE source_movie_id='XOT7T' AND public_movie_id=$1),
    (SELECT count(*) FROM public_movies WHERE redirect_to_id IS NULL),
    (SELECT count(*) FROM public_movies WHERE redirect_to_id=$1)`, page).Scan(&sourcePages, &activePages, &redirected); err != nil || sourcePages != 2 || activePages != 1 || redirected != 1 {
		t.Fatalf("page=%d sources on page=%d active pages=%d redirected=%d err=%v", page, sourcePages, activePages, redirected, err)
	}
}
