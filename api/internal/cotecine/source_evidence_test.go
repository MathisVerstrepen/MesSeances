package cotecine

import (
	"golang.org/x/net/html"
	"slices"
	"strings"
	"testing"
)

func TestDirectorsOfFilmBlock(t *testing.T) {
	for credit, want := range map[string][]string{
		`<p class="hr_p hr_real">Réalisé par <strong>Alan Mak, Andrew Lau</strong></p>`: {"Alan Mak", "Andrew Lau"},
		`<p class="hr_p hr_real">Réalisé par</p>`:                                       nil,
		``: nil,
	} {
		doc, err := html.Parse(strings.NewReader(`<div class="hr_film">` + credit + `<p class="hr_cast">Avec Tony Leung</p></div>`))
		if err != nil {
			t.Fatal(err)
		}
		if got := directors(doc); !slices.Equal(got, want) {
			t.Errorf("%s: directors=%q", credit, got)
		}
	}
}
