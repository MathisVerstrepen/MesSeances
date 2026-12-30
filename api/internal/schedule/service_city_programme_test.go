package schedule

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

type cityTestSession struct {
	movie    int64
	theater  string
	date     string
	clock    string
	language Language
}

// cityProgrammeService serves a town of the given cinemas on 2026-08-15, 10:00.
func cityProgrammeService(t *testing.T, theaters int, movies []PublicMovieRecord, sessions []cityTestSession) *Service {
	t.Helper()
	location, _ := time.LoadLocation(Timezone)
	template := testDataset()
	data := Dataset{SchemaVersion: 1, Provider: ProviderUGC, Scope: ScopeAll, GeneratedAt: template.GeneratedAt, Timezone: Timezone, Window: Window{From: "2026-08-15", Through: "2026-08-31"}, PublicMovies: movies}
	dates := map[string][]string{}
	for index, session := range sessions {
		record := template.Showtimes[0]
		start, err := time.ParseInLocation("2006-01-02 15:04", session.date+" "+session.clock, location)
		if err != nil {
			t.Fatal(err)
		}
		if start.Hour() < 8 {
			start = start.AddDate(0, 0, 1)
		}
		record.ID, record.ProviderShowingID = fmt.Sprintf("ugc-showing-%d", 100+index), fmt.Sprint(100+index)
		record.ServiceDate, record.TheaterID, record.StartTime, record.EndTime = session.date, session.theater, start, start.Add(100*time.Minute)
		record.Movie = MovieRecord{ProviderID: fmt.Sprint(session.movie), Slug: fmt.Sprintf("ugc-film-%d", session.movie), Title: "Source", RuntimeMinutes: 100, PublicMovieID: session.movie}
		record.Language = LanguageVF
		if session.language != "" {
			record.Language = session.language
		}
		data.Showtimes = append(data.Showtimes, record)
		if !slices.Contains(dates[session.theater], session.date) {
			dates[session.theater] = append(dates[session.theater], session.date)
		}
	}
	for index := range theaters {
		id := fmt.Sprintf("ugc-%d", index+1)
		data.Theaters = append(data.Theaters, TheaterRecord{ID: id, ProviderID: fmt.Sprint(index + 1), Slug: id, Name: fmt.Sprintf("Cinéma %d", index+1), City: "Lille", PostalCode: "59000", AvailableDates: dates[id]})
	}
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func cityTestMovie(id int64, title, release string, directors ...Director) PublicMovieRecord {
	return PublicMovieRecord{ID: id, TMDBID: id, Title: title, ReleaseDate: release, RuntimeMinutes: 100, Directors: directors}
}

func cityProgrammeSlugs(result CityProgramme) []string {
	slugs := []string{}
	for _, item := range result.Items {
		slugs = append(slugs, item.Movie.Slug)
	}
	return slugs
}

func TestCityProgrammeSortsAndFiltersByRating(t *testing.T) {
	service := cityProgrammeService(t, 1,
		[]PublicMovieRecord{cityTestMovie(1, "Moyen", "2026-08-05"), cityTestMovie(2, "Sans note", "2026-08-05"), cityTestMovie(3, "Bon", "2026-08-05")},
		[]cityTestSession{
			{movie: 1, theater: "ugc-1", date: "2026-08-15", clock: "14:00"},
			{movie: 2, theater: "ugc-1", date: "2026-08-15", clock: "15:00"},
			{movie: 3, theater: "ugc-1", date: "2026-08-15", clock: "16:00"},
		})
	ratings := &MovieRatings{Of: testRatings(map[int64]float64{1: 6, 3: 7.5})}
	query := CityProgrammeQuery{Slug: "lille", Days: 1, Sort: CityProgrammeSortRating, Ratings: ratings}
	result, err := service.CityProgramme(query)
	if got := cityProgrammeSlugs(result); err != nil || !slices.Equal(got, []string{"film-3", "film-1", "film-2"}) {
		t.Fatalf("films=%v err=%v", got, err)
	}
	ratings.Minimum = 7.5
	result, err = service.CityProgramme(query)
	if got := cityProgrammeSlugs(result); err != nil || !slices.Equal(got, []string{"film-3"}) || result.Selections.All != 1 || result.Theaters[0].ShowtimeCount != 1 || len(result.OtherMovies) != 0 {
		t.Fatalf("films=%v result=%+v err=%v", got, result, err)
	}
	query.Ratings = nil
	if _, err := service.CityProgramme(query); err == nil {
		t.Fatal("rating sort accepted without ratings")
	}
}

func testRatings(averages map[int64]float64) func(int64) (float64, float64, bool) {
	return func(tmdbID int64) (float64, float64, bool) {
		average, rated := averages[tmdbID]
		return average, average, rated
	}
}

func TestMoviesSortAndFilterByRating(t *testing.T) {
	service := cityProgrammeService(t, 1,
		[]PublicMovieRecord{cityTestMovie(1, "Moyen", "2026-08-05"), cityTestMovie(2, "Sans note", "2026-08-05"), cityTestMovie(3, "Bon", "2026-08-05"), {ID: 4, Title: "Sans fiche"}},
		[]cityTestSession{
			{movie: 1, theater: "ugc-1", date: "2026-08-15", clock: "14:00"},
			{movie: 2, theater: "ugc-1", date: "2026-08-15", clock: "15:00"},
			{movie: 2, theater: "ugc-1", date: "2026-08-15", clock: "19:00"},
			{movie: 3, theater: "ugc-1", date: "2026-08-15", clock: "16:00"},
			{movie: 4, theater: "ugc-1", date: "2026-08-15", clock: "16:00"},
		})
	ratings := &MovieRatings{Of: testRatings(map[int64]float64{1: 6, 3: 7.5})}
	list := func(query MovieCatalogQuery) []string {
		t.Helper()
		result, err := service.Movies(query)
		if err != nil || result.Total != len(result.Items) {
			t.Fatalf("total=%d err=%v", result.Total, err)
		}
		slugs := []string{}
		for _, item := range result.Items {
			slugs = append(slugs, item.Slug)
		}
		return slugs
	}
	if got := list(MovieCatalogQuery{Sort: MovieCatalogSortRating, Ratings: ratings}); !slices.Equal(got, []string{"film-3", "film-1", "film-4", "film-2"}) {
		t.Fatalf("films=%v", got)
	}
	// The public catalog ignores a sort it does not know.
	if got := list(MovieCatalogQuery{Sort: MovieCatalogSortRating}); got[0] != "film-2" {
		t.Fatalf("films=%v", got)
	}
	ratings.Minimum = 7.5
	if got := list(MovieCatalogQuery{Ratings: ratings}); !slices.Equal(got, []string{"film-3"}) {
		t.Fatalf("films=%v", got)
	}
}

func TestCityProgrammeListsASmallTownByFilm(t *testing.T) {
	service := cityProgrammeService(t, 2,
		[]PublicMovieRecord{cityTestMovie(1, "Récent", "2026-08-05"), cityTestMovie(2, "Ancien", "1990-01-01"), cityTestMovie(3, "Bientôt", "2026-08-20"), {ID: 4, Title: "Quiz", NonFilmCategory: "activity", NonFilmKind: "game"}},
		[]cityTestSession{
			{movie: 2, theater: "ugc-2", date: "2026-08-15", clock: "14:00"},
			{movie: 1, theater: "ugc-1", date: "2026-08-15", clock: "20:00", language: LanguageVOSTFR},
			{movie: 1, theater: "ugc-2", date: "2026-08-15", clock: "00:30"},
			{movie: 1, theater: "ugc-2", date: "2026-08-15", clock: "17:00"},
			{movie: 4, theater: "ugc-1", date: "2026-08-15", clock: "18:00"},
			{movie: 3, theater: "ugc-1", date: "2026-08-20", clock: "20:00"},
		})
	result, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 1, ExcludedTypes: []string{"activity"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Compact || result.From != "2026-08-15" || result.Through != "2026-08-15" || !slices.Equal(result.AvailableDates, []string{"2026-08-15", "2026-08-20"}) {
		t.Fatalf("result=%+v", result)
	}
	if got := cityProgrammeSlugs(result); !slices.Equal(got, []string{"film-1", "film-2"}) || result.Total != 2 || result.ShowtimeCount != 4 || result.TheaterCount != 2 {
		t.Fatalf("films=%v %+v", got, result)
	}
	if result.Selections != (CityProgrammeSelections{All: 2, New: 1, Classics: 1}) || result.Theaters[0].ID != "ugc-2" || result.Theaters[0].ShowtimeCount != 3 {
		t.Fatalf("selections=%+v theaters=%+v", result.Selections, result.Theaters)
	}
	film := result.Items[0]
	if !film.Detailed || len(film.Theaters) != 2 || film.Theaters[0].ID != "ugc-2" || len(film.Theaters[0].Showtimes) != 2 || film.Theaters[0].Showtimes[1].Date != "2026-08-15" || film.LastStartTime != film.Theaters[0].Showtimes[1].StartTime {
		t.Fatalf("film=%+v", film)
	}
	if len(result.OtherMovies) != 1 || result.OtherMovies[0].Slug != "film-3" || result.OtherMovies[0].NextDate != "2026-08-20" {
		t.Fatalf("other=%+v", result.OtherMovies)
	}
	for name, test := range map[string]struct {
		query CityProgrammeQuery
		want  []string
	}{
		"every type":     {CityProgrammeQuery{}, []string{"film-1", "film-2", "film-4"}},
		"new":            {CityProgrammeQuery{Selection: CityProgrammeNew, ExcludedTypes: []string{"activity"}}, []string{"film-1"}},
		"classics":       {CityProgrammeQuery{Selection: CityProgrammeClassics}, []string{"film-2"}},
		"one cinema":     {CityProgrammeQuery{TheaterIDs: []string{"ugc-2", "ugc-elsewhere"}}, []string{"film-1", "film-2"}},
		"version":        {CityProgrammeQuery{Language: LanguageVOSTFR}, []string{"film-1"}},
		"after midnight": {CityProgrammeQuery{StartAfter: "00:00"}, []string{"film-1"}},
		"before":         {CityProgrammeQuery{StartBefore: "14:00"}, []string{}},
		"title":          {CityProgrammeQuery{Sort: CityProgrammeSortTitle, ExcludedTypes: []string{"activity"}}, []string{"film-2", "film-1"}},
		"next":           {CityProgrammeQuery{Sort: CityProgrammeSortNext, ExcludedTypes: []string{"activity"}}, []string{"film-2", "film-1"}},
		"one film":       {CityProgrammeQuery{Movie: "film-2"}, []string{"film-2"}},
		"another date":   {CityProgrammeQuery{Date: "2026-08-20"}, []string{"film-3"}},
		"the week":       {CityProgrammeQuery{Days: 7, ExcludedTypes: []string{"activity"}}, []string{"film-1", "film-2", "film-3"}},
		"limit":          {CityProgrammeQuery{Limit: 1}, []string{"film-1"}},
	} {
		test.query.Slug = "lille"
		if test.query.Days == 0 {
			test.query.Days = 1
		}
		got, err := service.CityProgramme(test.query)
		if err != nil || !slices.Equal(cityProgrammeSlugs(got), test.want) {
			t.Errorf("%s: films=%v want=%v err=%v", name, cityProgrammeSlugs(got), test.want, err)
		}
	}
	// The count of the week ignores the day and the filters.
	if result.UpcomingMovieCount != 3 || result.UpcomingClassicCount != 1 {
		t.Fatalf("upcoming=%d classics=%d", result.UpcomingMovieCount, result.UpcomingClassicCount)
	}
	filtered, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 1, TheaterIDs: []string{"ugc-1"}, ExcludedTypes: []string{"activity"}})
	if err != nil || len(filtered.OtherMovies) != 1 || filtered.Theaters[0].ShowtimeCount != 3 || filtered.UpcomingMovieCount != 3 {
		t.Fatalf("a cinema filter changed the other films or the counts: %+v err=%v", filtered, err)
	}
}

