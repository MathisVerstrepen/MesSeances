package pathe

import (
	"slices"
	"testing"
)

func TestParseShowsReadsDirectors(t *testing.T) {
	for directors, want := range map[string][]string{`["Joe Russo, Anthony Russo"]`: {"Joe Russo", "Anthony Russo"}, `null`: nil, `{}`: nil} {
		shows, err := parseShows([]byte(`{"shows":[{"slug":"film","title":"Film","duration":90,"genres":[],"isMovie":true,"directors":` + directors + `}]}`))
		if err != nil || !slices.Equal(shows["film"].directors, want) {
			t.Errorf("%s: show=%+v err=%v", directors, shows["film"], err)
		}
	}
}
