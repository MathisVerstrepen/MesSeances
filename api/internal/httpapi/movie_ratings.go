package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/ratings"
)

// RatingReader reads the ratings other sites give to films. They are shown on
// the website only: these routes stay out of the public API documentation.
type RatingReader interface {
	Movie(ctx context.Context, tmdbID int64) ([]ratings.Published, error)
	Examples(ctx context.Context, now time.Time) ([]ratings.Example, error)
}

type movieRatingsResponse struct {
	Ratings []ratings.Published `json:"ratings"`
}

// ratingExample is a film of the preview shown beside the account's weights.
type ratingExample struct {
	Slug      string              `json:"slug"`
	Title     string              `json:"title"`
	PosterURL *string             `json:"poster_url"`
	Ratings   []ratings.Published `json:"ratings"`
}

func (api *API) movieRatings(w http.ResponseWriter, r *http.Request) {
	movie, err := api.schedule.Movie(chi.URLParam(r, "slug"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	response := movieRatingsResponse{Ratings: []ratings.Published{}}
	if movie.Movie.TMDBID != nil && api.ratings != nil {
		if response.Ratings, err = api.ratings.Movie(r.Context(), *movie.Movie.TMDBID); err != nil {
			writeRatingsUnavailable(w)
			return
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (api *API) ratingExamples(w http.ResponseWriter, r *http.Request) {
	response := struct {
		Movies []ratingExample `json:"movies"`
	}{Movies: []ratingExample{}}
	if api.ratings != nil {
		examples, err := api.ratings.Examples(r.Context(), time.Now())
		if err != nil {
			writeRatingsUnavailable(w)
			return
		}
		ids := make([]int64, len(examples))
		for i, example := range examples {
			ids[i] = example.TMDBID
		}
		movies, err := api.schedule.MoviesByTMDBID(ids)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		for _, example := range examples {
			if movie, found := movies[example.TMDBID]; found {
				response.Movies = append(response.Movies, ratingExample{Slug: movie.Slug, Title: movie.Title, PosterURL: movie.PosterURL, Ratings: example.Ratings})
			}
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func writeRatingsUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "ratings_unavailable", "Notes indisponibles.")
}
