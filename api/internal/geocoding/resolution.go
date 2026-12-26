package geocoding

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"

	"messeances/api/internal/schedule"
)

var (
	ErrResolutionInvalid     = errors.New("invalid theater location resolution")
	ErrResolutionNotFound    = errors.New("theater location not found")
	ErrResolutionConflict    = errors.New("theater location conflict")
	ErrResolutionUnavailable = errors.New("theater location resolution unavailable")
	ErrCandidateSearch       = errors.New("theater location candidate search failed")
)

var (
	ugcTheaterID      = regexp.MustCompile(`^[1-9][0-9]*$`)
	chainTheaterID    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
	cgrTheaterID      = regexp.MustCompile(`^[A-Z][0-9]{4}$`)
	megaramaTheaterID = regexp.MustCompile(`^EMS[0-9]{4}$`)
)

type ResolutionSuggestion struct {
	Label      string
	Score      float64
	Latitude   *float64
	Longitude  *float64
	PostalCode *string
	City       *string
	Type       *string
}

type PendingLocation struct {
	Provider            string
	ProviderTheaterID   string
	TheaterID           string
	Name                string
	Address             string
	PostalCode          string
	City                string
	Status              Status
	UpdatedAt           time.Time
	Suggestion          *ResolutionSuggestion
	CanAcceptSuggestion bool
	addressHash         string
}

type ResolutionStore interface {
	Pending(context.Context, int, int) ([]PendingLocation, error)
	AcceptSuggestion(context.Context, string, string, time.Time, time.Time) error
	SetManual(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt *time.Time, position ManualPosition, updatedAt time.Time) error
	Verify(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt, updatedAt time.Time) error
	Inventory(ctx context.Context, now time.Time) ([]TheaterPosition, error)
	Address(ctx context.Context, provider, providerTheaterID string) (Theater, error)
}

// ManualPosition is a point chosen by a person.
type ManualPosition struct {
	Latitude  float64
	Longitude float64
	Origin    Origin
}

func (p ManualPosition) valid() bool {
	return validCoordinates(p.Latitude, p.Longitude) && (p.Origin == OriginIGN || p.Origin == OriginPoint)
}

type ResolutionService struct {
	store    ResolutionStore
	provider Provider
	now      func() time.Time
}

// NewResolutionService accepts a nil provider: candidates are then unavailable.
func NewResolutionService(store ResolutionStore, provider Provider, now func() time.Time) *ResolutionService {
	if now == nil {
		now = time.Now
	}
	return &ResolutionService{store: store, provider: provider, now: now}
}

// decisionTime keeps the precision PostgreSQL stores, so that the caller can
// send the time back as the expected version.
func (s *ResolutionService) decisionTime() (time.Time, error) {
	now := s.now().UTC().Truncate(time.Microsecond)
	if now.IsZero() {
		return time.Time{}, fmt.Errorf("invalid theater location resolution clock")
	}
	return now, nil
}

// Inventory returns every current cinema with its position and what to check.
func (s *ResolutionService) Inventory(ctx context.Context) ([]TheaterPosition, error) {
	if s == nil || s.store == nil {
		return nil, ErrResolutionUnavailable
	}
	items, err := s.store.Inventory(ctx, s.now().UTC())
	if err != nil {
		return nil, err
	}
	describePositions(items)
	return items, nil
}

func (s *ResolutionService) Pending(ctx context.Context, limit, offset int) ([]PendingLocation, error) {
	if s == nil || s.store == nil {
		return nil, ErrResolutionUnavailable
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, ErrResolutionInvalid
	}
	items, err := s.store.Pending(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	for index := range items {
		item := &items[index]
		item.CanAcceptSuggestion = item.Status == StatusAmbiguous && validResolutionSuggestion(item.Suggestion) && item.addressHash == AddressHash(item.Address, item.PostalCode, item.City)
	}
	return items, nil
}

// AcceptSuggestion and the other decisions return the new version of the row.
func (s *ResolutionService) AcceptSuggestion(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt time.Time) (time.Time, error) {
	return s.decide(provider, providerTheaterID, &expectedUpdatedAt, func(now time.Time) error {
		return s.store.AcceptSuggestion(ctx, provider, providerTheaterID, expectedUpdatedAt, now)
	})
}

// SetManual places a cinema, whatever its state. expectedUpdatedAt is nil for a
// cinema without a stored location.
func (s *ResolutionService) SetManual(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt *time.Time, position ManualPosition) (time.Time, error) {
	if !position.valid() {
		return time.Time{}, ErrResolutionInvalid
	}
	return s.decide(provider, providerTheaterID, expectedUpdatedAt, func(now time.Time) error {
		return s.store.SetManual(ctx, provider, providerTheaterID, expectedUpdatedAt, position, now)
	})
}

// Verify confirms the stored position for the current address.
func (s *ResolutionService) Verify(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt time.Time) (time.Time, error) {
	return s.decide(provider, providerTheaterID, &expectedUpdatedAt, func(now time.Time) error {
		return s.store.Verify(ctx, provider, providerTheaterID, expectedUpdatedAt, now)
	})
}

func (s *ResolutionService) decide(provider, providerTheaterID string, expectedUpdatedAt *time.Time, write func(time.Time) error) (time.Time, error) {
	if s == nil || s.store == nil {
		return time.Time{}, ErrResolutionUnavailable
	}
	if !ValidProviderTheaterID(provider, providerTheaterID) || expectedUpdatedAt != nil && expectedUpdatedAt.IsZero() {
		return time.Time{}, ErrResolutionInvalid
	}
	now, err := s.decisionTime()
	if err != nil {
		return time.Time{}, err
	}
	if err := write(now); err != nil {
		return time.Time{}, err
	}
	return now, nil
}

func ValidProviderTheaterID(provider, providerTheaterID string) bool {
	switch provider {
	case "ugc":
		return len(providerTheaterID) <= 128 && ugcTheaterID.MatchString(providerTheaterID)
	case "kinepolis", "pathe":
		return chainTheaterID.MatchString(providerTheaterID)
	case "cgr":
		return cgrTheaterID.MatchString(providerTheaterID)
	case "megarama":
		return megaramaTheaterID.MatchString(providerTheaterID)
	default:
		// Every other source provider uses the schedule identity rules.
		return schedule.IsSourceProvider(schedule.Provider(provider)) && schedule.ValidProviderIdentity(schedule.Provider(provider), "theater", providerTheaterID)
	}
}

func validResolutionSuggestion(suggestion *ResolutionSuggestion) bool {
	return suggestion != nil && suggestion.Latitude != nil && suggestion.Longitude != nil && !math.IsNaN(*suggestion.Latitude) && !math.IsNaN(*suggestion.Longitude) && !math.IsInf(*suggestion.Latitude, 0) && !math.IsInf(*suggestion.Longitude, 0) && validCoordinates(*suggestion.Latitude, *suggestion.Longitude)
}
