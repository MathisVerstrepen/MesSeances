package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/geocoding"
)

type theaterLocationSuggestionResponse struct {
	Label      string   `json:"label"`
	Score      float64  `json:"score"`
	Latitude   *float64 `json:"latitude"`
	Longitude  *float64 `json:"longitude"`
	PostalCode *string  `json:"postal_code"`
	City       *string  `json:"city"`
	Type       *string  `json:"type"`
	// Only with scope=all.
	SameCity *bool `json:"same_city,omitempty"`
}

type theaterLocationResponse struct {
	Provider            string                             `json:"provider"`
	ProviderTheaterID   string                             `json:"provider_theater_id"`
	TheaterID           string                             `json:"theater_id"`
	Name                string                             `json:"name"`
	Address             string                             `json:"address"`
	PostalCode          string                             `json:"postal_code"`
	City                string                             `json:"city"`
	Status              geocoding.Status                   `json:"status"`
	UpdatedAt           time.Time                          `json:"updated_at"`
	Suggestion          *theaterLocationSuggestionResponse `json:"suggestion"`
	CanAcceptSuggestion bool                               `json:"can_accept_suggestion"`
}

type theaterLocationsResponse struct {
	Items  []theaterLocationResponse `json:"items"`
	Limit  int                       `json:"limit"`
	Offset int                       `json:"offset"`
}

type acceptTheaterLocationRequest struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

type manualTheaterLocationRequest struct {
	// Null for a cinema without a stored location.
	ExpectedUpdatedAt *string          `json:"expected_updated_at"`
	Latitude          *float64         `json:"latitude"`
	Longitude         *float64         `json:"longitude"`
	Origin            geocoding.Origin `json:"origin"`
}

func (a *adminAPI) pendingTheaterLocations(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := parseTheaterLocationPagination(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_query", "Pagination invalide.")
		return
	}
	if a.locations == nil {
		a.writeTheaterLocationError(w, geocoding.ErrResolutionUnavailable)
		return
	}
	items, err := a.locations.Pending(r.Context(), limit, offset)
	if err != nil {
		a.writeTheaterLocationError(w, err)
		return
	}
	responseItems := make([]theaterLocationResponse, len(items))
	for index, item := range items {
		responseItems[index] = theaterLocationResponse{
			Provider: item.Provider, ProviderTheaterID: item.ProviderTheaterID, TheaterID: item.TheaterID,
			Name: item.Name, Address: item.Address, PostalCode: item.PostalCode, City: item.City,
			Status: item.Status, UpdatedAt: item.UpdatedAt, CanAcceptSuggestion: item.CanAcceptSuggestion,
		}
		if item.Suggestion != nil {
			responseItems[index].Suggestion = &theaterLocationSuggestionResponse{
				Label: item.Suggestion.Label, Score: item.Suggestion.Score,
				Latitude: item.Suggestion.Latitude, Longitude: item.Suggestion.Longitude,
				PostalCode: item.Suggestion.PostalCode, City: item.Suggestion.City, Type: item.Suggestion.Type,
			}
		}
	}
	writeJSON(w, http.StatusOK, theaterLocationsResponse{Items: responseItems, Limit: limit, Offset: offset})
}

func (a *adminAPI) acceptTheaterLocationSuggestion(w http.ResponseWriter, r *http.Request) {
	provider, providerTheaterID, expectedUpdatedAt, ok := a.expectedTheaterLocation(w, r)
	if !ok {
		return
	}
	updatedAt, err := a.locations.AcceptSuggestion(r.Context(), provider, providerTheaterID, expectedUpdatedAt)
	if err != nil {
		a.writeTheaterLocationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, theaterLocationDecisionResponse{Status: geocoding.StatusManual, UpdatedAt: updatedAt})
}

