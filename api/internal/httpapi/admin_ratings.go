package httpapi

import (
	"context"
	"net/http"
	"time"

	"messeances/api/internal/ratings"
)

// AdminRatingReader tells how the reading of the ratings of other sites goes.
type AdminRatingReader interface {
	Overview(ctx context.Context, now time.Time) (ratings.Overview, error)
}

func (a *adminAPI) adminRatings(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		writeError(w, http.StatusBadRequest, "invalid_query", "Paramètres invalides.")
		return
	}
	if a.ratings == nil {
		writeError(w, http.StatusServiceUnavailable, "ratings_unavailable", "L’état des notes est indisponible.")
		return
	}
	overview, err := a.ratings.Overview(r.Context(), a.now())
	if err != nil {
		a.logger.WarnContext(r.Context(), "admin_ratings_failed", "component", "admin")
		writeError(w, http.StatusServiceUnavailable, "ratings_unavailable", "L’état des notes est indisponible.")
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

// summarizeRatings keeps the last run of each site.
func (a *adminAPI) summarizeRatings(ctx context.Context) (ratings.Overview, error) {
	if a.ratings == nil {
		return ratings.Overview{}, errSummaryUnavailable
	}
	overview, err := a.ratings.Overview(ctx, a.now())
	if err != nil {
		return ratings.Overview{}, err
	}
	for i := range overview.Sources {
		source := &overview.Sources[i]
		source.Runs = source.Runs[:min(len(source.Runs), 1)]
		source.Problems = []ratings.FilmProblem{}
	}
	return overview, nil
}
