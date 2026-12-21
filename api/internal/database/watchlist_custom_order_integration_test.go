package database

import "testing"

func TestWatchlistCustomOrderMigrationIntegration(t *testing.T) {
	for _, upgrade := range []bool{false, true} {
		name := "fresh"
		if upgrade {
			name = "upgrade_from_098"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			pool, _ := newMigrationTestPool(t, ctx, "watchlist_custom_order_")
			if upgrade {
				installMigrationPrefix(t, ctx, pool, 98, "098_account_planning_three_day_view.sql")
			} else if err := RunMigrations(ctx, pool); err != nil {
				t.Fatal(err)
			}
			exec := func(sql string) {
				t.Helper()
				if _, err := pool.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			exec(`INSERT INTO accounts(id,email,created_at,email_verified_at,verification_source) OVERRIDING SYSTEM VALUE VALUES(1,'one@example.com',now(),now(),'email'),(2,'two@example.com',now(),now(),'email')`)
			exec(`INSERT INTO public_movies(id,identity_anchor_tmdb_id,title,runtime_minutes) OVERRIDING SYSTEM VALUE VALUES(10,10,'Film',0),(20,20,'Autre',0)`)
			exec(`INSERT INTO account_watchlist_state(account_id,revision,sort_order,view_mode) VALUES(1,7,'release_asc','tags')`)
			exec(`INSERT INTO account_watchlist_items(account_id,public_movie_id,added_at) VALUES(1,10,'2026-09-01T12:00:00.123456Z'),(1,20,'2026-09-02T12:00:00Z'),(2,10,'2026-09-02T12:00:00Z')`)
			exec(`INSERT INTO account_watchlist_tags(account_id,id,name,name_key,color) OVERRIDING SYSTEM VALUE VALUES(1,100,'Été','été','blue')`)
			exec(`INSERT INTO account_watchlist_item_tags VALUES(1,10,100)`)
			exec(`UPDATE account_watchlist_state SET filter_tag_id=100`)
			snapshot := func() string {
				t.Helper()
				var data string
				err := pool.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY account_id,id) FROM account_watchlist_tags t),
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY account_id,public_movie_id,tag_id) FROM account_watchlist_item_tags t),
 (SELECT jsonb_agg(to_jsonb(t)-'custom_order_shared' ORDER BY account_id) FROM account_watchlist_state t),
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY account_id,public_movie_id) FROM account_watchlist_items t),
 (SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM accounts t),
 (SELECT jsonb_agg(to_jsonb(t)-'metacritic_id'-'non_film_category'-'non_film_kind' ORDER BY id) FROM public_movies t))::text`).Scan(&data)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			before := snapshot()
			for range 2 {
				if err := RunMigrations(ctx, pool); err != nil {
					t.Fatal(err)
				}
			}
			assertCompleteMigrationHistory(t, ctx, pool, mustEmbeddedMigrations(t))
			if snapshot() != before {
				t.Fatal("migration changed existing data or initialized absent state")
			}
			var valid bool
			var count int
			if err := pool.QueryRow(ctx, `SELECT custom_order_shared AND (SELECT count(*) FROM account_watchlist_state)=1 AND (SELECT count(*) FROM account_watchlist_item_positions)=0 FROM account_watchlist_state WHERE account_id=1`).Scan(&valid); err != nil || !valid {
				t.Fatal("missing shared default or backfilled positions", err)
			}
			exec(`UPDATE account_watchlist_state SET sort_order='custom',custom_order_shared=false WHERE account_id=1`)
			for _, order := range []any{nil, "", "Custom", "custom ", "manual"} {
				if _, err := pool.Exec(ctx, `UPDATE account_watchlist_state SET sort_order=$1 WHERE account_id=1`, order); err == nil {
					t.Fatal("invalid SQL sort accepted")
				}
			}
			if _, err := pool.Exec(ctx, `UPDATE account_watchlist_state SET custom_order_shared=NULL WHERE account_id=1`); err == nil {
				t.Fatal("null sharing flag accepted")
			}
			exec(`INSERT INTO account_watchlist_item_positions VALUES(1,10,'list',0),(1,20,'list',1),(1,10,'tags',1),(1,20,'tags',0),(2,10,'list',0)`)
			for _, row := range [][]any{
				{1, 10, "list", 2},    // duplicate view position for one saved row
				{1, 10, "grouped", 0}, // unknown view
				{1, 10, nil, 0},       // missing view
				{2, 20, "list", 0},    // film not saved by this account
				{3, 10, "list", 0},    // unknown account
				{2, 10, "tags", -1},   // negative position
				{2, 10, "tags", nil},  // missing position
			} {
				if _, err := pool.Exec(ctx, `INSERT INTO account_watchlist_item_positions VALUES($1,$2,$3,$4)`, row...); err == nil {
					t.Fatalf("invalid position %v accepted", row)
				}
			}
			// Removing a saved film or deleting the account cascades positions only.
			exec(`DELETE FROM account_watchlist_items WHERE account_id=1 AND public_movie_id=20`)
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM account_watchlist_item_positions WHERE account_id=1`).Scan(&count); err != nil || count != 2 {
				t.Fatal("film removal did not cascade its positions", err)
			}
			exec(`DELETE FROM accounts`)
			if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM account_watchlist_state)+(SELECT count(*) FROM account_watchlist_items)+(SELECT count(*) FROM account_watchlist_item_positions)`).Scan(&count); err != nil || count != 0 {
				t.Fatal("account cascade failed", err)
			}
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM public_movies`).Scan(&count); err != nil || count != 2 {
				t.Fatal("account deletion removed public movies", err)
			}
		})
	}
}
