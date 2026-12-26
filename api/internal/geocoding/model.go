package geocoding

import (
	"context"
	"errors"
	"time"
)

type Status string

const (
	StatusMatched   Status = "matched"
	StatusAmbiguous Status = "ambiguous"
	StatusNotFound  Status = "not_found"
	StatusManual    Status = "manual"
)

const (
	SourceIGN    = "ign"
	SourceManual = "manual"
)

// Origin says where a manual position came from.
type Origin string

const (
	// OriginIGN is an address found by IGN and chosen by a person.
	OriginIGN Origin = "ign"
	// OriginPoint is a point placed on the map or typed as coordinates.
	OriginPoint Origin = "point"
)

type Location struct {
	Provider          string
	ProviderTheaterID string
	Latitude          *float64
	Longitude         *float64
	Source            string
	MatchedLabel      string
	MatchScore        *float64
	AddressHash       string
	Status            Status
	UpdatedAt         time.Time
	Suggestion        *CandidateSuggestion
	// Origin of a manual position; empty when it was not recorded.
	Origin Origin
	// VerifiedAt is when a person last confirmed the position.
	VerifiedAt *time.Time
}

type CandidateSuggestion struct {
	Latitude   *float64
	Longitude  *float64
	PostalCode string
	City       string
	Type       string
}

type Theater struct {
	Provider   string
	ProviderID string
	Address    string
	PostalCode string
	City       string
	Location   *Location
}

type Query struct {
	Address    string
	PostalCode string
	City       string
	// Text searches a free address instead of the three fields above.
	Text string
	// Limit is the number of candidates; 0 keeps the provider's default.
	Limit int
}

// ErrQueryRejected is returned by a provider that cannot search this address:
// the same query would always be refused.
var ErrQueryRejected = errors.New("geocoding query rejected")

type Candidate struct {
	Longitude      float64
	Latitude       float64
	HasCoordinates bool
	Label          string
	Score          float64
	HasScore       bool
	PostalCode     string
	City           string
	Type           string
}

type Provider interface {
	Search(context.Context, Query) ([]Candidate, error)
}

type Store interface {
	Select(context.Context) ([]Theater, error)
	Save(context.Context, *Location, Location) (bool, error)
	KeepManualAddresses(context.Context, []Location) error
}
