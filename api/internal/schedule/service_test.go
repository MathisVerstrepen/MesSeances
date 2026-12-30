package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func testDataset() Dataset {
	location, _ := time.LoadLocation(Timezone)
	showing := func(id, theater, movieID, title, poster, clock string, language Language, runtime int) ShowtimeRecord {
		start, _ := time.ParseInLocation("2006-01-02 15:04", "2026-08-15 "+clock, location)
		if start.Hour() < 8 {
			start = start.AddDate(0, 0, 1)
		}
		return ShowtimeRecord{ID: "ugc-showing-" + id, ProviderShowingID: id, ServiceDate: "2026-08-15", TheaterID: theater, Movie: MovieRecord{ProviderID: movieID, Slug: "ugc-film-" + movieID, Title: title, RuntimeMinutes: runtime, PosterURL: poster}, StartTime: start, EndTime: start.Add(time.Duration(runtime) * time.Minute), Language: language, ProviderVersion: string(language), Format: Format2D, Room: "Salle 1", BookingURL: "https://www.ugc.fr/reservationSeances.html?id=" + id}
	}
	return Dataset{SchemaVersion: 1, Provider: ProviderUGC, Scope: ScopeAll, GeneratedAt: time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC), Timezone: Timezone, Window: Window{From: "2026-08-15", Through: "2026-08-15"}, Theaters: []TheaterRecord{{ID: "ugc-25", ProviderID: "25", Slug: "ugc-25", Name: "UGC Lille", Address: "Lille", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}}, {ID: "ugc-26", ProviderID: "26", Slug: "ugc-26", Name: "UGC Villeneuve", Address: "Villeneuve", City: "Villeneuve d'Ascq", PostalCode: "59650", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}}, {ID: "ugc-99", ProviderID: "99", Slug: "ugc-99", Name: "UGC Lyon", Address: "Lyon", City: "Lyon", PostalCode: "69000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{"UGC_ILLIMITE"}}}, Showtimes: []ShowtimeRecord{showing("100", "ugc-25", "200", "Film A", "https://static.ugc.fr/posters/200.jpg", "12:00", LanguageVOSTFR, 100), showing("104", "ugc-26", "200", "Film A", "https://static.ugc.fr/posters/200.jpg", "18:00", LanguageVOSTFR, 100), showing("101", "ugc-25", "201", "Film B", "", "14:30", LanguageVFSME, 95), showing("102", "ugc-26", "202", "Film C", "", "00:15", LanguageVO, 75), showing("103", "ugc-99", "203", "Film D", "", "12:30", LanguageVF, 90)}}
}

func TestOriginalLanguageMatchingAndServices(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		for _, original := range []string{"fr", "en", ""} {
			for _, tc := range []struct {
				language                                  Language
				originalFrench, originalOther, vf, vostfr bool
			}{
				{LanguageVOSTFR, true, true, false, true},
				{LanguageVO, true, true, false, false},
				{LanguageVF, true, false, true, false},
				{LanguageVFSME, true, false, true, false},
				{LanguageVFSTF, true, false, true, false},
				{"", false, false, false, false},
				{"SPANISH", false, false, false, false},
			} {
				data := mk2ValidationDataset()
				record := &data.Showtimes[0]
				record.Movie.RuntimeMinutes = 100
				record.Language = tc.language
				if tc.language != "" {
					record.ProviderVersion = string(tc.language)
				}
				if canonical {
					data.PublicMovies[0].TMDBID = 42
					data.PublicMovies[0].RuntimeMinutes = 100
					data.PublicMovies[0].OriginalLanguage = original
					// Stale enrichment must not override corrected or unknown public metadata.
					record.Movie.Enrichment = &MovieEnrichment{TMDBID: 99, OriginalLanguage: "fr"}
				} else {
					data.PublicMovies, data.MovieSources, data.MovieAliases = nil, nil, nil
					record.Movie.PublicMovieID = 0
					record.Movie.Enrichment = &MovieEnrichment{TMDBID: 42, OriginalLanguage: original}
				}
				if err := ValidateDataset(data, true); err != nil {
					t.Fatal(err)
				}
				service, err := NewService(newTestSource(data), ServiceOptions{})
				if err != nil {
					t.Fatal(err)
				}
				wantOriginal := tc.originalOther
				if original == "fr" {
					wantOriginal = tc.originalFrench
				}
				for _, query := range []struct {
					language Language
					want     bool
				}{
					{LanguageOriginal, wantOriginal}, {LanguageAll, true}, {LanguageVF, tc.vf}, {LanguageVOSTFR, tc.vostfr},
					{LanguageVOF, original == "fr" && tc.vf},
				} {
					if got := matchesLanguage(tc.language, query.language, original); got != query.want {
						t.Fatalf("matcher stored=%q original=%q query=%s got=%v", tc.language, original, query.language, got)
					}
					timeline, err := service.Timeline(TimelineQuery{Date: record.ServiceDate, TheaterIDs: []string{record.TheaterID}, Language: query.language})
					if err != nil || len(timeline.Theaters) != 1 {
						t.Fatalf("timeline=%+v err=%v", timeline, err)
					}
					slot, err := service.SearchSlot(SlotQuery{Date: record.ServiceDate, TheaterIDs: []string{record.TheaterID}, StartAfter: "08:00", FinishBefore: "02:00", Language: query.language})
					if err != nil {
						t.Fatal(err)
					}
					wantCount := 0
					if query.want {
						wantCount = 1
					}
					if len(timeline.Theaters[0].Showtimes) != wantCount || len(slot) != wantCount {
						t.Fatalf("canonical=%v stored=%q original=%q query=%s: timeline=%d slot=%d want=%d", canonical, tc.language, original, query.language, len(timeline.Theaters[0].Showtimes), len(slot), wantCount)
					}
					film, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: materializeCatalogMovie(service.source.Snapshot(), record.Movie).Slug, Date: record.ServiceDate, Language: query.language})
					filmWant := query.want
					if query.language == LanguageVF {
						filmWant = tc.language == LanguageVF
					}
					if err != nil || (len(film.Theaters) > 0) != filmWant {
						t.Fatalf("film canonical=%v stored=%q original=%q query=%s: result=%+v err=%v", canonical, tc.language, original, query.language, film, err)
					}
					if query.want {
						for _, showing := range []Showtime{timeline.Theaters[0].Showtimes[0].Showtime, slot[0].Showtime} {
							if showing.Language != tc.language || original == "" && showing.Movie.OriginalLanguage != nil || original != "" && (showing.Movie.OriginalLanguage == nil || *showing.Movie.OriginalLanguage != original) {
								t.Fatalf("canonical=%v original=%q showing=%+v", canonical, original, showing)
							}
						}
					}
				}
			}
		}
	}
}

func TestOriginalLanguageLookupFailsClosed(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		for _, metadata := range []MovieEnrichment{{}, {OriginalLanguage: "fr"}, {TMDBID: -1, OriginalLanguage: "fr"}, {TMDBID: 42, OriginalLanguage: "FR"}} {
			data := testDataset()
			record := data.Showtimes[0].Movie
			record.Enrichment = &metadata
			if canonical {
				record.PublicMovieID = 1
				data.PublicMovies = []PublicMovieRecord{{ID: 1, TMDBID: metadata.TMDBID, OriginalLanguage: metadata.OriginalLanguage}}
				record.Enrichment = &MovieEnrichment{TMDBID: 99, OriginalLanguage: "fr"}
			}
			view := NewSnapshotView(data)
			if language := movieOriginalLanguage(view, record); language != "" || materializeCatalogMovie(view, record).OriginalLanguage != nil {
				t.Fatalf("invalid/unassociated metadata accepted: canonical=%v metadata=%+v language=%q", canonical, metadata, language)
			}
		}
	}
}

func kinepolisTestDataset() Dataset {
	location, _ := time.LoadLocation(Timezone)
	start, _ := time.ParseInLocation("2006-01-02 15:04", "2026-08-15 20:00", location)
	return Dataset{SchemaVersion: SchemaVersion, Provider: ProviderKinepolis, Scope: ScopeAll, GeneratedAt: time.Date(2026, 8, 14, 13, 0, 0, 0, time.UTC), Timezone: Timezone, Window: Window{From: "2026-08-15", Through: "2026-08-15"}, Theaters: []TheaterRecord{{Provider: ProviderKinepolis, ID: "kinepolis-LOM", ProviderID: "LOM", Slug: "kinepolis-LOM", Name: "Kinepolis Lomme", City: "Lomme", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{}}}, Showtimes: []ShowtimeRecord{{Provider: ProviderKinepolis, ID: "kinepolis-showing-VS1", ProviderShowingID: "VS1", ServiceDate: "2026-08-15", TheaterID: "kinepolis-LOM", Movie: MovieRecord{Provider: ProviderKinepolis, ProviderID: "HO200", Slug: "kinepolis-film-HO200", Title: "Film A", RuntimeMinutes: 100, PosterURL: "https://cdn.kinepolis.fr/images/posters/ho200.jpg", Overview: "Résumé Kinepolis", ReleaseDate: "2026-01-02", Genres: []string{"Drame"}}, StartTime: start, EndTime: start.Add(100 * time.Minute), Language: LanguageVF, ProviderVersion: "VF", Format: "IMAX", Room: "7", BookingURL: "https://kinepolis.fr/direct-vista-redirect/VS1/0/LOM/0"}}}
}

func patheTestDataset() Dataset {
	location, _ := time.LoadLocation(Timezone)
	start, _ := time.ParseInLocation("2006-01-02 15:04", "2026-08-15 21:00", location)
	return Dataset{SchemaVersion: SchemaVersion, Provider: ProviderPathe, Scope: ScopeAll, GeneratedAt: time.Date(2026, 8, 14, 14, 0, 0, 0, time.UTC), Timezone: Timezone, Window: Window{From: "2026-08-15", Through: "2026-08-15"}, Theaters: []TheaterRecord{{Provider: ProviderPathe, ID: "pathe-lille", ProviderID: "lille", Slug: "pathe-lille", Name: "Pathé Lille", Address: "1 rue du Cinéma", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-15"}, AcceptedPasses: []string{}}}, Showtimes: []ShowtimeRecord{{Provider: ProviderPathe, ID: "pathe-showing-V3308S135392", ProviderShowingID: "V3308S135392", ServiceDate: "2026-08-15", TheaterID: "pathe-lille", Movie: MovieRecord{Provider: ProviderPathe, ProviderID: "film-a", Slug: "pathe-film-film-a", Title: "Film Pathé", RuntimeMinutes: 110, PosterURL: "https://www.pathe.fr/media/poster.jpg", Genres: []string{"Drame"}}, StartTime: start, EndTime: start.Add(110 * time.Minute), Language: LanguageVOSTFR, ProviderVersion: "vost", Format: FormatICE, Room: "ICE", BookingURL: "https://s.pathe.fr/fr/V3308S135392/booking"}}}
}

func combinedTestDataset() Dataset {
	ugc, kinepolis := testDataset(), kinepolisTestDataset()
	for index := range ugc.Showtimes {
		if ugc.Showtimes[index].Movie.ProviderID == "200" {
			ugc.Showtimes[index].Movie.Enrichment = &MovieEnrichment{TMDBID: 42, Overview: "Résumé TMDB", PosterURL: "https://image.tmdb.org/t/p/w500/a.jpg"}
		}
	}
	kinepolis.Showtimes[0].Movie.Enrichment = &MovieEnrichment{TMDBID: 42, Overview: "Résumé TMDB", PosterURL: "https://image.tmdb.org/t/p/w500/a.jpg"}
	ugc.Provider = ProviderCombined
	ugc.GeneratedAt = kinepolis.GeneratedAt
	ugc.Theaters = append(ugc.Theaters, kinepolis.Theaters...)
	ugc.Showtimes = append(ugc.Showtimes, kinepolis.Showtimes...)
	return ugc
}

type testSource struct{ view *SnapshotView }

func (s testSource) Snapshot() *SnapshotView { return s.view }

func newTestSource(data Dataset) testSource { return testSource{view: NewSnapshotView(data)} }

func testServiceNow() time.Time {
	return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC)
}

func testService(t *testing.T) *Service {
	t.Helper()
	data := testDataset()
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	source := newTestSource(data)
	service, err := NewService(source, ServiceOptions{DefaultCity: "Lille", CityAliases: map[string][]string{"Lille": {"Lille", "Villeneuve d'Ascq"}}, Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestTimelineLilleDefaultAndExplicitFrance(t *testing.T) {
	service := testService(t)
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll})
	if err != nil {
		t.Fatal(err)
	}
	if len(timeline.Theaters) != 2 {
		t.Fatalf("default theaters=%d", len(timeline.Theaters))
	}
	explicit, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, TheaterIDs: []string{"ugc-99"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(explicit.Theaters) != 1 || explicit.Theaters[0].City != "Lyon" {
		t.Fatalf("explicit=%+v", explicit.Theaters)
	}
	if explicit.Theaters[0].Showtimes[0].BookingURL == nil || explicit.Theaters[0].Showtimes[0].StartTime.Location() != time.UTC {
		t.Fatal("booking URL or UTC conversion missing")
	}
}

func TestShowtimeWithoutBookingLinkIsNull(t *testing.T) {
	data := testDataset()
	for i := range data.Showtimes {
		data.Showtimes[i].BookingURL = ""
	}
	service, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, TheaterIDs: []string{"ugc-25"}})
	if err != nil || len(timeline.Theaters) != 1 || len(timeline.Theaters[0].Showtimes) == 0 {
		t.Fatalf("timeline=%+v err=%v", timeline, err)
	}
	for _, showtime := range timeline.Theaters[0].Showtimes {
		if showtime.BookingURL != nil {
			t.Fatalf("booking=%q", *showtime.BookingURL)
		}
	}
}

func TestTimelineMediaIsNullableAndUsesCatalogPosterPrecedence(t *testing.T) {
	data := testDataset()
	for i := range data.Showtimes {
		if data.Showtimes[i].Movie.ProviderID == "200" {
			data.Showtimes[i].Movie.Enrichment = &MovieEnrichment{TMDBID: 42, PosterURL: "https://image.tmdb.org/t/p/w500/a.jpg", BackdropURL: "https://image.tmdb.org/t/p/w780/a.jpg"}
		}
	}
	service, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll, TheaterIDs: []string{"ugc-25", "ugc-26"}})
	if err != nil || len(timeline.Theaters) != 2 || len(timeline.Theaters[0].Showtimes) != 2 || len(timeline.Theaters[1].Showtimes) != 2 {
		t.Fatalf("timeline=%+v err=%v", timeline, err)
	}
	matched, missing, repeated := timeline.Theaters[0].Showtimes[0], timeline.Theaters[0].Showtimes[1], timeline.Theaters[1].Showtimes[0]
	if matched.BackdropURL == nil || *matched.BackdropURL != "https://image.tmdb.org/t/p/w780/a.jpg" || missing.BackdropURL != nil {
		t.Fatalf("matched=%+v missing=%+v", matched, missing)
	}
	if matched.PosterURL == nil || *matched.PosterURL != "https://image.tmdb.org/t/p/w500/a.jpg" {
		t.Fatalf("enriched poster did not win: %+v", matched)
	}
	if repeated.PosterURL == nil || *repeated.PosterURL != "https://image.tmdb.org/t/p/w500/a.jpg" || repeated.Movie.Slug != "tmdb-film-42" {
		t.Fatalf("matched movie identity changed across showtimes: %+v", repeated)
	}
	if missing.PosterURL != nil {
		t.Fatalf("missing poster is not null: %+v", missing)
	}
	if matched.Movie.TMDBID == nil || *matched.Movie.TMDBID != 42 || missing.Movie.TMDBID != nil {
		t.Fatalf("tmdb ids: matched=%v missing=%v", matched.Movie.TMDBID, missing.Movie.TMDBID)
	}
	// Clients read a list, empty rather than null.
	for _, theater := range timeline.Theaters {
		if theater.AcceptedPasses == nil {
			t.Fatalf("null accepted passes: %+v", theater)
		}
	}
	if matched.StartOffsetMinutes != 240 || matched.DurationMinutes != 100 || missing.StartOffsetMinutes != 390 || missing.DurationMinutes != 95 {
		t.Fatalf("timeline geometry changed: matched=%+v missing=%+v", matched, missing)
	}
	results, err := service.SearchSlot(SlotQuery{TheaterIDs: []string{"ugc-25"}, Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "17:00", Language: LanguageAll})
	if err != nil || len(results) != 2 {
		t.Fatalf("slot results=%+v err=%v", results, err)
	}
	if results[0].PosterURL == nil || *results[0].PosterURL != "https://image.tmdb.org/t/p/w500/a.jpg" || results[0].BackdropURL == nil || *results[0].BackdropURL != "https://image.tmdb.org/t/p/w780/a.jpg" {
		t.Fatalf("slot enriched media=%+v", results[0])
	}
	if results[1].PosterURL != nil || results[1].BackdropURL != nil {
		t.Fatalf("slot missing media must remain null: %+v", results[1])
	}
}

