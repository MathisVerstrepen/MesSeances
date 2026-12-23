package enrichment

import (
	"slices"
	"strings"
	"time"

	"messeances/api/internal/tmdb"
)

// Films sharing a title are told apart by their director, which every provider
// but the Cotecine ticketing funnels and most Notre-Billetterie sites names for
// most films. SCARE also attaches a
// TMDB ID, but one looked up by title: over 2,450 films both sides had matched,
// 97 % agreed and the others were homonyms (Peter Fleischmann's La Faille linked
// to Gregory Hoblit's). The title therefore proves nothing about such an ID; only
// the director does.
//
// Some providers also give the production year (Ciné Digital, the TicketingCiné
// family, Cinéville, the American Cosmograph). With the director, it stands in for a runtime that
// disagrees: Ciné Digital publishes many provisional ones.

// sourceYearTolerance bounds the gap between the source's production year and
// TMDB's release year.
const sourceYearTolerance = 1

// titleClaimProvider reports whether the provider's TMDB links come from a title
// search, and so need the director to confirm them.
func titleClaimProvider(provider string) bool { return provider == SourceScare }

// directedCandidate returns the only film by a director the source names, among
// the candidates sharing its title and the confirmed claim. Films whose runtime
// contradicts the source's only count when no other does, and with the source's
// year: a programme or another version keeps an administrator's review, like two
// films of one director under one title.
func directedCandidate(scores []scoredCandidate, claim *tmdb.Details, movie Movie) *tmdb.Details {
	if len(movie.SourceDirectors) == 0 {
		return nil
	}
	var agreeing, dated []tmdb.Details
	for _, scored := range scores {
		details := scored.details
		switch {
		case !sharesDirector(details.Directors, movie.SourceDirectors):
		case movie.RuntimeMinutes == 0 || details.Runtime == 0 || abs(movie.RuntimeMinutes-details.Runtime) <= claimTitleRuntimeTolerance:
			agreeing = append(agreeing, details)
		case sharesYear(details.ReleaseDate, movie.SourceYear) && 2*min(movie.RuntimeMinutes, details.Runtime) >= max(movie.RuntimeMinutes, details.Runtime):
			// A short film and the feature made from it are not one film.
			dated = append(dated, details)
		}
	}
	if claim != nil && sharesDirector(claim.Directors, movie.SourceDirectors) {
		agreeing = append(agreeing, *claim)
	}
	if len(agreeing) == 0 {
		agreeing = dated
	}
	for _, details := range agreeing {
		if details.ID != agreeing[0].ID {
			return nil
		}
	}
	if len(agreeing) == 0 {
		return nil
	}
	return &agreeing[0]
}

func sharesYear(release string, year int) bool {
	date, err := time.Parse(time.DateOnly, release)
	return err == nil && year > 0 && abs(date.Year()-year) <= sourceYearTolerance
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
