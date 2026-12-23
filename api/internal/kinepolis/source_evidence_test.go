package kinepolis

import (
	"slices"
	"testing"
)

func TestParseFilmReadsDirectors(t *testing.T) {
	person := func(role, first, last string) any {
		return map[string]any{"role": role, "firstName": first, "lastName": last}
	}
	film := parseFilm(map[string]any{"id": "1", "title": "Film", "filmPersons": []any{person("A", "Tony", "Leung"), person("D", "Alan", "Mak"), person("D", "", "Lau")}})
	if !slices.Equal(film.directors, []string{"Alan Mak", "Lau"}) {
		t.Fatalf("film=%+v", film)
	}
}