func TestSearchSlotStrictBoundariesAndFilters(t *testing.T) {
	service := testService(t)
	tests := []struct {
		name  string
		query SlotQuery
		want  []string
	}{{"inclusive", SlotQuery{City: "Lille", Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "13:40", Language: LanguageAll}, []string{"ugc-showing-100"}}, {"ads shift start only", SlotQuery{City: "Lille", Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "13:40", BufferAds: 20, Language: LanguageAll}, []string{"ugc-showing-100"}}, {"VF includes SME", SlotQuery{City: "Lille", Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "17:00", Language: LanguageVF}, []string{"ugc-showing-101"}}, {"post midnight alias", SlotQuery{City: "LILLE", Date: "2026-08-15", StartAfter: "00:15", FinishBefore: "01:30", Language: LanguageAll}, []string{"ugc-showing-102"}}, {"exact theater", SlotQuery{TheaterIDs: []string{"ugc-99"}, Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "14:00", Language: LanguageAll}, []string{"ugc-showing-103"}}}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			results, err := service.SearchSlot(test.query)
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != len(test.want) {
				t.Fatalf("count=%d want=%d", len(results), len(test.want))
			}
			for i := range results {
				if results[i].Showtime.ID != test.want[i] {
					t.Fatalf("id=%s", results[i].Showtime.ID)
				}
			}
		})
	}
}

func TestCanonicalUGCEndTimesAcrossMovieAndSlotSearch(t *testing.T) {
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		t.Fatal(err)
	}
	data := testDataset()
	record := &data.Showtimes[0]
	record.StartTime = time.Date(2026, 8, 15, 16, 30, 0, 0, location)
	record.EndTime = time.Date(2026, 8, 15, 20, 3, 0, 0, location)
	record.Movie.RuntimeMinutes = 197
	data.Showtimes = data.Showtimes[:1]
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: record.Movie.Slug, Date: "2026-08-15", TheaterIDs: []string{record.TheaterID}})
	if err != nil || len(detail.Theaters) != 1 || len(detail.Theaters[0].Showtimes) != 1 || !detail.Theaters[0].Showtimes[0].EndTime.Equal(record.EndTime) || detail.Theaters[0].Showtimes[0].Movie.RuntimeMinutes != 197 {
		t.Fatalf("detail=%+v error=%v", detail, err)
	}
	query := SlotQuery{TheaterIDs: []string{record.TheaterID}, Date: "2026-08-15", StartAfter: "16:30", FinishBefore: "20:00", IncludeAds: true, Language: LanguageAll}
	results, err := service.SearchSlot(query)
	if err != nil || len(results) != 0 {
		t.Fatalf("finish 20:00 results=%+v error=%v", results, err)
	}
	query.FinishBefore = "20:03"
	results, err = service.SearchSlot(query)
	if err != nil || len(results) != 1 || !results[0].Showtime.EndTime.Equal(record.EndTime) || !results[0].EffectiveEndTime.Equal(record.EndTime) {
		t.Fatalf("finish 20:03 results=%+v error=%v", results, err)
	}
	query.BufferAds = 20
	query.FinishBefore = "20:03"
	results, err = service.SearchSlot(query)
	if err != nil || len(results) != 1 || !results[0].EffectiveStartTime.Equal(record.StartTime) || !results[0].EffectiveEndTime.Equal(record.EndTime) {
		t.Fatalf("checked buffered results=%+v error=%v", results, err)
	}
	query.IncludeAds = false
	query.StartAfter = "16:50"
	query.BufferAds = 20
	results, err = service.SearchSlot(query)
	wantEffectiveStart := time.Date(2026, 8, 15, 16, 50, 0, 0, location)
	if err != nil || len(results) != 1 || !results[0].EffectiveStartTime.Equal(wantEffectiveStart) || !results[0].EffectiveEndTime.Equal(record.EndTime) || !results[0].Showtime.EndTime.Equal(record.EndTime) {
		t.Fatalf("unchecked buffered results=%+v error=%v", results, err)
	}
	query.FinishBefore = "20:00"
	results, err = service.SearchSlot(query)
	if err != nil || len(results) != 0 {
		t.Fatalf("buffered finish 20:00 results=%+v error=%v", results, err)
	}
}

func TestSearchSlotAdsChangeEffectiveStartButNotEnd(t *testing.T) {
	service := testService(t)
	base := SlotQuery{TheaterIDs: []string{"ugc-25"}, Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "13:40", BufferAds: 20, Language: LanguageAll}

	includedQuery := base
	includedQuery.IncludeAds = true
	included, err := service.SearchSlot(includedQuery)
	if err != nil || len(included) != 1 {
		t.Fatalf("included=%+v err=%v", included, err)
	}
	excluded, err := service.SearchSlot(base)
	if err != nil || len(excluded) != 1 {
		t.Fatalf("excluded=%+v err=%v", excluded, err)
	}
	if !included[0].EffectiveStartTime.Equal(included[0].Showtime.StartTime) {
		t.Fatalf("included effective start=%s showtime start=%s", included[0].EffectiveStartTime, included[0].Showtime.StartTime)
	}
	if !excluded[0].EffectiveStartTime.Equal(excluded[0].Showtime.StartTime.Add(20 * time.Minute)) {
		t.Fatalf("excluded effective start=%s showtime start=%s", excluded[0].EffectiveStartTime, excluded[0].Showtime.StartTime)
	}
	if !included[0].EffectiveEndTime.Equal(excluded[0].EffectiveEndTime) || !included[0].EffectiveEndTime.Equal(included[0].Showtime.EndTime) {
		t.Fatalf("included end=%s excluded end=%s showtime end=%s", included[0].EffectiveEndTime, excluded[0].EffectiveEndTime, included[0].Showtime.EndTime)
	}
	if included[0].SlackBeforeMinutes != 0 || excluded[0].SlackBeforeMinutes != 20 || included[0].SlackAfterMinutes != 0 || excluded[0].SlackAfterMinutes != 0 {
		t.Fatalf("included slack=%d/%d excluded slack=%d/%d", included[0].SlackBeforeMinutes, included[0].SlackAfterMinutes, excluded[0].SlackBeforeMinutes, excluded[0].SlackAfterMinutes)
	}

	exactExcluded := base
	exactExcluded.StartAfter = "12:20"
	results, err := service.SearchSlot(exactExcluded)
	if err != nil || len(results) != 1 || results[0].SlackBeforeMinutes != 0 {
		t.Fatalf("exact excluded boundary=%+v err=%v", results, err)
	}
	exactIncluded := exactExcluded
	exactIncluded.IncludeAds = true
	results, err = service.SearchSlot(exactIncluded)
	if err != nil || len(results) != 0 {
		t.Fatalf("included after advertised start=%+v err=%v", results, err)
	}
}

func TestSearchSlotExcludedAdsUsesEffectiveBoundariesAfterMidnight(t *testing.T) {
	service := testService(t)
	query := SlotQuery{City: "Lille", Date: "2026-08-15", StartAfter: "00:35", FinishBefore: "01:30", BufferAds: 20, Language: LanguageAll}
	results, err := service.SearchSlot(query)
	if err != nil || len(results) != 1 {
		t.Fatalf("excluded midnight=%+v err=%v", results, err)
	}
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		t.Fatal(err)
	}
	effectiveStart := results[0].EffectiveStartTime.In(location)
	effectiveEnd := results[0].EffectiveEndTime.In(location)
	if results[0].Showtime.ID != "ugc-showing-102" || effectiveStart.Day() != 16 || effectiveStart.Hour() != 0 || effectiveStart.Minute() != 35 || effectiveEnd.Day() != 16 || effectiveEnd.Hour() != 1 || effectiveEnd.Minute() != 30 {
		t.Fatalf("excluded midnight result=%+v", results[0])
	}
	query.IncludeAds = true
	results, err = service.SearchSlot(query)
	if err != nil || len(results) != 0 {
		t.Fatalf("included midnight after advertised start=%+v err=%v", results, err)
	}
}

func TestSearchSlotAdsSemanticsAcrossProviders(t *testing.T) {
	for _, test := range []struct {
		name string
		data Dataset
	}{
		{name: "UGC", data: testDataset()},
		{name: "Kinepolis", data: kinepolisTestDataset()},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := test.data
			data.Showtimes = data.Showtimes[:1]
			service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
			if err != nil {
				t.Fatal(err)
			}
			record := data.Showtimes[0]
			location, _ := time.LoadLocation(Timezone)
			start := record.StartTime.In(location)
			end := record.EndTime.In(location)
			query := SlotQuery{TheaterIDs: []string{record.TheaterID}, Date: record.ServiceDate, StartAfter: start.Format("15:04"), FinishBefore: end.Format("15:04"), BufferAds: 20, IncludeAds: true, Language: LanguageAll}
			checked, err := service.SearchSlot(query)
			if err != nil || len(checked) != 1 || !checked[0].EffectiveStartTime.Equal(record.StartTime) || !checked[0].EffectiveEndTime.Equal(record.EndTime) {
				t.Fatalf("checked=%+v error=%v", checked, err)
			}
			query.IncludeAds = false
			query.StartAfter = start.Add(20 * time.Minute).Format("15:04")
			unchecked, err := service.SearchSlot(query)
			if err != nil || len(unchecked) != 1 || !unchecked[0].EffectiveStartTime.Equal(record.StartTime.Add(20*time.Minute)) || !unchecked[0].EffectiveEndTime.Equal(record.EndTime) {
				t.Fatalf("unchecked=%+v error=%v", unchecked, err)
			}
		})
	}
}

func TestSearchSlotZeroAdsBuffer(t *testing.T) {
	service := testService(t)
	base := SlotQuery{TheaterIDs: []string{"ugc-25"}, Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "13:40", Language: LanguageAll}
	unchecked, err := service.SearchSlot(base)
	if err != nil || len(unchecked) != 1 {
		t.Fatalf("unchecked=%+v error=%v", unchecked, err)
	}
	base.IncludeAds = true
	checked, err := service.SearchSlot(base)
	if err != nil || len(checked) != 1 || !checked[0].EffectiveStartTime.Equal(unchecked[0].EffectiveStartTime) || !checked[0].EffectiveEndTime.Equal(unchecked[0].EffectiveEndTime) || checked[0].SlackBeforeMinutes != unchecked[0].SlackBeforeMinutes || checked[0].SlackAfterMinutes != unchecked[0].SlackAfterMinutes {
		t.Fatalf("checked=%+v unchecked=%+v error=%v", checked, unchecked, err)
	}
	if !checked[0].EffectiveStartTime.Equal(checked[0].Showtime.StartTime) || !checked[0].EffectiveEndTime.Equal(checked[0].Showtime.EndTime) {
		t.Fatalf("zero-buffer result=%+v", checked[0])
	}
}