func TestCityProgrammeGivesBothReleaseDates(t *testing.T) {
	released := cityTestMovie(1, "Sorti", "2026-08-04")
	released.FrenchReleaseDate = "2026-08-05"
	service := cityProgrammeService(t, 1, []PublicMovieRecord{released, cityTestMovie(2, "Sans date française", "2026-08-01")}, []cityTestSession{
		{movie: 1, theater: "ugc-1", date: "2026-08-15", clock: "14:00"},
		{movie: 1, theater: "ugc-1", date: "2026-08-15", clock: "17:00"},
		{movie: 2, theater: "ugc-1", date: "2026-08-15", clock: "20:00"},
	})
	result, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Date: "2026-08-15"})
	if err != nil || len(result.Items) != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	first, second := result.Items[0], result.Items[1]
	if first.ReleaseDate == nil || *first.ReleaseDate != "2026-08-04" || first.FrenchReleaseDate == nil || *first.FrenchReleaseDate != "2026-08-05" || second.FrenchReleaseDate != nil {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
}

func TestCityProgrammeOpensOnTheNextScreeningDay(t *testing.T) {
	service := cityProgrammeService(t, 1, []PublicMovieRecord{cityTestMovie(1, "Film", "2026-08-05")}, []cityTestSession{{movie: 1, theater: "ugc-1", date: "2026-08-18", clock: "20:00"}})
	day, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 1})
	if err != nil || day.From != "2026-08-18" || day.Total != 1 {
		t.Fatalf("day=%+v err=%v", day, err)
	}
	week, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 7})
	if err != nil || week.From != "2026-08-15" || week.Through != "2026-08-21" || week.Total != 1 {
		t.Fatalf("week=%+v err=%v", week, err)
	}
	// A cinema closed for the week shows the one it opens again.
	later := cityProgrammeService(t, 1, []PublicMovieRecord{cityTestMovie(1, "Film", "2026-08-05")}, []cityTestSession{{movie: 1, theater: "ugc-1", date: "2026-08-22", clock: "20:00"}})
	week, err = later.CityProgramme(CityProgrammeQuery{Slug: "lille"})
	if err != nil || week.From != "2026-08-22" || week.Through != "2026-08-28" || week.Total != 1 {
		t.Fatalf("later week=%+v err=%v", week, err)
	}
}

