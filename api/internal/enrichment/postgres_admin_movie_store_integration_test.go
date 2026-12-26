package enrichment

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
)

func TestAdminMovieShowtimeCountIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)

	// Keep past and staged generations alongside the published generation. Source
	// IDs deliberately collide across providers, and one public movie has two sources.
	if _, err := pool.Exec(ctx, `
INSERT INTO schedule_snapshot (version,schema_version,provider,scope,generated_at,timezone,window_from,window_through)
VALUES (2,1,'combined','all_cinemas',CURRENT_TIMESTAMP,'Europe/Paris',CURRENT_DATE,CURRENT_DATE+1);
INSERT INTO public_movies (id,identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes)
OVERRIDING SYSTEM VALUE VALUES
    (1,'ugc','1','Zero',90), (2,'ugc','10','Combined',90),
    (3,'kinepolis','10','Other provider',90), (4,'ugc','12','Inactive only',90),
    (5,'ugc','13','Tie',90), (6,'ugc','14','Expired only',90);
INSERT INTO public_movies (id,redirect_to_id,identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes)
OVERRIDING SYSTEM VALUE VALUES (7,2,'ugc','15','Redirect',90);
INSERT INTO public_movie_sources (source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes) VALUES
    ('ugc','10',2,'ugc-film-10','Combined',90), ('ugc','11',2,'ugc-film-11','Combined peer',90),
    ('kinepolis','10',3,'kinepolis-film-10','Other provider',90), ('ugc','12',4,'ugc-film-12','Inactive only',90),
    ('ugc','13',5,'ugc-film-13','Tie',90), ('ugc','14',6,'ugc-film-14','Expired only',90),
    ('ugc','15',7,'ugc-film-15','Redirect',90);
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes)
SELECT generation,source_provider,source_movie_id,source_slug,title,runtime_minutes
FROM public_movie_sources CROSS JOIN generate_series(1,3) generation;
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes)
VALUES (2,'ugc','99','ugc-film-99','Unmapped',90);
INSERT INTO theaters (generation_id,id,provider_id,slug,name,address,city,postal_code)
SELECT generation,'ugc-'||theater,theater::text,'ugc-'||theater,'Test theater','Test','Lille','59000'
FROM generate_series(1,3) generation CROSS JOIN generate_series(1,2) theater;
INSERT INTO theater_dates (generation_id,theater_id,service_date)
SELECT generation_id,id,CURRENT_DATE+day_offset
FROM theaters CROSS JOIN generate_series(-1,41) day_offset;
INSERT INTO showtimes (generation_id,id,provider_showing_id,service_date,theater_id,movie_provider_id,
    start_time,end_time,language,provider_version,format,room,booking_url,provider)
SELECT generation,provider||'-showing-'||showing_id,showing_id,(CURRENT_TIMESTAMP+starts_in)::date,
    theater,movie_id,CURRENT_TIMESTAMP+starts_in,CURRENT_TIMESTAMP+starts_in+interval '90 minutes',
    language,language,format,'1','https://example.test/booking',provider
FROM (VALUES
    (2,'101','ugc','10',interval '1 hour','VF','2D','ugc-1'),
    (2,'102','ugc','10',interval '40 days','VO','3D','ugc-2'),
    (2,'103','ugc','10',interval '-1 minute','VF','2D','ugc-1'),
    (2,'104','ugc','10',interval '-1 day','VF','2D','ugc-1'),
    (2,'105','ugc','11',interval '1 hour','VOSTFR','IMAX','ugc-1'),
    (2,'201','kinepolis','10',interval '1 hour','VF','2D','ugc-2'),
    (2,'501','ugc','13',interval '1 hour','VF','2D','ugc-1'),
    (2,'601','ugc','14',interval '-1 minute','VF','2D','ugc-1'),
    (2,'701','ugc','15',interval '1 hour','VF','2D','ugc-1'),
    (2,'901','ugc','99',interval '1 hour','VF','2D','ugc-1'),
    (1,'101','ugc','10',interval '1 hour','VF','2D','ugc-1'),
    (3,'101','ugc','10',interval '1 hour','VF','2D','ugc-1'),
    (1,'401','ugc','12',interval '1 hour','VF','2D','ugc-1'),
    (3,'401','ugc','12',interval '1 hour','VF','2D','ugc-1')
) fixture(generation,showing_id,provider,movie_id,starts_in,language,format,theater);
`); err != nil {
		t.Fatalf("seed admin showtime fixtures failed: %v", err)
	}
	store := NewPostgresStore(pool)
	t.Run("poster identity uses confirmed public movie match", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE public_movies SET confirmed_tmdb_id=42 WHERE id=2`); err != nil {
			t.Fatal("set confirmed movie identity failed")
		}
		for _, test := range []struct {
			id      int64
			want    int64
			wantErr error
		}{
			{id: 2, want: 42},
			{id: 1, want: 0},
			{id: 7, wantErr: ErrAdminMovieNotFound},
			{id: 999, wantErr: ErrAdminMovieNotFound},
			{id: 0, wantErr: ErrAdminMovieInvalid},
		} {
			id, err := store.AdminMovieTMDBID(ctx, test.id)
			if id != test.want || !errors.Is(err, test.wantErr) {
				t.Fatalf("movie=%d identity=%d err=%v", test.id, id, err)
			}
		}
	})
	// One statement: the group and its primary member refer to each other.
	if _, err := pool.Exec(ctx, `WITH source AS (SELECT source_provider, source_movie_id FROM public_movie_sources WHERE public_movie_id=5),
    movie_group AS (INSERT INTO local_movie_groups (id, primary_source_provider, primary_source_movie_id) OVERRIDING SYSTEM VALUE
        SELECT 9001, source_provider, source_movie_id FROM source)
INSERT INTO local_movie_group_members (local_movie_id, source_provider, source_movie_id)
SELECT 9001, source_provider, source_movie_id FROM source`); err != nil {
		t.Fatalf("seed local movie group failed: %v", err)
	}
	query := AdminMovieQuery{Limit: 100, OverrideStatus: "all", Sort: "showtime_count", Direction: "asc"}
	list, err := store.AdminMovies(ctx, query)
	if err != nil || list.Total != 6 || len(list.Items) != 6 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	counts := make(map[string]int)
	for _, item := range list.Items {
		counts[item.ID] = item.ShowtimeCount
	}
	if want := map[string]int{"1": 0, "2": 3, "3": 1, "4": 0, "5": 1, "6": 0}; !reflect.DeepEqual(counts, want) {
		t.Fatalf("counts=%v want=%v", counts, want)
	}

	t.Run("each film names its identity or its local group", func(t *testing.T) {
		for _, item := range list.Items {
			wantTMDB, wantLocal := item.ID == "2", item.ID == "5"
			if (item.TMDBID != nil && *item.TMDBID == 42) != wantTMDB || (item.LocalMovieID != nil && *item.LocalMovieID == "local-film-9001") != wantLocal ||
				!wantTMDB && item.TMDBID != nil || !wantLocal && item.LocalMovieID != nil {
				t.Fatalf("item=%+v", item)
			}
		}
	})

	t.Run("global sort before pagination with stable ties", func(t *testing.T) {
		for direction, want := range map[string][]string{
			"asc": {"1", "4", "6", "3", "5", "2"}, "desc": {"2", "3", "5", "1", "4", "6"},
		} {
			paged := query
			paged.Direction, paged.Limit = direction, 2
			var got []string
			for paged.Offset = 0; paged.Offset < len(want); paged.Offset += paged.Limit {
				page, err := store.AdminMovies(ctx, paged)
				if err != nil || page.Total != 6 || page.Limit != 2 || page.Offset != paged.Offset || len(page.Items) != 2 {
					t.Fatalf("query=%+v page=%+v err=%v", paged, page, err)
				}
				for _, item := range page.Items {
					got = append(got, item.ID)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("direction=%s ids=%v want=%v", direction, got, want)
			}
		}
	})

	t.Run("strict cutoff independent of timezone", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal("begin cutoff test failed")
		}
		defer rollback(tx)
		if _, err := tx.Exec(ctx, "SET LOCAL TIME ZONE 'Pacific/Honolulu'"); err != nil {
			t.Fatal("set cutoff test timezone failed")
		}
		// CURRENT_TIMESTAMP is fixed throughout this transaction, so equality and
		// adjacent microseconds exercise the production SQL without a wall-clock race.
		for _, test := range []struct{ microseconds, want int }{{-1, 0}, {0, 0}, {1, 1}} {
			if _, err := tx.Exec(ctx, `UPDATE showtimes
SET start_time=CURRENT_TIMESTAMP+($1::bigint * interval '1 microsecond'), end_time=CURRENT_TIMESTAMP+interval '1 hour'
WHERE generation_id=2 AND id='ugc-showing-601'`, test.microseconds); err != nil {
				t.Fatal("set cutoff fixture failed")
			}
			var got int
			if err := tx.QueryRow(ctx, adminMovieEffectiveCTE+"SELECT showtime_count FROM effective WHERE id=6").Scan(&got); err != nil || got != test.want {
				t.Fatalf("microseconds=%d count=%d want=%d err=%v", test.microseconds, got, test.want, err)
			}
		}
	})

	t.Run("filtered and patch responses retain count", func(t *testing.T) {
		filtered := query
		filtered.Search = "Combined"
		list, err := store.AdminMovies(ctx, filtered)
		if err != nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].ShowtimeCount != 3 {
			t.Fatalf("filtered list=%+v err=%v", list, err)
		}
		expected, err := time.Parse(time.RFC3339Nano, list.Items[0].UpdatedAt)
		if err != nil {
			t.Fatal(err)
		}
		patch := AdminMoviePatch{ExpectedUpdatedAt: expected, Overrides: AdminMovieOverrides{
			Title: AdminMovieOverrideValue[string]{Present: true, Value: stringPointer("Combined manual")},
		}}
		for range 2 {
			item, err := store.UpdateAdminMovie(ctx, 2, patch)
			if err != nil || item.ShowtimeCount != 3 || item.TMDBID == nil || *item.TMDBID != 42 || item.Values.Title != "Combined manual" {
				t.Fatalf("updated item=%+v err=%v", item, err)
			}
			patch.ExpectedUpdatedAt, err = time.Parse(time.RFC3339Nano, item.UpdatedAt)
			if err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("upcoming and missing filters use published screenings and effective values", func(t *testing.T) {
		// 2 is complete, 3 gets its poster from an override, 5 is a stage show,
		// 6 is incomplete but has no future screening.
		if _, err := pool.Exec(ctx, `
UPDATE public_movies SET release_date='2026-01-01', genres='{Drame}', overview='Synopsis',
    poster_url=CASE WHEN id=2 THEN 'https://image.tmdb.org/t/p/w500/a.jpg' END WHERE id IN (2,3);
UPDATE public_movies SET non_film_category='stage', non_film_kind='show' WHERE id=5;
INSERT INTO public_movie_metadata_overrides (public_movie_id,poster_url,poster_url_overridden)
VALUES (3,'https://image.tmdb.org/t/p/w500/b.jpg',true);
`); err != nil {
			t.Fatalf("seed missing field fixtures failed: %v", err)
		}
		ids := func(change func(*AdminMovieQuery)) []string {
			t.Helper()
			filtered := AdminMovieQuery{Limit: 100, OverrideStatus: "all", Sort: "id", Direction: "asc", Totals: true}
			change(&filtered)
			list, err := store.AdminMovies(ctx, filtered)
			if err != nil || int(list.Total) != len(list.Items) || list.Totals == nil {
				t.Fatalf("query=%+v list=%+v err=%v", filtered, list, err)
			}
			if want := (AdminMovieTotals{All: 6, Upcoming: 3}); *list.Totals != want {
				t.Fatalf("totals=%+v want=%+v", *list.Totals, want)
			}
			got := []string{}
			for _, item := range list.Items {
				got = append(got, item.ID)
			}
			return got
		}
		for name, test := range map[string]struct {
			change func(*AdminMovieQuery)
			want   []string
		}{
			"upcoming":            {func(q *AdminMovieQuery) { q.Showtimes = "upcoming" }, []string{"2", "3", "5"}},
			"poster":              {func(q *AdminMovieQuery) { q.Missing = "poster_url" }, []string{"1", "4", "5", "6"}},
			"runtime":             {func(q *AdminMovieQuery) { q.Missing = "runtime_minutes" }, []string{}},
			"any upcoming":        {func(q *AdminMovieQuery) { q.Showtimes, q.Missing = "upcoming", "any" }, []string{"5"}},
			"any upcoming film":   {func(q *AdminMovieQuery) { q.Showtimes, q.Missing, q.NonFilm = "upcoming", "any", "film" }, []string{}},
			"overview and search": {func(q *AdminMovieQuery) { q.Missing, q.Search = "overview", "ONLY" }, []string{"4", "6"}},
		} {
			if got := ids(test.change); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("%s ids=%v want=%v", name, got, test.want)
			}
		}

		// The Go list of empty fields says what the SQL conditions select.
		for field := range adminMovieMissingConditions {
			all, err := store.AdminMovies(ctx, AdminMovieQuery{Limit: 100, OverrideStatus: "all", Sort: "id", Direction: "asc"})
			if err != nil {
				t.Fatal(err)
			}
			missing := []string{}
			for _, item := range all.Items {
				if slices.Contains(MissingAdminMovieFields(item.Values), field) {
					missing = append(missing, item.ID)
				}
			}
			if got := ids(func(q *AdminMovieQuery) { q.Missing = string(field) }); !slices.Equal(got, missing) {
				t.Fatalf("missing %s: SQL=%v Go=%v", field, got, missing)
			}
		}

		// An override can also empty a field, and each empty field counts once.
		if _, err := pool.Exec(ctx, `UPDATE public_movie_metadata_overrides
SET poster_url=NULL, runtime_minutes=0, runtime_minutes_overridden=true WHERE public_movie_id=3`); err != nil {
			t.Fatal("empty overridden fields failed")
		}
		plain := AdminMovieQuery{Limit: 1, OverrideStatus: "all", Sort: "title", Direction: "asc"}
		list, err := store.AdminMovies(ctx, plain)
		if err != nil || list.Totals != nil {
			t.Fatalf("unrequested totals=%+v err=%v", list.Totals, err)
		}
		plain.Totals = true
		list, err = store.AdminMovies(ctx, plain)
		if want := (AdminMovieTotals{All: 6, Upcoming: 3, MissingPoster: 1, Incomplete: 1}); err != nil || list.Totals == nil || *list.Totals != want {
			t.Fatalf("totals=%+v want=%+v err=%v", list.Totals, want, err)
		}
	})

	t.Run("search ignores case, accents, ligatures and apostrophe style", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE public_movies SET title='L’Œuvre de Léo' WHERE id=1`); err != nil {
			t.Fatal("rename search fixture failed")
		}
		for search, want := range map[string]int64{
			"leo": 1, "LÉO": 1, "l'oeuvre": 1, "L’œuvre": 1, "le\u0301o": 1, "lea": 0, "%": 0,
		} {
			filtered := query
			filtered.Search = search
			if list, err := store.AdminMovies(ctx, filtered); err != nil || list.Total != want {
				t.Fatalf("search=%q total=%d want=%d err=%v", search, list.Total, want, err)
			}
		}
	})

	t.Run("no published generation retains movies with zero counts", func(t *testing.T) {
		if _, err := pool.Exec(ctx, "DELETE FROM schedule_snapshot"); err != nil {
			t.Fatal("remove test snapshot failed")
		}
		list, err := store.AdminMovies(ctx, query)
		if err != nil || list.Total != 6 || len(list.Items) != 6 {
			t.Fatalf("list=%+v err=%v", list, err)
		}
		for _, item := range list.Items {
			if item.ShowtimeCount != 0 {
				t.Fatalf("movie=%s count=%d without published generation", item.ID, item.ShowtimeCount)
			}
		}
	})
}