func TestSearchSlotFormatFilteringAndValidation(t *testing.T) {
	data := testDataset()
	data.Showtimes[0].Format = Format3D
	data.Showtimes[1].Format = FormatScreenX
	data.Showtimes[2].Format = FormatLaserUltra
	service, err := NewService(newTestSource(data), ServiceOptions{CityAliases: map[string][]string{"Lille": {"Lille", "Villeneuve d'Ascq"}}})
	if err != nil {
		t.Fatal(err)
	}
	base := SlotQuery{City: "Lille", Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "20:00", Language: LanguageAll}
	for _, test := range []struct {
		name   string
		format Format
		want   []string
	}{
		{"omitted defaults to all", "", []string{"ugc-showing-100", "ugc-showing-101", "ugc-showing-104"}},
		{"explicit all", FormatAll, []string{"ugc-showing-100", "ugc-showing-101", "ugc-showing-104"}},
		{"screenx", FormatScreenX, []string{"ugc-showing-104"}},
		{"laser ultra", FormatLaserUltra, []string{"ugc-showing-101"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			query := base
			query.Format = test.format
			results, err := service.SearchSlot(query)
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != len(test.want) {
				t.Fatalf("results=%+v", results)
			}
			for index := range test.want {
				if results[index].Showtime.ID != test.want[index] {
					t.Fatalf("result[%d]=%q want=%q", index, results[index].Showtime.ID, test.want[index])
				}
			}
		})
	}
	base.Format = "screenx"
	if _, err := service.SearchSlot(base); err == nil || err.Error() != "Le paramètre format doit être ALL, 2D, 3D, IMAX, DOLBY, SCREENX, LASER_ULTRA, 4DX, ICE ou INFINITY_VISION." {
		t.Fatalf("invalid format error=%v", err)
	}
}

func TestSearchSlotInfinityVisionExactFiltering(t *testing.T) {
	data := testDataset()
	one := data.Showtimes[0]
	one.Format = FormatInfinityVision
	two := one
	two.ID, two.ProviderShowingID, two.Format = "ugc-showing-999", "999", FormatICE
	two.BookingURL = "https://www.ugc.fr/reservationSeances.html?id=999"
	data.Showtimes = []ShowtimeRecord{one, two}
	service, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format Format
		ids    []string
	}{
		{"", []string{one.ID, two.ID}}, {FormatAll, []string{one.ID, two.ID}},
		{FormatInfinityVision, []string{one.ID}}, {FormatICE, []string{two.ID}}, {Format3D, []string{}},
	} {
		got, err := service.SearchSlot(SlotQuery{TheaterIDs: []string{one.TheaterID}, Date: one.ServiceDate, StartAfter: "11:00", FinishBefore: "21:00", Language: LanguageAll, Format: tc.format})
		if err != nil || len(got) != len(tc.ids) {
			t.Fatalf("format %q: results=%+v err=%v", tc.format, got, err)
		}
		for i, id := range tc.ids {
			if got[i].Showtime.ID != id {
				t.Fatalf("format %q: got %s want %s", tc.format, got[i].Showtime.ID, id)
			}
		}
	}
	for _, format := range []Format{"infinity_vision", "Infinity Vision", "invented"} {
		if err := validateSlotFormat(format); err == nil {
			t.Fatalf("accepted %q", format)
		}
	}
}

func TestTheatersCatalogAliasOrderingAndCopies(t *testing.T) {
	service := testService(t)
	all := service.Theaters(TheaterCatalogQuery{})
	want := []string{"ugc-25", "ugc-99", "ugc-26"}
	if len(all) != len(want) {
		t.Fatalf("theaters=%d", len(all))
	}
	for i := range want {
		if all[i].ID != want[i] {
			t.Fatalf("theater[%d]=%s", i, all[i].ID)
		}
	}
	all[0].AvailableDates[0] = "changed"
	if service.Theaters(TheaterCatalogQuery{})[0].AvailableDates[0] != "2026-08-15" {
		t.Fatal("catalog leaked snapshot slices")
	}
	alias := service.Theaters(TheaterCatalogQuery{City: "lille"})
	if len(alias) != 2 || alias[0].ID != "ugc-25" || alias[1].ID != "ugc-26" {
		t.Fatalf("alias=%+v", alias)
	}
	if other := service.Theaters(TheaterCatalogQuery{Chain: "other"}); len(other) != 0 {
		t.Fatalf("non-UGC theaters=%+v", other)
	}
}

func TestCombinedProviderIdentityAndTheaterFiltering(t *testing.T) {
	data := combinedTestDataset()
	pathe := patheTestDataset()
	data.Theaters = append(data.Theaters, pathe.Theaters...)
	data.Showtimes = append(data.Showtimes, pathe.Showtimes...)
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	if all := service.Theaters(TheaterCatalogQuery{}); len(all) != 5 {
		t.Fatalf("all=%+v", all)
	}
	kinepolis := service.Theaters(TheaterCatalogQuery{Chain: "KINEPOLIS"})
	if len(kinepolis) != 1 || kinepolis[0].Provider != ProviderKinepolis {
		t.Fatalf("kinepolis=%+v", kinepolis)
	}
	ugc := service.Theaters(TheaterCatalogQuery{Chain: "ugc"})
	if len(ugc) != 3 || ugc[0].Provider != ProviderUGC {
		t.Fatalf("ugc=%+v", ugc)
	}
	patheTheaters := service.Theaters(TheaterCatalogQuery{Chain: "PATHE"})
	if len(patheTheaters) != 1 || patheTheaters[0].Provider != ProviderPathe {
		t.Fatalf("pathe=%+v", patheTheaters)
	}
	catalog, err := service.Movies(MovieCatalogQuery{PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Total != 5 || len(catalog.Items) != 5 || catalog.Items[0].Slug != "tmdb-film-42" {
		t.Fatalf("catalog=%+v", catalog)
	}
	schedule, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "tmdb-film-42", Date: "2026-08-15"})
	if err != nil || len(schedule.Theaters) != 3 {
		t.Fatalf("schedule=%+v err=%v", schedule, err)
	}
	wantShowtimes := map[string]struct {
		provider Provider
		booking  string
	}{
		"ugc-showing-100":       {ProviderUGC, "https://www.ugc.fr/reservationSeances.html?id=100"},
		"ugc-showing-104":       {ProviderUGC, "https://www.ugc.fr/reservationSeances.html?id=104"},
		"kinepolis-showing-VS1": {ProviderKinepolis, "https://kinepolis.fr/direct-vista-redirect/VS1/0/LOM/0"},
	}
	for _, theater := range schedule.Theaters {
		for _, showtime := range theater.Showtimes {
			want, exists := wantShowtimes[showtime.ID]
			if !exists || showtime.Provider != want.provider || showtime.Movie.Slug != "tmdb-film-42" || showtime.BookingURL == nil || *showtime.BookingURL != want.booking {
				t.Fatalf("showtime=%+v theater=%+v", showtime, theater)
			}
			delete(wantShowtimes, showtime.ID)
		}
	}
	if len(wantShowtimes) != 0 {
		t.Fatalf("missing showtimes=%+v", wantShowtimes)
	}
	for _, oldSlug := range []string{"ugc-film-200", "kinepolis-film-HO200"} {
		_, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: oldSlug, Date: "2026-08-15"})
		var notFound *NotFoundError
		if !errors.As(err, &notFound) {
			t.Fatalf("old slug %q error=%v", oldSlug, err)
		}
	}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", TheaterIDs: []string{"kinepolis-LOM"}, Language: LanguageAll})
	if err != nil || timeline.Theaters[0].Provider != ProviderKinepolis || timeline.Theaters[0].Showtimes[0].Provider != ProviderKinepolis || timeline.Theaters[0].Showtimes[0].Movie.Slug != "tmdb-film-42" {
		t.Fatalf("timeline=%+v err=%v", timeline, err)
	}
	slots, err := service.SearchSlot(SlotQuery{TheaterIDs: []string{"kinepolis-LOM"}, Date: "2026-08-15", StartAfter: "19:00", FinishBefore: "23:00", Language: LanguageAll})
	if err != nil || len(slots) != 1 || slots[0].Showtime.Movie.Slug != "tmdb-film-42" || slots[0].Showtime.ID != "kinepolis-showing-VS1" {
		t.Fatalf("slots=%+v err=%v", slots, err)
	}
}

func TestUnmatchedSameTitleMoviesRemainProviderSpecific(t *testing.T) {
	data := combinedTestDataset()
	for index := range data.Showtimes {
		if data.Showtimes[index].Movie.ProviderID == "200" || data.Showtimes[index].Movie.ProviderID == "HO200" {
			data.Showtimes[index].Movie.Enrichment = nil
		}
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := service.Movies(MovieCatalogQuery{Search: "Film A", PageSize: 1})
	if err != nil || catalog.Total != 2 || len(catalog.Items) != 1 {
		t.Fatalf("catalog=%+v err=%v", catalog, err)
	}
	secondPage, err := service.Movies(MovieCatalogQuery{Search: "Film A", Page: 2, PageSize: 1})
	if err != nil || secondPage.Total != 2 || len(secondPage.Items) != 1 {
		t.Fatalf("second page=%+v err=%v", secondPage, err)
	}
	slugs := map[string]bool{catalog.Items[0].Slug: true, secondPage.Items[0].Slug: true}
	if !slugs["ugc-film-200"] || !slugs["kinepolis-film-HO200"] {
		t.Fatalf("slugs=%+v", slugs)
	}
	ugc, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"})
	if err != nil || len(ugc.Theaters) != 2 {
		t.Fatalf("ugc=%+v err=%v", ugc, err)
	}
	for _, theater := range ugc.Theaters {
		for _, showtime := range theater.Showtimes {
			if showtime.Provider != ProviderUGC || showtime.Movie.Slug != "ugc-film-200" {
				t.Fatalf("UGC detail crossed provider boundary: %+v", showtime)
			}
		}
	}
	kinepolis, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "kinepolis-film-HO200", Date: "2026-08-15"})
	if err != nil || len(kinepolis.Theaters) != 1 || kinepolis.Theaters[0].Showtimes[0].Provider != ProviderKinepolis {
		t.Fatalf("kinepolis=%+v err=%v", kinepolis, err)
	}
}

func TestLocalMovieAggregatesCanonicalMetadataAndSourceShowtimes(t *testing.T) {
	data := combinedTestDataset()
	canonical := MovieRecord{
		Title:          "Film local canonique",
		RuntimeMinutes: 120,
		PosterURL:      "https://static.ugc.fr/posters/local.jpg",
		Overview:       "Résumé local",
		ReleaseDate:    "2026-02-03",
		Genres:         []string{"Comédie", "Famille"},
	}
	for index := range data.Showtimes {
		movie := &data.Showtimes[index].Movie
		if movie.ProviderID != "200" && movie.ProviderID != "HO200" {
			continue
		}
		movie.Title = canonical.Title
		movie.RuntimeMinutes = canonical.RuntimeMinutes
		movie.PosterURL = canonical.PosterURL
		movie.Overview = canonical.Overview
		movie.ReleaseDate = canonical.ReleaseDate
		movie.Genres = append([]string(nil), canonical.Genres...)
		movie.Enrichment = nil
		movie.LocalMovieID = 17
		movie.LocalMetadataProvider = ProviderUGC
		data.Showtimes[index].EndTime = data.Showtimes[index].StartTime.Add(120 * time.Minute)
	}
	if err := ValidateDataset(data, true); err != nil {
		t.Fatalf("valid local movie rejected: %v", err)
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := service.Movies(MovieCatalogQuery{Search: "canonique", PageSize: 10})
	if err != nil || catalog.Total != 1 || len(catalog.Items) != 1 {
		t.Fatalf("catalog=%+v err=%v", catalog, err)
	}
	movie := catalog.Items[0]
	if movie.Slug != "local-film-17" || movie.Title != canonical.Title || movie.RuntimeMinutes != 120 || movie.TMDBID != nil || movie.PosterURL == nil || *movie.PosterURL != canonical.PosterURL || movie.Overview == nil || *movie.Overview != canonical.Overview || movie.ReleaseDate == nil || *movie.ReleaseDate != canonical.ReleaseDate || len(movie.Genres) != 2 {
		t.Fatalf("movie=%+v", movie)
	}
	detail, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "local-film-17", Date: "2026-08-15"})
	if err != nil || len(detail.Theaters) != 3 {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}
	want := map[string]struct {
		provider Provider
		booking  string
	}{
		"ugc-showing-100":       {ProviderUGC, "https://www.ugc.fr/reservationSeances.html?id=100"},
		"ugc-showing-104":       {ProviderUGC, "https://www.ugc.fr/reservationSeances.html?id=104"},
		"kinepolis-showing-VS1": {ProviderKinepolis, "https://kinepolis.fr/direct-vista-redirect/VS1/0/LOM/0"},
	}
	for _, theater := range detail.Theaters {
		for _, showtime := range theater.Showtimes {
			expected, ok := want[showtime.ID]
			if !ok || theater.Provider != expected.provider || showtime.Provider != expected.provider || showtime.Movie.Slug != "local-film-17" || showtime.BookingURL == nil || *showtime.BookingURL != expected.booking || !showtime.EndTime.Equal(showtime.StartTime.Add(120*time.Minute)) {
				t.Fatalf("theater=%+v showtime=%+v", theater, showtime)
			}
			delete(want, showtime.ID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing showtimes=%v", want)
	}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", TheaterIDs: []string{"kinepolis-LOM"}, Language: LanguageAll})
	if err != nil || len(timeline.Theaters) != 1 || timeline.Theaters[0].Showtimes[0].Movie.Slug != "local-film-17" || timeline.Theaters[0].Showtimes[0].DurationMinutes != 120 {
		t.Fatalf("timeline=%+v err=%v", timeline, err)
	}
	slots, err := service.SearchSlot(SlotQuery{TheaterIDs: []string{"kinepolis-LOM"}, Date: "2026-08-15", StartAfter: "20:00", FinishBefore: "22:00", Language: LanguageAll})
	if err != nil || len(slots) != 1 || slots[0].Showtime.Movie.Slug != "local-film-17" || !slots[0].EffectiveEndTime.Equal(slots[0].Showtime.StartTime.Add(120*time.Minute)) {
		t.Fatalf("slots=%+v err=%v", slots, err)
	}
	for _, oldSlug := range []string{"ugc-film-200", "kinepolis-film-HO200"} {
		if _, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: oldSlug, Date: "2026-08-15"}); err == nil {
			t.Fatalf("member slug %q remained public", oldSlug)
		}
	}
}

