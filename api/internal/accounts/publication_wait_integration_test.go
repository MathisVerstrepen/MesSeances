package accounts

import (
	"context"
	"testing"
	"time"

	"messeances/api/internal/publicmoviepg"
)

// A publication copies the whole schedule in one transaction, for tens of
// seconds. Saving a film must not wait for it, and a merge still uncommitted
// when the film is saved must apply to it afterwards.
func TestAccountFilmWritesDoNotWaitForPublicationIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	one := f.complete(t, "publication@example.com", "publication_owner")
	raw := one.Cookie.Token
	a := watchlistSeedMovie(t, f, 10, "Merged")
	b := watchlistSeedMovie(t, f, 20, "Target")
	c := watchlistSeedMovie(t, f, 30, "Removed")
	view, err := f.service.SaveWatchlist(t.Context(), raw, "publication_owner", "0", b, true)
	if err != nil {
		t.Fatal(err)
	}
	if view, err = f.service.SaveWatchlist(t.Context(), raw, "publication_owner", view.Revision, c, true); err != nil {
		t.Fatal(err)
	}
	if view, err = f.service.CreateWatchlistTag(t.Context(), raw, "publication_owner", view.Revision, "Tag", "red"); err != nil {
		t.Fatal(err)
	}
	tag := view.Tags[0].ID

	publication, err := f.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = publication.Rollback(context.Background()) }()
	// The real reconciliation takes the writer lock and every film row.
	if err = publicmoviepg.Reconcile(t.Context(), publication); err != nil {
		t.Fatal(err)
	}
	if _, err = publication.Exec(t.Context(), `UPDATE public_movies SET redirect_to_id=20,confirmed_tmdb_id=NULL WHERE id=10`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if view, err = f.service.SaveWatchlist(ctx, raw, "publication_owner", view.Revision, a, true); err != nil || len(view.Items) != 3 {
		t.Fatalf("add waited for the publication: %d films, %v", len(view.Items), err)
	}
	if view, err = f.service.AssignWatchlistTag(ctx, raw, "publication_owner", view.Revision, a, tag, true); err != nil {
		t.Fatal("tag waited for the publication:", err)
	}
	if view, err = f.service.SaveWatchlist(ctx, raw, "publication_owner", view.Revision, c, false); err != nil || len(view.Items) != 2 {
		t.Fatalf("removal waited for the publication: %d films, %v", len(view.Items), err)
	}
	preferences := defaultWatchedPreferences()
	preferences.AutoRemoveWatchlist = true
	watched, err := f.service.SaveWatchedPreferences(ctx, raw, "publication_owner", "0", preferences)
	if err != nil {
		t.Fatal("preferences waited for the publication:", err)
	}
	result, err := f.service.SaveWatched(ctx, raw, "publication_owner", watched.Revision, b, view.Revision, true)
	if err != nil || result.Watchlist == nil || len(result.Watchlist.Items) != 1 {
		t.Fatal("watched waited for the publication:", err)
	}
	if err = publication.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}

	// The film saved before the merge now shows as its target, tag included.
	if view, err = f.service.Watchlist(t.Context(), raw); err != nil || len(view.Items) != 1 || view.Items[0].Slug != b || len(view.Items[0].TagIDs) != 1 {
		t.Fatalf("merge lost the saved film: %+v %v", view.Items, err)
	}
	if view, err = f.service.SaveWatchlist(t.Context(), raw, "publication_owner", view.Revision, b, false); err != nil || len(view.Items) != 0 || watchedRows(t, f, "account_watchlist_items") != 0 {
		t.Fatalf("removal after the merge left the film: %+v %v", view.Items, err)
	}
}
