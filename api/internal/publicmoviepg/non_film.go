package publicmoviepg

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/nonfilm"
)

// classifyNonFilm tells from its sources whether a reconciled page is anything
// but an ordinary film: a room rental, an activity, a talk, a surprise film…
// A confirmed TMDB movie is a film.
func classifyNonFilm(item *component) nonfilm.Class {
	sources := make([]nonfilm.Source, 0, len(item.members))
	for _, member := range item.members {
		sources = append(sources, nonfilm.Source{Provider: member.key.provider, Title: member.title, Genres: member.genres})
	}
	return nonfilm.ClassifyPage(item.metadata.tmdbID, sources)
}

type nonFilmAssignment struct {
	ID       int64   `json:"id"`
	Category *string `json:"category"`
	Kind     *string `json:"kind"`
}

// persistNonFilm writes the classification of every reconciled page. The
// columns come from migration 104; older schemas, which migration tests
// publish under, have nothing to write.
func persistNonFilm(ctx context.Context, tx pgx.Tx, components []*component) error {
	var present bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_attribute
WHERE attrelid='public_movies'::regclass AND attname='non_film_category' AND NOT attisdropped)`).Scan(&present); err != nil {
		return fmt.Errorf("read public movie schema failed")
	}
	if !present {
		return nil
	}
	assignments := make([]nonFilmAssignment, 0, len(components))
	for _, item := range components {
		class := classifyNonFilm(item)
		assignment := nonFilmAssignment{ID: item.publicID}
		if !class.IsFilm() {
			category, kind := string(class.Category), string(class.Kind)
			assignment.Category, assignment.Kind = &category, &kind
		}
		assignments = append(assignments, assignment)
	}
	if _, err := tx.Exec(ctx, `UPDATE public_movies movie SET non_film_category=v.category, non_film_kind=v.kind,
    updated_at=CURRENT_TIMESTAMP
FROM jsonb_to_recordset($1::jsonb) AS v(id bigint, category text, kind text)
WHERE movie.id=v.id AND movie.redirect_to_id IS NULL
    AND (movie.non_film_category, movie.non_film_kind) IS DISTINCT FROM (v.category, v.kind)`, assignments); err != nil {
		return fmt.Errorf("write public movie non-film classification failed")
	}
	return nil
}