func TestMoviesCatalogPaginationSearchAndCurrentScope(t *testing.T) {
	service := testService(t)
	wantGeneratedAt := testDataset().GeneratedAt
	catalog, err := service.Movies(MovieCatalogQuery{Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !catalog.GeneratedAt.Equal(wantGeneratedAt) || catalog.Total != 4 || len(catalog.Items) != 2 || catalog.Items[0].Title != "Film A" || catalog.Items[1].Title != "Film B" {
		t.Fatalf("catalog=%+v", catalog)
	}
	if catalog.Items[0].PosterURL == nil || *catalog.Items[0].PosterURL != "https://static.ugc.fr/posters/200.jpg" || catalog.Items[1].PosterURL != nil {
		t.Fatalf("posters=%+v", catalog.Items)
	}
	secondPage, err := service.Movies(MovieCatalogQuery{Page: 2, PageSize: 2})
	if err != nil || len(secondPage.Items) != 2 || secondPage.Items[0].Title != "Film C" || secondPage.Items[1].Title != "Film D" {
		t.Fatalf("second page=%+v err=%v", secondPage, err)
	}
	searched, err := service.Movies(MovieCatalogQuery{Search: " film a "})
	if err != nil || searched.Total != 1 || len(searched.Items) != 1 || searched.Items[0].Slug != "ugc-film-200" {
		t.Fatalf("searched=%+v err=%v", searched, err)
	}
	current := false
	empty, err := service.Movies(MovieCatalogQuery{CurrentlyScreened: &current})
	if err != nil || !empty.GeneratedAt.Equal(wantGeneratedAt) || empty.Total != 0 || len(empty.Items) != 0 || empty.Page != 1 || empty.PageSize != 24 {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
	if _, err := service.Movies(MovieCatalogQuery{Page: -1}); err == nil {
		t.Fatal("negative page accepted")
	}
	if _, err := service.Movies(MovieCatalogQuery{PageSize: 101}); err == nil {
		t.Fatal("oversized page accepted")
	}
}

func TestMoviesCatalogCityScopeIsTheCityAlone(t *testing.T) {
	// The Lille alias of this service must not add Villeneuve d'Ascq.
	service := testService(t)
	for city, theaterID := range map[string]string{"lille": "ugc-25", " Lille ": "ugc-25", "villeneuve-d-ascq": "ugc-26"} {
		want, err := service.Movies(MovieCatalogQuery{TheaterIDs: []string{theaterID}})
		if err != nil || want.Total == 0 {
			t.Fatalf("theater=%s want=%+v err=%v", theaterID, want, err)
		}
		got, err := service.Movies(MovieCatalogQuery{City: city})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("city=%q got=%+v want=%+v err=%v", city, got, want, err)
		}
	}
	_, err := service.Movies(MovieCatalogQuery{City: "lile"})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("unknown city err=%v", err)
	}
}

func TestMoviesCatalogTheaterScopeFiltersCountsAndPaginates(t *testing.T) {
	data := testDataset()
	appendShowing := func(source int, id, theaterID string) {
		record := data.Showtimes[source]
		record.ID = id
		record.ProviderShowingID = id
		record.TheaterID = theaterID
		data.Showtimes = append(data.Showtimes, record)
	}
	appendShowing(0, "a-extra-1", "ugc-25")
	appendShowing(0, "a-extra-2", "ugc-25")
	appendShowing(2, "b-selected-1", "ugc-26")
	appendShowing(2, "b-selected-2", "ugc-26")
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}

	national, err := service.Movies(MovieCatalogQuery{PageSize: 1})
	if err != nil || len(national.Items) != 1 || national.Items[0].Slug != "ugc-film-200" || national.Items[0].ShowtimeCount != 4 {
		t.Fatalf("national=%+v err=%v", national, err)
	}
	selected, err := service.Movies(MovieCatalogQuery{TheaterIDs: []string{"ugc-26"}, PageSize: 1})
	if err != nil || selected.Total != 3 || len(selected.Items) != 1 || selected.Items[0].Slug != "ugc-film-201" || selected.Items[0].ShowtimeCount != 2 {
		t.Fatalf("selected=%+v err=%v", selected, err)
	}
	secondPage, err := service.Movies(MovieCatalogQuery{TheaterIDs: []string{"ugc-26"}, Page: 2, PageSize: 1})
	if err != nil || secondPage.Total != 3 || len(secondPage.Items) != 1 || secondPage.Items[0].Slug != "ugc-film-200" || secondPage.Items[0].ShowtimeCount != 1 {
		t.Fatalf("secondPage=%+v err=%v", secondPage, err)
	}
	for message, ids := range map[string][]string{
		"Le paramètre theaters contient un identifiant de cinéma vide.":        {"ugc-26", ""},
		"Le paramètre theaters ne contient aucun identifiant de cinéma connu.": {"unknown", "gone"},
	} {
		_, err := service.Movies(MovieCatalogQuery{TheaterIDs: ids})
		var validation *ValidationError
		if !errors.As(err, &validation) || validation.Message != message {
			t.Fatalf("ids=%v err=%v", ids, err)
		}
	}
	partial, err := service.Movies(MovieCatalogQuery{TheaterIDs: []string{"gone", "ugc-26", "gone"}, PageSize: 1})
	if err != nil || !slices.Equal(partial.UnknownTheaters, []string{"gone"}) {
		t.Fatalf("partial=%+v err=%v", partial, err)
	}
	partial.UnknownTheaters = nil
	if !reflect.DeepEqual(partial, selected) {
		t.Fatalf("partial=%+v selected=%+v", partial, selected)
	}
}

func TestMoviesCatalogGenreAndDurationFiltersPrecedePagination(t *testing.T) {
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		t.Fatal(err)
	}
	data := testDataset()
	data.Window = Window{From: "2026-08-14", Through: "2026-08-14"}
	data.Theaters = data.Theaters[:1]
	data.Theaters[0].AvailableDates = []string{"2026-08-14"}
	showing := func(id, title string, runtime int, genres []string, hour int) ShowtimeRecord {
		start := time.Date(2026, 8, 14, hour, 0, 0, 0, location)
		return ShowtimeRecord{
			ID:                "ugc-showing-" + id,
			ProviderShowingID: id,
			ServiceDate:       "2026-08-14",
			TheaterID:         "ugc-25",
			Movie:             MovieRecord{ProviderID: id, Slug: "ugc-film-" + id, Title: title, RuntimeMinutes: runtime, Genres: genres},
			StartTime:         start,
			EndTime:           start.Add(time.Duration(runtime) * time.Minute),
		}
	}
	courtEncore := showing("1001", "Court", 89, []string{"Comédie"}, 19)
	courtEncore.ID = "ugc-showing-1006"
	courtEncore.ProviderShowingID = "1006"
	data.Showtimes = []ShowtimeRecord{
		showing("1000", "Zéro", 0, []string{"Documentaire"}, 12),
		showing("1001", "Court", 89, []string{"Comédie"}, 13),
		showing("1002", "Bas", 90, []string{"Drame"}, 15),
		showing("1003", "Haut", 120, []string{"Animation"}, 16),
		showing("1004", "Long", 121, []string{"Comédie", "Drame"}, 17),
		showing("1005", "Milieu", 100, []string{"Thriller"}, 18),
		courtEncore,
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: func() time.Time {
		return time.Date(2026, 8, 14, 8, 0, 0, 0, location)
	}})
	if err != nil {
		t.Fatal(err)
	}

	page, err := service.Movies(MovieCatalogQuery{Genres: []string{" drame ", "COMÉDIE", "Drame"}, Sort: MovieCatalogSortTitleAsc, Page: 2, PageSize: 1})
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].Title != "Court" || page.Items[0].ShowtimeCount != 2 {
		t.Fatalf("filtered page=%+v err=%v", page, err)
	}
	wantGenres := []string{"Animation", "Comédie", "Documentaire", "Drame", "Thriller"}
	if !reflect.DeepEqual(page.AvailableGenres, wantGenres) {
		t.Fatalf("available genres=%v want %v", page.AvailableGenres, wantGenres)
	}

	for _, test := range []struct {
		name     string
		duration MovieCatalogDuration
		want     []string
	}{
		{name: "short excludes zero and includes 89", duration: MovieCatalogDurationShort, want: []string{"Court"}},
		{name: "medium includes 90 through 120", duration: MovieCatalogDurationMedium, want: []string{"Bas", "Haut", "Milieu"}},
		{name: "long starts above 120", duration: MovieCatalogDurationLong, want: []string{"Long"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog, err := service.Movies(MovieCatalogQuery{Duration: &test.duration, Sort: MovieCatalogSortTitleAsc, PageSize: 10})
			if err != nil || catalog.Total != len(test.want) || len(catalog.Items) != len(test.want) {
				t.Fatalf("catalog=%+v err=%v", catalog, err)
			}
			for index, title := range test.want {
				if catalog.Items[index].Title != title {
					t.Fatalf("item[%d]=%q want %q", index, catalog.Items[index].Title, title)
				}
			}
		})
	}

	unknown, err := service.Movies(MovieCatalogQuery{Genres: []string{"Inconnu"}, PageSize: 10})
	if err != nil || unknown.Total != 0 || len(unknown.Items) != 0 || !reflect.DeepEqual(unknown.AvailableGenres, wantGenres) {
		t.Fatalf("unknown genre result=%+v err=%v", unknown, err)
	}
	medium := MovieCatalogDurationMedium
	combined, err := service.Movies(MovieCatalogQuery{Genres: []string{"Drame"}, Duration: &medium, PageSize: 10})
	if err != nil || combined.Total != 1 || combined.Items[0].Title != "Bas" {
		t.Fatalf("combined=%+v err=%v", combined, err)
	}
}

func TestMoviesCatalogParisDatePresetsAndInclusiveRanges(t *testing.T) {
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		t.Fatal(err)
	}
	data := testDataset()
	data.Window = Window{From: "2026-08-14", Through: "2026-08-17"}
	data.Theaters = data.Theaters[:1]
	data.Theaters[0].AvailableDates = []string{"2026-08-14", "2026-08-15", "2026-08-16", "2026-08-17"}
	showing := func(id, serviceDate string, start time.Time) ShowtimeRecord {
		return ShowtimeRecord{
			ID:                "ugc-showing-" + id,
			ProviderShowingID: id,
			ServiceDate:       serviceDate,
			TheaterID:         "ugc-25",
			Movie:             MovieRecord{ProviderID: "200", Slug: "ugc-film-200", Title: "Film daté", RuntimeMinutes: 100, Genres: []string{"Drame"}},
			StartTime:         start,
			EndTime:           start.Add(100 * time.Minute),
		}
	}
	data.Showtimes = []ShowtimeRecord{
		showing("2000", "2026-08-14", time.Date(2026, 8, 14, 20, 0, 0, 0, location)),
		showing("2001", "2026-08-15", time.Date(2026, 8, 15, 20, 0, 0, 0, location)),
		showing("2002", "2026-08-15", time.Date(2026, 8, 16, 0, 30, 0, 0, location)),
		showing("2003", "2026-08-16", time.Date(2026, 8, 16, 20, 0, 0, 0, location)),
		showing("2004", "2026-08-17", time.Date(2026, 8, 17, 20, 0, 0, 0, location)),
	}
	newService := func(now time.Time) *Service {
		t.Helper()
		service, err := NewService(newTestSource(data), ServiceOptions{Now: func() time.Time { return now }})
		if err != nil {
			t.Fatal(err)
		}
		return service
	}
	date := func(value string) *string { return &value }
	assertCount := func(name string, service *Service, query MovieCatalogQuery, want int) {
		t.Helper()
		catalog, err := service.Movies(query)
		if err != nil || catalog.Total != 1 || len(catalog.Items) != 1 || catalog.Items[0].ShowtimeCount != want {
			t.Fatalf("%s catalog=%+v err=%v", name, catalog, err)
		}
	}

	friday := newService(time.Date(2026, 8, 14, 8, 0, 0, 0, location))
	assertCount("weekday today", friday, MovieCatalogQuery{Date: date("today")}, 1)
	assertCount("weekday tomorrow", friday, MovieCatalogQuery{Date: date("tomorrow")}, 2)
	assertCount("weekday weekend", friday, MovieCatalogQuery{Date: date("weekend")}, 3)
	assertCount("inclusive custom range", friday, MovieCatalogQuery{Date: date("2026-08-15"), DateTo: date("2026-08-16")}, 3)
	assertCount("equal custom endpoints", friday, MovieCatalogQuery{Date: date("2026-08-15"), DateTo: date("2026-08-15")}, 2)

	saturday := newService(time.Date(2026, 8, 15, 8, 0, 0, 0, location))
	assertCount("Saturday weekend", saturday, MovieCatalogQuery{Date: date("weekend")}, 3)
	sunday := newService(time.Date(2026, 8, 16, 8, 0, 0, 0, location))
	assertCount("Sunday weekend", sunday, MovieCatalogQuery{Date: date("weekend")}, 1)
}

