package httpapi

import (
	"errors"
	"net/http"

	"messeances/api/internal/accounts"
	"messeances/api/internal/schedule"
)

type accountPlanningItem struct {
	ExpectedUsername *string `json:"expected_username"`
	TheaterID        *string `json:"theater_id"`
	ShowtimeID       *string `json:"showtime_id"`
}

type accountPlanningDelete struct {
	ExpectedUsername *string `json:"expected_username"`
	ID               *string `json:"id"`
}

type accountPlanningBlock struct {
	ExpectedUsername *string `json:"expected_username"`
	// Required by updates, rejected by creations.
	ID       *string `json:"id"`
	Label    *string `json:"label"`
	Start    *string `json:"start"`
	End      *string `json:"end"`
	Date     *string `json:"date"`
	Weekdays *string `json:"weekdays"`
}

type accountPlanningPreferences struct {
	ExpectedUsername *string `json:"expected_username"`
	DefaultView      *string `json:"default_view"`
}

func parsePlanningBlock(input accountPlanningBlock) (accounts.PlanningBlockInput, bool) {
	if input.ExpectedUsername == nil || input.Label == nil || input.Start == nil || input.End == nil || input.Date == nil || input.Weekdays == nil {
		return accounts.PlanningBlockInput{}, false
	}
	return accounts.PlanningBlockInput{Label: *input.Label, Start: *input.Start, End: *input.End, Date: *input.Date, Weekdays: *input.Weekdays}, true
}

// writePlanning shows planned showtimes as currently published.
func (h *accountHTTP) writePlanning(w http.ResponseWriter, view accounts.PlanningView) {
	view.ApplyPlanningListings(h.schedule.PlanningListings(view.PlanningListingKeys()))
	writeJSON(w, http.StatusOK, view)
}

func (h *accountHTTP) planning(w http.ResponseWriter, r *http.Request) {
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.Planning(r.Context(), raw)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}

func (h *accountHTTP) addPlanningItem(w http.ResponseWriter, r *http.Request) {
	var input accountPlanningItem
	if !accountJSON(w, r, &input) {
		return
	}
	if input.ExpectedUsername == nil || input.TheaterID == nil || input.ShowtimeID == nil || !accounts.ValidPlanningShowtimeKey(*input.TheaterID, *input.ShowtimeID) {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	showtime, err := h.schedule.PlanningShowtime(*input.TheaterID, *input.ShowtimeID)
	if errors.Is(err, schedule.ErrPlanningShowtimeNotFound) {
		accountError(w, accounts.ErrPlanningShowtimeNotFound)
		return
	}
	if err != nil {
		accountError(w, accounts.ErrUnavailable)
		return
	}
	view, err := h.service.AddPlanningItem(r.Context(), raw, *input.ExpectedUsername, showtime)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}

func (h *accountHTTP) deletePlanningItem(w http.ResponseWriter, r *http.Request) {
	var input accountPlanningDelete
	if !accountJSON(w, r, &input) {
		return
	}
	if input.ExpectedUsername == nil || input.ID == nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.DeletePlanningItem(r.Context(), raw, *input.ExpectedUsername, *input.ID)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}

func (h *accountHTTP) createPlanningBlock(w http.ResponseWriter, r *http.Request) {
	var input accountPlanningBlock
	if !accountJSON(w, r, &input) {
		return
	}
	block, ok := parsePlanningBlock(input)
	if !ok || input.ID != nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.CreatePlanningBlock(r.Context(), raw, *input.ExpectedUsername, block)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}

func (h *accountHTTP) updatePlanningBlock(w http.ResponseWriter, r *http.Request) {
	var input accountPlanningBlock
	if !accountJSON(w, r, &input) {
		return
	}
	block, ok := parsePlanningBlock(input)
	if !ok || input.ID == nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.UpdatePlanningBlock(r.Context(), raw, *input.ExpectedUsername, *input.ID, block)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}

func (h *accountHTTP) deletePlanningBlock(w http.ResponseWriter, r *http.Request) {
	var input accountPlanningDelete
	if !accountJSON(w, r, &input) {
		return
	}
	if input.ExpectedUsername == nil || input.ID == nil {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.DeletePlanningBlock(r.Context(), raw, *input.ExpectedUsername, *input.ID)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}

func (h *accountHTTP) savePlanningPreferences(w http.ResponseWriter, r *http.Request) {
	var input accountPlanningPreferences
	if !accountJSON(w, r, &input) {
		return
	}
	if input.ExpectedUsername == nil || input.DefaultView == nil || !accounts.ValidPlanningView(*input.DefaultView) {
		accountError(w, accounts.ErrInvalidInput)
		return
	}
	raw, err := h.cookie(r)
	if err != nil {
		accountError(w, err)
		return
	}
	view, err := h.service.SavePlanningPreferences(r.Context(), raw, *input.ExpectedUsername, *input.DefaultView)
	if err != nil {
		accountError(w, err)
		return
	}
	h.writePlanning(w, view)
}
