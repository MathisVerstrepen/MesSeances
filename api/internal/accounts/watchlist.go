package accounts

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxWatchlistItems = 1000

var (
	ErrWatchlistChanged             = errors.New("watchlist changed")
	ErrWatchlistLimit               = errors.New("watchlist limit reached")
	ErrMovieNotFound                = errors.New("movie not found")
	ErrWatchlistUnavailable         = errors.New("watchlist unavailable")
	ErrWatchlistExternalUnavailable = errors.New("watchlist external unavailable")
)

type WatchlistMovie struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	PosterURL   string `json:"poster_url,omitempty"`
	ReleaseDate string `json:"release_date,omitempty"`
}

type WatchlistItem struct {
	WatchlistMovie
	AddedAt           time.Time `json:"added_at"`
	FrenchReleaseDate string    `json:"french_release_date,omitempty"`
	TagIDs            []string  `json:"tag_ids"`
	// Custom-order positions; absent for films added after the last saved order.
	ListPosition *int `json:"list_position,omitempty"`
	TagsPosition *int `json:"tags_position,omitempty"`
}

type WatchlistView struct {
	Username                string          `json:"username"`
	Revision                string          `json:"revision"`
	SortOrder               string          `json:"sort_order"`
	ViewMode                string          `json:"view_mode"`
	FilterTagID             *string         `json:"filter_tag_id"`
	CustomOrderShared       bool            `json:"custom_order_shared"`
	Items                   []WatchlistItem `json:"items"`
	Tags                    []WatchlistTag  `json:"tags"`
	ExternalSearchAvailable bool            `json:"external_search_available"`
}

// UNION (rather than UNION ALL) terminates even corrupt redirect cycles. Only
// actual canonical targets are returned; no title-based identity inference.
const watchlistResolution = `WITH RECURSIVE resolved(saved_id,id,redirect_to_id,added_at) AS (
 SELECT i.public_movie_id,p.id,p.redirect_to_id,i.added_at FROM account_watchlist_items i
 JOIN public_movies p ON p.id=i.public_movie_id WHERE i.account_id=$1
 UNION SELECT r.saved_id,p.id,p.redirect_to_id,r.added_at FROM resolved r
 JOIN public_movies p ON p.id=r.redirect_to_id
) `

const watchlistSummary = ` 'film-' || p.id::text,
 CASE WHEN o.title_overridden THEN o.title ELSE p.title END,
 COALESCE(CASE WHEN o.poster_url_overridden THEN o.poster_url ELSE p.poster_url END,''),
 COALESCE((CASE WHEN o.release_date_overridden THEN o.release_date ELSE p.release_date END)::text,'') `

func (s *Service) readWatchlist(ctx context.Context, tx pgx.Tx, a account) (WatchlistView, int64, error) {
	view := WatchlistView{Username: *a.username, Revision: "0", SortOrder: "added_desc", ViewMode: "list", CustomOrderShared: true, Items: []WatchlistItem{}, Tags: []WatchlistTag{}, ExternalSearchAvailable: s.watchlistProvider != nil}
	var revision int64
	err := tx.QueryRow(ctx, `SELECT revision,sort_order,view_mode,filter_tag_id::text,custom_order_shared FROM account_watchlist_state WHERE account_id=$1`, a.id).Scan(&revision, &view.SortOrder, &view.ViewMode, &view.FilterTagID, &view.CustomOrderShared)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return view, 0, ErrWatchlistUnavailable
	}
	view.Revision = strconv.FormatInt(revision, 10)
	view.Tags, err = readWatchlistTags(ctx, tx, a.id)
	if err != nil {
		return view, 0, err
	}
	rows, err := tx.Query(ctx, watchlistResolution+`SELECT `+watchlistSummary+`, saved.added_at, COALESCE(fr.french_release_date::text,''), saved.tag_ids, saved.list_position, saved.tags_position
 FROM (SELECT r.id,min(r.added_at) added_at,
 COALESCE(array_agg(DISTINCT t.tag_id ORDER BY t.tag_id) FILTER (WHERE t.tag_id IS NOT NULL),'{}'::bigint[]) tag_ids,
 min(pl.position) list_position, min(pt.position) tags_position
 FROM resolved r LEFT JOIN account_watchlist_item_tags t ON t.account_id=$1 AND t.public_movie_id=r.saved_id
 LEFT JOIN account_watchlist_item_positions pl ON pl.account_id=$1 AND pl.public_movie_id=r.saved_id AND pl.view_mode='list'
 LEFT JOIN account_watchlist_item_positions pt ON pt.account_id=$1 AND pt.public_movie_id=r.saved_id AND pt.view_mode='tags'
 WHERE r.redirect_to_id IS NULL GROUP BY r.id) saved
 JOIN public_movies p ON p.id=saved.id LEFT JOIN public_movie_metadata_overrides o ON o.public_movie_id=p.id
 `+watchlistReleaseObservation+` ORDER BY saved.added_at DESC, 'film-' || p.id::text`, a.id)
	if err != nil {
		return view, 0, ErrWatchlistUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var item WatchlistItem
		var tagIDs []int64
		if err := rows.Scan(&item.Slug, &item.Title, &item.PosterURL, &item.ReleaseDate, &item.AddedAt, &item.FrenchReleaseDate, &tagIDs, &item.ListPosition, &item.TagsPosition); err != nil {
			return view, 0, ErrWatchlistUnavailable
		}
		item.TagIDs = make([]string, len(tagIDs))
		for i, id := range tagIDs {
			item.TagIDs[i] = strconv.FormatInt(id, 10)
		}
		item.AddedAt = item.AddedAt.UTC()
		view.Items = append(view.Items, item)
	}
	if rows.Err() != nil {
		return view, 0, ErrWatchlistUnavailable
	}
	return view, revision, nil
}