func TestMoviesCatalogAdvancedFilterValidation(t *testing.T) {
	service := testService(t)
	date := func(value string) *string { return &value }
	duration := func(value MovieCatalogDuration) *MovieCatalogDuration { return &value }
	truth := true
	for _, test := range []struct {
		name    string
		query   MovieCatalogQuery
		message string
	}{
		{name: "empty genre", query: MovieCatalogQuery{Genres: []string{"Drame", ""}}, message: "Le paramètre genres contient une valeur vide."},
		{name: "empty duration", query: MovieCatalogQuery{Duration: duration("")}, message: "Le paramètre duration doit être short, medium ou long."},
		{name: "invalid duration", query: MovieCatalogQuery{Duration: duration("tiny")}, message: "Le paramètre duration doit être short, medium ou long."},
		{name: "empty date", query: MovieCatalogQuery{Date: date("")}, message: "Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD."},
		{name: "invalid date", query: MovieCatalogQuery{Date: date("15-08-2026")}, message: "Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD."},
		{name: "invalid date to", query: MovieCatalogQuery{Date: date("2026-08-16"), DateTo: date("17-08-2026")}, message: "Le paramètre date_to doit respecter le format YYYY-MM-DD."},
		{name: "past start", query: MovieCatalogQuery{Date: date("2026-08-14")}, message: "Les dates de séance ne peuvent pas être antérieures à aujourd’hui."},
		{name: "past end", query: MovieCatalogQuery{Date: date("2026-08-15"), DateTo: date("2026-08-14")}, message: "Les dates de séance ne peuvent pas être antérieures à aujourd’hui."},
		{name: "inverted range", query: MovieCatalogQuery{Date: date("2026-08-17"), DateTo: date("2026-08-16")}, message: "Le paramètre date_to doit être supérieur ou égal au paramètre date."},
		{name: "date to without date", query: MovieCatalogQuery{DateTo: date("2026-08-16")}, message: "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{name: "date to with preset", query: MovieCatalogQuery{Date: date("today"), DateTo: date("2026-08-16")}, message: "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{name: "date to with malformed start", query: MovieCatalogQuery{Date: date("15-08-2026"), DateTo: date("2026-08-16")}, message: "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{name: "invalid date with ended inventory", query: MovieCatalogQuery{IncludeEnded: true, Date: date("invalid")}, message: "Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD."},
		{name: "date to alone with ended inventory", query: MovieCatalogQuery{IncludeEnded: true, DateTo: date("2026-08-16")}, message: "Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD."},
		{name: "unknown theater with ended inventory", query: MovieCatalogQuery{IncludeEnded: true, TheaterIDs: []string{"unknown"}}, message: "Le paramètre theaters ne contient aucun identifiant de cinéma connu."},
		{name: "existing ended conflict", query: MovieCatalogQuery{IncludeEnded: true, CurrentlyScreened: &truth}, message: "Le paramètre include_ended est incompatible avec currently_screened=true."},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Movies(test.query)
			var validation *ValidationError
			if !errors.As(err, &validation) || validation.Message != test.message {
				t.Fatalf("error=%v want %q", err, test.message)
			}
		})
	}
}

func TestMovieCatalogShowtimeCountIsOmittedOutsideMovies(t *testing.T) {
	service := testService(t)
	detail, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"})
	if err != nil {
		t.Fatal(err)
	}
	city, err := service.City("lille")
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]any{"movie detail movie": detail.Movie, "city detail movies": city.Movies} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), "showtime_count") {
			t.Fatalf("%s exposed an unscoped count: %s", name, encoded)
		}
	}
}

func TestMoviesCatalogExcludesOnlyShowtimesPastWarningWindow(t *testing.T) {
	data := testDataset()
	now := data.Showtimes[0].StartTime.Add(movieCatalogWarningWindow)
	appendShowing := func(source int, id, theaterID string) {
		record := data.Showtimes[source]
		record.ID = id
		record.ProviderShowingID = id
		record.TheaterID = theaterID
		data.Showtimes = append(data.Showtimes, record)
	}
	appendShowing(2, "b-selected-1", "ugc-26")
	appendShowing(2, "b-selected-2", "ugc-26")
	expired := data.Showtimes[0]
	expired.ID = "expired-only"
	expired.ProviderShowingID = "expired-only"
	expired.TheaterID = "ugc-26"
	expired.Movie = MovieRecord{ProviderID: "204", Slug: "ugc-film-204", Title: "Film E", RuntimeMinutes: 90}
	expired.StartTime = now.Add(-movieCatalogWarningWindow - time.Nanosecond)
	expired.EndTime = expired.StartTime.Add(90 * time.Minute)
	data.Showtimes = append(data.Showtimes, expired)

	clockCalls := 0
	service, err := NewService(newTestSource(data), ServiceOptions{Now: func() time.Time {
		clockCalls++
		return now
	}})
	if err != nil {
		t.Fatal(err)
	}
	assertCatalog := func(name string, query MovieCatalogQuery, wantSlugs []string, wantCounts []int) {
		t.Helper()
		catalog, err := service.Movies(query)
		if err != nil || catalog.Total != len(wantSlugs) || len(catalog.Items) != len(wantSlugs) {
			t.Fatalf("%s catalog=%+v err=%v", name, catalog, err)
		}
		for index := range wantSlugs {
			if catalog.Items[index].Slug != wantSlugs[index] || catalog.Items[index].ShowtimeCount != wantCounts[index] {
				t.Fatalf("%s item[%d]=%+v want slug=%q count=%d", name, index, catalog.Items[index], wantSlugs[index], wantCounts[index])
			}
		}
	}

	assertCatalog("national", MovieCatalogQuery{PageSize: 10}, []string{"ugc-film-201", "ugc-film-200", "ugc-film-202", "ugc-film-203"}, []int{3, 2, 1, 1})
	assertCatalog("selected", MovieCatalogQuery{TheaterIDs: []string{"ugc-26"}, PageSize: 10}, []string{"ugc-film-201", "ugc-film-200", "ugc-film-202"}, []int{2, 1, 1})
	assertCatalog("boundary", MovieCatalogQuery{TheaterIDs: []string{"ugc-25"}, PageSize: 10}, []string{"ugc-film-200", "ugc-film-201"}, []int{1, 1})
	if clockCalls != 3 {
		t.Fatalf("clock calls=%d want one per catalog request", clockCalls)
	}
}

func TestMoviesCatalogSortOrdersAndDefaults(t *testing.T) {
	data := testDataset()
	record := func(id, slug, title string, runtime int, releaseDate string, tmdbID int64) ShowtimeRecord {
		result := data.Showtimes[0]
		result.ID = id
		result.Movie = MovieRecord{Slug: slug, Title: title, RuntimeMinutes: runtime, ReleaseDate: releaseDate}
		if tmdbID > 0 {
			result.Movie.Enrichment = &MovieEnrichment{TMDBID: tmdbID}
		}
		return result
	}
	data.Showtimes = []ShowtimeRecord{
		record("a-1", "slug-a", "Alpha", 100, "2024-01-01", 0),
		record("b-1", "provider-b-1", "Bravo", 90, "2025-01-01", 20),
		record("b-2", "provider-b-2", "Bravo", 90, "2025-01-01", 20),
		record("b-3", "provider-b-3", "Bravo", 90, "2025-01-01", 20),
		record("c-1", "slug-c", "Charlie", 90, "", 0),
		record("c-2", "slug-c", "Charlie", 90, "", 0),
		record("d-1", "slug-d", "Alpha", 110, "2025-01-01", 0),
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		sort MovieCatalogSort
		want []string
	}{
		{name: "title ascending", sort: MovieCatalogSortTitleAsc, want: []string{"slug-a", "slug-d", "tmdb-film-20", "slug-c"}},
		{name: "title descending", sort: MovieCatalogSortTitleDesc, want: []string{"slug-c", "tmdb-film-20", "slug-a", "slug-d"}},
		{name: "release date descending", sort: MovieCatalogSortReleaseDateDesc, want: []string{"slug-d", "tmdb-film-20", "slug-a", "slug-c"}},
		{name: "runtime ascending", sort: MovieCatalogSortRuntimeAsc, want: []string{"tmdb-film-20", "slug-c", "slug-a", "slug-d"}},
		{name: "runtime descending", sort: MovieCatalogSortRuntimeDesc, want: []string{"slug-d", "slug-a", "tmdb-film-20", "slug-c"}},
		{name: "showtimes descending", sort: MovieCatalogSortShowtimesDesc, want: []string{"tmdb-film-20", "slug-c", "slug-a", "slug-d"}},
		{name: "missing defaults to showtimes", want: []string{"tmdb-film-20", "slug-c", "slug-a", "slug-d"}},
		{name: "invalid defaults to showtimes", sort: MovieCatalogSort("unknown"), want: []string{"tmdb-film-20", "slug-c", "slug-a", "slug-d"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			catalog, err := service.Movies(MovieCatalogQuery{Sort: test.sort, PageSize: 10})
			if err != nil {
				t.Fatal(err)
			}
			if catalog.Total != len(test.want) || len(catalog.Items) != len(test.want) {
				t.Fatalf("catalog=%+v", catalog)
			}
			for index, want := range test.want {
				if catalog.Items[index].Slug != want {
					t.Fatalf("items[%d].Slug=%q want %q; catalog=%+v", index, catalog.Items[index].Slug, want, catalog)
				}
			}
		})
	}

	page, err := service.Movies(MovieCatalogQuery{Sort: MovieCatalogSortTitleDesc, Page: 2, PageSize: 1})
	if err != nil || page.Total != 4 || len(page.Items) != 1 || page.Items[0].Slug != "tmdb-film-20" {
		t.Fatalf("pre-sorted page=%+v err=%v", page, err)
	}
}

func TestMovieCatalogEnrichmentPrecedenceAndNullableDefaults(t *testing.T) {
	data := testDataset()
	for index := range data.Showtimes {
		if data.Showtimes[index].Movie.ProviderID == "200" {
			data.Showtimes[index].Movie.Enrichment = &MovieEnrichment{TMDBID: 42, Overview: "Résumé", ReleaseDate: "2026-01-02", Genres: []string{"Drame"}, PosterURL: "https://image.tmdb.org/t/p/w500/a.jpg"}
		}
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := service.Movies(MovieCatalogQuery{PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	matched, unmatched := catalog.Items[0], catalog.Items[1]
	if matched.TMDBID == nil || *matched.TMDBID != 42 || matched.Overview == nil || matched.ReleaseDate == nil || len(matched.Genres) != 1 || matched.PosterURL == nil || *matched.PosterURL != "https://image.tmdb.org/t/p/w500/a.jpg" {
		t.Fatalf("matched=%+v", matched)
	}
	if unmatched.TMDBID != nil || unmatched.Overview != nil || unmatched.ReleaseDate != nil || unmatched.Genres == nil || len(unmatched.Genres) != 0 {
		t.Fatalf("unmatched=%+v", unmatched)
	}
}

func TestMovieShowtimesBackdropUsesValidatedMatchedEnrichment(t *testing.T) {
	tests := []struct {
		name     string
		backdrop string
		want     *string
	}{
		{name: "matched", backdrop: "https://image.tmdb.org/t/p/w780/a.jpg", want: stringPointer("https://image.tmdb.org/t/p/w780/a.jpg")},
		{name: "missing"},
		{name: "rejected", backdrop: "https://example.com/t/p/w780/a.jpg"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := testDataset()
			for index := range data.Showtimes {
				if data.Showtimes[index].Movie.ProviderID == "200" {
					data.Showtimes[index].Movie.Enrichment = &MovieEnrichment{TMDBID: 42, BackdropURL: test.backdrop}
				}
			}
			service, err := NewService(newTestSource(data), ServiceOptions{})
			if err != nil {
				t.Fatal(err)
			}
			schedule, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "tmdb-film-42", Date: "2026-08-15"})
			if err != nil {
				t.Fatal(err)
			}
			if test.want == nil && schedule.BackdropURL != nil {
				t.Fatalf("backdrop=%q want nil", *schedule.BackdropURL)
			}
			if test.want != nil && (schedule.BackdropURL == nil || *schedule.BackdropURL != *test.want) {
				t.Fatalf("backdrop=%v want %q", schedule.BackdropURL, *test.want)
			}
		})
	}
}

func stringPointer(value string) *string { return &value }

func movieShowtimesPagingDataset() Dataset {
	data := testDataset()
	theater, showing := data.Theaters[0], data.Showtimes[0]
	data.Theaters, data.Showtimes = nil, nil
	for i := range 24 {
		row := theater
		row.ID = fmt.Sprintf("ugc-%02d", i)
		row.Slug, row.ProviderID = row.ID, fmt.Sprint(i)
		row.City = fmt.Sprintf("City %02d", i/8)
		row.Name = fmt.Sprintf("Cinema %02d", i)
		data.Theaters = append(data.Theaters, row)
		if i == 23 { // Catalog includes a cinema where this movie does not play.
			continue
		}
		r := showing
		r.ID, r.ProviderShowingID, r.TheaterID = fmt.Sprintf("ugc-showing-%02d", i), fmt.Sprint(i), row.ID
		r.StartTime = showing.StartTime.Add(time.Duration(23-i) * time.Minute)
		r.EndTime = r.StartTime.Add(100 * time.Minute)
		if i >= 10 {
			r.Language, r.Format = LanguageVF, FormatIMAX
		}
		data.Showtimes = append(data.Showtimes, r)
	}
	// Date evidence exists only at a cinema beyond the first two pages.
	extra := data.Showtimes[22]
	extra.ID, extra.ProviderShowingID, extra.ServiceDate = "ugc-showing-1000", "1000", "2026-08-16"
	extra.StartTime, extra.EndTime = extra.StartTime.AddDate(0, 0, 1), extra.EndTime.AddDate(0, 0, 1)
	data.Showtimes = append(data.Showtimes, extra)
	return data
}

