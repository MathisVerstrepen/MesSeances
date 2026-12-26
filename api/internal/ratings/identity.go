package ratings

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// identity is what a page says about its film. Empty fields are unknown.
type identity struct {
	Titles    []string
	Directors []string
	Years     []int
	Runtime   int
}

const runtimeTolerance = 5 // Minutes.

// matches tells whether a page is about the film. Site identifiers come from
// other catalogues and some are wrong, often naming a film with the same title.
// A shared director needs one more agreement. Without one, because names are
// missing or written in another script, the title must agree together with the
// exact runtime, or with the year and runtime as far as they are known.
func (f Film) matches(page identity) bool {
	title := false
	for _, candidate := range page.Titles {
		title = title || sameTitle(candidate, f.Title) || sameTitle(candidate, f.OriginalTitle)
	}
	year, knownYear := false, len(page.Years) > 0 && !f.ReleaseDate.IsZero()
	for _, candidate := range page.Years {
		year = year || knownYear && distance(candidate, f.ReleaseDate.Year()) <= 1
	}
	knownRuntime := page.Runtime > 0 && f.Runtime > 0
	runtime := knownRuntime && distance(page.Runtime, f.Runtime) <= runtimeTolerance
	if sharesPerson(page.Directors, f.Directors) {
		return title || year || runtime
	}
	exact := knownRuntime && page.Runtime == f.Runtime
	return title && (exact || (year || runtime) && year == knownYear && runtime == knownRuntime)
}

func distance(a, b int) int { return max(a-b, b-a) }

var latinLetters = strings.NewReplacer("œ", "oe", "æ", "ae", "ø", "o", "ß", "ss", "ł", "l", "đ", "d", "ı", "i")

// words folds a name to lowercase words without accents or punctuation.
func words(value string) []string {
	folded := latinLetters.Replace(strings.ToLower(value))
	var plain strings.Builder
	for _, r := range norm.NFKD.String(folded) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			plain.WriteRune(r)
		default:
			plain.WriteByte(' ')
		}
	}
	return strings.Fields(plain.String())
}

func sameTitle(a, b string) bool {
	first, second := strings.Join(words(a), ""), strings.Join(words(b), "")
	return first != "" && first == second
}

// sharesPerson compares names in any word order. Two shared words are enough:
// middle names and initials come and go.
func sharesPerson(first, second []string) bool {
	for _, a := range first {
		left := words(a)
		for _, b := range second {
			right := words(b)
			shared := 0
			for _, word := range left {
				for _, other := range right {
					if word == other {
						shared++
						break
					}
				}
			}
			if shared >= 2 || shared == 1 && len(left) == 1 && len(right) == 1 {
				return true
			}
		}
	}
	return false
}
