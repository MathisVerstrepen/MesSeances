package database

import "testing"

func TestMatchDecisionOriginMigrationIntegration(t *testing.T) {
	ctx := t.Context()
	pool, _ := newMigrationTestPool(t, ctx, "movieflow_decision_origin_migration_")
	installMigrationPrefix(t, ctx, pool, 99, "099_account_watchlist_custom_order.sql")
	if _, err := pool.Exec(ctx, `INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,candidates,evaluated_at,retry_after,updated_at) VALUES
('ugc','1','tmdb','rejected',NULL,NULL,'evenement',90,'[]',now(),now(),now()),
('ugc','2','tmdb','matched',99,1,'film corrige',90,'[{"id":42,"title":"Ancien","score":0.96}]',now(),now(),now()),
('ugc','3','tmdb','matched',999,1,'film manuel',90,'[]',now(),now(),now()),
('ugc','4','tmdb','matched',42,1,'film exact',90,'[{"id":42,"title":"Film","score":1}]',now(),now(),now()),
('ugc','5','tmdb','matched',43,0.96,'film proche',94,'[]',now(),now(),now()),
('ugc','6','tmdb','review_required',NULL,NULL,'film ambigu',90,'[{"id":42,"title":"Film"}]',now(),now(),now())`); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT source_movie_id, decision_origin FROM movie_matches ORDER BY source_movie_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var id, origin string
		if err := rows.Scan(&id, &origin); err != nil {
			t.Fatal(err)
		}
		got[id] = origin
	}
	want := map[string]string{"1": "admin", "2": "admin", "3": "admin", "4": "automatic", "5": "automatic", "6": "automatic"}
	if rows.Err() != nil || len(got) != len(want) {
		t.Fatalf("origins=%v err=%v", got, rows.Err())
	}
	for id, origin := range want {
		if got[id] != origin {
			t.Fatalf("origins=%v want=%v", got, want)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,normalized_source_title,source_runtime_minutes,evaluated_at,retry_after,updated_at) VALUES('ugc','7','tmdb','unmatched','nouveau',90,now(),now(),now())`); err != nil {
		t.Fatal(err)
	}
	var origin string
	if err := pool.QueryRow(ctx, `SELECT decision_origin FROM movie_matches WHERE source_movie_id='7'`).Scan(&origin); err != nil || origin != "automatic" {
		t.Fatalf("default origin=%q err=%v", origin, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE movie_matches SET decision_origin='reviewer' WHERE source_movie_id='7'`); err == nil {
		t.Fatal("unknown decision origin accepted")
	}
}
