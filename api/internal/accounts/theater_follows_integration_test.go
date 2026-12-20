package accounts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"messeances/api/internal/database"
)

func TestTheaterFollowPersistenceIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "one@example.com", "follow_one")
	two := f.complete(t, "two@example.com", "follow_two")
	var initialAuthRevision int64
	if err := f.pool.QueryRow(ctx, `SELECT auth_revision FROM accounts WHERE email='one@example.com'`).Scan(&initialAuthRevision); err != nil {
		t.Fatal(err)
	}
	assertView := func(raw, username, revision string, ids, hidden []string) {
		t.Helper()
		v, err := f.service.TheaterFollows(ctx, raw)
		if err != nil || v.Username != username || v.Revision != revision || v.TheaterIDs == nil || v.HiddenTheaterIDs == nil || !slices.Equal(v.TheaterIDs, ids) || !slices.Equal(v.HiddenTheaterIDs, hidden) {
			t.Fatalf("view %+v: %v", v, err)
		}
	}
	selectTheaters := func(revision string, ids ...string) {
		t.Helper()
		if _, err := f.service.SaveTheaterPreferences(ctx, one.Cookie.Token, "follow_one", revision, ids); err != nil {
			t.Fatal(err)
		}
	}
	assertView(one.Cookie.Token, "follow_one", "0", []string{}, []string{})
	// Only selected cinemas can be shown or hidden.
	for _, followed := range []bool{true, false} {
		if _, err := f.service.SaveTheaterFollows(ctx, one.Cookie.Token, "follow_one", "0", []string{"ugc-1"}, followed); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("unselected cinema accepted", err)
		}
	}
	var rows int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM account_activity_hidden_theaters`).Scan(&rows); err != nil || rows != 0 {
		t.Fatal("empty read/remove wrote state")
	}
	// A selected cinema is followed by default.
	selectTheaters("0", "unknown-z", "ugc-2", "ugc-1")
	assertView(one.Cookie.Token, "follow_one", "1", []string{"ugc-1", "ugc-2", "unknown-z"}, []string{})
	if _, err := f.service.SaveTheaterFollows(ctx, two.Cookie.Token, "follow_one", "1", []string{"ugc-1"}, false); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("client chose owner")
	}
	for _, step := range []struct {
		expected, revision string
		ids, followedIDs   []string
		followed           bool
	}{
		{"1", "1", []string{"ugc-1"}, []string{"ugc-1", "ugc-2", "unknown-z"}, true},
		{"1", "2", []string{"ugc-1"}, []string{"ugc-2", "unknown-z"}, false},
		{"2", "2", []string{"ugc-1"}, []string{"ugc-2", "unknown-z"}, false},
		{"2", "3", []string{"unknown-z", "ugc-2"}, []string{}, false},
		{"3", "4", []string{"ugc-2", "ugc-1"}, []string{"ugc-1", "ugc-2"}, true},
	} {
		v, err := f.service.SaveTheaterFollows(ctx, one.Cookie.Token, "follow_one", step.expected, step.ids, step.followed)
		if err != nil || v.Revision != step.revision || v.TheaterIDs == nil || !slices.Equal(v.TheaterIDs, step.followedIDs) {
			t.Fatalf("mutation %+v: %v", v, err)
		}
	}
	if _, err := f.service.SaveTheaterFollows(ctx, one.Cookie.Token, "follow_one", "3", []string{"ugc-1"}, true); !errors.Is(err, ErrTheaterFollowsChanged) {
		t.Fatal("stale no-op succeeded")
	}
	assertView(one.Cookie.Token, "follow_one", "4", []string{"ugc-1", "ugc-2"}, []string{"unknown-z"})
	// Deselecting a hidden cinema forgets it: selected again, it is followed.
	selectTheaters("1", "ugc-1", "ugc-2")
	assertView(one.Cookie.Token, "follow_one", "6", []string{"ugc-1", "ugc-2"}, []string{})
	selectTheaters("2", "ugc-1", "ugc-2", "unknown-z")
	assertView(one.Cookie.Token, "follow_one", "7", []string{"ugc-1", "ugc-2", "unknown-z"}, []string{})
	if _, err := f.service.SaveTheaterFollows(ctx, one.Cookie.Token, "follow_one", "7", []string{"ugc-2"}, false); err != nil {
		t.Fatal(err)
	}
	// Any selection change moves the revision, even when nothing hidden goes.
	selectTheaters("3", "ugc-2", "unknown-z")
	assertView(one.Cookie.Token, "follow_one", "9", []string{"unknown-z"}, []string{"ugc-2"})
	assertView(two.Cookie.Token, "follow_two", "0", []string{}, []string{})
	// Membership is separate from account authority and other resources.
	var revision int64
	if err := f.pool.QueryRow(ctx, `SELECT auth_revision FROM accounts WHERE email='one@example.com'`).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if revision != initialAuthRevision {
		t.Fatalf("follow changed auth revision: before=%d after=%d", initialAuthRevision, revision)
	}
	if err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM account_watchlist_state)+(SELECT count(*) FROM account_watchlist_items)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatal("follow wrote watchlist")
	}
	login, err := f.service.Login(ctx, "one@example.com", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	assertView(login.Cookie.Token, "follow_one", "9", []string{"unknown-z"}, []string{"ugc-2"})
	if err = f.service.Logout(ctx, one.Cookie.Token, false); err != nil {
		t.Fatal(err)
	}
	assertView(login.Cookie.Token, "follow_one", "9", []string{"unknown-z"}, []string{"ugc-2"})
}

func TestTheaterFollowSchemaIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	a := f.complete(t, "schema@example.com", "follow_schema")
	if _, err := f.service.SaveTheaterPreferences(t.Context(), a.Cookie.Token, "follow_schema", "0", []string{"ugc-1", "ugc-2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SaveTheaterFollows(t.Context(), a.Cookie.Token, "follow_schema", "1", []string{"ugc-1"}, false); err != nil {
		t.Fatal(err)
	}
	var before, after time.Time
	if err := f.pool.QueryRow(t.Context(), `SELECT applied_at FROM movieflow_schema_migrations WHERE version=103 AND name='103_account_activity_hidden_theaters.sql'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := database.RunMigrations(t.Context(), f.pool); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(t.Context(), `SELECT applied_at FROM movieflow_schema_migrations WHERE version=103`).Scan(&after); err != nil || !before.Equal(after) {
		t.Fatal("migration reapplied", err)
	}
	for _, statement := range []string{
		`UPDATE account_activity_hidden_theaters SET revision=0`,
		`UPDATE account_activity_hidden_theaters SET revision=9007199254740992`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=NULL`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=ARRAY['']`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=ARRAY['ugc/1']`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=ARRAY['ugc-1',NULL]`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=ARRAY['ugc-1','ugc-1']`,
		`UPDATE account_activity_hidden_theaters SET theater_ids='[0:0]={ugc-1}'::text[]`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=ARRAY[['ugc-1','ugc-2']]`,
		`UPDATE account_activity_hidden_theaters SET theater_ids=ARRAY(SELECT 'unknown-'||n FROM generate_series(1,4097) n)`,
		`INSERT INTO account_activity_hidden_theaters VALUES(9223372036854775807,1,'{}')`,
		`INSERT INTO account_activity_hidden_theaters SELECT * FROM account_activity_hidden_theaters`,
		`SELECT 1 FROM account_theater_follows`,
	} {
		if _, err := f.pool.Exec(t.Context(), statement); err == nil {
			t.Fatal("invalid private state accepted", statement)
		}
	}
	v, err := f.service.TheaterFollows(t.Context(), a.Cookie.Token)
	if err != nil || v.Revision != "2" || !slices.Equal(v.TheaterIDs, []string{"ugc-2"}) || !slices.Equal(v.HiddenTheaterIDs, []string{"ugc-1"}) {
		t.Fatal("constraint/reapply changed state", v, err)
	}
}

