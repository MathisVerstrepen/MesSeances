package schedule

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
)

// nearbyDataset places Lille and Villeneuve d'Ascq about 6 km apart and leaves
// the cinema of Lyon without a position.
func nearbyDataset() Dataset {
	data := combinedTestDataset()
	for index := range data.Theaters {
		theater := &data.Theaters[index]
		switch theater.ID {
		case "ugc-25":
			theater.Latitude, theater.Longitude = floatPointer(50.6372), floatPointer(3.0633)
		case "ugc-26":
			theater.Latitude, theater.Longitude = floatPointer(50.6233), floatPointer(3.1437)
		}
	}
	return data
}

func nearbyService(t *testing.T, data Dataset) *Service {
	t.Helper()
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

// Next to the cinema of Villeneuve d'Ascq, which the catalog lists after Lille.
var villeneuve = NearQuery{Latitude: 50.6233, Longitude: 3.1437, RadiusKM: 20}

func TestHaversineDistance(t *testing.T) {
	if got := haversineKM(48.8566, 2.3522, 45.7640, 4.8357); math.Abs(got-391.5) > 1 {
		t.Fatalf("Paris-Lyon=%f", got)
	}
	if got := haversineKM(48.8566, 2.3522, 48.8566, 2.3522); got != 0 {
		t.Fatalf("same point=%f", got)
	}
}

func TestTheatersNearSortsByDistanceWithinRadius(t *testing.T) {
	service := nearbyService(t, nearbyDataset())
	ids := func(near NearQuery, chain Provider) []string {
		t.Helper()
		theaters, err := service.TheatersNear(near, chain)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, theater := range theaters {
			if theater.DistanceKM == nil || *theater.DistanceKM > near.RadiusKM {
				t.Fatalf("theater=%+v", theater)
			}
			got = append(got, theater.ID)
		}
		return got
	}
	if got := ids(villeneuve, ""); !slices.Equal(got, []string{"ugc-26", "ugc-25"}) {
		t.Fatalf("nearest first=%v", got)
	}
	if got := ids(NearQuery{Latitude: 50.6233, Longitude: 3.1437, RadiusKM: 5}, ""); !slices.Equal(got, []string{"ugc-26"}) {
		t.Fatalf("within 5 km=%v", got)
	}
	if got := ids(villeneuve, ProviderPathe); len(got) != 0 {
		t.Fatalf("other chain=%v", got)
	}
	theaters, _ := service.TheatersNear(villeneuve, "")
	if *theaters[0].DistanceKM != 0 || *theaters[1].DistanceKM != 5.88 {
		t.Fatalf("distances=%v %v", *theaters[0].DistanceKM, *theaters[1].DistanceKM)
	}
	for _, theater := range service.Theaters(TheaterCatalogQuery{}) {
		if theater.DistanceKM != nil {
			t.Fatalf("distance without a point: %+v", theater)
		}
	}
}

func TestNearScopesEveryScreeningSearch(t *testing.T) {
	service := nearbyService(t, nearbyDataset())
	near, nowhere := villeneuve, NearQuery{Latitude: 0, Longitude: 0, RadiusKM: 100}

	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, Near: &near})
	if err != nil || len(timeline.Theaters) != 2 || timeline.Theaters[0].ID != "ugc-26" || *timeline.Theaters[1].DistanceKM != 5.88 {
		t.Fatalf("timeline=%+v err=%v", timeline.Theaters, err)
	}
	slot := SlotQuery{Date: "2026-08-15", StartAfter: "08:00", FinishBefore: "02:00", Language: LanguageAll, IncludeAds: true, Near: &near}
	results, err := service.SearchSlot(slot)
	if err != nil || len(results) != 4 {
		t.Fatalf("slot=%d err=%v", len(results), err)
	}
	for _, result := range results {
		if result.Theater.DistanceKM == nil {
			t.Fatalf("slot theater=%+v", result.Theater)
		}
	}
	movies, err := service.Movies(MovieCatalogQuery{Near: &near})
	listed, listErr := service.Movies(MovieCatalogQuery{TheaterIDs: []string{"ugc-25", "ugc-26"}})
	if err != nil || listErr != nil || movies.Total != 3 || movies.Total != listed.Total {
		t.Fatalf("movies=%d listed=%d err=%v", movies.Total, listed.Total, err)
	}

	// Nothing around is an empty answer, never the whole country.
	timeline, err = service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, Near: &nowhere})
	if err != nil || len(timeline.Theaters) != 0 {
		t.Fatalf("empty timeline=%+v err=%v", timeline.Theaters, err)
	}
	slot.Near = &nowhere
	if results, err = service.SearchSlot(slot); err != nil || results == nil || len(results) != 0 {
		t.Fatalf("empty slot=%+v err=%v", results, err)
	}
	if movies, err = service.Movies(MovieCatalogQuery{Near: &nowhere}); err != nil || movies.Total != 0 {
		t.Fatalf("empty movies=%d err=%v", movies.Total, err)
	}
	schedule, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "tmdb-film-42", Date: "2026-08-15", Near: &nowhere})
	if err != nil || len(schedule.Theaters) != 0 || len(schedule.AvailableDates) != 0 || schedule.Pagination.Total != 0 {
		t.Fatalf("empty showtimes=%+v err=%v", schedule.Theaters, err)
	}
}

