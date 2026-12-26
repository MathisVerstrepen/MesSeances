package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/ratings"
	"messeances/api/internal/schedule"
)

// RatingReader reads the ratings other sites give to films. They are shown on
// the website only: these routes stay out of the public API documentation.
type RatingReader interface {
	Movie(ctx context.Context, tmdbID int64) ([]ratings.Published, error)
	Examples(ctx context.Context, now time.Time) ([]ratings.Example, error)
	Index(ctx context.Context, now time.Time) (ratings.Index, error)
}

// requireSitePage refuses the reads that do not come from a page of the site. It
// turns away scripts, other sites and typed addresses, but a client that copies
// the headers of a browser still gets through.
func (api *API) requireSitePage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !api.fromSitePage(r) {
			writeError(w, http.StatusForbidden, "site_only", "Les notes sont réservées aux pages de MesSeances.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// fromSitePage trusts Origin and Sec-Fetch-Site, which pages cannot set
// themselves. In production, public pages read the API on its own subdomain:
// their browser sends the Origin of the site. Reads on the site's own address
// have no Origin, only Sec-Fetch-Site. Browsers without it (Safari before 16.4)
// are known by their Referer, absent from the account pages.
func (api *API) fromSitePage(r *http.Request) bool {
	if values := r.Header.Values("Origin"); len(values) > 0 {
		return len(values) == 1 && values[0] == api.origin
	}
	if values := r.Header.Values("Sec-Fetch-Site"); len(values) > 0 {
		return len(values) == 1 && values[0] == "same-origin"
	}
	referer, err := url.Parse(r.Referer())
	return err == nil && referer.Host != "" && referer.Scheme+"://"+referer.Host == api.origin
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

const (
	maxAverageMovies = 100
	// The weights of the account, as comma-separated lists of ratings.
	ignoredRatingsKey = "ignored"
	halfRatingsKey    = "half"
	doubleRatingsKey  = "double"
	minimumRatingKey  = "minimum_rating"
)

// movieScores reads the weights of the request and gives the score of any film,
// or nil after writing an error.
func (api *API) movieScores(w http.ResponseWriter, r *http.Request) func(tmdbID int64) (ratings.Score, bool) {
	query := r.URL.Query()
	weights := ratings.Weights{Ignored: splitAccountList(query.Get(ignoredRatingsKey)), Half: splitAccountList(query.Get(halfRatingsKey)), Double: splitAccountList(query.Get(doubleRatingsKey))}
	if !weights.Valid() {
		writeError(w, http.StatusBadRequest, "invalid_query", "Les poids des notes sont invalides.")
		return nil
	}
	if api.ratings == nil {
		return ratings.Index{}.Scores(weights)
	}
	index, err := api.ratings.Index(r.Context(), time.Now())
	if err != nil {
		writeRatingsUnavailable(w)
		return nil
	}
	return index.Scores(weights)
}

// ratingAverages gives the scores of the films a page shows. The films without
// one are absent.
func (api *API) ratingAverages(w http.ResponseWriter, r *http.Request) {
	slugs := parseCSVQuery(r.URL.Query(), "movies")
	if len(slugs) == 0 || len(slugs) > maxAverageMovies {
		writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre movies doit contenir entre 1 et 100 films.")
		return
	}
	scores := api.movieScores(w, r)
	if scores == nil {
		return
	}
	ids, err := api.schedule.MovieTMDBIDs(slugs)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	response := struct {
		Movies map[string]ratings.Score `json:"movies"`
	}{Movies: make(map[string]ratings.Score, len(ids))}
	for slug, id := range ids {
		if score, rated := scores(id); rated {
			response.Movies[slug] = score
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// withRatings serves a film list that can be sorted by rating, or limited to
// the best rated films.
func (api *API) withRatings(write func(http.ResponseWriter, *http.Request, *schedule.MovieRatings)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		minimum := 0.0
		if query := r.URL.Query(); query.Has(minimumRatingKey) {
			value, err := strconv.ParseFloat(query.Get(minimumRatingKey), 64)
			if err != nil || !(value > 0 && value <= 10) {
				writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre minimum_rating doit être compris entre 0 et 10.")
				return
			}
			minimum = value
		}
		scores := api.movieScores(w, r)
		if scores == nil {
			return
		}
		write(w, r, &schedule.MovieRatings{Minimum: minimum, Of: func(tmdbID int64) (average, rank float64, rated bool) {
			score, rated := scores(tmdbID)
			return score.Average, score.Rank, rated
		}})
	}
}

func writeRatingsUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "ratings_unavailable", "Notes indisponibles.")
}
