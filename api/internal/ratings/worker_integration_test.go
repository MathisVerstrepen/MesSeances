package ratings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
)

func TestRatingsRunIntegration(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	store := &Store{Pool: pool}
	// Films 1 to 40 are on screen; 41 is cached but not screened.
	if _, err := pool.Exec(ctx, `INSERT INTO movie_metadata_cache(provider,provider_movie_id,locale,provider_title,localized_title,runtime_minutes,release_date,directors,imdb_id,fetched_at,refresh_after)
SELECT 'tmdb',n,'fr-FR','Film '||n,'Le film '||n,90,CASE WHEN n>1 THEN date '2026-12-01'-n END,'[{"id":7,"name":"Ada Bell"}]','tt'||lpad(n::text,7,'0'),now(),now() FROM generate_series(1,41) n;
INSERT INTO schedule_snapshot(singleton,version,schema_version,provider,scope,generated_at,timezone,window_from,window_through) VALUES(true,5,1,'ugc','all_cinemas',now(),'Europe/Paris','2026-12-26','2026-12-27')
ON CONFLICT (singleton) DO UPDATE SET version=5;
INSERT INTO movies(generation_id,provider,provider_id,slug,title,runtime_minutes) SELECT 5,'ugc',n::text,'ugc-film-'||n,'Film '||n,90 FROM generate_series(1,40) n;
INSERT INTO movies(generation_id,provider,provider_id,slug,title,runtime_minutes) VALUES(4,'ugc','41','ugc-film-41','Film 41',90);
INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,evaluated_at,retry_after,updated_at)
SELECT 'ugc',n::text,'tmdb','matched',n,1,'film',90,now(),now(),now() FROM generate_series(1,41) n`); err != nil {
		t.Fatal(err)
	}

	links := Dependencies{Pool: pool}
	if ids, err := links.metadataColumn("imdb_id")(ctx, []int64{1, 41, 99}); err != nil || len(ids) != 2 || !slices.Equal(ids[1], []string{"tt0000001"}) {
		t.Fatalf("metadata links=%v err=%v", ids, err)
	}
	if ids, err := links.matchedSources(`^[1-9]$`, "ugc", "cgr")(ctx, []int64{1, 12}); err != nil || len(ids) != 1 || !slices.Equal(ids[1], []string{"1"}) {
		t.Fatalf("matched links=%v err=%v", ids, err)
	}
	// Pages found earlier, not those of other films nor the TMDB IDs once asked for.
	if _, err := pool.Exec(ctx, `INSERT INTO movie_rating_checks(tmdb_id,source,site_id,status,checked_at,next_check_at) VALUES
 (1,'pages','one','rated',now(),now()), (2,'pages','two','unrated',now(),now()), (3,'pages','three','failed',now(),now()),
 (4,'pages','other','mismatch',now(),now()), (5,'pages','5','not_found',now(),now()), (6,'pages','6','failed',now(),now()), (1,'other','no','rated',now(),now())`); err != nil {
		t.Fatal(err)
	}
	if ids, err := links.checkedPages("pages")(ctx, []int64{1, 3, 4, 5, 6}); err != nil || len(ids) != 2 || !slices.Equal(ids[1], []string{"one"}) || !slices.Equal(ids[3], []string{"three"}) {
		t.Fatalf("checked links=%v err=%v", ids, err)
	}

	now := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	var asked []int64
	var answer func(Film) Result
	var failure error
	rated := func(film Film) Result {
		return Result{TMDBID: film.TMDBID, SiteID: film.SiteIDs[0], Status: Rated, Ratings: []Rating{
			{Kind: Press, Score: 3.5, Scale: 5, Count: 12, Reviews: []Review{{"Le Monde", 3.5}}},
			{Kind: Audience, Score: 4.1, Scale: 5, Count: 900, Votes: []int{100, 0, 100, 200, 500}},
		}}
	}
	source := Source{
		Key: "site", Every: 6 * time.Hour, Refresh: func(Film, time.Time) time.Duration { return 20 * time.Hour },
		Links: []Links{
			links.matchedSources(`^[0-9]+$`, "ugc"),
			func(context.Context, []int64) (map[int64][]string, error) { return nil, errors.New("unavailable") },
		},
		Extract: func(_ context.Context, films []Film, emit func(Result) error) error {
			for _, film := range films {
				asked = append(asked, film.TMDBID)
				if err := emit(answer(film)); err != nil {
					return err
				}
			}
			return failure
		},
	}
	// check runs once and compares the films read, the ratings kept and the
	// delay before the next run.
	check := func(step string, films, ratings int, next time.Duration) {
		t.Helper()
		asked = nil
		runOnce(ctx, store, source, slog.New(slog.DiscardHandler), func() time.Time { return now })
		var stored int
		var gotNext time.Time
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM movie_ratings WHERE source='site'), next_run_at FROM rating_source_state WHERE source='site'`).Scan(&stored, &gotNext); err != nil {
			t.Fatal(err)
		}
		if len(asked) != films || stored != ratings || !gotNext.Equal(now.Add(next)) {
			t.Fatalf("%s: films=%d ratings=%d next=%s", step, len(asked), stored, gotNext.Sub(now))
		}
	}

	answer = rated
	check("first run", 40, 80, 6*time.Hour)
	if asked[0] != 2 || asked[39] != 1 {
		t.Fatalf("newest first: %v", asked)
	}
	check("not planned", 0, 80, 6*time.Hour)
	now = now.Add(6 * time.Hour)
	check("no film due", 0, 80, 6*time.Hour)

	// A withdrawn press rating disappears; a failed check keeps everything; an
	// invalid score is a failed check.
	now = now.Add(18 * time.Hour)
	answer = func(film Film) Result {
		result := rated(film)
		switch film.TMDBID {
		case 2:
			result.Ratings = result.Ratings[1:]
		case 3:
			result = Result{TMDBID: 3, SiteID: "3", Status: Failed}
		case 4:
			result.Ratings[0].Score = 7
		case 5:
			result = Result{TMDBID: 5, SiteID: "5", Status: Unrated}
		}
		return result
	}
	check("changes", 40, 77, 6*time.Hour)
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM movie_rating_checks WHERE source='site' AND tmdb_id=4`).Scan(&status); err != nil || status != string(Failed) {
		t.Fatalf("invalid score status=%s err=%v", status, err)
	}

	// A refusal keeps what was read before it.
	now = now.Add(24 * time.Hour)
	answer, failure = rated, fmt.Errorf("page: %w", ErrBlocked)
	check("refusal", 40, 80, day)

	// A site that suddenly rates nothing is not believed.
	now = now.Add(24 * time.Hour)
	failure = nil
	answer = func(film Film) Result {
		return Result{TMDBID: film.TMDBID, SiteID: film.SiteIDs[0], Status: Unrated}
	}
	check("mass loss", lossMinimum, 80, failurePeriod)

	// Without a refresh rule, every film is read at each run.
	now = now.Add(failurePeriod)
	answer, source.Refresh, source.Every = rated, nil, day
	check("whole catalogue", 40, 80, day)
	now = now.Add(day)
	// A detail that could not be read this time keeps its previous value.
	answer = func(film Film) Result {
		result := rated(film)
		result.Ratings[1].Score, result.Ratings[1].Votes = 4.2, nil
		return result
	}
	check("whole catalogue again", 40, 80, day)
	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM movie_ratings WHERE source='site' AND score=4.2 AND breakdown='[100,0,100,200,500]'`).Scan(&kept); err != nil || kept != 40 {
		t.Fatalf("breakdowns kept=%d err=%v", kept, err)
	}

	now = now.Add(day)
	source.Links = source.Links[1:]
	check("no identifiers", 0, 80, failurePeriod)

	if run, err := store.claim(ctx, "site", now.Add(day)); err != nil || run == 0 {
		t.Fatalf("claimed=%d err=%v", run, err)
	}
	if run, err := store.claim(ctx, "site", now.Add(day)); err != nil || run != 0 {
		t.Fatalf("second replica claimed=%d err=%v", run, err)
	}
	// Saving extends the lease of a long run.
	later := now.Add(day + 10*time.Minute)
	if err := store.save(ctx, "site", nil, later); err != nil {
		t.Fatal(err)
	}
	if run, err := store.claim(ctx, "site", later.Add(leasePeriod-time.Second)); err != nil || run != 0 {
		t.Fatalf("lease not extended: claimed=%d err=%v", run, err)
	}
	if err := store.save(ctx, "site", []filmCheck{{Result: Result{TMDBID: 1, SiteID: "", Status: Rated}, next: now}}, now); err == nil {
		t.Fatal("empty site ID saved")
	}
}