func TestMovieShowtimesNearSortsByDistanceByDefault(t *testing.T) {
	service := nearbyService(t, nearbyDataset())
	order := func(sort MovieShowtimesSort) []string {
		t.Helper()
		near := villeneuve
		result, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "tmdb-film-42", Date: "2026-08-15", Near: &near, Sort: sort})
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, theater := range result.Theaters {
			if theater.DistanceKM == nil {
				t.Fatalf("theater=%+v", theater)
			}
			ids = append(ids, theater.ID)
		}
		return ids
	}
	nearest, catalog := []string{"ugc-26", "ugc-25"}, []string{"ugc-25", "ugc-26"}
	for sort, want := range map[MovieShowtimesSort][]string{"": nearest, MovieShowtimesSortDistance: nearest, MovieShowtimesSortCatalog: catalog, MovieShowtimesSortNext: catalog} {
		if got := order(sort); !slices.Equal(got, want) {
			t.Fatalf("sort=%q got=%v want=%v", sort, got, want)
		}
	}
}

func TestMovieShowtimesNearPagesByDistance(t *testing.T) {
	data := movieShowtimesPagingDataset()
	for index := range data.Theaters {
		// The last cinemas of the catalog are the nearest.
		data.Theaters[index].Latitude, data.Theaters[index].Longitude = floatPointer(48+float64(24-index)/100), floatPointer(2)
	}
	service := nearbyService(t, data)
	near := NearQuery{Latitude: 48, Longitude: 2, RadiusKM: 100}
	slug := data.Showtimes[0].Movie.Slug
	first, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: slug, Date: "2026-08-15", Near: &near})
	if err != nil || first.Pagination == nil || first.Pagination.Total != 23 || !first.Pagination.HasMore || first.Theaters[0].ID != "ugc-22" {
		t.Fatalf("first=%+v err=%v", first.Pagination, err)
	}
	last, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: slug, Date: "2026-08-15", Near: &near, Page: 3})
	if err != nil || len(last.Theaters) != 3 || last.Theaters[2].ID != "ugc-00" {
		t.Fatalf("last=%+v err=%v", last.Theaters, err)
	}
}

