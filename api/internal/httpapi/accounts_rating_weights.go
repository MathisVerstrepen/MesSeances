package httpapi

import (
	"net/http"

	"messeances/api/internal/accounts"
)

// Each list is comma-separated like the other account list fields. The ratings
// in no list count once.
type accountRatingWeights struct {
	ExpectedUsername *string `json:"expected_username"`
	Ignored          *string `json:"ignored"`
	Half             *string `json:"half"`
	Double           *string `json:"double"`
}

func (h *accountHTTP) ratingWeights(w http.ResponseWriter, r *http.Request) {
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.RatingWeights(r.Context(), raw)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *accountHTTP) saveRatingWeights(w http.ResponseWriter, r *http.Request) {
	var input accountRatingWeights
	if !accountJSON(w, r, &input) {
		return
	}
	if input.ExpectedUsername == nil || input.Ignored == nil || input.Half == nil || input.Double == nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	weights := accounts.RatingWeights{Ignored: splitAccountList(*input.Ignored), Half: splitAccountList(*input.Half), Double: splitAccountList(*input.Double)}
	if !weights.Valid() {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.SaveRatingWeights(r.Context(), raw, *input.ExpectedUsername, weights)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