func TestCityProgrammeCountsTheBusyFilmsOfAWeek(t *testing.T) {
	var sessions []cityTestSession
	for day := range 6 {
		for hour := range 4 {
			sessions = append(sessions, cityTestSession{movie: 1, theater: "ugc-1", date: fmt.Sprintf("2026-08-%d", 15+day), clock: fmt.Sprintf("%d:00", 12+hour)})
		}
	}
	sessions = append(sessions, cityTestSession{movie: 2, theater: "ugc-1", date: "2026-08-16", clock: "14:00"})
	service := cityProgrammeService(t, 1, []PublicMovieRecord{cityTestMovie(1, "Partout", "2026-08-05"), cityTestMovie(2, "Rare", "2026-08-05")}, sessions)
	week, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille"})
	if err != nil || week.Compact || len(week.Items) != 2 || week.Items[0].Detailed || week.Items[0].ShowtimeCount != 24 || !week.Items[1].Detailed {
		t.Fatalf("week=%+v err=%v", week, err)
	}
	day, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 1})
	if err != nil || len(day.Items) != 1 || !day.Items[0].Detailed {
		t.Fatalf("day=%+v err=%v", day, err)
	}
}

func TestCityProgrammeCountsTheBusyFilmsOfADenseCity(t *testing.T) {
	movies := []PublicMovieRecord{cityTestMovie(1, "Partout", "2026-08-05"), cityTestMovie(2, "Rare", "2026-08-05"), cityTestMovie(3, "Un seul cinéma", "2026-08-05")}
	var sessions []cityTestSession
	for theater := range 5 {
		sessions = append(sessions, cityTestSession{movie: 1, theater: fmt.Sprintf("ugc-%d", theater+1), date: "2026-08-15", clock: "20:00"})
	}
	sessions = append(sessions, cityTestSession{movie: 2, theater: "ugc-1", date: "2026-08-15", clock: "14:00"})
	for hour := range 4 {
		sessions = append(sessions, cityTestSession{movie: 3, theater: "ugc-2", date: "2026-08-15", clock: fmt.Sprintf("%d:00", 12+hour)})
	}
	service := cityProgrammeService(t, 5, movies, sessions)
	result, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 1})
	if err != nil || !result.Compact || len(result.OtherMovies) != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for name, test := range map[string]struct {
		query   CityProgrammeQuery
		through string
	}{
		"no period":  {CityProgrammeQuery{}, "2026-08-21"},
		"one cinema": {CityProgrammeQuery{TheaterIDs: []string{"ugc-1"}}, "2026-08-21"},
		"a date":     {CityProgrammeQuery{Date: "2026-08-15"}, "2026-08-15"},
		"one day":    {CityProgrammeQuery{Days: 1}, "2026-08-15"},
		"one film":   {CityProgrammeQuery{Movie: "film-1"}, "2026-08-15"},
	} {
		test.query.Slug = "lille"
		got, err := service.CityProgramme(test.query)
		if err != nil || got.From != "2026-08-15" || got.Through != test.through {
			t.Errorf("%s: from=%s through=%s err=%v", name, got.From, got.Through, err)
		}
	}
	detailed := map[string]bool{}
	for _, item := range result.Items {
		detailed[item.Movie.Slug] = item.Detailed
		listed := 0
		for _, theater := range item.Theaters {
			listed += len(theater.Showtimes)
		}
		if item.Detailed && listed != item.ShowtimeCount || !item.Detailed && listed != 0 {
			t.Errorf("%s: %d sessions listed out of %d", item.Movie.Slug, listed, item.ShowtimeCount)
		}
	}
	if detailed["film-1"] || !detailed["film-2"] || !detailed["film-3"] {
		t.Fatalf("detailed=%v", detailed)
	}
	one, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Movie: "film-1"})
	if err != nil || len(one.Items) != 1 || !one.Items[0].Detailed || len(one.Items[0].Theaters) != 5 {
		t.Fatalf("one=%+v err=%v", one, err)
	}
}