func TestNearValidation(t *testing.T) {
	service := nearbyService(t, nearbyDataset())
	const nearMessage = "Le paramètre near doit respecter le format latitude,longitude en degrés décimaux, par exemple 48.857,2.352."
	const radiusMessage = "Le paramètre radius_km doit être un nombre supérieur à 0 et inférieur ou égal à 100."
	for _, test := range []struct {
		near    NearQuery
		message string
	}{
		{NearQuery{Latitude: 91, RadiusKM: 5}, nearMessage},
		{NearQuery{Longitude: -181, RadiusKM: 5}, nearMessage},
		{NearQuery{Latitude: math.NaN(), RadiusKM: 5}, nearMessage},
		{NearQuery{Longitude: math.Inf(1), RadiusKM: 5}, nearMessage},
		{NearQuery{RadiusKM: 0}, radiusMessage},
		{NearQuery{RadiusKM: 100.1}, radiusMessage},
		{NearQuery{RadiusKM: math.NaN()}, radiusMessage},
	} {
		_, theatersErr := service.TheatersNear(test.near, "")
		_, timelineErr := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, Near: &test.near})
		_, moviesErr := service.Movies(MovieCatalogQuery{Near: &test.near})
		_, showtimesErr := service.MovieShowtimes(MovieShowtimesQuery{Slug: "tmdb-film-42", Near: &test.near})
		for _, err := range []error{theatersErr, timelineErr, moviesErr, showtimesErr} {
			var validation *ValidationError
			if !errors.As(err, &validation) || validation.Message != test.message {
				t.Fatalf("near=%+v err=%v", test.near, err)
			}
		}
	}
	if _, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "tmdb-film-42", Sort: MovieShowtimesSortDistance}); err == nil || err.Error() != "Le tri distance nécessite le paramètre near." {
		t.Fatalf("distance without a point err=%v", err)
	}
}

func TestNearBoundsTimelineAndSlotOnly(t *testing.T) {
	data := testDataset()
	template := data.Theaters[0]
	data.Theaters = data.Theaters[:0]
	for index := range MaxSelectedTheaters + 1 {
		theater := template
		theater.ID = fmt.Sprintf("ugc-%d", index)
		theater.Slug, theater.ProviderID = theater.ID, fmt.Sprint(index)
		theater.Latitude, theater.Longitude = floatPointer(50), floatPointer(3)
		data.Theaters = append(data.Theaters, theater)
	}
	data.Showtimes = nil
	service := nearbyService(t, data)
	near := NearQuery{Latitude: 50, Longitude: 3, RadiusKM: 1}
	const message = "La zone demandée contient 101 cinémas, pour 100 au plus : réduisez radius_km."
	if _, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, Near: &near}); err == nil || err.Error() != message {
		t.Fatalf("timeline err=%v", err)
	}
	if _, err := service.SearchSlot(SlotQuery{Date: "2026-08-15", StartAfter: "08:00", FinishBefore: "02:00", Language: LanguageAll, Near: &near}); err == nil || err.Error() != message {
		t.Fatalf("slot err=%v", err)
	}
	if theaters, err := service.TheatersNear(near, ""); err != nil || len(theaters) != 101 {
		t.Fatalf("theaters=%d err=%v", len(theaters), err)
	}
}

func TestMoviesFiltersByTMDBID(t *testing.T) {
	service := nearbyService(t, nearbyDataset())
	result, err := service.Movies(MovieCatalogQuery{TMDBIDs: []string{"7", "42"}})
	if err != nil || result.Total != 1 || *result.Items[0].TMDBID != 42 {
		t.Fatalf("result=%+v err=%v", result.Items, err)
	}
	if result, err = service.Movies(MovieCatalogQuery{TMDBIDs: []string{"7"}}); err != nil || result.Total != 0 {
		t.Fatalf("unknown=%+v err=%v", result.Items, err)
	}
	for _, values := range [][]string{{""}, {"42", ""}, {"0"}, {"-1"}, {"042"}, {"tt123"}, make([]string, 101)} {
		if _, err := service.Movies(MovieCatalogQuery{TMDBIDs: values}); err == nil {
			t.Fatalf("accepted %q", values)
		}
	}
}
