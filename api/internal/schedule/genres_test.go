package schedule

import (
	"slices"
	"testing"
)

func TestMoviesGroupGenreSpellings(t *testing.T) {
	data := statisticsDataset()
	stored := [][]string{
		{"Familial", "null", "Opera"},
		{"Famille/Enfants", "Film d'aventures", "Aventure"},
		{"Comédie dramatique", "Divers"},
		{"Comédie", "Opéra"},
	}
	for i, genres := range stored {
		data.PublicMovies[i].Genres = slices.Clone(genres)
	}
	service := statisticsService(t, data, testServiceNow())
	search := func(genres ...string) MovieCatalog {
		t.Helper()
		catalog, err := service.Movies(MovieCatalogQuery{Genres: genres, IncludeEnded: true, PageSize: 100})
		if err != nil {
			t.Fatal(err)
		}
		return catalog
	}
	slugs := func(catalog MovieCatalog) []string {
		result := make([]string, 0, len(catalog.Items))
		for _, item := range catalog.Items {
			result = append(result, item.Slug)
		}
		slices.Sort(result)
		return result
	}
	slug := func(position int) string { return publicMovieIDSlug(data.PublicMovies[position].ID) }

	all := search()
	for _, want := range []string{"Aventure", "Comédie", "Drame", "Famille", "Opéra"} {
		if !slices.Contains(all.AvailableGenres, want) {
			t.Errorf("available genres %v miss %q", all.AvailableGenres, want)
		}
	}
	for _, variant := range []string{"Familial", "Famille/Enfants", "Film d'aventures", "Opera", "Comédie dramatique", "Divers", "null"} {
		if slices.Contains(all.AvailableGenres, variant) {
			t.Errorf("available genres %v list %q", all.AvailableGenres, variant)
		}
	}
	for _, tc := range []struct {
		genres []string
		want   []string
	}{
		{[]string{"Famille"}, []string{slug(0), slug(1)}},
		{[]string{" familial "}, []string{slug(0), slug(1)}},
		{[]string{"Opera"}, []string{slug(0), slug(3)}},
		{[]string{"Comédie"}, []string{slug(2), slug(3)}},
		// An older link to a compound genre needs all its parents.
		{[]string{"Comédie dramatique"}, []string{slug(2)}},
		{[]string{"Drame", "Aventure"}, []string{slug(1), slug(2)}},
		{[]string{"Divers"}, []string{}},
	} {
		slices.Sort(tc.want)
		if got := slugs(search(tc.genres...)); !slices.Equal(got, tc.want) {
			t.Errorf("genres %v: got %v, want %v", tc.genres, got, tc.want)
		}
	}
	for i, genres := range stored {
		if !slices.Equal(service.source.Snapshot().data.PublicMovies[i].Genres, genres) {
			t.Errorf("stored genres of movie %d changed", i)
		}
	}
}

func TestPublicMovieGenres(t *testing.T) {
	raw := []string{"Animation à partir de 3 ans", "Familial", "Science-Fiction", "Expérimental", " ", "Animation"}
	if got, want := materializePublicMovie(PublicMovieRecord{ID: 1, Title: "Film", Genres: raw}).Genres, []string{"Animation", "Famille", "Science-fiction", "Expérimental"}; !slices.Equal(got, want) {
		t.Errorf("film genres %v, want %v", got, want)
	}
	if got := materializePublicMovie(PublicMovieRecord{ID: 1, Title: "Film"}).Genres; got == nil || len(got) != 0 {
		t.Errorf("missing genres %#v, want an empty list", got)
	}
	talk := PublicMovieRecord{ID: 2, Title: "Débat", Genres: []string{"Philosophie", "Société"}, NonFilmCategory: "talk", NonFilmKind: "lecture"}
	if got := materializePublicMovie(talk).Genres; !slices.Equal(got, talk.Genres) {
		t.Errorf("talk genres %v, want its themes", got)
	}
}