func TestCityProgrammeGroupsClassicsByCycle(t *testing.T) {
	ozu, other := Director{ID: 10, Name: "Yasujirō Ozu"}, Director{ID: 11, Name: "Autre"}
	cartoon := cityTestMovie(6, "Dessins animés", "1970-01-01")
	cartoon.RuntimeMinutes, cartoon.Genres = 45, []string{"Animation"}
	movies := []PublicMovieRecord{cityTestMovie(1, "A", "1950-01-01", ozu), cityTestMovie(2, "B", "1951-01-01", ozu), cityTestMovie(3, "C", "1952-01-01", ozu), cityTestMovie(4, "D", "1953-01-01", ozu, other), cityTestMovie(5, "E", "1954-01-01"), cartoon}
	service := cityProgrammeService(t, 1, movies, []cityTestSession{
		{movie: 3, theater: "ugc-1", date: "2026-08-15", clock: "12:00"},
		{movie: 1, theater: "ugc-1", date: "2026-08-17", clock: "12:00"},
		{movie: 2, theater: "ugc-1", date: "2026-08-16", clock: "12:00"},
		// Already started at 10:00: it comes after the sessions to come.
		{movie: 4, theater: "ugc-1", date: "2026-08-15", clock: "09:00"},
		{movie: 5, theater: "ugc-1", date: "2026-08-18", clock: "12:00"},
		{movie: 6, theater: "ugc-1", date: "2026-08-15", clock: "10:30"},
	})
	result, err := service.CityProgramme(CityProgrammeQuery{Slug: "lille", Days: 7, Selection: CityProgrammeClassics, Sort: CityProgrammeSortCycles})
	if err != nil || !slices.Equal(cityProgrammeSlugs(result), []string{"film-3", "film-2", "film-1", "film-5", "film-4"}) {
		t.Fatalf("films=%v err=%v", cityProgrammeSlugs(result), err)
	}
	if result.UpcomingMovieCount != 6 || result.UpcomingClassicCount != 5 || len(result.Cycles) != 1 || result.Cycles[0].Director != ozu || result.Cycles[0].MovieCount != 3 || !slices.Equal(result.Cycles[0].TheaterIDs, []string{"ugc-1"}) {
		t.Fatalf("cycles=%+v count=%d", result.Cycles, result.UpcomingClassicCount)
	}
	if result.Items[0].CycleDirectorID == nil || *result.Items[0].CycleDirectorID != 10 || result.Items[4].CycleDirectorID != nil {
		t.Fatalf("items=%+v", result.Items)
	}
}

func TestCityProgrammeRejectsInvalidQueries(t *testing.T) {
	service := cityProgrammeService(t, 1, []PublicMovieRecord{cityTestMovie(1, "Film", "2026-08-05")}, []cityTestSession{{movie: 1, theater: "ugc-1", date: "2026-08-15", clock: "20:00"}})
	for _, query := range []CityProgrammeQuery{{Date: "15/08/2026"}, {Days: 8}, {Days: -1}, {Limit: 401}, {Selection: "old"}, {Sort: "random"}, {Language: "ES"}, {StartAfter: "25:00"}, {StartBefore: "05:00"}, {ExcludedTypes: []string{"film"}}, {TheaterIDs: make([]string, MaxSelectedTheaters+1)}} {
		query.Slug = "lille"
		var validation *ValidationError
		if _, err := service.CityProgramme(query); !errors.As(err, &validation) {
			t.Errorf("%+v: err=%v", query, err)
		}
	}
	var missing *NotFoundError
	if _, err := service.CityProgramme(CityProgrammeQuery{Slug: "nulle-part"}); !errors.As(err, &missing) {
		t.Errorf("err=%v", err)
	}
}
