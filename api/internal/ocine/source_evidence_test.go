package ocine

import (
	"messeances/api/internal/schedule"
	"slices"
	"testing"
)

func TestBoxofficeMoviesReadDirectors(t *testing.T) {
	movies := map[string]schedule.MovieRecord{}
	err := addBoxofficeMovies([]byte(`[{"id":"1001","title":"Film","direction":["Alan Mak","Andrew Lau"]}]`), []string{"1001"}, movies)
	if err != nil || !slices.Equal(movies["1001"].SourceDirectors, []string{"Alan Mak", "Andrew Lau"}) {
		t.Fatalf("movies=%+v err=%v", movies, err)
	}
}
