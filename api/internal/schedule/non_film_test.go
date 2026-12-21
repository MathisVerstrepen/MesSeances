package schedule

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
)

// nonFilmDataset gives every test showtime a public page: Film A (1) and
// Film D (4) are films, page 2 is an activity (Kinepolis Play) and page 3 a
// room rental (LOCATION).
func nonFilmDataset() Dataset {
	data := testDataset()
	pages := map[string]int64{"200": 1, "201": 2, "202": 3, "203": 4}
	titles := map[int64]string{1: "Film A", 2: "Kinepolis Play", 3: "LOCATION", 4: "Film D"}
	for index := range data.Showtimes {
		movie := &data.Showtimes[index].Movie
		movie.Provider = ProviderUGC
		movie.PublicMovieID = pages[movie.ProviderID]
		movie.Title = titles[movie.PublicMovieID]
	}
	for providerID, id := range map[string]int64{"200": 1, "201": 2, "202": 3, "203": 4} {
		data.PublicMovies = append(data.PublicMovies, PublicMovieRecord{ID: id, IdentityAnchorProvider: ProviderUGC, IdentityAnchorSourceID: providerID, Title: titles[id], RuntimeMinutes: 90, UpdatedAt: data.GeneratedAt})
		data.MovieSources = append(data.MovieSources, PublicMovieSourceRecord{Provider: ProviderUGC, SourceMovieID: providerID, SourceSlug: "ugc-film-" + providerID, PublicMovieID: id, Title: titles[id], RuntimeMinutes: 90})
		data.MovieAliases = append(data.MovieAliases, MovieSlugAliasRecord{Slug: "ugc-film-" + providerID, Provider: ProviderUGC, SourceMovieID: providerID, PublicMovieID: id, Kind: "source"})
	}
	for index := range data.PublicMovies {
		switch data.PublicMovies[index].ID {
		case 2:
			data.PublicMovies[index].NonFilmCategory, data.PublicMovies[index].NonFilmKind = "activity", "game"
		case 3:
			data.PublicMovies[index].NonFilmCategory, data.PublicMovies[index].NonFilmKind = "hidden", "rental"
		}
	}
	return data
}

func nonFilmService(t *testing.T) *Service {
	t.Helper()
	data := nonFilmDataset()
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestNonFilmSessionsLeaveFilmListings(t *testing.T) {
	service := nonFilmService(t)
	catalog, err := service.Movies(MovieCatalogQuery{IncludeEnded: true})
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Total != 2 || catalog.Items[0].Slug != "film-1" || catalog.Items[1].Slug != "film-4" {
		t.Fatalf("catalog=%+v", catalog.Items)
	}
	current, err := service.Movies(MovieCatalogQuery{TheaterIDs: []string{"ugc-25"}})
	if err != nil {
		t.Fatal(err)
	}
	if current.Total != 1 || current.Items[0].Slug != "film-1" {
		t.Fatalf("cinema films=%+v", current.Items)
	}
	slots, err := service.SearchSlot(SlotQuery{TheaterIDs: []string{"ugc-25", "ugc-26"}, Date: "2026-08-15", StartAfter: "08:00", FinishBefore: "23:59", Language: LanguageAll})
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range slots {
		if slot.Showtime.Movie.Slug != "film-1" {
			t.Fatalf("slot offers %s", slot.Showtime.Movie.Slug)
		}
	}
	if len(slots) != 2 {
		t.Fatalf("slots=%d", len(slots))
	}
	city, err := service.City("lille")
	if err != nil {
		t.Fatal(err)
	}
	if len(city.Movies) != 1 || city.Movies[0].Slug != "film-1" {
		t.Fatalf("city movies=%+v", city.Movies)
	}
}

func TestActivitiesStayOnCinemaProgrammes(t *testing.T) {
	service := nonFilmService(t)
	programme, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-25", Date: "2026-08-15", DateProvided: true})
	if err != nil {
		t.Fatal(err)
	}
	var activity *Showtime
	for index := range programme.Showtimes {
		if programme.Showtimes[index].Movie.Slug == "film-2" {
			activity = &programme.Showtimes[index].Showtime
		}
	}
	if activity == nil || activity.Movie.NonFilm == nil || *activity.Movie.NonFilm != (NonFilm{Category: "activity", Kind: "game"}) {
		t.Fatalf("activity session=%+v", activity)
	}
	for _, movie := range programme.Discovery.Movies {
		if movie.Slug == "film-2" {
			t.Fatal("cinema discovery lists an activity")
		}
	}
	page, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "film-2", Date: "2026-08-15", Language: LanguageAll})
	if err != nil {
		t.Fatal(err)
	}
	if page.Movie.NonFilm == nil || page.Movie.NonFilm.Kind != "game" {
		t.Fatalf("activity page=%+v", page.Movie)
	}
	film, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "film-1", Date: "2026-08-15", Language: LanguageAll})
	if err != nil {
		t.Fatal(err)
	}
	if film.Movie.NonFilm != nil {
		t.Fatalf("film non_film=%+v", film.Movie.NonFilm)
	}
}

