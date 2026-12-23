package schedule

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSourceEvidenceNeverFailsAPayload(t *testing.T) {
	for raw, want := range map[string]struct {
		directors DirectorNames
		year      ProductionYear
	}{
		`{"d":"Joe Russo, Anthony  Russo","y":2026}`:       {DirectorNames{"Joe Russo", "Anthony Russo"}, 2026},
		`{"d":["Joe Russo, Anthony Russo"],"y":"2026"}`:    {DirectorNames{"Joe Russo", "Anthony Russo"}, 2026},
		`{"d":["Alan Mak","Andrew Lau"],"y":" 2003 "}`:     {DirectorNames{"Alan Mak", "Andrew Lau"}, 2003},
		`{"d":"Merlin Crossingham et Will Becher","y":""}`: {DirectorNames{"Merlin Crossingham", "Will Becher"}, 0},
		`{"d":"","y":0}`:                                     {},
		`{"d":null,"y":null}`:                                {},
		`{"d":"null","y":"2026-2027"}`:                       {},
		`{"d":{"name":"Joe Russo"},"y":{"production":2026}}`: {},
		`{"d":[1,2],"y":20260}`:                              {},
		`{}`:                                                 {},
	} {
		var film struct {
			D DirectorNames
			Y ProductionYear
		}
		if err := json.Unmarshal([]byte(raw), &film); err != nil || !reflect.DeepEqual(film.D, want.directors) || film.Y != want.year {
			t.Errorf("%s: directors=%q year=%d err=%v", raw, film.D, film.Y, err)
		}
	}
}

func TestSplitDirectorsIsBounded(t *testing.T) {
	lists := make([]string, 40)
	for i := range lists {
		lists[i] = "A, B"
	}
	if got := len(SplitDirectors(lists...)); got != maxSourceDirectors {
		t.Fatalf("directors=%d", got)
	}
}

func TestWithoutSourceEvidence(t *testing.T) {
	film := MovieRecord{ProviderID: "1", Title: "Film", RuntimeMinutes: 90}
	credited := film
	credited.SourceTMDBID, credited.SourceAllocineID, credited.SourceDirectors, credited.SourceYear = 7, "7", []string{"A"}, 2026
	if !reflect.DeepEqual(credited.WithoutSourceEvidence(), film) || credited.SourceYear != 2026 {
		t.Fatalf("film=%+v", credited)
	}
}
