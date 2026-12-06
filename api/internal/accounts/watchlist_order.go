package accounts

import (
	"context"
	"regexp"

	"github.com/jackc/pgx/v5"
)

var watchlistCanonicalSlug = regexp.MustCompile(`^film-[1-9][0-9]{0,18}$`)

// watchlistOrderView is the position set a save writes: the list order, or the
// tag view's own order when the two views keep separate orders.
func watchlistOrderView(shared bool, viewMode string) string {
	if viewMode == "tags" && !shared {
		return "tags"
	}
	return "list"
}

func watchlistItemPosition(item WatchlistItem, viewMode string) *int {
	if viewMode == "tags" {
		return item.TagsPosition
	}
	return item.ListPosition
}

// SaveWatchlistOrder stores slugs, a permutation of the whole canonical
// membership, as the custom order displayed by viewMode, chooses whether the
// list and tag views share it, and selects the custom sort, all in one
// revision. Any other film set means the list changed meanwhile.
func (s *Service) SaveWatchlistOrder(ctx context.Context, raw, username, expectedRevision, viewMode string, slugs []string, shared bool) (WatchlistView, error) {
	if _, err := theaterRevision(expectedRevision); err != nil || (viewMode != "list" && viewMode != "tags") || len(slugs) > maxWatchlistItems {
		return WatchlistView{}, ErrInvalidInput
	}
	seen := make(map[string]bool, len(slugs))
	for _, slug := range slugs {
		if !watchlistCanonicalSlug.MatchString(slug) || seen[slug] {
			return WatchlistView{}, ErrInvalidInput
		}
		seen[slug] = true
	}
	if err := s.sessionQuota(ctx, raw, "watchlist_write", false, true); err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	return s.mutateWatchlist(ctx, raw, username, expectedRevision, func(tx pgx.Tx, a account, view WatchlistView) (bool, error) {
		if len(view.Items) != len(slugs) {
			return false, ErrWatchlistChanged
		}
		target := watchlistOrderView(shared, viewMode)
		unchanged := view.SortOrder == "custom" && view.CustomOrderShared == shared
		positions := make(map[string]*int, len(view.Items))
		for _, item := range view.Items {
			positions[item.Slug] = watchlistItemPosition(item, target)
		}
		for i, slug := range slugs {
			position, saved := positions[slug]
			if !saved {
				return false, ErrWatchlistChanged
			}
			if position == nil || *position != i {
				unchanged = false
			}
		}
		if unchanged {
			return false, nil
		}
		exec := func(query string, args ...any) error {
			if _, err := tx.Exec(ctx, query, args...); err != nil {
				return ErrWatchlistUnavailable
			}
			return nil
		}
		// A shared order never keeps tag positions. Separating while editing the
		// list leaves the tag view on the previous common order.
		if shared || (view.CustomOrderShared && target == "list") {
			if err := exec(`DELETE FROM account_watchlist_item_positions WHERE account_id=$1 AND view_mode='tags'`, a.id); err != nil {
				return false, err
			}
		}
		if !shared && view.CustomOrderShared && target == "list" {
			if err := exec(`INSERT INTO account_watchlist_item_positions(account_id,public_movie_id,view_mode,position)
 SELECT account_id,public_movie_id,'tags',position FROM account_watchlist_item_positions WHERE account_id=$1 AND view_mode='list'`, a.id); err != nil {
				return false, err
			}
		}
		if err := exec(`DELETE FROM account_watchlist_item_positions WHERE account_id=$1 AND view_mode=$2`, a.id, target); err != nil {
			return false, err
		}
		// Every saved row resolving to a canonical film takes that film's position.
		if err := exec(watchlistResolution+`INSERT INTO account_watchlist_item_positions(account_id,public_movie_id,view_mode,position)
 SELECT $1,r.saved_id,$2,(o.ord-1)::integer FROM resolved r
 JOIN unnest($3::text[]) WITH ORDINALITY o(slug,ord) ON o.slug='film-' || r.id::text
 WHERE r.redirect_to_id IS NULL`, a.id, target, slugs); err != nil {
			return false, err
		}
		return true, exec(`INSERT INTO account_watchlist_state(account_id,revision,sort_order,custom_order_shared) VALUES($1,1,'custom',$2)
 ON CONFLICT(account_id) DO UPDATE SET sort_order='custom',custom_order_shared=EXCLUDED.custom_order_shared`, a.id, shared)
	})
}
