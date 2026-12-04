package schedule

import (
	"errors"
	"testing"
)

func TestPlanningShowtimeCopiesPublishedShowtime(t *testing.T) {
	service := testService(t)
	got, err := service.PlanningShowtime("ugc-26", "ugc-showing-102")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "ugc-showing-102" || got.Provider != ProviderUGC || got.ServiceDate != "2026-08-15" || got.Movie.Title != "Film C" ||
		got.Theater.ID != "ugc-26" || got.Theater.Name != "UGC Villeneuve" || got.Theater.Slug != "ugc-26" || got.Theater.Provider != ProviderUGC ||
		got.Theater.CitySlug == "" || got.Room != "Salle 1" || got.BookingURL == nil || got.StartTime.In(service.location).Day() != 16 {
		t.Fatalf("%+v", got)
	}
	for _, tc := range []struct{ theater, showtime string }{
		{"ugc-25", "ugc-showing-102"}, // listed by another cinema
		{"ugc-404", "ugc-showing-102"},
		{"ugc-26", "ugc-showing-999"},
	} {
		if _, err := service.PlanningShowtime(tc.theater, tc.showtime); !errors.Is(err, ErrPlanningShowtimeNotFound) {
			t.Fatalf("%v: %v", tc, err)
		}
	}
	var missing *Service
	if _, err := missing.PlanningShowtime("ugc-26", "ugc-showing-102"); !errors.Is(err, ErrNoCompleteSnapshot) {
		t.Fatal(err)
	}
}

func TestPlanningListingsSeparateListedMissingAndUnknown(t *testing.T) {
	service := testService(t)
	listedKey := PlanningKey{TheaterID: "ugc-25", ShowtimeID: "ugc-showing-100", ServiceDate: "2026-08-15"}
	missingKey := PlanningKey{TheaterID: "ugc-25", ShowtimeID: "ugc-showing-404", ServiceDate: "2026-08-15"}
	pastKey := PlanningKey{TheaterID: "ugc-25", ShowtimeID: "ugc-showing-100", ServiceDate: "2026-08-01"}
	unknownTheater := PlanningKey{TheaterID: "ugc-404", ShowtimeID: "ugc-showing-100", ServiceDate: "2026-08-15"}
	listed, missing := service.PlanningListings([]PlanningKey{listedKey, missingKey, pastKey, unknownTheater})
	if len(listed) != 1 || listed[listedKey].Movie.Title != "Film A" || listed[listedKey].PosterURL == nil {
		t.Fatalf("listed %+v", listed)
	}
	if len(missing) != 1 || !missing[missingKey] {
		t.Fatalf("missing %+v", missing)
	}
	var none *Service
	if listed, missing := none.PlanningListings([]PlanningKey{listedKey}); len(listed) != 0 || len(missing) != 0 {
		t.Fatal("nil service reported listings")
	}
}
