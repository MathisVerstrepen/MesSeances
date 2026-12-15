package database

import "testing"

func TestScareDecodedTitleFingerprintMigrationIntegration(t *testing.T) {
	ctx := t.Context()
	pool, _ := newMigrationTestPool(t, ctx, "movieflow_scare_fingerprint_migration_")
	installMigrationPrefix(t, ctx, pool, 100, "100_movie_match_decision_origin.sql")
	if _, err := pool.Exec(ctx, `
INSERT INTO public_movies(id,identity_anchor_tmdb_id,title,runtime_minutes) OVERRIDING SYSTEM VALUE VALUES(10,10,'Fixture',0);
INSERT INTO public_movie_sources(source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes) VALUES
('scare','1-ta',10,'scare-film-1-ta','Les filles d&rsquo;Abraham',0),
('scare','1-tb',10,'scare-film-1-tb','Espoir &#8211; L&rsquo;âge d&rsquo;or',0),
('scare','1-tc',10,'scare-film-1-tc','Apollo 8211',0),
('scare','1-te',10,'scare-film-1-te','L&rsquo;automatique',0),
('ugc','4',10,'ugc-film-4','L&rsquo;autre',90);
INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,evaluated_at,retry_after,updated_at,decision_origin) VALUES
('scare','1-ta','tmdb','matched',42,1,'les filles d rsquo abraham',0,now(),now(),now(),'admin'),
('scare','1-tb','tmdb','rejected',NULL,NULL,'espoir 8211 l rsquo age d rsquo or',0,now(),now(),now(),'admin'),
('scare','1-tc','tmdb','rejected',NULL,NULL,'apollo 8211',0,now(),now(),now(),'admin'),
('scare','1-td','tmdb','rejected',NULL,NULL,'l rsquo orphelin',0,now(),now(),now(),'admin'),
('scare','1-te','tmdb','unmatched',NULL,NULL,'l rsquo automatique',0,now(),now(),now(),'automatic'),
('ugc','4','tmdb','unmatched',NULL,NULL,'l rsquo autre',90,now(),now(),now(),'automatic');`); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT source_movie_id, normalized_source_title, status, decision_origin FROM movie_matches ORDER BY source_movie_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var id, title, status, origin string
		if err := rows.Scan(&id, &title, &status, &origin); err != nil {
			t.Fatal(err)
		}
		got[id] = title + "|" + status + "|" + origin
	}
	// Only administrator SCARE decisions whose source title carried an entity
	// change; a genuine number, automatic decisions (evaluated again with the
	// decoded title), decisions without source and other providers stay.
	want := map[string]string{
		"1-ta": "les filles d abraham|matched|admin",
		"1-tb": "espoir l age d or|rejected|admin",
		"1-tc": "apollo 8211|rejected|admin",
		"1-td": "l rsquo orphelin|rejected|admin",
		"1-te": "l rsquo automatique|unmatched|automatic",
		"4":    "l rsquo autre|unmatched|automatic",
	}
	if rows.Err() != nil || len(got) != len(want) {
		t.Fatalf("decisions=%v err=%v", got, rows.Err())
	}
	for id, value := range want {
		if got[id] != value {
			t.Fatalf("decisions=%v want=%v", got, want)
		}
	}
}
