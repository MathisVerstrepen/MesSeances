package accounts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// accountMovie is one film of an account list, read in a single statement.
type accountMovie struct {
	id    int64   // canonical film
	saved []int64 // stored rows that resolve to it, earliest addition first
	count int     // stored rows of the whole list
}

// Both resolve $1's stored rows to canonical films; $2 is the requested slug.
const (
	watchlistMovieSQL = watchlistResolution + accountMovieTarget + `SELECT t.id,
 ARRAY(SELECT saved_id FROM resolved r WHERE r.id=t.id AND r.redirect_to_id IS NULL ORDER BY added_at,saved_id),
 (SELECT count(*) FROM account_watchlist_items WHERE account_id=$1) FROM target t WHERE t.redirect_to_id IS NULL`
	watchedMovieSQL = watchedResolution + accountMovieTarget + `SELECT t.id,
 ARRAY(SELECT saved_id FROM resolved r WHERE r.id=t.id AND r.redirect_to_id IS NULL ORDER BY watched_at,saved_id),
 (SELECT count(*) FROM account_watched_items WHERE account_id=$1) FROM target t WHERE t.redirect_to_id IS NULL`
	accountMovieTarget = `, target(id,redirect_to_id) AS (
 SELECT p.id,p.redirect_to_id FROM public_movies p WHERE 'film-' || p.id::text=$2
 UNION SELECT p.id,p.redirect_to_id FROM movie_slug_aliases a JOIN public_movies p ON p.id=a.public_movie_id WHERE a.slug=$2
 UNION SELECT p.id,p.redirect_to_id FROM target t JOIN public_movies p ON p.id=t.redirect_to_id
) `
)

// readAccountMovie replaces the catalog writer lock, which a publication holds
// for tens of seconds. The caller holds the account row, so only the catalog
// can change meanwhile: writing the exact rows returned here is then the same
// as having saved just before a concurrent merge. Films are never deleted, and
// every read follows redirects, so such a row still shows as the merged film.
func readAccountMovie(ctx context.Context, tx pgx.Tx, query string, accountID int64, slug string, unavailable error) (accountMovie, error) {
	var movie accountMovie
	if !theaterPreferenceID.MatchString(slug) {
		return movie, ErrInvalidInput
	}
	err := tx.QueryRow(ctx, query, accountID, slug).Scan(&movie.id, &movie.saved, &movie.count)
	if errors.Is(err, pgx.ErrNoRows) {
		return movie, ErrMovieNotFound
	}
	if err != nil {
		return movie, unavailable
	}
	return movie, nil
}
