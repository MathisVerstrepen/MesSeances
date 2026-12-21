package httpapi

import (
	"net/http"
	"strings"

	"messeances/api/internal/accounts"
)

// HiddenNonFilmCategories is comma-separated, empty to hide nothing, like the
// other account list fields.
type accountDisplayPreferences struct {
	ExpectedUsername        *string `json:"expected_username"`
	HiddenNonFilmCategories *string `json:"hidden_non_film_categories"`
}

func (h *accountHTTP) displayPreferences(w http.ResponseWriter, r *http.Request) {
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.DisplayPreferences(r.Context(), raw)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *accountHTTP) saveDisplayPreferences(w http.ResponseWriter, r *http.Request) {
	var input accountDisplayPreferences
	if !accountJSON(w, r, &input) {
		return
	}
	if input.ExpectedUsername == nil || input.HiddenNonFilmCategories == nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	hidden := []string{}
	if *input.HiddenNonFilmCategories != "" {
		hidden = strings.Split(*input.HiddenNonFilmCategories, ",")
	}
	if !accounts.ValidHiddenNonFilmCategories(hidden) {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.SaveDisplayPreferences(r.Context(), raw, *input.ExpectedUsername, hidden)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