func watchlistError(err error) error {
	if errors.Is(err, ErrUnavailable) {
		return ErrWatchlistUnavailable
	}
	return err
}

func (s *Service) Watchlist(ctx context.Context, raw string) (WatchlistView, error) {
	var view WatchlistView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, raw, true)
		if err != nil {
			return err
		}
		view, _, err = s.readWatchlist(ctx, tx, a)
		return err
	})
	if err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	return view, nil
}

// WatchlistScreeningMembership reads only the canonical identities needed by the homepage.
func (s *Service) WatchlistScreeningMembership(ctx context.Context, raw string) (string, []string, error) {
	var username string
	var slugs []string
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, raw, true)
		if err != nil {
			return err
		}
		username = *a.username
		rows, err := tx.Query(ctx, watchlistResolution+`SELECT DISTINCT 'film-' || id::text FROM resolved WHERE redirect_to_id IS NULL`, a.id)
		if err != nil {
			return ErrWatchlistUnavailable
		}
		slugs, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return ErrWatchlistUnavailable
		}
		return nil
	})
	if err != nil {
		return "", nil, watchlistError(err)
	}
	return username, slugs, nil
}

func resolveWatchlistMovie(ctx context.Context, tx pgx.Tx, slug string) (int64, error) {
	if !theaterPreferenceID.MatchString(slug) {
		return 0, ErrInvalidInput
	}
	var id int64
	err := tx.QueryRow(ctx, `WITH RECURSIVE target(id,redirect_to_id) AS (
 SELECT p.id,p.redirect_to_id FROM public_movies p WHERE 'film-' || p.id::text=$1
 UNION SELECT p.id,p.redirect_to_id FROM movie_slug_aliases a JOIN public_movies p ON p.id=a.public_movie_id WHERE a.slug=$1
 UNION SELECT p.id,p.redirect_to_id FROM target t JOIN public_movies p ON p.id=t.redirect_to_id
) SELECT id FROM target WHERE redirect_to_id IS NULL`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrMovieNotFound
	}
	if err != nil {
		return 0, ErrWatchlistUnavailable
	}
	return id, nil
}

func watchlistMembership(ctx context.Context, tx pgx.Tx, accountID, movieID int64) (bool, int, error) {
	var saved bool
	var count int
	err := tx.QueryRow(ctx, watchlistResolution+`SELECT EXISTS(SELECT 1 FROM resolved WHERE id=$2 AND redirect_to_id IS NULL),
 (SELECT count(*) FROM account_watchlist_items WHERE account_id=$1)`, accountID, movieID).Scan(&saved, &count)
	if err != nil {
		return false, 0, ErrWatchlistUnavailable
	}
	return saved, count, nil
}

func (s *Service) changeWatchlist(ctx context.Context, tx pgx.Tx, a account, id, revision int64, saved bool) error {
	exists, count, err := watchlistMembership(ctx, tx, a.id, id)
	if err != nil {
		return err
	}
	if exists == saved {
		return nil
	}
	if saved && count >= maxWatchlistItems {
		return ErrWatchlistLimit
	}
	if revision == maxTheaterPreferenceRevision {
		return ErrWatchlistUnavailable
	}
	if saved {
		_, err = tx.Exec(ctx, `INSERT INTO account_watchlist_items(account_id,public_movie_id,added_at) VALUES($1,$2,$3)`, a.id, id, s.now().UTC())
	} else {
		_, err = tx.Exec(ctx, watchlistResolution+`DELETE FROM account_watchlist_items WHERE account_id=$1 AND public_movie_id IN (SELECT saved_id FROM resolved WHERE id=$2 AND redirect_to_id IS NULL)`, a.id, id)
	}
	if err != nil {
		return ErrWatchlistUnavailable
	}
	_, err = tx.Exec(ctx, `INSERT INTO account_watchlist_state(account_id,revision) VALUES($1,$2) ON CONFLICT(account_id) DO UPDATE SET revision=EXCLUDED.revision`, a.id, revision+1)
	if err != nil {
		return ErrWatchlistUnavailable
	}
	return nil
}

