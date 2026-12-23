package cineville

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestParseMovieReadsDirectorsAndYear(t *testing.T) {
	var f film
	if err := json.Unmarshal([]byte(`{"visa":"164170","titre_cotecine":"Film","movie_data":{"visa":"164170","titre":"Film","duree":"1H31","realisateurs":"Alan Mak, Andrew Lau","anneeproduction":"2026"}}`), &f); err != nil {
		t.Fatal(err)
	}
	m, err := parseMovie(f)
	if err != nil || !slices.Equal(m.SourceDirectors, []string{"Alan Mak", "Andrew Lau"}) || m.SourceYear != 2026 {
		t.Fatalf("movie=%+v err=%v", m, err)
	}
	// Another cinema may publish the film without them.
	bare := m
	bare.SourceDirectors, bare.SourceYear = nil, 0
	if merged := mergeMovie(bare, m); len(merged.SourceDirectors) != 2 || merged.SourceYear != 2026 {
		t.Fatalf("merged=%+v", merged)
	}
}
