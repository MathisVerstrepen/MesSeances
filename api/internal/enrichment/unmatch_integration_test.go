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

func TestUnmatchIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool := dbtest.Pool(t)

	location, _ := time.LoadLocation(schedule.Timezone)
	start := time.Date(2026, 8, 24, 18, 0, 0, 0, location)
	fixtureNow := time.Date(2026, 8, 23, 12, 0, 0, 123456000, time.UTC)
	dataset := schedule.Dataset{
		SchemaVersion: schedule.SchemaVersion,
		Provider:      schedule.ProviderUGC,
		Scope:         schedule.ScopeAll,
		GeneratedAt:   fixtureNow,
		Timezone:      schedule.Timezone,
		Window:        schedule.Window{From: "2026-08-24", Through: "2026-08-24"},
		Theaters: []schedule.TheaterRecord{{
			Provider: schedule.ProviderUGC, ID: "ugc-1", ProviderID: "1", Slug: "ugc-1", Name: "Cinéma test", Address: "1 rue test", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-24"}, AcceptedPasses: []string{"UGC_ILLIMITE"},
		}},
	}
	for index, movie := range []struct{ id, title string }{{"10", "LE CID (COMEDIE-FRANCAISE)"}, {"11", "LE CID"}, {"12", "RUY BLAS (COMEDIE-FRANCAISE)"}} {
		showingID := "10" + movie.id
		dataset.Showtimes = append(dataset.Showtimes, schedule.ShowtimeRecord{
			Provider: schedule.ProviderUGC, ID: "ugc-showing-" + showingID, ProviderShowingID: showingID, ServiceDate: "2026-08-24", TheaterID: "ugc-1",
			Movie:     schedule.MovieRecord{Provider: schedule.ProviderUGC, ProviderID: movie.id, Slug: "ugc-film-" + movie.id, Title: movie.title, RuntimeMinutes: 140},
			StartTime: start.Add(time.Duration(index) * time.Hour), EndTime: start.Add(time.Duration(index)*time.Hour + 140*time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: schedule.Format2D, Room: "1", BookingURL: "https://www.ugc.fr/reservationSeances.html?id=" + showingID,
		})
	}
	pgStore := schedulepg.NewStore(pool)
	if _, err := pgStore.Replace(ctx, []schedule.Dataset{dataset}); err != nil {
		t.Fatalf("publish unmatch fixtures failed: %v", err)
	}

	store := NewPostgresStore(pool)
	older := Metadata{Provider: ProviderTMDB, ProviderMovieID: 1341468, Locale: LocaleFrench, ProviderTitle: "Le Cid", LocalizedTitle: "Le Cid", ReleaseDate: "2021-06-07", RuntimeMinutes: 138, Genres: []string{"Drame"}, FetchedAt: fixtureNow, RefreshAfter: fixtureNow.Add(metadataTTL)}
	for _, id := range []string{"10", "11"} {
		title := map[string]string{"10": "LE CID (COMEDIE-FRANCAISE)", "11": "LE CID"}[id]
		match := Match{SourceProvider: SourceUGC, SourceMovieID: id, MetadataProvider: ProviderTMDB, Status: StatusMatched, MetadataMovieID: 1341468, Score: .98, NormalizedSourceTitle: NormalizeTitle(title), SourceRuntimeMinutes: 140, Candidates: []Candidate{{ID: 1341468, Title: "Le Cid", Score: .98}}, EvaluatedAt: fixtureNow, RetryAfter: fixtureNow.Add(metadataTTL)}
		if err := store.Publish(ctx, Publication{Match: match, Metadata: older}); err != nil {
			t.Fatalf("publish matched fixture %s failed: %v", id, err)
		}
	}
	if err := store.SaveDecision(ctx, Match{SourceProvider: SourceUGC, SourceMovieID: "12", MetadataProvider: ProviderTMDB, Status: StatusReviewRequired, NormalizedSourceTitle: NormalizeTitle("RUY BLAS (COMEDIE-FRANCAISE)"), SourceRuntimeMinutes: 140, Candidates: []Candidate{}, EvaluatedAt: fixtureNow, RetryAfter: fixtureNow.Add(decisionTTL)}); err != nil {
		t.Fatalf("save review fixture failed: %v", err)
	}

	items, err := store.PendingMatches(ctx, PendingMatchFilterMatched, "", 20, 0)
	if err != nil || len(items) != 2 {
		t.Fatalf("matched items=%+v err=%v", items, err)
	}
	var token time.Time
	for _, item := range items {
		if item.SourceMovieID == "10" && item.UpdatedAt != nil {
			token = *item.UpdatedAt
		}
	}
	if token.IsZero() {
		t.Fatal("optimistic token missing")
	}
	before, beforeRevision, err := pgStore.Load(ctx)
	if err != nil {
		t.Fatalf("load catalog before unmatch failed: %v", err)
	}
	if publicSourceID(before, schedule.ProviderUGC, "10") != publicSourceID(before, schedule.ProviderUGC, "11") {
		t.Fatal("matched fixtures are not grouped")
	}

	unmatchNow := fixtureNow.Add(2 * time.Hour)
	service := NewReviewService(store, nil, func() time.Time { return unmatchNow })
	if err := service.Unmatch(ctx, SourceUGC, "10", token.Add(-time.Nanosecond)); !errors.Is(err, ErrReviewConflict) {
		t.Fatalf("stale token err=%v", err)
	}
	if err := service.Unmatch(ctx, SourceUGC, "12", token); !errors.Is(err, ErrReviewConflict) {
		t.Fatalf("unmatched source err=%v", err)
	}
	if err := service.Unmatch(ctx, SourceUGC, "404", token); !errors.Is(err, ErrReviewNotFound) {
		t.Fatalf("missing source err=%v", err)
	}
	if err := service.Unmatch(ctx, SourceUGC, "10", token); err != nil {
		t.Fatalf("unmatch failed: %v", err)
	}

	var status, origin string
	var metadataMovieID *int64
	var score *float64
	var updatedAt time.Time
	if err := pool.QueryRow(ctx, `SELECT status, decision_origin, metadata_movie_id, score, updated_at FROM movie_matches WHERE source_provider='ugc' AND source_movie_id='10' AND metadata_provider='tmdb'`).Scan(&status, &origin, &metadataMovieID, &score, &updatedAt); err != nil {
		t.Fatalf("read unmatched row failed: %v", err)
	}
	if status != StatusRejected || origin != DecisionOriginAdmin || metadataMovieID != nil || score != nil || !updatedAt.Equal(unmatchNow) {
		t.Fatalf("status=%s origin=%s metadata=%v score=%v updated=%s", status, origin, metadataMovieID, score, updatedAt)
	}
	after, afterRevision, err := pgStore.Load(ctx)
	if err != nil {
		t.Fatalf("load catalog after unmatch failed: %v", err)
	}
	unmatched, peer := publicSourceID(after, schedule.ProviderUGC, "10"), publicSourceID(after, schedule.ProviderUGC, "11")
	if unmatched <= 0 || unmatched == peer {
		t.Fatalf("unmatch did not split unmatched=%d peer=%d", unmatched, peer)
	}
	var confirmed *int64
	if err := pool.QueryRow(ctx, "SELECT confirmed_tmdb_id FROM public_movies WHERE id=$1", unmatched).Scan(&confirmed); err != nil || confirmed != nil {
		t.Fatalf("unmatched public movie tmdb=%v err=%v", confirmed, err)
	}
	if afterRevision.EnrichmentVersion != beforeRevision.EnrichmentVersion+1 {
		t.Fatalf("enrichment version before=%d after=%d", beforeRevision.EnrichmentVersion, afterRevision.EnrichmentVersion)
	}
	if err := service.Unmatch(ctx, SourceUGC, "10", unmatchNow); !errors.Is(err, ErrReviewConflict) {
		t.Fatalf("second unmatch err=%v", err)
	}
	rejected, err := store.PendingMatches(ctx, PendingMatchFilterRejected, "", 20, 0)
	if err != nil || len(rejected) != 1 || rejected[0].SourceMovieID != "10" {
		t.Fatalf("rejected items=%+v err=%v", rejected, err)
	}

	// The administrator's decision sticks: the matcher neither searches nor re-matches it.
	provider := &fakeProvider{searchErr: errors.New("search must not run"), details: map[int64]tmdb.Details{}}
	summary, err := NewMatcher(store, provider, func() time.Time { return unmatchNow.Add(metadataTTL) }).Run(ctx, []Movie{{SourceProvider: SourceUGC, ProviderID: "10", Title: "LE CID (COMEDIE-FRANCAISE)", RuntimeMinutes: 140, FirstShowingAt: start}})
	if err != nil || summary.Reused != 1 || provider.searches != 0 {
		t.Fatalf("summary=%+v searches=%d err=%v", summary, provider.searches, err)
	}
}
