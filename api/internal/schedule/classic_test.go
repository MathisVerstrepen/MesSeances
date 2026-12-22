package schedule

import (
	"testing"
)

func TestClassicGoesByTheFirstReleaseOrTheProgramme(t *testing.T) {
	for _, test := range []struct {
		name, release, liveShow string
		labels                  []SessionLabel
		want                    bool
	}{
		{name: "older than ten years", release: "2016-08-14", want: true},
		{name: "ten years to the day", release: "2016-08-15"},
		{name: "recent", release: "2026-08-12"},
		{name: "no release date"},
		{name: "recent but filed as a classic", release: "2020-01-01", labels: []SessionLabel{SelectionUGCCulte}, want: true},
		{name: "other programme", release: "2020-01-01", labels: []SessionLabel{SelectionCultAnim}},
		{name: "old broadcast", release: "1982-01-01", liveShow: "opera"},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := nonFilmDataset()
			for index := range data.PublicMovies {
				if movie := &data.PublicMovies[index]; movie.ID == 1 {
					movie.ReleaseDate = test.release
				}
			}
			for index := range data.Showtimes {
				data.Showtimes[index].Labels = test.labels
			}
			service := advanceService(t, data)
			view := service.CatalogView()
			found := false
			for _, record := range view.data.Showtimes {
				if record.Movie.PublicMovieID != 1 || record.ServiceDate != "2026-08-15" {
					continue
				}
				found = true
				movie := materializeCatalogMovie(view, record.Movie)
				if test.liveShow != "" {
					movie.LiveShow = &LiveShow{Kind: test.liveShow}
				}
				if got := isClassic(movie, record); got != test.want {
					t.Errorf("classic=%v want=%v", got, test.want)
				}
			}
			if !found {
				t.Fatal("no session of the film")
			}
		})
	}
}
