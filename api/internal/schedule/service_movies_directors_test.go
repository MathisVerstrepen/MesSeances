package schedule

import (
	"reflect"
	"testing"
)

func directorCatalogService(t *testing.T) *Service {
	t.Helper()
	service := scopedSearchService(t)
	view := service.source.Snapshot()
	villeneuve := Director{ID: 137427, Name: "Denis Villeneuve"}
	coen := []Director{{ID: 1223, Name: "Joel Coen"}, {ID: 1224, Name: "Ethan Coen"}}
	for i := range view.data.PublicMovies {
		movie := &view.data.PublicMovies[i]
		switch movie.ID {
		case 2:
			movie.TMDBID, movie.Directors = 2002, []Director{villeneuve}
		case 3:
			movie.TMDBID, movie.Directors = 2003, append([]Director{}, coen...)
		case 4:
			movie.TMDBID, movie.Directors = 2004, []Director{villeneuve, coen[0]}
		case 1:
			// Without a confirmed TMDB identity, cached directors are not exposed.
			movie.Directors = []Director{villeneuve}
		case 6:
			// No showtimes: listed only when ended films are included.
			movie.Directors = []Director{villeneuve, {ID: 525, Name: "Christopher Nolan"}}
		}
	}
	return service
}

func TestMoviesCatalogDirectorFilter(t *testing.T) {
	service := directorCatalogService(t)
	all, err := service.Movies(MovieCatalogQuery{Sort: MovieCatalogSortTitleAsc, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	wantAvailable := []MovieCatalogDirector{{ID: 137427, Name: "Denis Villeneuve", MovieCount: 2}, {ID: 1224, Name: "Ethan Coen", MovieCount: 1}, {ID: 1223, Name: "Joel Coen", MovieCount: 2}}
	if !reflect.DeepEqual(all.AvailableDirectors, wantAvailable) {
		t.Fatalf("available directors=%+v", all.AvailableDirectors)
	}
	for _, item := range all.Items {
		if item.Slug == "film-1" && item.Directors != nil {
			t.Fatalf("unconfirmed movie exposes directors: %+v", item)
		}
	}

	filtered, err := service.Movies(MovieCatalogQuery{Directors: []string{"137427"}, Sort: MovieCatalogSortTitleAsc, PageSize: 100})
	if err != nil || filtered.Total != 2 || filtered.Items[0].Slug != "film-2" || filtered.Items[1].Slug != "film-4" {
		t.Fatalf("filtered=%+v err=%v", filtered, err)
	}
	if !reflect.DeepEqual(filtered.AvailableDirectors, wantAvailable) {
		t.Fatalf("director filter must not narrow available directors: %+v", filtered.AvailableDirectors)
	}
	if !reflect.DeepEqual(filtered.Items[0].Directors, []Director{{ID: 137427, Name: "Denis Villeneuve"}}) {
		t.Fatalf("directors=%+v", filtered.Items[0].Directors)
	}

	union, err := service.Movies(MovieCatalogQuery{Directors: []string{"1224", "137427", "1224"}, Sort: MovieCatalogSortTitleAsc, PageSize: 100})
	if err != nil || union.Total != 3 {
		t.Fatalf("union=%+v err=%v", union, err)
	}

	// A selected director without a matching film keeps a resolvable name.
	none, err := service.Movies(MovieCatalogQuery{Directors: []string{"525", "999"}, PageSize: 100})
	if err != nil || none.Total != 0 {
		t.Fatalf("none=%+v err=%v", none, err)
	}
	if len(none.AvailableDirectors) != 4 || none.AvailableDirectors[0] != (MovieCatalogDirector{ID: 525, Name: "Christopher Nolan"}) {
		t.Fatalf("selected director not resolved: %+v", none.AvailableDirectors)
	}
}

func TestMoviesCatalogOmittedFacetsStayEmptyWithoutChangingResults(t *testing.T) {
	service := directorCatalogService(t)
	for _, query := range []MovieCatalogQuery{
		{Sort: MovieCatalogSortTitleAsc, PageSize: 100},
		{Directors: []string{"137427"}, Sort: MovieCatalogSortTitleAsc, PageSize: 100},
		{IncludeEnded: true, Sort: MovieCatalogSortTitleAsc, PageSize: 100},
	} {
		full, err := service.Movies(query)
		if err != nil {
			t.Fatal(err)
		}
		for _, omit := range []struct{ genres, directors bool }{{true, true}, {true, false}, {false, true}} {
			query.OmitGenreFacet, query.OmitDirectorFacet = omit.genres, omit.directors
			got, err := service.Movies(query)
			if err != nil {
				t.Fatal(err)
			}
			wantGenres, wantDirectors := full.AvailableGenres, full.AvailableDirectors
			if omit.genres {
				wantGenres = []string{}
			}
			if omit.directors {
				wantDirectors = []MovieCatalogDirector{}
			}
			if !reflect.DeepEqual(got.AvailableGenres, wantGenres) || !reflect.DeepEqual(got.AvailableDirectors, wantDirectors) {
				t.Fatalf("omit=%+v genres=%v directors=%+v", omit, got.AvailableGenres, got.AvailableDirectors)
			}
			got.AvailableGenres, got.AvailableDirectors = full.AvailableGenres, full.AvailableDirectors
			if !reflect.DeepEqual(got, full) {
				t.Fatalf("omitting facets changed the catalog: omit=%+v got=%+v want=%+v", omit, got, full)
			}
		}
	}
	empty, err := service.Movies(MovieCatalogQuery{CurrentlyScreened: new(bool), OmitDirectorFacet: true})
	if err != nil || empty.AvailableDirectors == nil || len(empty.AvailableDirectors) != 0 {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
}

func TestMoviesCatalogDirectorFilterValidation(t *testing.T) {
	service := directorCatalogService(t)
	for _, values := range [][]string{{""}, {"0"}, {"-1"}, {"01"}, {"abc"}, {"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}} {
		if _, err := service.Movies(MovieCatalogQuery{Directors: values}); err == nil {
			t.Fatalf("directors %q accepted", values)
		}
	}
}

func TestMoviesCatalogDirectorFilterIncludesEndedFilmsLast(t *testing.T) {
	service := directorCatalogService(t)
	result, err := service.Movies(MovieCatalogQuery{IncludeEnded: true, Directors: []string{"137427"}, Sort: MovieCatalogSortTitleAsc, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	var slugs []string
	for _, item := range result.Items {
		slugs = append(slugs, item.Slug)
	}
	// "Film E inédit" sorts before "Film Z" by title but has no showtime.
	if !reflect.DeepEqual(slugs, []string{"film-2", "film-4", "film-6"}) || result.Items[2].ShowtimeCount != 0 {
		t.Fatalf("slugs=%v items=%+v", slugs, result.Items)
	}
	want := []MovieCatalogDirector{{ID: 137427, Name: "Denis Villeneuve", MovieCount: 2}, {ID: 1224, Name: "Ethan Coen", MovieCount: 1}, {ID: 1223, Name: "Joel Coen", MovieCount: 2}}
	if !reflect.DeepEqual(result.AvailableDirectors, want) {
		t.Fatalf("ended films counted in available directors: %+v", result.AvailableDirectors)
	}
}
