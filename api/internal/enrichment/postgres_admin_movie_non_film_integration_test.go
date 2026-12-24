package enrichment

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
)

func TestAdminMovieNonFilmOverrideIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, `
INSERT INTO public_movies (id,identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes,non_film_category,non_film_kind)
OVERRIDING SYSTEM VALUE VALUES
    (1,'ugc','1','LOCATION',60,'hidden','rental'),
    (2,'ugc','2','Kinepolis Play',120,'activity','game'),
    (3,'ugc','3','AU FIL DU JEU',30,NULL,NULL),
    (4,'ugc','4','Conférence',90,'talk','lecture'),
    (5,'ugc','5','Hypnose',90,'stage','hypnosis'),
    (6,'ugc','6','Film surprise',100,'screening','surprise');
INSERT INTO public_movie_sources (source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes) VALUES
    ('ugc','1',1,'ugc-film-1','LOCATION',60), ('ugc','2',2,'ugc-film-2','Kinepolis Play',120),
    ('ugc','3',3,'ugc-film-3','AU FIL DU JEU',30);`); err != nil {
		t.Fatalf("seed fixtures failed: %v", err)
	}
	store := NewPostgresStore(pool)
	list := func(nonFilm string) []string {
		t.Helper()
		result, err := store.AdminMovies(ctx, AdminMovieQuery{Limit: 50, OverrideStatus: "all", NonFilm: nonFilm, Sort: "id", Direction: "asc"})
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, item := range result.Items {
			ids = append(ids, item.ID)
		}
		return ids
	}
	if got := list("hidden"); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("hidden=%v", got)
	}
	if got := list("activity"); !slices.Equal(got, []string{"2"}) {
		t.Fatalf("activities=%v", got)
	}
	if got := list("film"); !slices.Equal(got, []string{"3"}) {
		t.Fatalf("films=%v", got)
	}
	for category, want := range map[string]string{"talk": "4", "stage": "5", "screening": "6"} {
		if got := list(category); !slices.Equal(got, []string{want}) {
			t.Fatalf("%s=%v", category, got)
		}
	}
	nonFilm := func(id string) bool {
		t.Helper()
		value, known, err := store.SourceNonFilm(ctx, "ugc", id)
		if err != nil || !known {
			t.Fatalf("source %s known=%v err=%v", id, known, err)
		}
		return value
	}
	if !nonFilm("1") || nonFilm("3") {
		t.Fatal("automatic classes")
	}
	if _, known, err := store.SourceNonFilm(ctx, "ugc", "404"); known || err != nil {
		t.Fatalf("unknown source known=%v err=%v", known, err)
	}

	update := func(id int64, patch AdminMoviePatch) AdminMovieItem {
		t.Helper()
		var updatedAt time.Time
		if err := pool.QueryRow(ctx, "SELECT updated_at FROM public_movies WHERE id=$1", id).Scan(&updatedAt); err != nil {
			t.Fatal(err)
		}
		patch.ExpectedUpdatedAt = updatedAt
		item, err := store.UpdateAdminMovie(ctx, id, patch)
		if err != nil {
			t.Fatalf("update %d: %v", id, err)
		}
		return item
	}
	// LOCATION was in fact a film: the administrator forces it.
	item := update(1, AdminMoviePatch{Overrides: AdminMovieOverrides{NonFilm: AdminMovieOverrideValue[string]{Present: true}}})
	if item.Values.NonFilm != nil || item.Automatic.NonFilm == nil || *item.Automatic.NonFilm != "hidden:rental" || !slices.Contains(item.OverriddenFields, AdminMovieFieldNonFilm) {
		t.Fatalf("forced film=%+v", item)
	}
	// AU FIL DU JEU is an activity the classifier missed.
	item = update(3, AdminMoviePatch{Overrides: AdminMovieOverrides{NonFilm: AdminMovieOverrideValue[string]{Present: true, Value: stringPointer("activity:game")}}})
	if item.Values.NonFilm == nil || *item.Values.NonFilm != "activity:game" || item.Automatic.NonFilm != nil {
		t.Fatalf("forced activity=%+v", item)
	}
	if nonFilm("1") || !nonFilm("3") {
		t.Fatal("matcher ignores the administrator's class")
	}
	if got := list("film"); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("films after corrections=%v", got)
	}
	var category, kind *string
	if err := pool.QueryRow(ctx, "SELECT non_film_category,non_film_kind FROM public_movies WHERE id=1").Scan(&category, &kind); err != nil || category == nil || *category != "hidden" {
		t.Fatal("the override must not rewrite the automatic class", err)
	}
	// Restoring goes back to the automatic class and drops the empty override.
	item = update(1, AdminMoviePatch{Restore: []AdminMovieField{AdminMovieFieldNonFilm}})
	if item.Values.NonFilm == nil || *item.Values.NonFilm != "hidden:rental" || len(item.OverriddenFields) != 0 {
		t.Fatalf("restored=%+v", item)
	}
	var overrides int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM public_movie_metadata_overrides WHERE public_movie_id=1").Scan(&overrides); err != nil || overrides != 0 {
		t.Fatalf("overrides=%d err=%v", overrides, err)
	}
	var updatedAt time.Time
	if err := pool.QueryRow(ctx, "SELECT updated_at FROM public_movies WHERE id=2").Scan(&updatedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateAdminMovie(ctx, 2, AdminMoviePatch{ExpectedUpdatedAt: updatedAt, Overrides: AdminMovieOverrides{NonFilm: AdminMovieOverrideValue[string]{Present: true, Value: stringPointer("activity:rental")}}}); !errors.Is(err, ErrAdminMovieInvalid) {
		t.Fatalf("invalid class accepted: %v", err)
	}
}

