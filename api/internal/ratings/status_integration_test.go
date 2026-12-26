package ratings

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
)

func TestRatingOverviewIntegration(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	store := &Store{Pool: pool}
	// Films 1 to 5 are on screen; 6 left the schedule after its last check.
	if _, err := pool.Exec(ctx, `INSERT INTO movie_metadata_cache(provider,provider_movie_id,locale,provider_title,localized_title,runtime_minutes,fetched_at,refresh_after)
SELECT 'tmdb',n,'fr-FR','Film '||n,'Le film '||n,90,now(),now() FROM generate_series(1,6) n;
INSERT INTO schedule_snapshot(singleton,version,schema_version,provider,scope,generated_at,timezone,window_from,window_through) VALUES(true,5,1,'ugc','all_cinemas',now(),'Europe/Paris','2026-12-26','2026-12-27')
ON CONFLICT (singleton) DO UPDATE SET version=5;
INSERT INTO movies(generation_id,provider,provider_id,slug,title,runtime_minutes) SELECT 5,'ugc',n::text,'ugc-film-'||n,'Film '||n,90 FROM generate_series(1,5) n;
INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,evaluated_at,retry_after,updated_at)
SELECT 'ugc',n::text,'tmdb','matched',n,1,'film',90,now(),now(),now() FROM generate_series(1,5) n;
INSERT INTO movie_rating_checks(tmdb_id,source,site_id,status,checked_at,next_check_at) VALUES
 (6,'letterboxd','6','failed',now(),now()), (5,'letterboxd','5','not_found',now(),now())`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	clock := func() time.Time { return now }
	statuses := map[int64]Status{1: Rated, 2: Rated, 3: Unrated, 4: Mismatch, 5: Failed}
	var failure error
	source := Source{
		Key: "ugc", Every: 6 * time.Hour,
		Links: []Links{Dependencies{Pool: pool}.matchedSources(`^[0-9]+$`, "ugc")},
		Extract: func(_ context.Context, films []Film, emit func(Result) error) error {
			for _, film := range films {
				result := Result{TMDBID: film.TMDBID, SiteID: film.SiteIDs[0], Status: statuses[film.TMDBID]}
				if result.Status == Rated {
					rating := Rating{Kind: Audience, Score: 4, Scale: 5, Count: 30}
					if film.TMDBID == 1 {
						rating.Votes = []int{0, 0, 0, 100, 0}
					}
					result.Ratings = []Rating{rating}
				}
				if err := emit(result); err != nil {
					return err
				}
			}
			return failure
		},
	}
	monitor := &Monitor{Store: store, Enabled: []string{"ugc"}}
	read := func() (ugc, letterboxd SourceOverview) {
		t.Helper()
		overview, err := monitor.Overview(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		if overview.Films != 5 || len(overview.Sources) != len(registry) || !overview.GeneratedAt.Equal(now) {
			t.Fatalf("overview=%+v", overview)
		}
		for _, item := range overview.Sources {
			switch item.Source {
			case "ugc":
				ugc = item
			case "letterboxd":
				letterboxd = item
			}
		}
		return ugc, letterboxd
	}

	ugc, letterboxd := read()
	if !ugc.Enabled || ugc.NextRunAt != nil || ugc.Runs == nil || len(ugc.Runs) != 0 {
		t.Fatalf("never read: %+v", ugc)
	}
	if letterboxd.Enabled || letterboxd.Films != (FilmCounts{NotFound: 1}) || len(letterboxd.Problems) != 1 || letterboxd.Problems[0].URL != "https://letterboxd.com/tmdb/5/" {
		t.Fatalf("disabled site: %+v", letterboxd)
	}

	want := FilmCounts{Rated: 2, Unrated: 1, Mismatch: 1, Failed: 1}
	runOnce(ctx, store, source, slog.New(slog.DiscardHandler), clock)
	ugc, _ = read()
	if len(ugc.Runs) != 1 || ugc.Running || *ugc.Runs[0].Outcome != Succeeded || ugc.Runs[0].Total != 5 || ugc.Runs[0].FilmCounts != want || ugc.Films != want ||
		ugc.Ratings != 2 || ugc.Splits != 1 || !ugc.LastSuccessAt.Equal(now) || !ugc.NextRunAt.Equal(now.Add(6*time.Hour)) {
		t.Fatalf("first run: %+v", ugc)
	}
	if len(ugc.Problems) != 2 || ugc.Problems[0].TMDBID != 4 || ugc.Problems[1].Title != "Le film 5" || ugc.Problems[1].URL != "https://www.ugc.fr/film.html?id=5" {
		t.Fatalf("problems: %+v", ugc.Problems)
	}

	first := now
	for err, outcome := range map[error]Outcome{
		ErrBlocked: Blocked, errMassLoss: MassLoss, errRepeatedFailures: RepeatedFailures, context.DeadlineExceeded: TimedOut, errors.New("other"): RunFailed,
	} {
		now, failure = now.Add(day), err
		runOnce(ctx, store, source, slog.New(slog.DiscardHandler), clock)
		if ugc, _ = read(); *ugc.Runs[0].Outcome != outcome || !ugc.LastSuccessAt.Equal(first) {
			t.Fatalf("%v: %+v", err, ugc)
		}
	}
	if len(ugc.Runs) != 6 || !ugc.Runs[5].StartedAt.Equal(first) {
		t.Fatalf("history: %+v", ugc.Runs)
	}

	// A run in progress shows how far it is; once its lease has ended it is
	// interrupted.
	now = now.Add(day)
	run, err := store.claim(ctx, "ugc", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.progress(ctx, run, 5, statusCounts{Rated: 2}); err != nil {
		t.Fatal(err)
	}
	if ugc, _ = read(); !ugc.Running || ugc.Runs[0].Outcome != nil || ugc.Runs[0].Total != 5 || ugc.Runs[0].Rated != 2 {
		t.Fatalf("running: %+v", ugc)
	}
	now = now.Add(leasePeriod)
	if ugc, _ = read(); ugc.Running || ugc.Runs[0].FinishedAt != nil {
		t.Fatalf("interrupted: %+v", ugc)
	}

	// Old runs are forgotten.
	now, failure = now.Add(runHistory), nil
	runOnce(ctx, store, source, slog.New(slog.DiscardHandler), clock)
	if ugc, _ = read(); len(ugc.Runs) != 1 {
		t.Fatalf("old runs: %+v", ugc.Runs)
	}
}
