package schedule

import (
	"encoding/json"
	"strings"
	"testing"
)

// advanceDataset gives Film A (page 1, played on 2026-08-15 in ugc-25 and
// ugc-26) a French release date; no other film has one.
func advanceDataset(frenchRelease string, excluded bool) Dataset {
	data := nonFilmDataset()
	for index := range data.PublicMovies {
		if movie := &data.PublicMovies[index]; movie.ID == 1 {
			movie.TMDBID = 42
			movie.HasUpcomingRelease = true
			movie.FrenchReleaseDate = frenchRelease
			movie.UpcomingExcluded = excluded
		}
	}
	return data
}

func advanceService(t *testing.T, data Dataset) *Service {
	t.Helper()
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestAdvanceScreeningPrecedesTheFrenchRelease(t *testing.T) {
	for _, test := range []struct {
		name, release string
		excluded      bool
		want          bool
	}{
		{"day before the release", "2026-08-16", false, true},
		{"release day", "2026-08-15", false, false},
		{"re-release of an old film", "1994-10-26", false, false},
		{"unknown date", "", false, false},
		{"release set aside by an administrator", "2026-08-16", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := advanceService(t, advanceDataset(test.release, test.excluded))
			seen := map[string]bool{}
			check := func(from string, showtime Showtime) {
				t.Helper()
				want := test.want && showtime.Movie.Slug == "film-1"
				if showtime.AdvanceScreening != want {
					t.Errorf("%s: %s advance=%t", from, showtime.Movie.Slug, showtime.AdvanceScreening)
				}
				seen[from] = seen[from] || showtime.Movie.Slug == "film-1"
			}
			theaters := []string{"ugc-25", "ugc-26", "ugc-99"}
			slots, err := service.SearchSlot(SlotQuery{TheaterIDs: theaters, Date: "2026-08-15", StartAfter: "08:00", FinishBefore: "23:59", Language: LanguageAll})
			if err != nil {
				t.Fatal(err)
			}
			for _, slot := range slots {
				check("slot", slot.Showtime)
			}
			timeline, err := service.Timeline(TimelineQuery{TheaterIDs: theaters, Date: "2026-08-15", Language: LanguageAll})
			if err != nil {
				t.Fatal(err)
			}
			for _, theater := range timeline.Theaters {
				for _, showtime := range theater.Showtimes {
					check("timeline", showtime.Showtime)
				}
			}
			programme, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-25", Date: "2026-08-15", DateProvided: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, showtime := range programme.Showtimes {
				check("cinema", showtime.Showtime)
			}
			film, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "film-1", Date: "2026-08-15", Language: LanguageAll})
			if err != nil {
				t.Fatal(err)
			}
			for _, theater := range film.Theaters {
				for _, showtime := range theater.Showtimes {
					check("film", showtime)
				}
			}
			for _, from := range []string{"slot", "timeline", "cinema", "film"} {
				if !seen[from] {
					t.Errorf("%s: film-1 is missing", from)
				}
			}
		})
	}
}

func TestSearchSlotKeepsOnlyAdvanceScreenings(t *testing.T) {
	service := advanceService(t, advanceDataset("2026-08-19", false))
	query := SlotQuery{TheaterIDs: []string{"ugc-25", "ugc-26", "ugc-99"}, Date: "2026-08-15", StartAfter: "08:00", FinishBefore: "23:59", Language: LanguageAll}
	all, err := service.SearchSlot(query)
	if err != nil {
		t.Fatal(err)
	}
	query.Special = SpecialAdvance
	advance, err := service.SearchSlot(query)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || len(advance) != 2 {
		t.Fatalf("all=%d advance=%d", len(all), len(advance))
	}
	for _, slot := range advance {
		if slot.Showtime.Movie.Slug != "film-1" || !slot.Showtime.AdvanceScreening {
			t.Fatalf("slot=%+v", slot.Showtime)
		}
	}
}

func TestOrdinaryShowtimeOmitsAdvanceScreening(t *testing.T) {
	for want, showtime := range map[bool]Showtime{false: {}, true: {AdvanceScreening: true}} {
		encoded, err := json.Marshal(showtime)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), `"advance_screening":true`) != want || !want && strings.Contains(string(encoded), "advance_screening") {
			t.Fatalf("wire=%s", encoded)
		}
	}
}

func TestAdvanceScreeningChangesOnlyItsPages(t *testing.T) {
	before := pageProjection(t, advanceDataset("2026-08-15", false), testServiceNow(), nil)
	after := pageProjection(t, advanceDataset("2026-08-16", false), testServiceNow(), nil)
	for path, fingerprint := range before.Fingerprints {
		want := path == "/film/film-1" || path == "/cinema/ugc-25" || path == "/cinema/ugc-26"
		if (fingerprint != after.Fingerprints[path]) != want {
			t.Errorf("%s changed=%t", path, !want)
		}
	}
}
