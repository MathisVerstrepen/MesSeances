package publicmoviepg

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"messeances/api/internal/liveshow"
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

// agreedSourceTitle is the title cinemas give a film TMDB names otherwise, or
// "" to keep TMDB's. TMDB falls back to the original title without a French
// one (Dikkie Dik 3 for Le Merveilleux Hiver de Tom le chat), and its French
// title can be wrong (Le Vaisseau fantôme for Nausicaä). TMDB loses only when
// no source uses its title and more than half agree on another one: at least
// two sources when TMDB has no French title, three otherwise. A title that
// only adds or drops words (007 Spectre, Jim Queen) is the same title, and a
// live show keeps TMDB's: cinemas abbreviate its institution (RBO 2026 Carmen).
func agreedSourceTitle(ordered []*source, tmdb tmdbMetadata) string {
	official := comparableTitle(tmdb.title)
	byTitle := make(map[string][]*source)
	titled, best := 0, ""
	for _, item := range ordered {
		if item.live {
			return ""
		}
		key := comparableTitle(item.title)
		if key == "" {
			continue
		}
		if strings.ReplaceAll(key, " ", "") == strings.ReplaceAll(official, " ", "") {
			return ""
		}
		titled++
		byTitle[key] = append(byTitle[key], item)
		if len(byTitle[key]) > len(byTitle[best]) {
			best = key
		}
	}
	required := 3
	if tmdb.title == tmdb.originalTitle && tmdb.originalLanguage != nil && *tmdb.originalLanguage != "fr" {
		required = 2
	}
	agreed := byTitle[best]
	if len(agreed) < required || 2*len(agreed) <= titled ||
		containsTitleWords(official, best) || containsTitleWords(best, official) {
		return ""
	}
	return sourceTitle(agreed)
}

// comparableTitle is liveshow.Normalize with the Latin letters that have no
// accent to strip written as ticketing systems do (Çatlı, CATLI).
func comparableTitle(title string) string {
	return strings.NewReplacer("ı", "i", "ł", "l", "ø", "o", "đ", "d", "ß", "ss").
		Replace(liveshow.Normalize(title))
}

// containsTitleWords reports whether every word of part is in title.
func containsTitleWords(title, part string) bool {
	words := make(map[string]bool)
	for _, word := range strings.Fields(title) {
		words[word] = true
	}
	for _, word := range strings.Fields(part) {
		if !words[word] {
			return false
		}
	}
	return true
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

const (
	// shortFilmRuntime is the runtime under which cinemas show a film within a
	// programme of several.
	shortFilmRuntime = 40
	// agreedRuntimeTolerance is how far apart sources that agree may be.
	agreedRuntimeTolerance = 5
	// agreedRuntimeDifference is the difference with TMDB up to which its
	// runtime stays: credits, rounding, frame rate.
	agreedRuntimeDifference = 10
	// agreedRuntimeSources is the number of agreeing sources that outweigh
	// TMDB on a feature: one alone may count a debate or an intermission.
	agreedRuntimeSources = 3
)

// agreedSourceRuntime is the runtime cinemas give a film TMDB times otherwise,
// or 0 to keep TMDB's. TMDB times a children's programme by its title short
// (Le Rêve de Sam, 7 minutes for a 41-minute session), and some features by
// another cut or by mistake (Nausicaä, 90 for 117). More than half of the
// sources with a runtime must agree. A live show keeps TMDB's: chains count
// its intermission or not.
func agreedSourceRuntime(ordered []*source, official int) int {
	best := commonSourceRuntime(ordered)
	timed, agreeing := 0, 0
	for _, item := range ordered {
		if item.live {
			return 0
		}
		if item.runtime == 0 {
			continue
		}
		timed++
		if abs(item.runtime-best) <= agreedRuntimeTolerance {
			agreeing++
		}
	}
	if 2*agreeing <= timed || abs(best-official) <= agreedRuntimeDifference {
		return 0
	}
	if official < shortFilmRuntime && best > official || agreeing >= agreedRuntimeSources {
		return best
	}
	return 0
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