func TestPendingMatchesLeaveOutClassifiedPagesIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, `
INSERT INTO schedule_snapshot (version,schema_version,provider,scope,generated_at,timezone,window_from,window_through)
VALUES (1,1,'combined','all_cinemas','2026-12-21T12:00:00Z','Europe/Paris','2026-12-22','2026-12-23');
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes) VALUES
    (1,'ugc','1','ugc-film-1','Karma',100), (1,'ugc','2','ugc-film-2','Conférence',90),
    (1,'ugc','3','ugc-film-3','Hypnose',90), (1,'ugc','4','ugc-film-4','Film surprise',100),
    (1,'ugc','5','ugc-film-5','Location',60);
INSERT INTO public_movies (id,identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes,non_film_category,non_film_kind)
OVERRIDING SYSTEM VALUE VALUES
    (1,'ugc','1','Karma',100,NULL,NULL), (2,'ugc','2','Conférence',90,'talk','lecture'),
    (3,'ugc','3','Hypnose',90,'stage','hypnosis'), (4,'ugc','4','Film surprise',100,'screening','surprise'),
    (5,'ugc','5','Location',60,'hidden','rental');
INSERT INTO public_movie_sources (source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes)
SELECT 'ugc',provider_id,provider_id::bigint,slug,title,runtime_minutes FROM movies;`); err != nil {
		t.Fatalf("seed fixtures failed: %v", err)
	}
	store := NewPostgresStore(pool)
	pending := func(filter PendingMatchFilter) []string {
		t.Helper()
		items, err := store.PendingMatches(ctx, filter, "", 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, item := range items {
			ids = append(ids, item.SourceMovieID)
		}
		slices.Sort(ids)
		return ids
	}
	if got := pending(PendingMatchFilterUnresolved); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("pending=%v", got)
	}
	// They stay reachable, to join a local movie group. Room rentals do not.
	if got := pending(PendingMatchFilterNonFilm); !slices.Equal(got, []string{"2", "3", "4"}) {
		t.Fatalf("non-film pending=%v", got)
	}
	// The surprise film turns out to be known: an administrator makes it a film.
	if _, err := pool.Exec(ctx, `INSERT INTO public_movie_metadata_overrides (public_movie_id,non_film_overridden) VALUES (4,true)`); err != nil {
		t.Fatal(err)
	}
	if got := pending(PendingMatchFilterUnresolved); !slices.Equal(got, []string{"1", "4"}) {
		t.Fatalf("pending after correction=%v", got)
	}
	if got := pending(PendingMatchFilterNonFilm); !slices.Equal(got, []string{"2", "3"}) {
		t.Fatalf("non-film pending after correction=%v", got)
	}
	// Once grouped, a talk leaves the list.
	if _, err := pool.Exec(ctx, `INSERT INTO local_movie_groups (id,primary_source_provider,primary_source_movie_id) OVERRIDING SYSTEM VALUE VALUES (1,'ugc','2');
INSERT INTO local_movie_group_members (local_movie_id,source_provider,source_movie_id) VALUES (1,'ugc','2'),(1,'ugc','3');`); err != nil {
		t.Fatal(err)
	}
	if got := pending(PendingMatchFilterNonFilm); len(got) != 0 {
		t.Fatalf("grouped non-film pending=%v", got)
	}
}

