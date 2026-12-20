package httpapi

import (
	"net/http"
	"strings"

	"messeances/api/internal/accounts"
)

// TheaterIDs is a comma-separated list of selected cinemas whose activity is
// shown (followed "true") or hidden (followed "false").
type accountTheaterFollows struct {
	ExpectedUsername *string `json:"expected_username"`
	ExpectedRevision *string `json:"expected_revision"`
	TheaterIDs       *string `json:"theater_ids"`
	Followed         *string `json:"followed"`
}

func (h *accountHTTP) theaterFollows(w http.ResponseWriter, r *http.Request) {
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.TheaterFollows(r.Context(), raw)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *accountHTTP) saveTheaterFollows(w http.ResponseWriter, r *http.Request) {
	var input accountTheaterFollows
	if !accountJSONLimit(w, r, &input, 1<<20) {
		return
	}
	if input.ExpectedUsername == nil || input.ExpectedRevision == nil || input.TheaterIDs == nil || *input.TheaterIDs == "" || input.Followed == nil || (*input.Followed != "true" && *input.Followed != "false") {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.SaveTheaterFollows(r.Context(), raw, *input.ExpectedUsername, *input.ExpectedRevision, strings.Split(*input.TheaterIDs, ","), *input.Followed == "true")
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
