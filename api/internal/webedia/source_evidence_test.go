package webedia

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestMovieRecordReadsDirectors(t *testing.T) {
	var m movie
	if err := json.Unmarshal([]byte(`{"id":"204864","title":"Film","direction":["Alan Mak","Andrew Lau"]}`), &m); err != nil {
		t.Fatal(err)
	}
	record, ok := movieRecord(site{movies: map[string]movie{"204864": m}}, "204864")
	if !ok || !slices.Equal(record.SourceDirectors, []string{"Alan Mak", "Andrew Lau"}) {
		t.Fatalf("record=%+v", record)
	}
}
