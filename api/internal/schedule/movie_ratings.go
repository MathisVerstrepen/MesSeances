package schedule

// MovieRatings lets a film list be sorted and filtered by ratings, which the
// schedule itself does not hold.
type MovieRatings struct {
	// Of gives the average of a TMDB film and its rank, the highest first, or
	// false without ratings.
	Of func(tmdbID int64) (average, rank float64, rated bool)
	// Minimum leaves out the films with a lower average, or without one. Zero
	// keeps them all.
	Minimum float64
}

// rank places the films without ratings last.
func (r *MovieRatings) rank(movie MovieCatalogItem) float64 {
	if r == nil || movie.TMDBID == nil {
		return 0
	}
	_, rank, _ := r.Of(*movie.TMDBID)
	return rank
}

func (r *MovieRatings) keeps(movie MovieCatalogItem) bool {
	if r == nil || r.Minimum == 0 {
		return true
	}
	if movie.TMDBID == nil {
		return false
	}
	average, _, rated := r.Of(*movie.TMDBID)
	return rated && average >= r.Minimum
}