func TestMovieShowtimesFixedPagesAndPartialScope(t *testing.T) {
	data := movieShowtimesPagingDataset()
	view := NewSnapshotView(data, SnapshotRevision{ScheduleVersion: 7, EnrichmentVersion: 3})
	service, err := NewService(testSource{view: view}, ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	base := MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"}
	all := make([]string, 0, len(data.Theaters))
	for _, theater := range data.Theaters {
		all = append(all, theater.ID)
	}
	for _, explicit := range []bool{false, true} {
		query := base
		if explicit {
			query.TheaterIDs = append(append([]string{}, all...), all[0])
		}
		for _, page := range []int{0, 1, 2, 3, 4, math.MaxInt} {
			query.Page = page
			result, err := service.MovieShowtimes(query)
			requestedPage := max(page, 1)
			wantCount := 0
			if requestedPage <= 3 {
				wantCount = min(10, 23-(requestedPage-1)*10)
			}
			wantPaging := &MovieShowtimesPagination{Page: requestedPage, PageSize: 10, Total: 23, HasMore: requestedPage < 3}
			if err != nil || len(result.Theaters) != wantCount || !reflect.DeepEqual(result.Pagination, wantPaging) {
				t.Fatalf("explicit=%v page=%d result=%+v err=%v", explicit, page, result, err)
			}
			for i, theater := range result.Theaters {
				if theater.ID != all[(requestedPage-1)*10+i] {
					t.Fatalf("page=%d theater[%d]=%s", page, i, theater.ID)
				}
			}
			if result.CatalogRevision != "schedule:7;enrichment:3" || !reflect.DeepEqual(result.AvailableDates, []string{"2026-08-15", "2026-08-16"}) || !reflect.DeepEqual(result.AvailableLanguages, []Language{LanguageVOSTFR, LanguageVF}) || !reflect.DeepEqual(result.AvailableFormats, []Format{Format2D, FormatIMAX}) || !result.CurrentlyScreened || result.ReleaseStatus != "showing" {
				t.Fatalf("page=%d metadata=%+v", page, result)
			}
		}
	}
	for _, page := range []int{0, 1, 2, 3} {
		query := base
		query.TheaterIDs, query.Page = all[:12], page
		result, err := service.MovieShowtimes(query)
		wantCount := 12
		if page > 0 {
			wantCount = max(0, min(10, 12-(page-1)*10))
		}
		if err != nil || len(result.Theaters) != wantCount || (result.Pagination == nil) != (page == 0) {
			t.Fatalf("partial page=%d result=%+v err=%v", page, result, err)
		}
		if result.Pagination != nil && result.Pagination.Total != 12 {
			t.Fatalf("partial total=%+v", result.Pagination)
		}
	}
	// Selecting every showing cinema is still partial if another catalog cinema exists.
	showingOnly := base
	showingOnly.TheaterIDs = all[:23]
	result, err := service.MovieShowtimes(showingOnly)
	if err != nil || result.Pagination != nil || len(result.Theaters) != 23 {
		t.Fatalf("showing-only selection=%+v err=%v", result, err)
	}
	// A city resolving to the entire catalog is also broad.
	for i := range data.Theaters {
		data.Theaters[i].City = "Paris"
	}
	service, _ = NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	base.City = "Paris"
	result, err = service.MovieShowtimes(base)
	if err != nil || len(result.Theaters) != 10 || result.Pagination == nil || result.Pagination.Total != 23 {
		t.Fatalf("full city result=%+v err=%v", result, err)
	}
}

func TestMovieShowtimesFiltersAndOrderBeforePaging(t *testing.T) {
	data := movieShowtimesPagingDataset()
	// Earliest matching cinema can have a past start; next must not discard it.
	data.Showtimes[22].StartTime = testServiceNow().Add(-time.Hour)
	data.Showtimes[22].EndTime = data.Showtimes[22].StartTime.Add(100 * time.Minute)
	// Insert tied starts out of ID order to verify per-cinema sorting.
	extra := data.Showtimes[10]
	extra.ID = "ugc-showing-10-a"
	data.Showtimes = append([]ShowtimeRecord{extra}, data.Showtimes...)
	service, _ := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	base := MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"}
	for _, tc := range []struct {
		language Language
		format   Format
		sort     MovieShowtimesSort
		first    string
		total    int
	}{
		{LanguageVF, FormatAll, MovieShowtimesSortCatalog, "ugc-10", 13},
		{LanguageAll, FormatIMAX, MovieShowtimesSortCatalog, "ugc-10", 13},
		{LanguageVF, FormatIMAX, MovieShowtimesSortNext, "ugc-22", 13},
		{LanguageAll, FormatAll, MovieShowtimesSortNext, "ugc-22", 23},
	} {
		query := base
		query.Language, query.Format, query.Sort = tc.language, tc.format, tc.sort
		result, err := service.MovieShowtimes(query)
		if err != nil || len(result.Theaters) != 10 || result.Theaters[0].ID != tc.first || result.Pagination.Total != tc.total {
			t.Fatalf("query=%+v result=%+v err=%v", query, result, err)
		}
		if !reflect.DeepEqual(result.AvailableLanguages, []Language{LanguageVOSTFR, LanguageVF}) || !reflect.DeepEqual(result.AvailableFormats, []Format{Format2D, FormatIMAX}) {
			t.Fatalf("filtered facets=%+v", result)
		}
		for _, theater := range result.Theaters {
			if theater.ID == "ugc-10" && (len(theater.Showtimes) != 2 || theater.Showtimes[0].ID != "ugc-showing-10" || theater.Showtimes[1].ID != extra.ID) {
				t.Fatalf("showtime order=%+v", theater.Showtimes)
			}
		}
	}
	base.Format = FormatICE
	result, err := service.MovieShowtimes(base)
	if err != nil || result.Theaters == nil || len(result.Theaters) != 0 || result.Pagination == nil || result.Pagination.Total != 0 || result.Pagination.HasMore || !result.CurrentlyScreened || result.ReleaseStatus != "showing" || len(result.AvailableDates) != 2 || len(result.AvailableFormats) != 2 {
		t.Fatalf("empty filter metadata=%+v err=%v", result, err)
	}
	base.Date = "2026-08-17"
	result, err = service.MovieShowtimes(base)
	if err != nil || result.AvailableLanguages == nil || len(result.AvailableLanguages) != 0 || result.AvailableFormats == nil || len(result.AvailableFormats) != 0 || len(result.AvailableDates) != 2 {
		t.Fatalf("empty date facets=%+v err=%v", result, err)
	}
	// Ties across cinemas use catalog rank, not input order or map iteration.
	for i := range data.Showtimes {
		data.Showtimes[i].StartTime = data.Showtimes[0].StartTime
	}
	service, _ = NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	base.Date, base.Format, base.Sort = "2026-08-15", FormatAll, MovieShowtimesSortNext
	result, err = service.MovieShowtimes(base)
	if err != nil || len(result.Theaters) != 10 || result.Theaters[0].ID != "ugc-00" || result.Theaters[9].ID != "ugc-09" {
		t.Fatalf("next ties=%+v err=%v", result, err)
	}
}

func TestMovieShowtimesRawFacetsAndValidation(t *testing.T) {
	data := movieShowtimesPagingDataset()
	for i := range data.Showtimes {
		data.Showtimes[i].Language = movieShowtimesLanguages[i%len(movieShowtimesLanguages)]
		data.Showtimes[i].Format = movieShowtimesFormats[i%len(movieShowtimesFormats)]
	}
	data.Showtimes[22].Language = ""
	service, _ := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	base := MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"}
	for _, format := range movieShowtimesFormats {
		query := base
		query.Format = format
		result, err := service.MovieShowtimes(query)
		if err != nil || len(result.Theaters) == 0 || !reflect.DeepEqual(result.AvailableLanguages, movieShowtimesLanguages) || !reflect.DeepEqual(result.AvailableFormats, movieShowtimesFormats) {
			t.Fatalf("format=%s result=%+v err=%v", format, result, err)
		}
		for _, theater := range result.Theaters {
			for _, showing := range theater.Showtimes {
				if showing.Format != format {
					t.Fatalf("format=%s showing=%+v", format, showing)
				}
			}
		}
	}
	for _, language := range movieShowtimesLanguages {
		query := base
		query.Language = language
		result, err := service.MovieShowtimes(query)
		if err != nil || len(result.Theaters) == 0 {
			t.Fatalf("language=%s result=%+v err=%v", language, result, err)
		}
		for _, theater := range result.Theaters {
			for _, showing := range theater.Showtimes {
				if showing.Language != language {
					t.Fatalf("language=%s showing=%+v", language, showing)
				}
			}
		}
	}
	for _, query := range []MovieShowtimesQuery{
		{Page: -1}, {Page: math.MinInt}, {Language: "Spanish"}, {Format: "invalid"}, {Sort: "invalid"},
		{TheaterIDs: []string{""}}, {TheaterIDs: []string{"unknown"}}, {City: "Paris", TheaterIDs: []string{"ugc-00"}},
	} {
		query.Slug, query.Date = base.Slug, base.Date
		_, err := service.MovieShowtimes(query)
		var validation *ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("query=%+v err=%v", query, err)
		}
	}
}

func TestMovieShowtimesBundleBoundsAndNeutralNationwide(t *testing.T) {
	data := movieShowtimesPagingDataset()
	view := NewSnapshotView(data, SnapshotRevision{ScheduleVersion: 7, EnrichmentVersion: 3})
	clockCalls := 0
	service, _ := NewService(testSource{view: view}, ServiceOptions{Now: func() time.Time {
		clockCalls++
		return testServiceNow()
	}})
	for _, city := range []string{"", "City 01"} {
		scoped, national, err := service.MovieShowtimesBundle(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", City: city, Language: LanguageVF, Format: FormatIMAX, Sort: MovieShowtimesSortNext, Page: math.MaxInt})
		if err != nil || clockCalls != 1 || len(scoped.Theaters) > 10 || len(national.Theaters) != 10 || scoped.Pagination == nil || scoped.Pagination.Page != 1 || national.Pagination.Page != 1 || national.Pagination.Total != 23 || national.Theaters[0].ID != "ugc-00" || scoped.CatalogRevision != national.CatalogRevision || scoped.CatalogRevision != "schedule:7;enrichment:3" {
			t.Fatalf("city=%s scoped=%+v national=%+v err=%v clock=%d", city, scoped, national, err, clockCalls)
		}
		clockCalls = 0
	}
}

func TestMovieShowtimesFallbackDate(t *testing.T) {
	service := testService(t)
	query := MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"}
	reference, err := service.MovieShowtimes(query)
	if err != nil || len(reference.AvailableDates) == 0 || !slices.Contains(reference.AvailableDates, "2026-08-15") {
		t.Fatalf("reference=%+v err=%v", reference, err)
	}

	for _, date := range []string{"2026-08-15", "2026-08-14", "2027-01-01"} {
		query := MovieShowtimesQuery{Slug: "ugc-film-200", Date: date, Fallback: MovieShowtimesFallbackNext}
		got, err := service.MovieShowtimes(query)
		if err != nil || got.Date != "2026-08-15" || !reflect.DeepEqual(got, reference) {
			t.Fatalf("date=%s got=%+v err=%v", date, got, err)
		}
		scoped, nationwide, err := service.MovieShowtimesBundle(query)
		if err != nil || scoped.Date != "2026-08-15" || nationwide.Date != "2026-08-15" || len(nationwide.Theaters) != len(reference.Theaters) {
			t.Fatalf("date=%s scoped=%+v nationwide=%+v err=%v", date, scoped, nationwide, err)
		}
	}

	unchanged, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2027-01-01"})
	if err != nil || unchanged.Date != "2027-01-01" || len(unchanged.Theaters) != 0 {
		t.Fatalf("without fallback=%+v err=%v", unchanged, err)
	}
	var validation *ValidationError
	if _, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", Fallback: "previous"}); !errors.As(err, &validation) {
		t.Fatalf("unknown fallback err=%v", err)
	}
}

func TestNextScreeningDate(t *testing.T) {
	dates := []string{"2026-08-13", "2026-08-16", "2026-08-18"}
	for _, test := range []struct{ name, requested, today, want string }{
		{"screened", "2026-08-18", "2026-08-15", "2026-08-18"},
		{"not screened today", "2026-08-15", "2026-08-15", "2026-08-16"},
		{"today comes first", "2026-08-17", "2026-08-16", "2026-08-16"},
		{"past screening day", "2026-08-13", "2026-08-15", "2026-08-16"},
		{"no screening left", "2026-08-13", "2026-08-19", "2026-08-13"},
	} {
		if got := nextScreeningDate(dates, test.requested, test.today); got != test.want {
			t.Errorf("%s: got %s, want %s", test.name, got, test.want)
		}
	}
	if got := nextScreeningDate(nil, "2026-08-15", "2026-08-15"); got != "2026-08-15" {
		t.Errorf("no dates: got %s", got)
	}
}

func TestMovieShowtimesScopesKnownEmptyAndUnknown(t *testing.T) {
	service := testService(t)
	schedule, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", City: "Lille"})
	if err != nil {
		t.Fatal(err)
	}
	if schedule.Movie.PosterURL == nil || len(schedule.Theaters) != 2 || schedule.Theaters[0].ID != "ugc-25" || schedule.Theaters[1].ID != "ugc-26" {
		t.Fatalf("schedule=%+v", schedule)
	}
	if schedule.Theaters[0].Showtimes[0].StartTime.Location() != time.UTC {
		t.Fatal("showtime not converted to UTC")
	}
	exact, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", TheaterIDs: []string{"ugc-26"}})
	if err != nil || len(exact.Theaters) != 1 || exact.Theaters[0].ID != "ugc-26" {
		t.Fatalf("exact=%+v err=%v", exact, err)
	}
	empty, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-16"})
	if err != nil || len(empty.Theaters) != 0 {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
	if _, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", City: "Lille", TheaterIDs: []string{"ugc-25"}}); err == nil {
		t.Fatal("city and theaters accepted together")
	}
	if _, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", TheaterIDs: []string{"unknown"}}); err == nil {
		t.Fatal("unknown theater accepted")
	}
	_, err = service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-999", Date: "2026-08-15"})
	var notFound *NotFoundError
	if !errors.As(err, &notFound) || notFound.Message != "Film introuvable." {
		t.Fatalf("unknown error=%v", err)
	}
}

