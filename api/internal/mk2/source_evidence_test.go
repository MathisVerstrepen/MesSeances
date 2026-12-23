package mk2

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestFilmReadsDirectors(t *testing.T) {
	for cast, want := range map[string][]string{
		`[{"personType":"Actor","displayName":"Tony Leung"},{"personType":"Director","displayName":"Alan Mak"},{"personType":"Director","displayName":"Andrew Lau"}]`: {"Alan Mak", "Andrew Lau"},
		`null`: nil, `"Alan Mak"`: nil,
	} {
		var f film
		if err := json.Unmarshal([]byte(`{"cast":`+cast+`}`), &f); err != nil || !slices.Equal(f.directors(), want) {
			t.Errorf("%s: directors=%q err=%v", cast, f.directors(), err)
		}
	}
}