// A source attached by its event to a page that is already identified needs no
// decision. A page shared only by undecided sources still does.
func TestPendingMatchesLeaveOutSettledPagesIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	// Page 1: a local group. Page 2: a TMDB match, reached through the redirect of
	// page 3. Page 4: undecided sources only. Page 5: a source alone in its group,
	// and a talk. Page 6: a lone source.
	if _, err := pool.Exec(ctx, `
INSERT INTO schedule_snapshot (version,schema_version,provider,scope,generated_at,timezone,window_from,window_through)
VALUES (1,1,'combined','all_cinemas','2026-12-21T12:00:00Z','Europe/Paris','2026-12-22','2026-12-23');
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes)
SELECT 1,'ugc',id,'ugc-film-'||id,'Film '||id,100 FROM unnest(ARRAY['11','12','21','31','41','42','51','52','61']) id;
INSERT INTO public_movies (id,identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes,confirmed_tmdb_id,redirect_to_id,non_film_category,non_film_kind)
OVERRIDING SYSTEM VALUE VALUES
    (1,'ugc','11','Film 11',100,NULL,NULL,NULL,NULL), (2,'ugc','21','Film 21',100,77,NULL,NULL,NULL),
    (3,'ugc','31','Film 31',100,NULL,2,NULL,NULL), (4,'ugc','41','Film 41',100,NULL,NULL,NULL,NULL),
    (5,'ugc','51','Film 51',100,NULL,NULL,'talk','lecture'), (6,'ugc','61','Film 61',100,NULL,NULL,NULL,NULL);
INSERT INTO public_movie_sources (source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes)
SELECT 'ugc',provider_id,left(provider_id,1)::bigint,slug,title,runtime_minutes FROM movies;`); err != nil {
		t.Fatalf("seed fixtures failed: %v", err)
	}
	store := NewPostgresStore(pool)
	pending := func(filter PendingMatchFilter) []string {
		t.Helper()
		items, err := store.PendingMatches(ctx, filter, "", 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, item := range items {
			ids = append(ids, item.SourceMovieID)
		}
		slices.Sort(ids)
		return ids
	}
	if got := pending(PendingMatchFilterUnresolved); !slices.Equal(got, []string{"11", "12", "21", "31", "41", "42", "61"}) {
		t.Fatalf("undecided pending=%v", got)
	}
	if got := pending(PendingMatchFilterNonFilm); !slices.Equal(got, []string{"51", "52"}) {
		t.Fatalf("undecided non-film pending=%v", got)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO local_movie_groups (id,primary_source_provider,primary_source_movie_id) OVERRIDING SYSTEM VALUE VALUES (1,'ugc','11'),(5,'ugc','51');
INSERT INTO local_movie_group_members (local_movie_id,source_provider,source_movie_id) VALUES (1,'ugc','11'),(5,'ugc','51');
INSERT INTO movie_matches (source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,candidates,evaluated_at,retry_after,updated_at)
VALUES ('ugc','21','tmdb','matched',77,1,'film 21',100,'[]',now(),now(),now());`); err != nil {
		t.Fatal(err)
	}
	if got := pending(PendingMatchFilterUnresolved); !slices.Equal(got, []string{"41", "42", "61"}) {
		t.Fatalf("pending=%v", got)
	}
	if got := pending(PendingMatchFilterNonFilm); len(got) != 0 {
		t.Fatalf("non-film pending=%v", got)
	}
	// The decided source itself stays in its own list.
	if got := pending(PendingMatchFilterMatched); !slices.Equal(got, []string{"21"}) {
		t.Fatalf("matched=%v", got)
	}
}
