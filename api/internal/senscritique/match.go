// Package senscritique finds the SensCritique page of the films known to TMDB.
//
// SensCritique pages carry no TMDB or IMDb identifier. Wikidata maps some films
// to their SensCritique ID; the public sitemap, which only gives a title slug
// and an ID, covers most others when a single page has the film's title.
package senscritique

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Film is a TMDB film with its French title.
type Film struct {
	TMDBID int64
	Title  string
}

var latinLetters = strings.NewReplacer("œ", "oe", "æ", "ae", "ø", "o", "ß", "ss", "ł", "l", "đ", "d")

// titleKey keeps the ASCII letters and digits only, because SensCritique slugs
// render an apostrophe either as a separator or as nothing. A title with
// letters from another script has no key: its remaining characters could name
// another film.
func titleKey(title string) string {
	var key strings.Builder
	for _, r := range latinLetters.Replace(norm.NFKD.String(strings.ToLower(title))) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			key.WriteRune(r)
		case r > unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsNumber(r)):
			return ""
		}
	}
	return key.String()
}

const ambiguous int64 = -1

// titleIndex holds, for each title key of our films, the only SensCritique page
// with that title, 0 when none was seen or ambiguous when several were.
type titleIndex map[string]int64

func newTitleIndex(films []Film) titleIndex {
	index := make(titleIndex, len(films))
	for _, film := range films {
		if key := titleKey(film.Title); key != "" {
			index[key] = 0
		}
	}
	return index
}

func (index titleIndex) add(slug string, id int64) {
	key := titleKey(slug)
	current, wanted := index[key]
	switch {
	case !wanted || current == id:
	case current == 0:
		index[key] = id
	default:
		index[key] = ambiguous
	}
}

// resolve gives each film the page Wikidata names, or else the only page with
// its title. A page two films claim identifies neither of them.
func resolve(films []Film, wikidata map[int64]int64, index titleIndex) map[int64]int64 {
	resolved := make(map[int64]int64, len(films))
	taken := make(map[int64]bool, len(wikidata))
	for _, id := range wikidata {
		taken[id] = true
	}
	claims := make(map[int64]int)
	byTitle := make(map[int64]int64)
	for _, film := range films {
		if id, ok := wikidata[film.TMDBID]; ok {
			resolved[film.TMDBID] = id
			continue
		}
		if id := index[titleKey(film.Title)]; id > 0 && !taken[id] {
			byTitle[film.TMDBID] = id
			claims[id]++
		}
	}
	for tmdbID, id := range byTitle {
		if claims[id] == 1 {
			resolved[tmdbID] = id
		}
	}
	return resolved
}
