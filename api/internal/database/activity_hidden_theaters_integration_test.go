package database

import (
	"slices"
	"testing"
)

func TestActivityHiddenTheatersMigrationIntegration(t *testing.T) {
	ctx := t.Context()
	pool, _ := newMigrationTestPool(t, ctx, "movieflow_activity_hidden_migration_")
	installMigrationPrefix(t, ctx, pool, 102, "102_cotecine_moved_cinemas.sql")
	// 1 followed part of its selection, 2 followed nothing (empty list), 3 has no
	// follow row, 4 followed cinemas without any selection, 5 followed 65 cinemas.
	mustCinevilleSQL(t, ctx, pool, `INSERT INTO accounts(email,created_at,pending_kind)
 SELECT 'fixture'||n||'@example.test',now(),'email' FROM generate_series(1,5) n`)
	mustCinevilleSQL(t, ctx, pool, `INSERT INTO account_theater_preferences(account_id,revision,theater_ids) VALUES
 (1,4,ARRAY['ugc-4','ugc-1','ugc-3','ugc-2']),(2,2,ARRAY['ugc-1']),(3,1,ARRAY['ugc-1']),
 (5,1,ARRAY(SELECT 'ugc-'||n FROM generate_series(1,70) n))`)
	mustCinevilleSQL(t, ctx, pool, `INSERT INTO account_theater_follows(account_id,revision,theater_ids) VALUES
 (1,7,ARRAY['ugc-3','ugc-1','gone-9']),(2,3,'{}'),(4,2,ARRAY['ugc-1']),
 (5,65,ARRAY(SELECT 'ugc-'||n FROM generate_series(1,65) n))`)
	mustCinevilleSQL(t, ctx, pool, `INSERT INTO account_notification_rules(account_id,kind,theater_scope,theater_ids,include_returns,armed_after_event_id,created_at,updated_at) VALUES
 (1,'cinema_activity','followed','{}',true,5,now(),now()),
 (1,'watchlist_screening','followed','{}',false,5,now(),now()),
 (1,'cinema_activity','preferred','{}',false,5,now(),now()),
 (1,'watchlist_screening','custom',ARRAY['ugc-9'],false,5,now(),now()),
 (2,'cinema_activity','followed','{}',false,5,now(),now()),
 (3,'cinema_activity','followed','{}',false,5,now(),now()),
 (5,'cinema_activity','followed','{}',false,5,now(),now())`)
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}

	hidden := map[int64][]string{}
	revisions := map[int64]int64{}
	rows, err := pool.Query(ctx, `SELECT account_id,revision,theater_ids FROM account_activity_hidden_theaters`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, revision int64
		var ids []string
		if err := rows.Scan(&id, &revision, &ids); err != nil {
			t.Fatal(err)
		}
		hidden[id], revisions[id] = ids, revision
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	// Selected but unfollowed cinemas are hidden, in canonical order; the follow
	// revision carries over. Accounts without a follow choice hide nothing.
	want := map[int64][]string{1: {"ugc-2", "ugc-4"}, 2: {}, 4: {}, 5: {"ugc-66", "ugc-67", "ugc-68", "ugc-69", "ugc-70"}}
	if len(hidden) != len(want) {
		t.Fatalf("hidden rows %v", hidden)
	}
	for id, ids := range want {
		if !slices.Equal(hidden[id], ids) {
			t.Fatalf("account %d hidden %v want %v", id, hidden[id], ids)
		}
	}
	if revisions[1] != 7 || revisions[2] != 3 || revisions[4] != 2 || revisions[5] != 65 {
		t.Fatalf("revisions %v", revisions)
	}

	// Followed-scope rules keep their cinemas as a custom list, or cover the
	// selection when their follow list is empty, missing or too long.
	type rule struct {
		account int64
		kind    string
		scope   string
		ids     []string
		returns bool
		armed   int64
	}
	got := []rule{}
	rows, err = pool.Query(ctx, `SELECT account_id,kind,theater_scope,theater_ids,include_returns,armed_after_event_id FROM account_notification_rules ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var r rule
		if err := rows.Scan(&r.account, &r.kind, &r.scope, &r.ids, &r.returns, &r.armed); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	wantRules := []rule{
		{1, "cinema_activity", "custom", []string{"gone-9", "ugc-1", "ugc-3"}, true, 5},
		{1, "watchlist_screening", "custom", []string{"gone-9", "ugc-1", "ugc-3"}, false, 5},
		{1, "cinema_activity", "preferred", []string{}, false, 5},
		{1, "watchlist_screening", "custom", []string{"ugc-9"}, false, 5},
		{2, "cinema_activity", "preferred", []string{}, false, 5},
		{3, "cinema_activity", "preferred", []string{}, false, 5},
		{5, "cinema_activity", "preferred", []string{}, false, 5},
	}
	if len(got) != len(wantRules) {
		t.Fatalf("rules %+v", got)
	}
	for i := range got {
		g, w := got[i], wantRules[i]
		if g.account != w.account || g.kind != w.kind || g.scope != w.scope || !slices.Equal(g.ids, w.ids) || g.returns != w.returns || g.armed != w.armed {
			t.Fatalf("rule %d = %+v want %+v", i, g, w)
		}
	}

	for _, statement := range []string{
		`SELECT 1 FROM account_theater_follows`,
		`INSERT INTO account_notification_rules(account_id,kind,theater_scope,armed_after_event_id,created_at,updated_at) VALUES(1,'cinema_activity','followed',0,now(),now())`,
	} {
		if _, err := pool.Exec(ctx, statement); err == nil {
			t.Fatal("retired follow state accepted", statement)
		}
	}
}