// expectedTheaterLocation reads a decision whose body only holds the expected
// version. It answers the request itself when it returns false.
func (a *adminAPI) expectedTheaterLocation(w http.ResponseWriter, r *http.Request) (string, string, time.Time, bool) {
	provider, providerTheaterID, ok := theaterLocationPath(r)
	var input acceptTheaterLocationRequest
	if !ok || decodeAdminJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return "", "", time.Time{}, false
	}
	expectedUpdatedAt, err := time.Parse(time.RFC3339Nano, input.ExpectedUpdatedAt)
	if err != nil || expectedUpdatedAt.IsZero() {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return "", "", time.Time{}, false
	}
	if a.locations == nil {
		a.writeTheaterLocationError(w, geocoding.ErrResolutionUnavailable)
		return "", "", time.Time{}, false
	}
	return provider, providerTheaterID, expectedUpdatedAt, true
}

func (a *adminAPI) setManualTheaterLocation(w http.ResponseWriter, r *http.Request) {
	provider, providerTheaterID, ok := theaterLocationPath(r)
	var input manualTheaterLocationRequest
	if !ok || decodeAdminJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	expectedUpdatedAt, position, ok := input.decision()
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if a.locations == nil {
		a.writeTheaterLocationError(w, geocoding.ErrResolutionUnavailable)
		return
	}
	updatedAt, err := a.locations.SetManual(r.Context(), provider, providerTheaterID, expectedUpdatedAt, position)
	if err != nil {
		a.writeTheaterLocationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, theaterLocationDecisionResponse{Status: geocoding.StatusManual, UpdatedAt: updatedAt})
}

func (input manualTheaterLocationRequest) decision() (*time.Time, geocoding.ManualPosition, bool) {
	if input.Latitude == nil || input.Longitude == nil || !validAdminCoordinates(*input.Latitude, *input.Longitude) {
		return nil, geocoding.ManualPosition{}, false
	}
	position := geocoding.ManualPosition{Latitude: *input.Latitude, Longitude: *input.Longitude, Origin: input.Origin}
	if position.Origin == "" {
		position.Origin = geocoding.OriginPoint
	}
	if position.Origin != geocoding.OriginPoint && position.Origin != geocoding.OriginIGN {
		return nil, geocoding.ManualPosition{}, false
	}
	if input.ExpectedUpdatedAt == nil {
		return nil, position, true
	}
	expectedUpdatedAt, err := time.Parse(time.RFC3339Nano, *input.ExpectedUpdatedAt)
	return &expectedUpdatedAt, position, err == nil && !expectedUpdatedAt.IsZero()
}

func parseTheaterLocationPagination(r *http.Request) (int, int, bool) {
	query := r.URL.Query()
	for key, values := range query {
		if (key != "limit" && key != "offset") || len(values) != 1 || values[0] == "" {
			return 0, 0, false
		}
	}
	limit, offset := 20, 0
	var err error
	if raw, exists := query["limit"]; exists {
		limit, err = strconv.Atoi(raw[0])
	}
	if err == nil {
		if raw, exists := query["offset"]; exists {
			offset, err = strconv.Atoi(raw[0])
		}
	}
	return limit, offset, err == nil && limit >= 1 && limit <= 100 && offset >= 0
}

func theaterLocationPath(r *http.Request) (string, string, bool) {
	provider, providerTheaterID := chi.URLParam(r, "provider"), chi.URLParam(r, "providerTheaterID")
	return provider, providerTheaterID, geocoding.ValidProviderTheaterID(provider, providerTheaterID)
}

func validAdminCoordinates(latitude, longitude float64) bool {
	return latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180
}

func (a *adminAPI) writeTheaterLocationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, geocoding.ErrResolutionInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, geocoding.ErrResolutionNotFound):
		writeError(w, http.StatusNotFound, "theater_location_not_found", "Localisation de cinéma introuvable.")
	case errors.Is(err, geocoding.ErrResolutionConflict):
		writeError(w, http.StatusConflict, "theater_location_conflict", "Cette localisation a changé ou la suggestion n'est plus disponible.")
	case errors.Is(err, geocoding.ErrCandidateSearch):
		writeError(w, http.StatusBadGateway, "theater_candidates_failed", "La recherche d'adresse IGN a échoué.")
	case errors.Is(err, geocoding.ErrResolutionUnavailable):
		writeError(w, http.StatusServiceUnavailable, "theater_location_unavailable", "Service de localisation indisponible.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}