func TestMovieShowtimesAvailableDatesIntersectResolvedScopeAndRemainSortedUnique(t *testing.T) {
	data := testDataset()
	appendShowing := func(source int, id, theaterID, date string) {
		record := data.Showtimes[source]
		record.ID = id
		record.ProviderShowingID = id
		record.TheaterID = theaterID
		record.ServiceDate = date
		record.StartTime = record.StartTime.AddDate(0, 0, mustDateDayOffset(t, record.ServiceDate, "2026-08-15"))
		record.EndTime = record.StartTime.Add(time.Duration(record.Movie.RuntimeMinutes) * time.Minute)
		data.Showtimes = append(data.Showtimes, record)
	}
	appendShowing(0, "film-a-17", "ugc-26", "2026-08-17")
	appendShowing(0, "film-a-16-a", "ugc-25", "2026-08-16")
	appendShowing(0, "film-a-16-b", "ugc-25", "2026-08-16")
	appendShowing(0, "film-a-14", "ugc-99", "2026-08-14")
	service, err := NewService(newTestSource(data), ServiceOptions{DefaultCity: "Lille", CityAliases: map[string][]string{"Lille": {"Lille", "Villeneuve d'Ascq"}}})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		query MovieShowtimesQuery
		want  []string
	}{
		{name: "national", query: MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"}, want: []string{"2026-08-14", "2026-08-15", "2026-08-16", "2026-08-17"}},
		{name: "city alias scope", query: MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", City: "Lille"}, want: []string{"2026-08-15", "2026-08-16", "2026-08-17"}},
		{name: "exact theater scope", query: MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15", TheaterIDs: []string{"ugc-25"}}, want: []string{"2026-08-15", "2026-08-16"}},
		{name: "known movie empty in scope", query: MovieShowtimesQuery{Slug: "ugc-film-201", Date: "2026-08-15", TheaterIDs: []string{"ugc-26"}}, want: []string{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := service.MovieShowtimes(test.query)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result.AvailableDates, test.want) {
				t.Fatalf("available dates=%v want %v", result.AvailableDates, test.want)
			}
		})
	}
}

func mustDateDayOffset(t *testing.T, value, base string) int {
	t.Helper()
	date, err := time.Parse(dateLayout, value)
	if err != nil {
		t.Fatal(err)
	}
	baseDate, err := time.Parse(dateLayout, base)
	if err != nil {
		t.Fatal(err)
	}
	return int(date.Sub(baseDate).Hours() / 24)
}

func TestSearchSlotRequiresBoundedScopeAndValidatesExactTheaters(t *testing.T) {
	service := testService(t)
	base := SlotQuery{Date: "2026-08-15", StartAfter: "12:00", FinishBefore: "14:00", Language: LanguageAll}
	if _, err := service.SearchSlot(base); err == nil || err.Error() != "Le paramètre city, theaters ou near est requis." {
		t.Fatalf("unscoped search err=%v", err)
	}
	base.TheaterIDs = []string{"ugc-25", "ugc-26", "ugc-99"}
	if results, err := service.SearchSlot(base); err != nil || len(results) != 2 || results[0].Theater.City == results[1].Theater.City {
		t.Fatalf("multi-city results=%+v err=%v", results, err)
	}
	base.TheaterIDs = make([]string, MaxSelectedTheaters+1)
	for i := range base.TheaterIDs {
		base.TheaterIDs[i] = "ugc-25"
	}
	if _, err := service.SearchSlot(base); err == nil || err.Error() != "Le paramètre theaters accepte au plus 100 cinémas." {
		t.Fatalf("oversized search err=%v", err)
	}
	base.City = "Lille"
	base.TheaterIDs = []string{"ugc-25"}
	if _, err := service.SearchSlot(base); err == nil {
		t.Fatal("city and theaters accepted together")
	}
	base.City = ""
	base.TheaterIDs = []string{"unknown"}
	if _, err := service.SearchSlot(base); err == nil {
		t.Fatal("unknown theater accepted")
	}
}

func TestCityIndexPreservesEqualFoldAliasSemantics(t *testing.T) {
	data := testDataset()
	data.Theaters[0].City = " Lille "
	data.Theaters[1].City = "Évry"
	data.Theaters[2].City = "Lyon"
	direct, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := direct.Theaters(TheaterCatalogQuery{City: " Lille "}); len(got) != 1 || got[0].ID != "ugc-25" || got[0].CitySlug != "lille" {
		t.Fatalf("trimmed direct request must match normalized stored city: %+v", got)
	}
	service, err := NewService(newTestSource(data), ServiceOptions{CityAliases: map[string][]string{
		"ZONE": {"ÉVRY", "Lyon"},
		"zone": {"évry", "Lyon"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := service.Theaters(TheaterCatalogQuery{City: "ZoNe"})
	if len(got) != 2 || got[0].ID != "ugc-99" || got[1].ID != "ugc-26" {
		t.Fatalf("alias union=%+v", got)
	}
	positions, err := service.selectTheaters(service.source.Snapshot(), nil, "ZoNe", false)
	if err != nil || len(positions) != 2 || positions[0] != 1 || positions[1] != 2 {
		t.Fatalf("indexed source order=%v err=%v", positions, err)
	}
}

func TestTheatersUsesPublicationCatalogOrderForFilters(t *testing.T) {
	data := testDataset()
	data.Theaters[0].City, data.Theaters[0].Name = "Zebra", "Zulu"
	data.Theaters[1].Provider = ProviderKinepolis
	data.Theaters[1].City, data.Theaters[1].Name = "Alpha", "Bravo"
	data.Theaters[2].City, data.Theaters[2].Name = "Alpha", "Alpha"
	service, err := NewService(newTestSource(data), ServiceOptions{CityAliases: map[string][]string{"AREA": {"Zebra", "Alpha"}}})
	if err != nil {
		t.Fatal(err)
	}
	assertIDs := func(label string, theaters []TheaterCatalogItem, want ...string) {
		t.Helper()
		if len(theaters) != len(want) {
			t.Fatalf("%s count=%d theaters=%+v", label, len(theaters), theaters)
		}
		for index := range want {
			if theaters[index].ID != want[index] {
				t.Fatalf("%s theater[%d]=%q want=%q", label, index, theaters[index].ID, want[index])
			}
		}
	}
	assertIDs("unfiltered", service.Theaters(TheaterCatalogQuery{}), "ugc-99", "ugc-26", "ugc-25")
	assertIDs("chain", service.Theaters(TheaterCatalogQuery{Chain: ProviderUGC}), "ugc-99", "ugc-25")
	assertIDs("selective alias", service.Theaters(TheaterCatalogQuery{City: "area"}), "ugc-99", "ugc-26", "ugc-25")
	view := service.source.Snapshot()
	positions := view.catalogPositionsForCities(service.cityLookupValues("area"))
	if len(positions) != 3 || positions[0] != 2 || positions[1] != 1 || positions[2] != 0 {
		t.Fatalf("catalog positions=%v", positions)
	}
}

func TestEmptyDefaultCityPreservesDefaultAndExplicitScopeSemantics(t *testing.T) {
	data := testDataset()
	service, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Without a default city, a timeline needs an explicit, bounded theater list.
	if _, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll}); err == nil || err.Error() != "Le paramètre theaters ou near est requis." {
		t.Fatalf("unscoped timeline err=%v", err)
	}
	ids := []string{data.Theaters[0].ID, data.Theaters[1].ID, data.Theaters[2].ID}
	timeline, err := service.Timeline(TimelineQuery{Date: "2026-08-15", TheaterIDs: ids, Language: LanguageAll})
	if err != nil || len(timeline.Theaters) != len(data.Theaters) {
		t.Fatalf("explicit timeline=%+v err=%v", timeline, err)
	}
	oversized := make([]string, MaxSelectedTheaters+1)
	for i := range oversized {
		oversized[i] = ids[0]
	}
	if _, err := service.Timeline(TimelineQuery{Date: "2026-08-15", TheaterIDs: oversized, Language: LanguageAll}); err == nil || err.Error() != "Le paramètre theaters accepte au plus 100 cinémas." {
		t.Fatalf("oversized timeline err=%v", err)
	}
	all, err := service.selectTheaters(service.source.Snapshot(), nil, "", false)
	if err != nil || len(all) != len(data.Theaters) {
		t.Fatalf("explicit empty city positions=%v err=%v", all, err)
	}

	data.Theaters[0].City = ""
	service, err = NewService(newTestSource(data), ServiceOptions{CityAliases: map[string][]string{"": {"Lyon"}}})
	if err != nil {
		t.Fatal(err)
	}
	// An alias keyed by the empty city is not a default city.
	if _, err := service.Timeline(TimelineQuery{Date: "2026-08-15", Language: LanguageAll}); err == nil || err.Error() != "Le paramètre theaters ou near est requis." {
		t.Fatalf("empty default alias timeline err=%v", err)
	}
}

func TestMoviesCatalogSearchPreservesSharedSlugVariants(t *testing.T) {
	data := testDataset()
	base := data.Showtimes[0]
	record := func(id, title, slug string, tmdbID int64) ShowtimeRecord {
		value := base
		value.ID = id
		value.ProviderShowingID = strings.TrimPrefix(id, "ugc-showing-")
		value.Movie.Title = title
		value.Movie.Slug = slug
		value.Movie.ProviderID = strings.TrimPrefix(slug, "ugc-film-")
		value.BookingURL = "https://www.ugc.fr/reservationSeances.html?id=" + value.ProviderShowingID
		if tmdbID > 0 {
			value.Movie.Enrichment = &MovieEnrichment{TMDBID: tmdbID}
		} else {
			value.Movie.Enrichment = nil
		}
		return value
	}
	data.Showtimes = []ShowtimeRecord{
		record("ugc-showing-501", "Alpha", "ugc-film-10", 42),
		record("ugc-showing-502", "Bêta", "ugc-film-11", 42),
		record("ugc-showing-503", "Bêta", "ugc-film-12", 42),
		record("ugc-showing-504", "Gamma", "ugc-film-20", 0),
		record("ugc-showing-505", "Gamma", "ugc-film-20", 0),
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	all, err := service.Movies(MovieCatalogQuery{Sort: MovieCatalogSortShowtimesDesc, PageSize: 1})
	if err != nil || all.Total != 2 || len(all.Items) != 1 || all.Items[0].Slug != "tmdb-film-42" || all.Items[0].Title != "Alpha" {
		t.Fatalf("all=%+v err=%v", all, err)
	}
	if all.Items[0].ShowtimeCount != 3 {
		t.Fatal("blank query lost combined variant counts")
	}
	blank, err := service.Movies(MovieCatalogQuery{Search: " \t\n", Sort: MovieCatalogSortShowtimesDesc, PageSize: 1})
	if err != nil || !reflect.DeepEqual(blank, all) {
		t.Fatal("whitespace query changed unfiltered catalog", err)
	}
	second, err := service.Movies(MovieCatalogQuery{Sort: MovieCatalogSortShowtimesDesc, Page: 2, PageSize: 1})
	if err != nil || second.Total != 2 || len(second.Items) != 1 || second.Items[0].Title != "Gamma" {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	filtered, err := service.Movies(MovieCatalogQuery{Search: " bêta ", Sort: MovieCatalogSortShowtimesDesc, PageSize: 10})
	if err != nil || filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Slug != "tmdb-film-42" || filtered.Items[0].Title != "Bêta" || filtered.Items[0].ShowtimeCount != 2 || filtered.Items[0].OriginalTitle != nil {
		t.Fatalf("filtered=%+v err=%v", filtered, err)
	}
	for _, query := range []string{"beta", " TA - BÉ "} {
		result, err := service.Movies(MovieCatalogQuery{Search: query, Sort: MovieCatalogSortShowtimesDesc, PageSize: 10})
		if err != nil || !reflect.DeepEqual(result, filtered) {
			t.Fatalf("query=%q result=%+v err=%v", query, result, err)
		}
	}
	for _, query := range []string{"alpha beta", "alpha gamma", "%_"} {
		result, err := service.Movies(MovieCatalogQuery{Search: query})
		if err != nil || result.Total != 0 {
			t.Fatalf("borrowed words or punctuation wildcard: query=%q result=%+v err=%v", query, result, err)
		}
	}
	variants := service.source.Snapshot().movieBySlug["tmdb-film-42"].variants
	if len(variants) != 2 || variants[0].count != 1 || variants[1].count != 2 {
		t.Fatalf("variants=%+v", variants)
	}
}

func TestCanonicalMovieInventoryAliasesEndedAndSourceTiming(t *testing.T) {
	data := combinedTestDataset()
	filtered := make([]ShowtimeRecord, 0, 3)
	for _, showing := range data.Showtimes {
		if showing.Movie.ProviderID != "200" && showing.Movie.ProviderID != "HO200" {
			continue
		}
		showing.Movie.PublicMovieID = 1
		filtered = append(filtered, showing)
	}
	data.Showtimes = filtered
	updated := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	data.PublicMovies = []PublicMovieRecord{
		{ID: 1, IdentityAnchorProvider: ProviderUGC, IdentityAnchorSourceID: "200", Title: "Film canonique", RuntimeMinutes: 120, TMDBID: 42, IMDBID: "tt1234567", TrailerVFYouTubeKey: "FRoff123456", TrailerVOYouTubeKey: "ENoff123456", UpdatedAt: updated},
		{ID: 2, RedirectToID: 1, IdentityAnchorProvider: ProviderKinepolis, IdentityAnchorSourceID: "OLD", Title: "Ancien doublon", RuntimeMinutes: 100, UpdatedAt: updated},
		{ID: 9, IdentityAnchorProvider: ProviderUGC, IdentityAnchorSourceID: "999", Title: "Film terminé", RuntimeMinutes: 88, UpdatedAt: updated.Add(time.Hour)},
	}
	data.MovieSources = []PublicMovieSourceRecord{
		{Provider: ProviderUGC, SourceMovieID: "200", PublicMovieID: 1, SourceSlug: "ugc-film-200", Title: "Film A", RuntimeMinutes: 100},
		{Provider: ProviderKinepolis, SourceMovieID: "HO200", PublicMovieID: 1, SourceSlug: "kinepolis-film-HO200", Title: "Film A", RuntimeMinutes: 100},
		{Provider: ProviderUGC, SourceMovieID: "999", PublicMovieID: 9, SourceSlug: "ugc-film-999", Title: "Film terminé", RuntimeMinutes: 88},
	}
	data.MovieAliases = []MovieSlugAliasRecord{
		{Slug: "ugc-film-200", PublicMovieID: 1, Kind: "source", Provider: ProviderUGC, SourceMovieID: "200"},
		{Slug: "tmdb-film-42", PublicMovieID: 1, Kind: "tmdb"},
	}
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	view := NewSnapshotView(data, SnapshotRevision{ScheduleVersion: 7, EnrichmentVersion: 3})
	service, err := NewService(testSource{view: view}, ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	current, err := service.Movies(MovieCatalogQuery{PageSize: 10})
	if err != nil || current.Total != 1 || current.Items[0].Slug != "film-1" || current.CatalogRevision != "schedule:7;enrichment:3" {
		t.Fatalf("current=%+v err=%v", current, err)
	}
	all, err := service.Movies(MovieCatalogQuery{IncludeEnded: true, Sort: MovieCatalogSortTitleAsc, PageSize: 10})
	if err != nil || all.Total != 2 || all.Items[0].Slug != "film-1" || all.Items[1].Slug != "film-9" {
		t.Fatalf("all=%+v err=%v", all, err)
	}
	ended, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "film-9", Date: "2026-08-15"})
	if err != nil || ended.Movie.Slug != "film-9" || ended.CurrentlyScreened || len(ended.AvailableDates) != 0 || len(ended.Theaters) != 0 {
		t.Fatalf("ended=%+v err=%v", ended, err)
	}
	for _, slug := range []string{"ugc-film-200", "tmdb-film-42", "film-2"} {
		detail, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: slug, Date: "2026-08-15", TheaterIDs: []string{"ugc-99"}})
		if err != nil || detail.Movie.Slug != "film-1" || !detail.CurrentlyScreened || len(detail.AvailableDates) != 0 || len(detail.Theaters) != 0 {
			t.Fatalf("alias=%q detail=%+v err=%v", slug, detail, err)
		}
	}
	national, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "film-1", Date: "2026-08-15"})
	if err != nil || !national.CurrentlyScreened || national.Movie.IMDBID == nil || *national.Movie.IMDBID != "tt1234567" || national.Movie.TrailerVFYouTubeKey == nil || *national.Movie.TrailerVFYouTubeKey != "FRoff123456" || national.Movie.TrailerVOYouTubeKey == nil || *national.Movie.TrailerVOYouTubeKey != "ENoff123456" {
		t.Fatalf("national=%+v err=%v", national, err)
	}
	for _, theater := range national.Theaters {
		for _, showing := range theater.Showtimes {
			if showing.Movie.RuntimeMinutes != 120 || showing.EndTime.Sub(showing.StartTime) != 100*time.Minute {
				t.Fatalf("source timing changed: %+v", showing)
			}
		}
	}
	pastService, err := NewService(testSource{view: view}, ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 16, 0, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	past, err := pastService.MovieShowtimes(MovieShowtimesQuery{Slug: "film-1", Date: "2026-08-15"})
	if err != nil || past.CurrentlyScreened {
		t.Fatalf("past=%+v err=%v", past, err)
	}
	truth := true
	if _, err := service.Movies(MovieCatalogQuery{IncludeEnded: true, CurrentlyScreened: &truth}); err == nil {
		t.Fatal("incompatible all-canonical query accepted")
	}
}

func TestMovieShowtimesUsesSnapshotCitySlugMapping(t *testing.T) {
	data := testDataset()
	data.Theaters[0].City = "Évry"
	data.Theaters[1].City = "Evry"
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.CurrentlyScreened || !reflect.DeepEqual(result.AvailableDates, []string{"2026-08-15"}) || len(result.Theaters) != 2 {
		t.Fatalf("result=%+v", result)
	}
	// Accent variants name one city, written with its accents.
	want := map[string]string{"ugc-25": "ugc-showing-100", "ugc-26": "ugc-showing-104"}
	for index, theater := range result.Theaters {
		if theater.Provider != ProviderUGC || theater.Slug != theater.ID || want[theater.ID] == "" || theater.City != "Évry" || theater.CitySlug != "evry" || len(theater.Showtimes) != 1 || theater.Showtimes[0].ID != want[theater.ID] {
			t.Fatalf("theater[%d]=%+v", index, theater)
		}
	}
}

func TestCitySlugNormalizationAndCollisionAssignment(t *testing.T) {
	for _, test := range []struct {
		name string
		want string
	}{
		{name: "  Villeneuve d'Ascq  ", want: "villeneuve-d-ascq"},
		{name: "Évry-Courcouronnes", want: "evry-courcouronnes"},
		{name: "Cœur d’Æsir", want: "coeur-d-aesir"},
		{name: "東京", want: "ville"},
	} {
		if got := cityBaseSlug(test.name); got != test.want {
			t.Fatalf("cityBaseSlug(%q)=%q want %q", test.name, got, test.want)
		}
	}

	identityMap := func(labelsByFold map[string][]string) map[string]string {
		result := make(map[string]string)
		for _, identity := range buildCityIdentities(labelsByFold) {
			result[identity.foldKey] = identity.slug
		}
		return result
	}
	forward := identityMap(map[string][]string{foldKey("Évry"): {"Évry"}, foldKey("Evry"): {"Evry"}})
	reverse := identityMap(map[string][]string{foldKey("Evry"): {"Evry"}, foldKey("Évry"): {"Évry"}})
	want := map[string]string{foldKey("Évry"): "evry--b6b4bc41", foldKey("Evry"): "evry--5a2839c1"}
	if !reflect.DeepEqual(forward, want) || !reflect.DeepEqual(reverse, want) {
		t.Fatalf("forward=%v reverse=%v want=%v", forward, reverse, want)
	}
}

func TestCityInventoryAndDetailUseExactBucketsAndDeterministicOrders(t *testing.T) {
	data := testDataset()
	data.Theaters[2].City = "Lille"
	duplicate := data.Showtimes[0]
	duplicate.ID = "ugc-showing-099"
	duplicate.ProviderShowingID = "099"
	data.Showtimes = append([]ShowtimeRecord{duplicate}, data.Showtimes...)
	service, err := NewService(newTestSource(data), ServiceOptions{CityAliases: map[string][]string{"Lille": {"Lille", "Villeneuve d'Ascq"}}})
	if err != nil {
		t.Fatal(err)
	}

	inventory := service.Cities()
	if !inventory.GeneratedAt.Equal(data.GeneratedAt) || len(inventory.Items) != 2 {
		t.Fatalf("inventory=%+v", inventory)
	}
	wantCities := []string{"Lille:lille", "Villeneuve d'Ascq:villeneuve-d-ascq"}
	for index, want := range wantCities {
		got := inventory.Items[index].Name + ":" + inventory.Items[index].Slug
		wantTheaters := 1
		if index == 0 {
			wantTheaters = 2
		}
		if got != want || len(inventory.Items[index].Theaters) != wantTheaters {
			t.Fatalf("items[%d]=%+v want %q", index, inventory.Items[index], want)
		}
	}

	detail, err := service.City("lille")
	if err != nil {
		t.Fatal(err)
	}
	if !detail.GeneratedAt.Equal(data.GeneratedAt) || detail.City != (City{Name: "Lille", Slug: "lille"}) || len(detail.Theaters) != 2 || detail.Theaters[0].Name != "UGC Lille" || detail.Theaters[1].Name != "UGC Lyon" || detail.Theaters[0].CitySlug != "lille" || len(detail.Movies) != 3 || detail.Movies[0].Title != "Film A" || detail.Movies[1].Title != "Film B" || detail.Movies[2].Title != "Film D" {
		t.Fatalf("detail=%+v", detail)
	}
	if _, err := service.City("Lille"); err == nil {
		t.Fatal("noncanonical city slug accepted")
	}
	var notFound *NotFoundError
	if _, err := service.City("unknown"); !errors.As(err, &notFound) || notFound.Message != "Ville introuvable." {
		t.Fatalf("unknown city error=%v", err)
	}
}

func TestTheaterShowtimesAvailableFormatsSpanProgramme(t *testing.T) {
	data := testDataset()
	data.Window.Through = "2026-08-16"
	data.Theaters[0].AvailableDates = []string{"2026-08-15", "2026-08-16"}
	data.Showtimes[0].Format = FormatIMAX
	data.Showtimes[1].Format = FormatScreenX // Another theater must not contribute.
	for i, format := range []Format{FormatDolby, FormatICE, FormatIMAX, Format3D} {
		showing := data.Showtimes[0]
		showing.ID = fmt.Sprintf("ugc-showing-%d", 500+i)
		showing.ProviderShowingID = fmt.Sprint(500 + i)
		showing.ServiceDate = "2026-08-16"
		showing.StartTime = showing.StartTime.AddDate(0, 0, 1)
		showing.EndTime = showing.EndTime.AddDate(0, 0, 1)
		showing.Format = format
		data.Showtimes = append(data.Showtimes, showing)
	}
	data.Theaters = append(data.Theaters, TheaterRecord{ID: "ugc-empty", ProviderID: "empty", Slug: "ugc-empty", Name: "UGC Empty", City: "Lille", AvailableDates: []string{}, AcceptedPasses: []string{}})
	service, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []Format{Format2D, Format3D, FormatDolby, FormatICE, FormatIMAX}
	catalog := service.Theaters(TheaterCatalogQuery{City: "lille"})
	for _, item := range catalog {
		detail, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: item.Slug})
		if err != nil || !reflect.DeepEqual(item.AvailableFormats, detail.AvailableFormats) {
			t.Fatalf("catalog formats=%v detail formats=%v err=%v", item.AvailableFormats, detail.AvailableFormats, err)
		}
		if item.ID == "ugc-25" {
			if !reflect.DeepEqual(item.AvailableFormats, want) {
				t.Fatalf("catalog formats=%v want=%v", item.AvailableFormats, want)
			}
			item.AvailableFormats[0] = FormatScreenX
		}
		if item.ID == "ugc-empty" {
			encoded, err := json.Marshal(item)
			if err != nil || !strings.Contains(string(encoded), `"available_formats":[]`) {
				t.Fatalf("empty catalog JSON=%s err=%v", encoded, err)
			}
		}
	}
	for _, date := range []string{"", "2026-08-15", "2026-08-16", "2027-01-01"} {
		result, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-25", Date: date})
		if err != nil || !reflect.DeepEqual(result.AvailableFormats, want) {
			t.Fatalf("date=%q formats=%v want=%v err=%v", date, result.AvailableFormats, want, err)
		}
	}
	empty, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-empty"})
	if err != nil || empty.AvailableFormats == nil || len(empty.AvailableFormats) != 0 {
		t.Fatalf("empty formats=%v err=%v", empty.AvailableFormats, err)
	}
	encoded, err := json.Marshal(empty)
	if err != nil || !strings.Contains(string(encoded), `"available_formats":[]`) {
		t.Fatalf("empty JSON=%s err=%v", encoded, err)
	}
}

