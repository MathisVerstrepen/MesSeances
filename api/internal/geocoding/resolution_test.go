package geocoding

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

func TestCinewestLocationIdentities(t *testing.T) {
	for _, id := range schedule.CinewestTheaterIDs() {
		if !ValidProviderTheaterID("cinewest", id) {
			t.Fatal("Cinewest location rejected")
		}
	}
	for _, id := range []string{"royanlelido", "cineoffice-cinewest", "ticketingcine-EMS9999", "webediamovies-W0000"} {
		if ValidProviderTheaterID("cinewest", id) {
			t.Fatal("unknown location accepted")
		}
	}
}

type resolutionMemoryStore struct {
	items          []PendingLocation
	err            error
	acceptCalls    int
	manualCalls    int
	lastProvider   string
	lastTheaterID  string
	lastExpectedAt time.Time
	lastUpdatedAt  time.Time
	lastPosition   ManualPosition
	theater        Theater
	positions      []TheaterPosition
}

func (s *resolutionMemoryStore) Inventory(context.Context, time.Time) ([]TheaterPosition, error) {
	return s.positions, s.err
}

func (s *resolutionMemoryStore) Address(context.Context, string, string) (Theater, error) {
	return s.theater, s.err
}

func (s *resolutionMemoryStore) Verify(context.Context, string, string, time.Time, time.Time) error {
	return s.err
}

func (s *resolutionMemoryStore) Pending(context.Context, int, int) ([]PendingLocation, error) {
	return append([]PendingLocation(nil), s.items...), s.err
}

func (s *resolutionMemoryStore) AcceptSuggestion(_ context.Context, provider, theaterID string, expectedAt, updatedAt time.Time) error {
	s.acceptCalls++
	s.lastProvider, s.lastTheaterID, s.lastExpectedAt, s.lastUpdatedAt = provider, theaterID, expectedAt, updatedAt
	return s.err
}

func (s *resolutionMemoryStore) SetManual(_ context.Context, provider, theaterID string, expectedAt *time.Time, position ManualPosition, updatedAt time.Time) error {
	s.manualCalls++
	s.lastProvider, s.lastTheaterID, s.lastExpectedAt, s.lastUpdatedAt = provider, theaterID, *expectedAt, updatedAt
	s.lastPosition = position
	return s.err
}

func TestResolutionPendingComputesSuggestionAvailabilityFromCurrentAddress(t *testing.T) {
	latitude, longitude := 50.6, 3.1
	base := PendingLocation{Provider: "cgr", ProviderTheaterID: "A1234", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille", Status: StatusAmbiguous, Suggestion: &ResolutionSuggestion{Latitude: &latitude, Longitude: &longitude}}
	base.addressHash = AddressHash(base.Address, base.PostalCode, base.City)
	wrongHash := base
	wrongHash.ProviderTheaterID, wrongHash.addressHash = "B1234", AddressHash("old", base.PostalCode, base.City)
	missingCoordinates := base
	missingCoordinates.ProviderTheaterID = "C1234"
	missingCoordinates.Suggestion = &ResolutionSuggestion{}
	notFound := base
	notFound.ProviderTheaterID, notFound.Status, notFound.Suggestion = "D1234", StatusNotFound, nil
	store := &resolutionMemoryStore{items: []PendingLocation{base, wrongHash, missingCoordinates, notFound}}
	service := NewResolutionService(store, nil, nil)
	items, err := service.Pending(context.Background(), 20, 0)
	if err != nil || len(items) != 4 || !items[0].CanAcceptSuggestion || items[1].CanAcceptSuggestion || items[2].CanAcceptSuggestion || items[3].CanAcceptSuggestion {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestResolutionServiceValidatesKeysCoordinatesAndVersionToken(t *testing.T) {
	now := time.Date(2026, 8, 26, 14, 0, 0, 0, time.FixedZone("test", 2*60*60))
	expected := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	store := &resolutionMemoryStore{}
	service := NewResolutionService(store, nil, func() time.Time { return now })

	if updated, err := service.AcceptSuggestion(context.Background(), "cgr", "A1234", expected); err != nil || !updated.Equal(now) || store.acceptCalls != 1 || !store.lastUpdatedAt.Equal(now.UTC()) || store.lastUpdatedAt.Location() != time.UTC {
		t.Fatalf("accept calls=%d updated=%s err=%v", store.acceptCalls, store.lastUpdatedAt, err)
	}
	for _, input := range []struct{ provider, id string }{{"other", "A1234"}, {"ugc", "0"}, {"cgr", "12345"}, {"pathe", "bad/id"}} {
		if _, err := service.AcceptSuggestion(context.Background(), input.provider, input.id, expected); !errors.Is(err, ErrResolutionInvalid) {
			t.Fatalf("key=%+v err=%v", input, err)
		}
	}
	if _, err := service.AcceptSuggestion(context.Background(), "ugc", "25", time.Time{}); !errors.Is(err, ErrResolutionInvalid) {
		t.Fatalf("zero timestamp err=%v", err)
	}
	for _, coordinates := range [][2]float64{{-90, -180}, {90, 180}, {0, 0}} {
		if _, err := service.SetManual(context.Background(), "ugc", "25", &expected, ManualPosition{coordinates[0], coordinates[1], OriginPoint}); err != nil {
			t.Fatalf("coordinates=%v err=%v", coordinates, err)
		}
	}
	for _, coordinates := range [][2]float64{{-90.1, 0}, {90.1, 0}, {0, -180.1}, {0, 180.1}, {math.NaN(), 0}, {0, math.Inf(1)}} {
		if _, err := service.SetManual(context.Background(), "ugc", "25", &expected, ManualPosition{coordinates[0], coordinates[1], OriginPoint}); !errors.Is(err, ErrResolutionInvalid) {
			t.Fatalf("invalid coordinates=%v err=%v", coordinates, err)
		}
	}
}

func TestValidProviderTheaterIDMirrorsCurrentProviderIdentities(t *testing.T) {
	for _, input := range []struct{ provider, id string }{{"ugc", "25"}, {"kinepolis", "FR-Lomme_1"}, {"pathe", "lille"}, {"cgr", "A1234"}, {"megarama", "EMS0565"}, {"cineville", "639"}, {"mk2", "0004"}, {"cinewest", "ticketingcine-EMS1378"}, {"grandecran", "G028P"}, {"noecinemas", "P8088"}, {"cinemovida", "P0176"}, {"cinemovida", "P0218"}, {"cinemovida", "P7951"}, {"cinemovida", "P0876"}} {
		if !ValidProviderTheaterID(input.provider, input.id) {
			t.Fatalf("valid key rejected: %+v", input)
		}
	}
	for _, id := range []string{"0", "01", "-1", "9223372036854775808"} {
		if ValidProviderTheaterID("cineville", id) {
			t.Fatal("invalid Cineville theater identity")
		}
	}
}
