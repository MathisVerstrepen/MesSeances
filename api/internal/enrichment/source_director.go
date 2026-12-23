package enrichment

import (
	"slices"
	"strings"

	"messeances/api/internal/tmdb"
)

// Films sharing a title are told apart by their director, which SCARE names for
// most films. The dataset also attaches a TMDB ID, but one looked up by title:
// over 2,450 films both sides had matched, 97 % agreed and the others were
// homonyms (Peter Fleischmann's La Faille linked to Gregory Hoblit's). The title
// therefore proves nothing about such an ID; only the director does.

// titleClaimProvider reports whether the provider's TMDB links come from a title
// search, and so need the director to confirm them.
func titleClaimProvider(provider string) bool { return provider == SourceScare }

// directedCandidate returns the only film by a director the source names, among
// the candidates sharing its title and the confirmed claim. Films whose runtime
// contradicts the source's are left out: a programme or another version keeps an
// administrator's review, like two films of one director under one title.
func directedCandidate(scores []scoredCandidate, claim *tmdb.Details, movie Movie) *tmdb.Details {
	if len(movie.SourceDirectors) == 0 {
		return nil
	}
	var found *tmdb.Details
	weigh := func(details tmdb.Details) bool {
		if !sharesDirector(details.Directors, movie.SourceDirectors) || found != nil && found.ID == details.ID {
			return true
		}
		if found != nil {
			return false
		}
		found = &details
		return true
	}
	for _, scored := range scores {
		comparable := movie.RuntimeMinutes > 0 && scored.details.Runtime > 0
		if comparable && abs(movie.RuntimeMinutes-scored.details.Runtime) > claimTitleRuntimeTolerance {
			continue
		}
		if !weigh(scored.details) {
			return nil
		}
	}
	if claim != nil && !weigh(*claim) {
		return nil
	}
	return found
}

func sharesDirector(directors []tmdb.Person, names []string) bool {
	return slices.ContainsFunc(directors, func(director tmdb.Person) bool {
		key := personKey(director.Name)
		return key != "" && slices.ContainsFunc(names, func(name string) bool { return personKey(name) == key })
	})
}

// personKey compares names whatever their case, accents and word order: cinemas
// also write "VIDOR King".
func personKey(name string) string {
	words := strings.Fields(NormalizeTitle(name))
	slices.Sort(words)
	return strings.Join(words, " ")
}