func TestTheaterShowtimesDateSemanticsOrderingAndExactSlug(t *testing.T) {
	data := testDataset()
	data.Theaters[0].AvailableDates = []string{"2026-08-16", "2026-08-15"}
	tie := data.Showtimes[0]
	tie.ID = "ugc-showing-050"
	tie.ProviderShowingID = "050"
	data.Showtimes = append(data.Showtimes, tie)
	data.Theaters = append(data.Theaters, TheaterRecord{ID: "ugc-empty", ProviderID: "empty", Slug: "ugc-empty", Name: "UGC Empty", City: "Lille", AvailableDates: []string{}, AcceptedPasses: []string{}})
	service, err := NewService(newTestSource(data), ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-25"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.GeneratedAt.Equal(data.GeneratedAt) || result.Timezone != Timezone || result.Date == nil || *result.Date != "2026-08-15" || result.Theater.CitySlug != "lille" || len(result.Showtimes) != 3 || result.Showtimes[0].ID != "ugc-showing-050" || result.Showtimes[1].ID != "ugc-showing-100" || result.Showtimes[0].StartOffsetMinutes != 240 {
		t.Fatalf("default result=%+v", result)
	}
	explicit, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-25", Date: "2027-01-01"})
	if err != nil || explicit.Date == nil || *explicit.Date != "2027-01-01" || len(explicit.Showtimes) != 0 {
		t.Fatalf("explicit=%+v err=%v", explicit, err)
	}
	empty, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-empty"})
	if err != nil || empty.Date != nil || len(empty.Showtimes) != 0 || empty.Showtimes == nil {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
	emptyJSON, err := json.Marshal(empty)
	if err != nil || !strings.Contains(string(emptyJSON), `"date":null,"showtimes":[]`) {
		t.Fatalf("empty JSON=%s err=%v", emptyJSON, err)
	}
	if _, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "ugc-25", Date: "15-08-2026"}); err == nil {
		t.Fatal("invalid date accepted")
	}
	var notFound *NotFoundError
	if _, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: "UGC-25"}); !errors.As(err, &notFound) || notFound.Message != "Cinéma introuvable." {
		t.Fatalf("case variant error=%v", err)
	}
}