func TestHiddenSessionsNeverReachThePublic(t *testing.T) {
	service := nonFilmService(t)
	for _, slug := range []string{"film-3", "ugc-film-202"} {
		_, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: slug, Date: "2026-08-15", Language: LanguageAll})
		var notFound *NotFoundError
		if !errors.As(err, &notFound) {
			t.Fatalf("%s err=%v", slug, err)
		}
	}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, TheaterIDs: []string{"ugc-25", "ugc-26"}})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, theater := range timeline.Theaters {
		for _, showing := range theater.Showtimes {
			seen++
			if showing.Movie.Slug == "film-3" {
				t.Fatal("timeline shows a room rental")
			}
		}
	}
	// Film A twice and the activity remain.
	if seen != 3 {
		t.Fatalf("timeline sessions=%d", seen)
	}
}

func TestNonFilmClassificationValidation(t *testing.T) {
	data := nonFilmDataset()
	data.PublicMovies[0].NonFilmCategory, data.PublicMovies[0].NonFilmKind = "activity", "rental"
	if err := ValidateDataset(data, true); err == nil {
		t.Fatal("an activity cannot be a rental")
	}
	data.PublicMovies[0].NonFilmCategory, data.PublicMovies[0].NonFilmKind = "", "game"
	if err := ValidateDataset(data, true); err == nil {
		t.Fatal("a film has no non-film kind")
	}
}

// Talks and on-site shows leave the film listings like activities, whereas
// special screenings stay listed and carry their own field.
func TestTalksAndStagesLeaveListingsButSpecialScreeningsStay(t *testing.T) {
	data := nonFilmDataset()
	classes := map[int64][2]string{2: {"stage", "comedy"}, 3: {"screening", "film_lecture"}, 4: {"screening", "surprise"}}
	for index := range data.PublicMovies {
		if class, ok := classes[data.PublicMovies[index].ID]; ok {
			data.PublicMovies[index].NonFilmCategory, data.PublicMovies[index].NonFilmKind = class[0], class[1]
		}
	}
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := service.Movies(MovieCatalogQuery{IncludeEnded: true})
	if err != nil {
		t.Fatal(err)
	}
	special := map[string]string{}
	for _, item := range catalog.Items {
		if item.NonFilm != nil {
			t.Fatalf("catalog lists %s as %+v", item.Slug, item.NonFilm)
		}
		special[item.Slug] = ""
		if item.SpecialScreening != nil {
			special[item.Slug] = string(*item.SpecialScreening)
		}
	}
	if want := map[string]string{"film-1": "", "film-3": "film_lecture", "film-4": "surprise"}; !maps.Equal(special, want) {
		t.Fatalf("catalog=%v", special)
	}
	for excluded, want := range map[string][]string{"film_lecture": {"film-1", "film-4"}, "surprise": {"film-1", "film-3"}, "film_lecture,surprise": {"film-1"}} {
		page, err := service.Movies(MovieCatalogQuery{IncludeEnded: true, ExcludedScreenings: strings.Split(excluded, ",")})
		if err != nil {
			t.Fatal(err)
		}
		slugs := []string{}
		for _, item := range page.Items {
			slugs = append(slugs, item.Slug)
		}
		slices.Sort(slugs)
		if !slices.Equal(slugs, want) || page.Total != len(want) {
			t.Fatalf("without %s: %v, total %d", excluded, slugs, page.Total)
		}
	}
	if _, err := service.Movies(MovieCatalogQuery{ExcludedScreenings: []string{"activity"}}); err == nil {
		t.Fatal("a type that is not a special screening was accepted")
	}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, TheaterIDs: []string{"ugc-25", "ugc-26"}})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, theater := range timeline.Theaters {
		for _, showing := range theater.Showtimes {
			movie := showing.Movie
			seen[movie.Slug] = true
			if movie.Slug == "film-2" && (movie.NonFilm == nil || *movie.NonFilm != (NonFilm{Category: "stage", Kind: "comedy"}) || movie.SpecialScreening != nil) {
				t.Fatalf("on-site show=%+v", movie)
			}
			if movie.Slug == "film-3" && (movie.NonFilm != nil || movie.SpecialScreening == nil || *movie.SpecialScreening != "film_lecture") {
				t.Fatalf("film lecture=%+v", movie)
			}
		}
	}
	if !seen["film-2"] || !seen["film-3"] {
		t.Fatalf("timeline=%v", seen)
	}
}
