package accounts

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/moviesearch"
	"messeances/api/internal/tmdb"
)

const maxDirectorSearchResults = 10

type directorSearchProvider interface {
	SearchDirectors(context.Context, string) ([]tmdb.Person, error)
}

// DirectorSearchResult is a director an alert can follow. MovieCount counts
// the confirmed catalog films crediting them; external results count zero.
type DirectorSearchResult struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	MovieCount int    `json:"movie_count"`
}

type DirectorSearchView struct {
	Username       string                 `json:"username"`
	Directors      []DirectorSearchResult `json:"directors"`
	ExternalStatus string                 `json:"external_status"`
}

// SearchNotificationDirectors finds directors in the public catalog first,
// then completes the list with TMDB people known for directing.
func (s *Service) SearchNotificationDirectors(ctx context.Context, raw, username, rawQuery string) (DirectorSearchView, error) {
	query, err := watchlistQuery(rawQuery)
	if err != nil {
		return DirectorSearchView{}, err
	}
	search := moviesearch.Compile(query)
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	owner, err := s.watchlistOwner(ctx, raw, username, "director_search")
	if err != nil {
		return DirectorSearchView{}, directorSearchError(err)
	}
	view := DirectorSearchView{Username: username, Directors: []DirectorSearchResult{}, ExternalStatus: "disabled"}
	var external []tmdb.Person
	if provider, ok := s.watchlistProvider.(directorSearchProvider); ok && provider != nil {
		release, err := s.admitWatchlistExternal()
		if err != nil {
			return DirectorSearchView{}, err
		}
		defer release()
		providerCtx, providerCancel := context.WithTimeout(ctx, 5*time.Second)
		external, err = provider.SearchDirectors(providerCtx, query)
		providerCancel()
		view.ExternalStatus = "ready"
		if err != nil {
			external = nil
			view.ExternalStatus = "unavailable"
		}
	}
	err = s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, raw, true)
		if err != nil {
			return err
		}
		if a.id != owner.id || a.revision != owner.revision || *a.username != username {
			return ErrUnauthorized
		}
		rows, err := tx.Query(ctx, `SELECT (d->>'id')::bigint, min(d->>'name'), count(DISTINCT p.id)
 FROM public_movies p
 JOIN movie_metadata_cache m ON m.provider='tmdb' AND m.locale='fr-FR' AND m.provider_movie_id=p.confirmed_tmdb_id
 CROSS JOIN LATERAL jsonb_array_elements(m.directors) d
 WHERE p.redirect_to_id IS NULL
 GROUP BY 1 ORDER BY 3 DESC, 2, 1`)
		if err != nil {
			return ErrUnavailable
		}
		known := map[int64]bool{}
		for rows.Next() {
			var id int64
			var result DirectorSearchResult
			if err := rows.Scan(&id, &result.Name, &result.MovieCount); err != nil {
				rows.Close()
				return ErrUnavailable
			}
			if len(view.Directors) < maxDirectorSearchResults && search.Matches(result.Name, "") {
				result.ID = strconv.FormatInt(id, 10)
				view.Directors = append(view.Directors, result)
				known[id] = true
			}
		}
		rows.Close()
		if rows.Err() != nil || ctx.Err() != nil {
			return ErrUnavailable
		}
		for _, person := range external {
			if len(view.Directors) >= maxDirectorSearchResults {
				break
			}
			if person.ID <= 0 || known[person.ID] {
				continue
			}
			known[person.ID] = true
			view.Directors = append(view.Directors, DirectorSearchResult{ID: strconv.FormatInt(person.ID, 10), Name: person.Name})
		}
		return nil
	})
	if err != nil {
		return DirectorSearchView{}, directorSearchError(err)
	}
	return view, nil
}

func directorSearchError(err error) error {
	if errors.Is(err, ErrWatchlistUnavailable) {
		return ErrUnavailable
	}
	return err
}
