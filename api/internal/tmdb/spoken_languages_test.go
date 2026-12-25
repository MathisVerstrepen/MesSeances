package tmdb

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSelectSpokenLanguages(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want []string
	}{
		{`[{"iso_639_1":"fr","name":"Français"}]`, []string{"fr"}},
		{`[{"iso_639_1":"fr"},{"iso_639_1":"en"},{"iso_639_1":"fr"}]`, []string{"fr", "en"}},
		{``, nil},
		{`null`, nil},
		{`[]`, nil},
		{`{"iso_639_1":"fr"}`, nil},
		// A dropped entry would make the film look spoken only in French.
		{`[{"iso_639_1":"fr"},{"iso_639_1":""}]`, nil},
		{`[{"iso_639_1":"fr"},{"iso_639_1":"FRA"}]`, nil},
		{"[" + strings.Repeat(`{"iso_639_1":"en"},`, maxSpokenLanguages) + `{"iso_639_1":"fr"}]`, nil},
	} {
		if got := selectSpokenLanguages(json.RawMessage(tc.raw)); got == nil || !slices.Equal(got, tc.want) {
			t.Errorf("raw=%.60s got=%v want=%v", tc.raw, got, tc.want)
		}
	}
}
