package publicmoviepg

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/dbtest"
)

func TestReconcileClassifiesNonFilmPagesIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO schedule_snapshot
    (version,schema_version,provider,scope,generated_at,timezone,window_from,window_through)
VALUES (1,1,'combined','all_cinemas',$1,'Europe/Paris','2026-12-22','2026-12-23');
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes,source_genres) VALUES
    (1,'pathe','location-de-salle','pathe-film-location-de-salle','LOCATION DE SALLE',5,ARRAY['Divers']),
    (1,'kinepolis','HO7337','kinepolis-film-HO7337','Kinepolis Play',120,ARRAY['Animation']),
    (1,'mk2','aristote','mk2-film-aristote','Aristote et le bonheur',90,ARRAY['philosophie']),
    (1,'ticketingcine','cdm','ticketingcine-film-cdm','Connaissance du Monde : L''Islande',90,ARRAY['Documentaire']),
    (1,'cgr','surprise','cgr-film-surprise','Film surprise',100,ARRAY[]::text[]),
    (1,'ugc','2','ugc-film-2','Visite d''équipe : Karma',140,ARRAY[]::text[]);`, pgx.QueryExecModeSimpleProtocol, now); err != nil {
		t.Fatalf("insert fixtures failed: %v", err)
	}
	reconcile := func() {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal("begin reconcile failed")
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if err := Reconcile(ctx, tx); err != nil {
			t.Fatalf("reconcile failed: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal("commit reconcile failed")
		}
	}
	classes := func() map[string]string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT s.source_provider, coalesce(c.non_film_category,'')||'/'||coalesce(c.non_film_kind,'')
FROM public_movie_sources s JOIN public_movies p ON p.id=s.public_movie_id JOIN public_movies c ON c.id=coalesce(p.redirect_to_id,p.id)`)
		if err != nil {
			t.Fatalf("read classes failed: %v", err)
		}
		result := map[string]string{}
		for rows.Next() {
			var provider, class string
			if err := rows.Scan(&provider, &class); err != nil {
				t.Fatal(err)
			}
			result[provider] = class
		}
		return result
	}
	reconcile()
	if got := classes(); got["pathe"] != "hidden/rental" || got["kinepolis"] != "activity/game" || got["ugc"] != "/" {
		t.Fatalf("classes=%v", got)
	}
	// mk2 names its talks by genre only, not by title.
	if got := classes(); got["mk2"] != "talk/lecture" || got["ticketingcine"] != "screening/film_lecture" || got["cgr"] != "screening/surprise" {
		t.Fatalf("page types=%v", got)
	}

	// A chain renaming its session reclassifies the page at the next publication.
	if _, err := pool.Exec(ctx, `UPDATE movies SET title='Karma' WHERE provider='kinepolis'`); err != nil {
		t.Fatal(err)
	}
	reconcile()
	if got := classes(); got["kinepolis"] != "/" || got["pathe"] != "hidden/rental" {
		t.Fatalf("after rename classes=%v", got)
	}

	// An administrator's class stays apart from the automatic one and follows
	// the page when an administrator groups it with another source.
	if _, err := pool.Exec(ctx, `INSERT INTO public_movie_metadata_overrides (public_movie_id,non_film_overridden)
SELECT public_movie_id,true FROM public_movie_sources WHERE source_provider='pathe'`); err != nil {
		t.Fatal(err)
	}
	reconcile()
	if got := classes(); got["pathe"] != "hidden/rental" {
		t.Fatalf("automatic class changed: %v", got)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO local_movie_groups (id,primary_source_provider,primary_source_movie_id) OVERRIDING SYSTEM VALUE VALUES (900,'ugc','2');
INSERT INTO local_movie_group_members (local_movie_id,source_provider,source_movie_id) VALUES (900,'ugc','2'),(900,'pathe','location-de-salle');`, pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatalf("group sources failed: %v", err)
	}
	reconcile()
	var pages int
	var forcedFilm bool
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT coalesce(p.redirect_to_id,p.id)),
    bool_and(coalesce(o.non_film_overridden,false) AND o.non_film_category IS NULL)
FROM public_movie_sources s JOIN public_movies p ON p.id=s.public_movie_id
LEFT JOIN public_movie_metadata_overrides o ON o.public_movie_id=coalesce(p.redirect_to_id,p.id)
WHERE (s.source_provider,s.source_movie_id) IN (('ugc','2'),('pathe','location-de-salle'))`).Scan(&pages, &forcedFilm); err != nil || pages != 1 || !forcedFilm {
		t.Fatalf("grouped pages=%d forced film=%v err=%v", pages, forcedFilm, err)
	}
}
