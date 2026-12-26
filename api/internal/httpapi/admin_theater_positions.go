package httpapi

import (
	"net/http"
	"time"

	"messeances/api/internal/geocoding"
)

// theaterPositionStatusNone is the status of a cinema that was never geocoded.
const theaterPositionStatusNone geocoding.Status = "none"

type theaterPositionResponse struct {
	Provider            string                             `json:"provider"`
	ProviderTheaterID   string                             `json:"provider_theater_id"`
	TheaterID           string                             `json:"theater_id"`
	Slug                string                             `json:"slug"`
	Name                string                             `json:"name"`
	Address             string                             `json:"address"`
	PostalCode          string                             `json:"postal_code"`
	City                string                             `json:"city"`
	Status              geocoding.Status                   `json:"status"`
	UpdatedAt           *time.Time                         `json:"updated_at"`
	Suggestion          *theaterLocationSuggestionResponse `json:"suggestion"`
	CanAcceptSuggestion bool                               `json:"can_accept_suggestion"`
	UpcomingShowtimes   int                                `json:"upcoming_showtimes"`
	Published           bool                               `json:"published"`
	Latitude            *float64                           `json:"latitude,omitempty"`
	Longitude           *float64                           `json:"longitude,omitempty"`
	Label               string                             `json:"label,omitempty"`
	Score               *float64                           `json:"score,omitempty"`
	Origin              geocoding.Origin                   `json:"origin,omitempty"`
	VerifiedAt          *time.Time                         `json:"verified_at,omitempty"`
	Issue               geocoding.Issue                    `json:"issue,omitempty"`
	Check               *theaterPositionCheckResponse      `json:"check,omitempty"`
}

type theaterPositionCheckResponse struct {
	Reason         geocoding.CheckReason `json:"reason"`
	DistanceMeters *int                  `json:"distance_meters,omitempty"`
	NearTheaterID  string                `json:"near_theater_id,omitempty"`
	NearName       string                `json:"near_name,omitempty"`
}

type theaterPositionsResponse struct {
	Items  []theaterPositionResponse `json:"items"`
	Limit  int                       `json:"limit"`
	Offset int                       `json:"offset"`
}

type theaterLocationDecisionResponse struct {
	Status    geocoding.Status `json:"status"`
	UpdatedAt time.Time        `json:"updated_at"`
}

type theaterCandidateResponse struct {
	Label      string  `json:"label"`
	Score      float64 `json:"score"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	PostalCode string  `json:"postal_code"`
	City       string  `json:"city"`
	Type       string  `json:"type"`
	SameCity   bool    `json:"same_city"`
}

// theaterLocations serves the cinemas to review, or every cinema with scope=all.
func (a *adminAPI) theaterLocations(w http.ResponseWriter, r *http.Request) {
	scope, scoped := r.URL.Query()["scope"]
	if !scoped {
		a.pendingTheaterLocations(w, r)
		return
	}
	if len(scope) != 1 || scope[0] != "all" || len(r.URL.Query()) != 1 {
		writeError(w, http.StatusBadRequest, "invalid_query", "Paramètres invalides.")
		return
	}
	if a.locations == nil {
		a.writeTheaterLocationError(w, geocoding.ErrResolutionUnavailable)
		return
	}
	items, err := a.locations.Inventory(r.Context())
	if err != nil {
		a.writeTheaterLocationError(w, err)
		return
	}
	response := theaterPositionsResponse{Items: make([]theaterPositionResponse, len(items)), Limit: len(items)}
	for index := range items {
		response.Items[index] = newTheaterPositionResponse(&items[index])
	}
	writeJSON(w, http.StatusOK, response)
}

func newTheaterPositionResponse(item *geocoding.TheaterPosition) theaterPositionResponse {
	response := theaterPositionResponse{
		Provider: item.Provider, ProviderTheaterID: item.ProviderTheaterID, TheaterID: item.TheaterID, Slug: item.Slug,
		Name: item.Name, Address: item.Address, PostalCode: item.PostalCode, City: item.City,
		Status: theaterPositionStatusNone, UpcomingShowtimes: item.UpcomingShowtimes, Published: item.Published,
		Issue: item.Issue, CanAcceptSuggestion: item.CanAcceptSuggestion,
	}
	if check := item.Check; check != nil {
		response.Check = &theaterPositionCheckResponse{Reason: check.Reason, NearTheaterID: check.NearTheaterID, NearName: check.NearName}
		if check.Reason == geocoding.CheckNearTheater {
			response.Check.DistanceMeters = &check.DistanceMeters
		}
	}
	location := item.Location
	if location == nil {
		return response
	}
	response.Status, response.UpdatedAt = location.Status, &location.UpdatedAt
	response.Latitude, response.Longitude = location.Latitude, location.Longitude
	response.Label, response.Score = location.MatchedLabel, location.MatchScore
	response.Origin, response.VerifiedAt = location.Origin, location.VerifiedAt
	if suggestion := location.Suggestion; suggestion != nil && location.MatchScore != nil {
		sameCity := item.SuggestionSameCity
		response.Suggestion = &theaterLocationSuggestionResponse{
			Label: location.MatchedLabel, Score: *location.MatchScore, Latitude: suggestion.Latitude, Longitude: suggestion.Longitude,
			PostalCode: optionalText(suggestion.PostalCode), City: optionalText(suggestion.City), Type: optionalText(suggestion.Type), SameCity: &sameCity,
		}
	}
	return response
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// theaterLocationCandidates searches IGN for a cinema or for the address in q.
func (a *adminAPI) theaterLocationCandidates(w http.ResponseWriter, r *http.Request) {
	provider, providerTheaterID, ok := theaterLocationPath(r)
	query := r.URL.Query()
	text, hasText := query["q"]
	if !ok || len(query) > 1 || len(query) == 1 && (!hasText || len(text) != 1 || text[0] == "") {
		writeError(w, http.StatusBadRequest, "invalid_query", "Recherche invalide.")
		return
	}
	if a.locations == nil {
		a.writeTheaterLocationError(w, geocoding.ErrResolutionUnavailable)
		return
	}
	candidates, err := a.locations.Candidates(r.Context(), provider, providerTheaterID, query.Get("q"))
	if err != nil {
		a.writeTheaterLocationError(w, err)
		return
	}
	response := struct {
		Candidates []theaterCandidateResponse `json:"candidates"`
	}{Candidates: make([]theaterCandidateResponse, len(candidates))}
	for index, candidate := range candidates {
		response.Candidates[index] = theaterCandidateResponse(candidate)
	}
	writeJSON(w, http.StatusOK, response)
}

// verifyTheaterLocation confirms the stored position of a cinema.
func (a *adminAPI) verifyTheaterLocation(w http.ResponseWriter, r *http.Request) {
	provider, providerTheaterID, expectedUpdatedAt, ok := a.expectedTheaterLocation(w, r)
	if !ok {
		return
	}
	updatedAt, err := a.locations.Verify(r.Context(), provider, providerTheaterID, expectedUpdatedAt)
	if err != nil {
		a.writeTheaterLocationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		VerifiedAt time.Time `json:"verified_at"`
		UpdatedAt  time.Time `json:"updated_at"`
	}{updatedAt, updatedAt})
}
