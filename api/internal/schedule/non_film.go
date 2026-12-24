package schedule

import "messeances/api/internal/nonfilm"

// NonFilm tells that a public movie is a public session held in a cinema
// rather than a screening. Hidden sessions (room rentals, closures,
// box-office entries) never reach the public schedule.
type NonFilm struct {
	// Category is activity, talk or stage (a show performed on site).
	Category string `json:"category"`
	// Kind is game, workshop, animation, exhibition, visit or meeting for an
	// activity; lecture or encounter for a talk; show, comedy or hypnosis on
	// stage.
	Kind string `json:"kind"`
}

// SpecialScreening tells that a public movie is a screening without an
// ordinary film's identity: film_lecture (a travel film commented on stage)
// or surprise (a film revealed at the screening). It stays listed with films.
type SpecialScreening string

func (m PublicMovieRecord) nonFilm() nonfilm.Class {
	return nonfilm.Class{Category: nonfilm.Category(m.NonFilmCategory), Kind: nonfilm.Kind(m.NonFilmKind)}
}

func materializeNonFilm(record PublicMovieRecord) *NonFilm {
	class := record.nonFilm()
	if class.ListedWithFilms() || class.Category == nonfilm.CategoryHidden {
		return nil
	}
	return &NonFilm{Category: string(class.Category), Kind: string(class.Kind)}
}

func materializeSpecialScreening(record PublicMovieRecord) *SpecialScreening {
	class := record.nonFilm()
	if class.Category != nonfilm.CategoryScreening {
		return nil
	}
	value := SpecialScreening(class.Kind)
	return &value
}

// removeHiddenSessions drops the sessions of hidden public movies (room
// rentals, closures, box-office entries) and their retained week counts. It
// returns the hidden public movie IDs, whose pages do not exist publicly.
func removeHiddenSessions(data *Dataset) map[int64]bool {
	hidden := make(map[int64]bool)
	for _, movie := range data.PublicMovies {
		if movie.RedirectToID == 0 && movie.nonFilm().Category == nonfilm.CategoryHidden {
			hidden[movie.ID] = true
		}
	}
	if len(hidden) == 0 {
		return hidden
	}
	showtimes := data.Showtimes[:0]
	for _, showing := range data.Showtimes {
		if !hidden[showing.Movie.PublicMovieID] {
			showtimes = append(showtimes, showing)
		}
	}
	data.Showtimes = showtimes
	history := data.WeekHistory[:0]
	for _, row := range data.WeekHistory {
		if !hidden[row.PublicMovieID] {
			history = append(history, row)
		}
	}
	data.WeekHistory = history
	return hidden
}

// isNonFilm reports whether a canonical movie slug is an activity, a talk or
// an on-site show.
func (v *SnapshotView) isNonFilm(slug string) bool { return v.nonFilmMovies[slug] }

// NonFilmOverrideJoinSQL joins, as nf_o, the metadata overrides of the
// canonical public movie aliased c, for FilmPageSQL and TMDBPageSQL.
const NonFilmOverrideJoinSQL = ` LEFT JOIN public_movie_metadata_overrides nf_o ON nf_o.public_movie_id=c.id`

// effectiveNonFilmSQL is the class category of c, NULL for an ordinary film.
// An administrator's class wins over reconciliation's.
const effectiveNonFilmSQL = `CASE WHEN coalesce(nf_o.non_film_overridden,false) THEN nf_o.non_film_category ELSE c.non_film_category END`

// FilmPageSQL is an SQL condition on the canonical public movie c, joined
// with NonFilmOverrideJoinSQL: it is listed with films. Special screenings
// are; hidden sessions, activities, talks and on-site shows are not.
const FilmPageSQL = `coalesce(` + effectiveNonFilmSQL + `,'screening')='screening'`

// effectiveNonFilmKindSQL is the class kind of c, NULL for an ordinary film.
const effectiveNonFilmKindSQL = `CASE WHEN coalesce(nf_o.non_film_overridden,false) THEN nf_o.non_film_kind ELSE c.non_film_kind END`

// SpecialScreeningSQL, on a page satisfying FilmPageSQL, is its kind of
// special screening, empty for an ordinary film.
const SpecialScreeningSQL = `coalesce(` + effectiveNonFilmKindSQL + `,'')`

// TMDBPageSQL, joined likewise, is narrower: c is an ordinary film, which TMDB
// can identify.
const TMDBPageSQL = `(` + effectiveNonFilmSQL + `) IS NULL`

// PublicNonFilmPageSQL, joined likewise, is TMDBPageSQL's published
// complement: an activity, a talk, an on-site show or a special screening.
// Hidden sessions have no public page.
const PublicNonFilmPageSQL = `coalesce(` + effectiveNonFilmSQL + `,'hidden')<>'hidden'`

// FilmActivityEpisodeSQL is an SQL condition on an unaliased
// cinema_activity_episodes row: the page of its anchor source is listed with films.
// Cinema activity announces films only; rentals, activities, talks and on-site
// shows never appear as new in a cinema's programme. Neither do the special
// screenings whose kinds the text[] query parameter excluded lists.
func FilmActivityEpisodeSQL(excluded string) string {
	return `NOT EXISTS (SELECT 1 FROM public_movie_sources nf_s
 JOIN public_movies nf_p ON nf_p.id=nf_s.public_movie_id JOIN public_movies c ON c.id=coalesce(nf_p.redirect_to_id,nf_p.id)` + NonFilmOverrideJoinSQL + `
 WHERE (nf_s.source_provider,nf_s.source_movie_id)=(cinema_activity_episodes.anchor_provider,cinema_activity_episodes.anchor_source_movie_id)
 AND (NOT ` + FilmPageSQL + ` OR ` + SpecialScreeningSQL + `=ANY(` + excluded + `)))`
}