func (s *Service) SaveWatchlist(ctx context.Context, raw, username, expectedRevision, slug string, saved bool) (WatchlistView, error) {
	revision, err := theaterRevision(expectedRevision)
	if err != nil || !theaterPreferenceID.MatchString(slug) {
		return WatchlistView{}, ErrInvalidInput
	}
	if err := s.sessionQuota(ctx, raw, "watchlist_write", false, true); err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	var view WatchlistView
	err = s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, raw, true)
		if err != nil {
			return err
		}
		if *a.username != username {
			return ErrUnauthorized
		}
		_, stored, err := s.readWatchlist(ctx, tx, a)
		if err != nil {
			return err
		}
		if stored != revision {
			return ErrWatchlistChanged
		}
		// Catalog writers never acquire account locks, so this order cannot invert.
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(6211428337968315)); err != nil {
			return ErrWatchlistUnavailable
		}
		id, err := resolveWatchlistMovie(ctx, tx, slug)
		if err != nil {
			return err
		}
		if err = s.changeWatchlist(ctx, tx, a, id, stored, saved); err != nil {
			return err
		}
		view, _, err = s.readWatchlist(ctx, tx, a)
		return err
	})
	if err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	return view, nil
}

func (s *Service) SaveWatchlistSort(ctx context.Context, raw, username, expectedRevision, sortOrder string) (WatchlistView, error) {
	revision, err := theaterRevision(expectedRevision)
	if err != nil {
		return WatchlistView{}, ErrInvalidInput
	}
	switch sortOrder {
	case "added_desc", "added_asc", "title_asc", "title_desc", "release_desc", "release_asc", "custom", "rating_desc":
	default:
		return WatchlistView{}, ErrInvalidInput
	}
	if err := s.sessionQuota(ctx, raw, "watchlist_write", false, true); err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	var view WatchlistView
	err = s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, raw, true)
		if err != nil {
			return err
		}
		if *a.username != username {
			return ErrUnauthorized
		}
		var stored int64
		view, stored, err = s.readWatchlist(ctx, tx, a)
		if err != nil {
			return err
		}
		if stored != revision {
			return ErrWatchlistChanged
		}
		if view.SortOrder == sortOrder {
			return nil
		}
		if stored == maxTheaterPreferenceRevision {
			return ErrWatchlistUnavailable
		}
		_, err = tx.Exec(ctx, `INSERT INTO account_watchlist_state(account_id,revision,sort_order) VALUES($1,$2,$3)
 ON CONFLICT(account_id) DO UPDATE SET revision=EXCLUDED.revision,sort_order=EXCLUDED.sort_order`, a.id, stored+1, sortOrder)
		if err != nil {
			return ErrWatchlistUnavailable
		}
		view.Revision = strconv.FormatInt(stored+1, 10)
		view.SortOrder = sortOrder
		return nil
	})
	if err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	return view, nil
}

func (s *Service) SaveWatchlistPreferences(ctx context.Context, raw, username, expectedRevision, viewMode, filterTagID string) (WatchlistView, error) {
	revision, err := theaterRevision(expectedRevision)
	if err != nil || (viewMode != "list" && viewMode != "tags") {
		return WatchlistView{}, ErrInvalidInput
	}
	var tagID *int64
	if filterTagID != "" {
		id, err := watchlistTMDBID(filterTagID)
		if err != nil {
			return WatchlistView{}, ErrInvalidInput
		}
		tagID = &id
	}
	if err := s.sessionQuota(ctx, raw, "watchlist_write", false, true); err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	var view WatchlistView
	err = s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, raw, true)
		if err != nil {
			return err
		}
		if *a.username != username {
			return ErrUnauthorized
		}
		var stored int64
		view, stored, err = s.readWatchlist(ctx, tx, a)
		if err != nil {
			return err
		}
		if stored != revision {
			return ErrWatchlistChanged
		}
		if tagID != nil {
			if _, err := readWatchlistTag(ctx, tx, a.id, *tagID); err != nil {
				return err
			}
		}
		currentFilter := ""
		if view.FilterTagID != nil {
			currentFilter = *view.FilterTagID
		}
		if view.ViewMode == viewMode && currentFilter == filterTagID {
			return nil
		}
		if stored == maxTheaterPreferenceRevision {
			return ErrWatchlistUnavailable
		}
		_, err = tx.Exec(ctx, `INSERT INTO account_watchlist_state(account_id,revision,view_mode,filter_tag_id) VALUES($1,$2,$3,$4)
 ON CONFLICT(account_id) DO UPDATE SET revision=EXCLUDED.revision,view_mode=EXCLUDED.view_mode,filter_tag_id=EXCLUDED.filter_tag_id`, a.id, stored+1, viewMode, tagID)
		if err != nil {
			return ErrWatchlistUnavailable
		}
		view.Revision = strconv.FormatInt(stored+1, 10)
		view.ViewMode = viewMode
		view.FilterTagID = nil
		if tagID != nil {
			view.FilterTagID = &filterTagID
		}
		return nil
	})
	if err != nil {
		return WatchlistView{}, watchlistError(err)
	}
	return view, nil
}
