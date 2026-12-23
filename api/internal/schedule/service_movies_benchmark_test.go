package schedule

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// catalogBenchmarkService has the size of the production schedule at the end of
// 2026: 1,450 cinemas, 215,000 sessions over two weeks, 4,000 films, most of
// them with few sessions, and a full cinema week of retained counts.
func catalogBenchmarkService(b *testing.B) (*Service, []string) {
	b.Helper()
	const theaters, sessions, movies, days, retained = 1450, 215_000, 4_000, 14, 60_000
	location, err := time.LoadLocation(Timezone)
	if err != nil {
		b.Fatal(err)
	}
	// A Tuesday: retained counts cover the whole cinema week.
	today := time.Date(2026, 8, 18, 0, 0, 0, 0, location)
	date := func(offset int) string { return today.AddDate(0, 0, offset).Format(dateLayout) }
	random := rand.New(rand.NewSource(1))
	popularity := rand.NewZipf(random, 1.1, 8, movies-1)
	data := testDataset()
	theaterTemplate, showingTemplate := data.Theaters[0], data.Showtimes[0]
	data.Window = Window{From: date(0), Through: date(days - 1)}
	data.Theaters, data.Showtimes = make([]TheaterRecord, theaters), make([]ShowtimeRecord, sessions)
	for i := range data.Theaters {
		theater := theaterTemplate
		theater.ProviderID = fmt.Sprint(i + 1)
		theater.ID = "ugc-" + theater.ProviderID
		theater.Slug, theater.City = theater.ID, fmt.Sprintf("City %03d", i%700)
		data.Theaters[i] = theater
	}
	genres := []string{"Action", "Comédie", "Drame", "Animation", "Documentaire", "Thriller"}
	for id := 1; id <= movies; id++ {
		source, title := fmt.Sprint(id), fmt.Sprintf("Film %04d", random.Intn(10_000))
		data.PublicMovies = append(data.PublicMovies, PublicMovieRecord{
			ID: int64(id), Title: title, OriginalTitle: title + " (VO)", RuntimeMinutes: 80 + id%70, TMDBID: int64(id), TMDBRuntimeMinutes: 80 + id%70, UpdatedAt: data.GeneratedAt,
			IdentityAnchorProvider: ProviderUGC, IdentityAnchorSourceID: source, ReleaseDate: fmt.Sprintf("%d-05-01", 1960+id%67), Overview: "Résumé du film.",
			Genres: []string{genres[id%6], genres[(id+2)%6]}, Directors: []Director{{ID: int64(id%2500 + 1), Name: fmt.Sprintf("Réalisateur %04d", id%2500+1)}},
		})
		data.MovieSources = append(data.MovieSources, PublicMovieSourceRecord{Provider: ProviderUGC, SourceMovieID: source, SourceSlug: "ugc-film-" + source, PublicMovieID: int64(id), Title: title, RuntimeMinutes: 100})
	}
	for i := range data.Showtimes {
		movie, day := int(popularity.Uint64())+1, random.Intn(days)
		if i < movies {
			movie = i + 1
		}
		showing := showingTemplate
		showing.Provider, showing.ProviderShowingID = ProviderUGC, fmt.Sprint(i+1)
		showing.ID = "ugc-showing-" + showing.ProviderShowingID
		showing.TheaterID, showing.ServiceDate = data.Theaters[i%theaters].ID, date(day)
		showing.StartTime = today.AddDate(0, 0, day).Add(time.Duration(600+5*random.Intn(144)) * time.Minute)
		showing.EndTime = showing.StartTime.Add(100 * time.Minute)
		source := data.MovieSources[movie-1]
		showing.Movie = MovieRecord{Provider: ProviderUGC, ProviderID: source.SourceMovieID, Slug: source.SourceSlug, Title: source.Title, RuntimeMinutes: 100, PublicMovieID: source.PublicMovieID}
		data.Showtimes[i] = showing
	}
	data.WeekHistoryFrom, data.WeekHistoryThrough = date(-6), date(0)
	for i := range retained {
		data.WeekHistory = append(data.WeekHistory, WeekHistoryCount{PublicMovieID: int64(popularity.Uint64()) + 1, TheaterID: data.Theaters[i%theaters].ID, ServiceDate: date(-(i % 7)), Count: 3})
	}
	source := &benchmarkSource{view: NewSnapshotView(data, SnapshotRevision{ScheduleVersion: 1})}
	service, err := NewService(source, ServiceOptions{Now: func() time.Time { return today.Add(15 * time.Hour) }})
	if err != nil {
		b.Fatal(err)
	}
	selected := make([]string, 30)
	for i := range selected {
		selected[i] = data.Theaters[i*40].ID
	}
	return service, selected
}

type benchmarkSource struct{ view *SnapshotView }

func (s *benchmarkSource) Snapshot() *SnapshotView { return s.view }

func BenchmarkServiceMovieCatalog(b *testing.B) {
	service, theaters := catalogBenchmarkService(b)
	current, from, through := true, "2026-08-18", "2026-08-24"
	for _, tc := range []struct {
		name  string
		query MovieCatalogQuery
	}{
		{"Summary", MovieCatalogQuery{CurrentlyScreened: &current, ScreeningSummary: true, Page: 3, PageSize: 100, OmitGenreFacet: true, OmitDirectorFacet: true}},
		{"Facets", MovieCatalogQuery{CurrentlyScreened: &current}},
		{"TitleAsc", MovieCatalogQuery{CurrentlyScreened: &current, Sort: MovieCatalogSortTitleAsc, OmitGenreFacet: true, OmitDirectorFacet: true}},
		{"IncludeEnded", MovieCatalogQuery{IncludeEnded: true, Search: "film 12"}},
		{"Classics", MovieCatalogQuery{Special: SpecialClassics}},
		{"TheatersWeek", MovieCatalogQuery{TheaterIDs: theaters, Date: &from, DateTo: &through, PageSize: 100, OmitGenreFacet: true, OmitDirectorFacet: true}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result, err := service.Movies(tc.query)
				if err != nil || len(result.Items) == 0 {
					b.Fatalf("items=%d err=%v", len(result.Items), err)
				}
			}
		})
	}
}

func BenchmarkSnapshotViewBuild(b *testing.B) {
	service, _ := catalogBenchmarkService(b)
	data := service.source.Snapshot().data
	b.ReportAllocs()
	for b.Loop() {
		_ = NewSnapshotView(data)
	}
}
