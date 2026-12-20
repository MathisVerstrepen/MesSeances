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

func TestReconcileGroupsLiveShowEventIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO schedule_snapshot
    (version,schema_version,provider,scope,generated_at,timezone,window_from,window_through)
VALUES (1,1,'combined','all_cinemas',$1,'Europe/Paris','2027-03-07','2027-03-08');
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes,source_genres) VALUES
    (1,'ugc','1','ugc-film-1','LE CID (COMEDIE-FRANCAISE)',140,ARRAY[]::text[]),
    (1,'kinepolis','HO1','kinepolis-film-HO1','Comédie Française 2027 : Le Cid - Rediffusion',140,ARRAY['Drame']),
    (1,'ugc','2','ugc-film-2','LE CID',95,ARRAY['Drame']);`, pgx.QueryExecModeSimpleProtocol, now); err != nil {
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
	reconcile()
	var ugcID, kinepolisID, filmID int64
	if err := pool.QueryRow(ctx, `SELECT
    max(public_movie_id) FILTER (WHERE source_provider='ugc' AND source_movie_id='1'),
    max(public_movie_id) FILTER (WHERE source_provider='kinepolis'),
    max(public_movie_id) FILTER (WHERE source_provider='ugc' AND source_movie_id='2')
FROM public_movie_sources`).Scan(&ugcID, &kinepolisID, &filmID); err != nil {
		t.Fatalf("read public IDs failed: %v", err)
	}
	// Both chains' Comédie-Française evening is one page; the film named Le
	// Cid, too short for the play, keeps its own.
	if ugcID <= 0 || ugcID != kinepolisID || filmID == ugcID {
		t.Fatalf("ugc=%d kinepolis=%d film=%d", ugcID, kinepolisID, filmID)
	}
	var title string
	var runtime int
	if err := pool.QueryRow(ctx, "SELECT title,runtime_minutes FROM public_movies WHERE id=$1", ugcID).Scan(&title, &runtime); err != nil || title != "LE CID (COMEDIE-FRANCAISE)" || runtime != 140 {
		t.Fatalf("title=%q runtime=%d err=%v", title, runtime, err)
	}

	// A chain listing the evening later joins the existing page.
	if _, err := pool.Exec(ctx, `INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes,source_genres) VALUES
    (1,'pathe','le-cid','pathe-film-le-cid','Le Cid (Comédie-Française)',140,ARRAY['Divers']),
    (1,'veo','10','veo-film-10','Le Cid (Comédie-Française)',140,ARRAY[]::text[])`); err != nil {
		t.Fatalf("insert later chains failed: %v", err)
	}
	reconcile()
	var pages int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT public_movie_id) FROM public_movie_sources WHERE NOT (source_provider='ugc' AND source_movie_id='2')`).Scan(&pages); err != nil || pages != 1 {
		t.Fatalf("pages=%d err=%v", pages, err)
	}
	if err := pool.QueryRow(ctx, "SELECT title FROM public_movies WHERE id=$1", ugcID).Scan(&title); err != nil || title != "Le Cid (Comédie-Française)" {
		t.Fatalf("title=%q err=%v", title, err)
	}
}
