package httpapi

import (
	"net/http"
	"strings"

	"messeances/api/internal/accounts"
)

// Both lists are comma-separated like the other account list fields, empty to
// hide or reduce nothing.
type accountDisplayPreferences struct {
	ExpectedUsername         *string `json:"expected_username"`
	HiddenNonFilmCategories  *string `json:"hidden_non_film_categories"`
	ReducedNonFilmCategories *string `json:"reduced_non_film_categories"`
}

func splitNonFilmCategories(value string) []string {
	if value == "" {
		return []string{}
	}
	return strings.Split(value, ",")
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
	if input.ExpectedUsername == nil || input.HiddenNonFilmCategories == nil || input.ReducedNonFilmCategories == nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	hidden := splitNonFilmCategories(*input.HiddenNonFilmCategories)
	reduced := splitNonFilmCategories(*input.ReducedNonFilmCategories)
	if !accounts.ValidDisplayPreferences(hidden, reduced) {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.SaveDisplayPreferences(r.Context(), raw, *input.ExpectedUsername, hidden, reduced)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