func TestTheaterFollowCapacityAndExhaustionIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	a := f.complete(t, "cap@example.com", "follow_cap")
	ids := make([]string, maxTheaterPreferences)
	for i := range ids {
		ids[i] = fmt.Sprintf("unknown-%04d", i)
	}
	ctx := t.Context()
	storedIDs := slices.Clone(ids)
	slices.Reverse(storedIDs)
	if _, err := f.pool.Exec(ctx, `INSERT INTO account_theater_preferences(account_id,revision,theater_ids) SELECT id,1,$1 FROM accounts WHERE email='cap@example.com'`, storedIDs); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_cap", "0", ids, false); !errors.Is(err, ErrTheaterFollowsChanged) {
		t.Fatal("selection before CAS")
	}
	if _, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_cap", "1", append(slices.Clone(ids), "extra"), false); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("more cinemas than a selection accepted")
	}
	v, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_cap", "1", storedIDs, false)
	if err != nil || v.Revision != "2" || len(v.TheaterIDs) != 0 || !slices.Equal(v.HiddenTheaterIDs, ids) {
		t.Fatal("hiding a full selection failed", err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE account_activity_hidden_theaters SET revision=$1`, maxTheaterPreferenceRevision); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE account_theater_preferences SET revision=$1`, maxTheaterPreferenceRevision-1); err != nil {
		t.Fatal(err)
	}
	// Both revisions near their limit still fit the combined revision.
	maxRevision := strconv.FormatInt(2*maxTheaterPreferenceRevision-1, 10)
	if v, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_cap", maxRevision, ids[:1], false); err != nil || v.Revision != maxRevision {
		t.Fatal("max-revision no-op rejected", err)
	}
	if _, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_cap", maxRevision, ids[:1], true); !errors.Is(err, ErrUnavailable) {
		t.Fatal("revision exhausted write succeeded")
	}
	// Pruning an exhausted hidden list fails the selection write as a whole.
	if _, err := f.service.SaveTheaterPreferences(ctx, a.Cookie.Token, "follow_cap", strconv.FormatInt(maxTheaterPreferenceRevision-1, 10), ids[1:]); !errors.Is(err, ErrUnavailable) {
		t.Fatal("selection write pruned an exhausted hidden list", err)
	}
	v, err = f.service.TheaterFollows(ctx, a.Cookie.Token)
	if err != nil || v.Revision != maxRevision || !slices.Equal(v.HiddenTheaterIDs, ids) {
		t.Fatal("exhaustion mutated state")
	}
}

func TestTheaterFollowConcurrentCASIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	one := f.complete(t, "cas@example.com", "follow_cas")
	two, err := f.service.Login(t.Context(), "cas@example.com", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SaveTheaterPreferences(t.Context(), one.Cookie.Token, "follow_cas", "0", []string{"unknown-1-0", "unknown-1-1", "unknown-2-0", "unknown-2-1"}); err != nil {
		t.Fatal(err)
	}
	for _, revision := range []string{"1", "2"} {
		start := make(chan struct{})
		done := make(chan error, 2)
		for i, raw := range []string{one.Cookie.Token, two.Cookie.Token} {
			go func() {
				<-start
				_, err := f.service.SaveTheaterFollows(t.Context(), raw, "follow_cas", revision, []string{"unknown-" + revision + "-" + strconv.Itoa(i)}, false)
				done <- err
			}()
		}
		close(start)
		success, conflict := 0, 0
		for range 2 {
			err := <-done
			switch {
			case err == nil:
				success++
			case errors.Is(err, ErrTheaterFollowsChanged):
				conflict++
			default:
				t.Fatal(err)
			}
		}
		if success != 1 || conflict != 1 {
			t.Fatal("CAS winners", success, conflict)
		}
		a, err := f.service.TheaterFollows(t.Context(), one.Cookie.Token)
		if err != nil {
			t.Fatal(err)
		}
		b, err := f.service.TheaterFollows(t.Context(), two.Cookie.Token)
		if err != nil || a.Revision != b.Revision || !slices.Equal(a.TheaterIDs, b.TheaterIDs) || !slices.Equal(a.HiddenTheaterIDs, b.HiddenTheaterIDs) {
			t.Fatal("sessions differ")
		}
	}
}

func TestTheaterFollowRollbackIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	a := f.complete(t, "rollback@example.com", "follow_rollback")
	ctx := t.Context()
	if _, err := f.service.SaveTheaterPreferences(ctx, a.Cookie.Token, "follow_rollback", "0", []string{"reject-me", "unknown"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `ALTER TABLE account_activity_hidden_theaters ADD CONSTRAINT fixture_reject_hidden CHECK (NOT ('reject-me'=ANY(theater_ids)))`); err != nil {
		t.Fatal(err)
	}
	for _, revision := range []string{"1", "2"} {
		digest, _ := TokenDigest(a.Cookie.Token)
		var before, after time.Time
		if err := f.pool.QueryRow(ctx, `SELECT last_seen_at FROM account_sessions WHERE token_digest=$1`, digest[:]).Scan(&before); err != nil {
			t.Fatal(err)
		}
		f.advance(time.Minute)
		v, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_rollback", revision, []string{"reject-me"}, false)
		if !errors.Is(err, ErrUnavailable) || v.Username != "" || v.TheaterIDs != nil {
			t.Fatal("failed commit leaked data")
		}
		if err := f.pool.QueryRow(ctx, `SELECT last_seen_at FROM account_sessions WHERE token_digest=$1`, digest[:]).Scan(&after); err != nil || !before.Equal(after) {
			t.Fatal("failed write retained session touch")
		}
		v, err = f.service.TheaterFollows(ctx, a.Cookie.Token)
		if err != nil || v.Revision != revision || len(v.TheaterIDs) != 2 || len(v.HiddenTheaterIDs) != 0 {
			t.Fatal("rollback lost state")
		}
		if revision == "1" {
			if _, err = f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_rollback", "1", []string{"unknown"}, false); err != nil {
				t.Fatal(err)
			}
			if _, err = f.pool.Exec(ctx, `UPDATE account_activity_hidden_theaters SET theater_ids='{}'`); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestTheaterFollowAuthorizationIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	assertDenied := func(raw string, want error) {
		t.Helper()
		if _, err := f.service.TheaterFollows(t.Context(), raw); !errors.Is(err, want) {
			t.Fatalf("read %v want %v", err, want)
		}
		if _, err := f.service.SaveTheaterFollows(t.Context(), raw, "follow_auth", "0", []string{"ugc-1"}, false); !errors.Is(err, want) {
			t.Fatalf("write %v want %v", err, want)
		}
	}
	assertDenied("", ErrUnauthorized)
	f.register(t, "pending@example.com", testPassword)
	pending, err := f.service.Login(t.Context(), "pending@example.com", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	assertDenied(pending.Cookie.Token, ErrPending)
	assertDenied(f.pending(t, "username@example.com").Cookie.Token, ErrPending)
	a := f.complete(t, "auth@example.com", "follow_auth")
	if err := f.service.Logout(t.Context(), a.Cookie.Token, true); err != nil {
		t.Fatal(err)
	}
	assertDenied(a.Cookie.Token, ErrUnauthorized)
	for _, expiry := range []time.Duration{SessionIdleLifetime, SessionLifetime} {
		a, err = f.service.Login(t.Context(), "auth@example.com", testPassword, "")
		if err != nil {
			t.Fatal(err)
		}
		f.advance(expiry)
		assertDenied(a.Cookie.Token, ErrUnauthorized)
	}
}

func TestTheaterFollowRevocationAndDeletionRaceIntegration(t *testing.T) {
	requireFollowDatabase(t)
	for _, operation := range []string{"revoke", "delete"} {
		t.Run(operation, func(t *testing.T) {
			f := newLifecycleFixture(t)
			a := f.complete(t, "race@example.com", "follow_race")
			if _, err := f.service.SaveTheaterPreferences(t.Context(), a.Cookie.Token, "follow_race", "0", []string{"ugc-1", "ugc-2"}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.service.SaveTheaterFollows(t.Context(), a.Cookie.Token, "follow_race", "1", []string{"ugc-1"}, false); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			tx, err := f.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			var id int64
			if err = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE email='race@example.com' FOR UPDATE`).Scan(&id); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := f.service.SaveTheaterFollows(ctx, a.Cookie.Token, "follow_race", "2", []string{"ugc-2"}, false)
				done <- err
			}()
			if operation == "delete" {
				_, err = tx.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, id)
			} else {
				err = revoke(ctx, tx, &account{id: id, revision: 1})
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err = <-done; !errors.Is(err, ErrUnauthorized) {
				t.Fatal("stale write accepted", err)
			}
			var revision int64
			err = f.pool.QueryRow(ctx, `SELECT revision FROM account_activity_hidden_theaters WHERE account_id=$1`, id).Scan(&revision)
			if operation == "delete" {
				if !errors.Is(err, pgx.ErrNoRows) {
					t.Fatal("cascade missing")
				}
			} else if err != nil || revision != 1 {
				t.Fatal("revoked write mutated state")
			}
		})
	}
}

func requireFollowDatabase(t *testing.T) {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL is required for integration tests")
	}
}
