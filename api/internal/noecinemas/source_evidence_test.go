package noecinemas

import (
	"slices"
	"testing"
)

func TestParseMoviesReadsDirectors(t *testing.T) {
	for direction, want := range map[string][]string{`["Alan Mak","Andrew Lau"]`: {"Alan Mak", "Andrew Lau"}, `null`: nil, `{"name":"A"}`: nil} {
		movies, err := parseMovies([]byte(`[{"id":"1001","title":"Film","direction":` + direction + `}]`))
		if err != nil || !slices.Equal(movies["1001"].SourceDirectors, want) {
			t.Errorf("%s: movie=%+v err=%v", direction, movies["1001"], err)
		}
	}
}
