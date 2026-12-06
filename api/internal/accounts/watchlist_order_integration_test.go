package accounts

import (
	"errors"
	"reflect"
	"strconv"
	"testing"
)

func watchlistOrderPositions(view WatchlistView, viewMode string) map[string]int {
	positions := map[string]int{}
	for _, item := range view.Items {
		if position := watchlistItemPosition(item, viewMode); position != nil {
			positions[item.Slug] = *position
		}
	}
	return positions
}

func assertWatchlistOrder(t *testing.T, view WatchlistView, viewMode string, want map[string]int) {
	t.Helper()
	if got := watchlistOrderPositions(view, viewMode); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s positions = %v, want %v", viewMode, got, want)
	}
}

func watchlistSlugs(view WatchlistView) []string {
	slugs := make([]string, len(view.Items))
	for i, item := range view.Items {
		slugs[i] = item.Slug
	}
	return slugs
}

func TestWatchlistCustomOrderIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "order@example.com", "order_owner")
	two := f.complete(t, "other@example.com", "other_owner")
	raw := one.Cookie.Token
	a := watchlistSeedMovie(t, f, 10, "A")
	b := watchlistSeedMovie(t, f, 20, "B")
	c := watchlistSeedMovie(t, f, 30, "C")
	view, err := f.service.Watchlist(ctx, raw)
	if err != nil || !view.CustomOrderShared {
		t.Fatal("new watchlists share one custom order", err)
	}
	for _, slug := range []string{a, b, c} {
		if view, err = f.service.SaveWatchlist(ctx, raw, "order_owner", view.Revision, slug, true); err != nil {
			t.Fatal(err)
		}
	}
	apiOrder := watchlistSlugs(view)
	assertWatchlistOrder(t, view, "list", map[string]int{})
	if _, err := f.service.SaveWatchlistOrder(ctx, two.Cookie.Token, "order_owner", view.Revision, "list", []string{c, a, b}, true); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("owner guard", err)
	}
	if _, err := f.service.SaveWatchlistOrder(ctx, raw, "order_owner", "0", "list", []string{a}, true); !errors.Is(err, ErrWatchlistChanged) {
		t.Fatal("membership check preceded revision", err)
	}
	for _, slugs := range [][]string{{c, b}, {c, b, a, "film-40"}, {c, b, "film-40"}, {}} {
		if _, err := f.service.SaveWatchlistOrder(ctx, raw, "order_owner", view.Revision, "list", slugs, false); !errors.Is(err, ErrWatchlistChanged) {
			t.Fatal("partial or foreign order accepted", err)
		}
	}
	persisted, err := f.service.Watchlist(ctx, raw)
	if err != nil || !reflect.DeepEqual(persisted, view) {
		t.Fatal("rejected order changed state", err)
	}
	// advance runs one actual change and checks the shared revision contract.
	advance := func(operation func(revision string) (WatchlistView, error)) {
		t.Helper()
		before := view
		changed, err := operation(before.Revision)
		revision, _ := strconv.Atoi(before.Revision)
		if err != nil || changed.Revision != strconv.Itoa(revision+1) || !reflect.DeepEqual(changed.Tags, before.Tags) || changed.ViewMode != before.ViewMode {
			t.Fatal("write must advance the revision once and keep unrelated state", err)
		}
		if _, err := operation(before.Revision); !errors.Is(err, ErrWatchlistChanged) {
			t.Fatal("stale write accepted", err)
		}
		unchanged, err := operation(changed.Revision)
		if err != nil || !reflect.DeepEqual(unchanged, changed) {
			t.Fatal("repeated write was not a no-op", err)
		}
		view = changed
	}
	order := func(viewMode string, shared bool, slugs ...string) func(string) (WatchlistView, error) {
		return func(revision string) (WatchlistView, error) {
			return f.service.SaveWatchlistOrder(ctx, raw, "order_owner", revision, viewMode, slugs, shared)
		}
	}
	sort := func(sortOrder string) func(string) (WatchlistView, error) {
		return func(revision string) (WatchlistView, error) {
			return f.service.SaveWatchlistSort(ctx, raw, "order_owner", revision, sortOrder)
		}
	}

	// The first saved order selects the custom sort; the API keeps its item order.
	advance(order("list", true, c, a, b))
	if view.SortOrder != "custom" || !view.CustomOrderShared || !reflect.DeepEqual(watchlistSlugs(view), apiOrder) {
		t.Fatal("order save must select custom sort without reordering items")
	}
	assertWatchlistOrder(t, view, "list", map[string]int{c: 0, a: 1, b: 2})
	assertWatchlistOrder(t, view, "tags", map[string]int{})
	// While shared, the tag view edits the list order.
	advance(order("tags", true, b, c, a))
	assertWatchlistOrder(t, view, "list", map[string]int{b: 0, c: 1, a: 2})
	assertWatchlistOrder(t, view, "tags", map[string]int{})
	// Separating from the tag view gives it its own order; the list keeps the common one.
	advance(order("tags", false, a, b, c))
	if view.CustomOrderShared {
		t.Fatal("sharing flag not saved")
	}
	assertWatchlistOrder(t, view, "tags", map[string]int{a: 0, b: 1, c: 2})
	assertWatchlistOrder(t, view, "list", map[string]int{b: 0, c: 1, a: 2})
	advance(order("list", false, a, c, b))
	assertWatchlistOrder(t, view, "list", map[string]int{a: 0, c: 1, b: 2})
	assertWatchlistOrder(t, view, "tags", map[string]int{a: 0, b: 1, c: 2})
	// Sharing again with an unchanged order is still a write; it drops the tag order.
	advance(order("list", true, a, c, b))
	if !view.CustomOrderShared {
		t.Fatal("sharing flag not saved")
	}
	assertWatchlistOrder(t, view, "list", map[string]int{a: 0, c: 1, b: 2})
	assertWatchlistOrder(t, view, "tags", map[string]int{})
	// Separating from the list view leaves the tag view on the previous common order.
	advance(order("list", false, c, a, b))
	assertWatchlistOrder(t, view, "list", map[string]int{c: 0, a: 1, b: 2})
	assertWatchlistOrder(t, view, "tags", map[string]int{a: 0, c: 1, b: 2})
	// Another sort keeps saved positions for a later return to the custom order.
	advance(sort("title_desc"))
	advance(sort("custom"))
	assertWatchlistOrder(t, view, "list", map[string]int{c: 0, a: 1, b: 2})
	assertWatchlistOrder(t, view, "tags", map[string]int{a: 0, c: 1, b: 2})

	// A new film has no position; removal cascades its positions.
	d := watchlistSeedMovie(t, f, 40, "D")
	if view, err = f.service.SaveWatchlist(ctx, raw, "order_owner", view.Revision, d, true); err != nil || view.SortOrder != "custom" || view.CustomOrderShared {
		t.Fatal("membership write reset custom order preferences", err)
	}
	assertWatchlistOrder(t, view, "list", map[string]int{c: 0, a: 1, b: 2})
	if view, err = f.service.SaveWatchlist(ctx, raw, "order_owner", view.Revision, a, false); err != nil {
		t.Fatal(err)
	}
	var stored int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM account_watchlist_item_positions WHERE public_movie_id=10`).Scan(&stored); err != nil || stored != 0 {
		t.Fatal("removal kept positions", err)
	}
	assertWatchlistOrder(t, view, "tags", map[string]int{c: 1, b: 2})

	// A canonical merge keeps the smallest contributing position and saves to every row.
	releaseSQL(t, f, `UPDATE public_movies SET redirect_to_id=30,confirmed_tmdb_id=NULL WHERE id=20`)
	if view, err = f.service.Watchlist(ctx, raw); err != nil {
		t.Fatal(err)
	}
	assertWatchlistOrder(t, view, "list", map[string]int{c: 0})
	assertWatchlistOrder(t, view, "tags", map[string]int{c: 1})
	advance(order("list", false, d, c))
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM account_watchlist_item_positions WHERE view_mode='list' AND public_movie_id IN (20,30) AND position=1`).Scan(&stored); err != nil || stored != 2 {
		t.Fatal("merged rows did not share their new position", err)
	}
	// Sharing from the tag view writes the common order; the other owner never saw any of it.
	advance(order("tags", true, c, d))
	assertWatchlistOrder(t, view, "list", map[string]int{c: 0, d: 1})
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM account_watchlist_item_positions WHERE view_mode='tags'`).Scan(&stored); err != nil || stored != 0 {
		t.Fatal("shared order kept tag positions", err)
	}
	isolated, err := f.service.Watchlist(ctx, two.Cookie.Token)
	if err != nil || isolated.SortOrder != "added_desc" || !isolated.CustomOrderShared {
		t.Fatal("custom order leaked across owners", err)
	}

	// At maximum revision a no-op succeeds and a change rolls back.
	releaseSQL(t, f, `UPDATE account_watchlist_state SET revision=9007199254740991`)
	max := strconv.FormatInt(maxTheaterPreferenceRevision, 10)
	if view, err = f.service.SaveWatchlistOrder(ctx, raw, "order_owner", max, "tags", []string{c, d}, true); err != nil || view.Revision != max {
		t.Fatal("max no-op", err)
	}
	for _, operation := range []func(string) (WatchlistView, error){order("list", true, d, c), order("list", false, c, d)} {
		if _, err := operation(max); !errors.Is(err, ErrWatchlistUnavailable) {
			t.Fatal("exhausted revision changed state", err)
		}
		persisted, err := f.service.Watchlist(ctx, raw)
		if err != nil || !reflect.DeepEqual(persisted, view) {
			t.Fatal("max revision failed to roll back the order", err)
		}
	}
}
