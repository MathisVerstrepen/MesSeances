package cgr

import (
	"slices"
	"testing"
)

func TestParseMoviesReadsDirectors(t *testing.T) {
	movies, err := parseMovies([]byte(`[{"id":"1001","title":"Film","direction":["Alan Mak","Andrew Lau"]},{"id":"1002","title":"Autre","direction":7}]`))
	if err != nil || !slices.Equal(movies["1001"].directors, []string{"Alan Mak", "Andrew Lau"}) || movies["1002"].directors != nil {
		t.Fatalf("movies=%+v err=%v", movies, err)
	}
}
