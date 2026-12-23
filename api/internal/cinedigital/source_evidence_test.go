package cinedigital

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestMovieRecordReadsDirectorsAndYear(t *testing.T) {
	var f film
	if err := json.Unmarshal([]byte(`{"id":41,"title":"FILM","director":"MAK Alan, LAU Andrew","filmyear":"2026"}`), &f); err != nil {
		t.Fatal(err)
	}
	if m, ok := movieRecord("cinema", f); !ok || !slices.Equal(m.SourceDirectors, []string{"MAK Alan", "LAU Andrew"}) || m.SourceYear != 2026 {
		t.Fatalf("movie=%+v", m)
	}
}
