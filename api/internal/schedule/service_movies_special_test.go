package schedule

import (
	"errors"
	"maps"
	"testing"
)

func TestMoviesCatalogSpecialFilter(t *testing.T) {
	service := scopedSearchService(t)
	view := service.source.Snapshot()
	for i := range view.data.Showtimes {
		record := &view.data.Showtimes[i]
		switch record.ProviderShowingID {
		case "1": // film-1, ugc-26, 15 August
			record.Labels = []SessionLabel{LabelDebate}
		case "3": // film-2, ugc-25, one of its two sessions of 15 August
			record.Labels = []SessionLabel{LabelCineClub, SelectionUGCCulte}
		case "4": // film-3, ugc-25, 16 August
			record.Labels = []SessionLabel{SelectionUGCFamily}
		case "6": // film-5, already over
			record.Labels = []SessionLabel{LabelDebate}
		}
	}
	for i := range view.data.PublicMovies {
		switch movie := &view.data.PublicMovies[i]; movie.ID {
		case 3:
			movie.ReleaseDate = "1998-01-01"
		case 4: // ugc-25, 17 August
			movie.FrenchReleaseDate = "2026-08-19"
		}
	}
	date, dateTo := "2026-08-15", "2026-08-16"
	for _, test := range []struct {
		name  string
		query MovieCatalogQuery
		want  map[string]int
	}{
		{"none", MovieCatalogQuery{}, map[string]int{"film-1": 1, "film-2": 2, "film-3": 1, "film-4": 1}},
		{"any", MovieCatalogQuery{Special: SpecialAny}, map[string]int{"film-1": 1, "film-2": 1, "film-4": 1}},
		{"label", MovieCatalogQuery{Special: "debate"}, map[string]int{"film-1": 1}},
		{"advance", MovieCatalogQuery{Special: SpecialAdvance}, map[string]int{"film-4": 1}},
		{"classics by age or programme", MovieCatalogQuery{Special: SpecialClassics}, map[string]int{"film-2": 1, "film-3": 1}},
		{"young audience", MovieCatalogQuery{Special: SpecialYoungAudience}, map[string]int{"film-3": 1}},
		{"no session", MovieCatalogQuery{Special: "surprise"}, map[string]int{}},
		{"cinemas", MovieCatalogQuery{Special: SpecialAny, TheaterIDs: []string{"ugc-25"}}, map[string]int{"film-2": 1, "film-4": 1}},
		{"dates", MovieCatalogQuery{Special: SpecialAny, Date: &date, DateTo: &dateTo}, map[string]int{"film-1": 1, "film-2": 1}},
		{"ended films stay out", MovieCatalogQuery{Special: SpecialAny, IncludeEnded: true, Search: "film"}, map[string]int{"film-1": 1, "film-2": 1, "film-4": 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.query.PageSize = 100
			catalog, err := service.Movies(test.query)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]int{}
			for _, item := range catalog.Items {
				got[item.Slug] = item.ShowtimeCount
			}
			if catalog.Total != len(test.want) || !maps.Equal(got, test.want) {
				t.Fatalf("films=%v want=%v", got, test.want)
			}
		})
	}

	// The genres offered are those of the films kept.
	catalog, err := service.Movies(MovieCatalogQuery{Special: "debate"})
	if err != nil || len(catalog.AvailableGenres) != 1 || catalog.AvailableGenres[0] != "Animation" {
		t.Fatalf("genres=%v err=%v", catalog.AvailableGenres, err)
	}
	for _, query := range []MovieCatalogQuery{{Special: "ALL"}, {Special: "ugc_culte"}, {Special: SpecialAny, ScreeningSummary: true}} {
		var validation *ValidationError
		if _, err := service.Movies(query); !errors.As(err, &validation) {
			t.Errorf("%+v: err=%v", query, err)
		}
	}
}
