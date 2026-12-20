package publicmoviepg

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// sourceTitle names a public movie without a TMDB title. The first source in
// metadata order (a local group's primary, then UGC, then provider order)
// chooses the words; another source spelling the same words with lower case
// or accents replaces its typography, so UGC's EUGENE ONEGUINE (OPERA DE
// PARIS) reads Eugène Onéguine (Opéra de Paris).
func sourceTitle(ordered []*source) string {
	best, key, score := "", "", -1
	for _, item := range ordered {
		title := collapseSpaceRuns(item.title)
		if title == "" {
			continue
		}
		if best == "" {
			best, key, score = title, titleWords(title), titleTypography(title)
			continue
		}
		if titleWords(title) == key {
			if candidate := titleTypography(title); candidate > score {
				best, score = title, candidate
			}
		}
	}
	return best
}

// eventTitle names a live show grouped by its institution and work, without
// an administrator's primary source: the words most sources use, spelled as
// sourceTitle does. Le Cid (Comédie-Française) wins over UGC's capitals and
// Kinepolis' Comédie Française 2027 : Le Cid - Rediffusion.
func eventTitle(ordered []*source) string {
	byWords := make(map[string][]*source)
	words := make([]string, 0)
	for _, item := range ordered {
		key := titleWords(item.title)
		if key == "" {
			continue
		}
		if byWords[key] == nil {
			words = append(words, key)
		}
		byWords[key] = append(byWords[key], item)
	}
	best := ""
	for _, key := range words {
		if best == "" || len(byWords[key]) > len(byWords[best]) {
			best = key
		}
	}
	return sourceTitle(byWords[best])
}

// collapseSpaceRuns trims a title and turns each run of several spaces into
// one: La Bayadère  (Opéra de Paris). A single no-break space, as French
// typography puts before a colon, stays.
func collapseSpaceRuns(title string) string {
	runes := []rune(strings.TrimSpace(title))
	var builder strings.Builder
	for index := 0; index < len(runes); index++ {
		if !unicode.IsSpace(runes[index]) {
			builder.WriteRune(runes[index])
			continue
		}
		end := index
		for end+1 < len(runes) && unicode.IsSpace(runes[end+1]) {
			end++
		}
		if end == index {
			builder.WriteRune(runes[index])
		} else {
			builder.WriteByte(' ')
		}
		index = end
	}
	return builder.String()
}

// titleWords compares titles regardless of case, accents, ligatures and
// punctuation.
func titleWords(title string) string {
	title = strings.NewReplacer("œ", "oe", "Œ", "OE", "æ", "ae", "Æ", "AE").Replace(title)
	var builder strings.Builder
	space := true
	for _, r := range norm.NFKD.String(strings.ToLower(title)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			space = false
		case !space:
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

// titleTypography ranks spellings of the same words: lower case first, then
// the number of accented letters.
func titleTypography(title string) int {
	lower, accents := 0, 0
	for _, r := range title {
		if unicode.IsLower(r) {
			lower = 1
		}
		if unicode.IsLetter(r) && r > unicode.MaxASCII && norm.NFD.String(string(r)) != string(r) {
			accents++
		}
	}
	return lower*1000 + accents
}

// commonSourceRuntime is the runtime most sources give, the first in metadata
// order on a tie, or 0 when none is known. Chains disagree on stage shows
// (intermission, introduction): one source should not set it alone.
func commonSourceRuntime(ordered []*source) int {
	counts := make(map[int]int, len(ordered))
	for _, item := range ordered {
		if item.runtime > 0 {
			counts[item.runtime]++
		}
	}
	best, bestCount := 0, 0
	for _, item := range ordered {
		if item.runtime > 0 && counts[item.runtime] > bestCount {
			best, bestCount = item.runtime, counts[item.runtime]
		}
	}
	return best
}
