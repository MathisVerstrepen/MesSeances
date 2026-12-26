package ratings

import (
	"testing"
	"time"
)

func released(year int) time.Time { return time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC) }

func TestFilmMatches(t *testing.T) {
	violinist := Film{Title: "La Violoniste", OriginalTitle: "The Violinist", ReleaseDate: released(2026), Runtime: 114, Directors: []string{"Ervin Han", "Raúl García"}}
	diary := Film{Title: "Quelques jours à Nagi", OriginalTitle: "ナギダイアリー", ReleaseDate: released(2026), Runtime: 110, Directors: []string{"深田晃司"}}
	undated := Film{Title: "Fenwick", Runtime: 74}
	for name, tc := range map[string]struct {
		film Film
		page identity
		want bool
	}{
		"same film":                    {violinist, identity{Titles: []string{"LA VIOLONISTE"}, Directors: []string{"Raul Garcia"}, Years: []int{2026}, Runtime: 113}, true},
		"homonym":                      {violinist, identity{Titles: []string{"The Violinist"}, Directors: []string{"Ernest Pintoff"}, Years: []int{1959}, Runtime: 8}, false},
		"re-release under a new title": {violinist, identity{Titles: []string{"Violin"}, Directors: []string{"Han Ervin"}, Years: []int{2030}, Runtime: 114}, true},
		"another film of the director": {violinist, identity{Titles: []string{"Tatsumi"}, Directors: []string{"Ervin Han"}, Years: []int{2011}, Runtime: 96}, false},
		"director in another script":   {diary, identity{Titles: []string{"Quelques jours a Nagi"}, Directors: []string{"Koji Fukada"}, Years: []int{2027}, Runtime: 108}, true},
		"late release, same runtime":   {diary, identity{Titles: []string{"Quelques jours à Nagi"}, Years: []int{2029}, Runtime: 110}, true},
		"contradicting runtime":        {diary, identity{Titles: []string{"Quelques jours à Nagi"}, Years: []int{2026}, Runtime: 60}, false},
		"title and year only":          {diary, identity{Titles: []string{"ナギダイアリー"}, Years: []int{2026}}, true},
		"undated film, near runtime":   {undated, identity{Titles: []string{"Fenwick"}, Runtime: 72}, true},
		"title only":                   {undated, identity{Titles: []string{"Fenwick"}}, false},
		"empty page":                   {undated, identity{}, false},
	} {
		if got := tc.film.matches(tc.page); got != tc.want {
			t.Errorf("%s: matches=%v", name, got)
		}
	}
}
