package schedule

import (
	"slices"
	"strings"
)

// ChainIndependent is the public chain grouping the generic independent
// cinema providers. Filters, statistics and the cinema directory show them as
// one "Cinémas indépendants" chain, except cinemas of a known brand (see
// brandTheaters); each cinema keeps its own provider.
const ChainIndependent Provider = "independants"

var independentProviders = [...]Provider{ProviderTicketingcine, ProviderScare, ProviderWebedia, ProviderCotecine, ProviderCinedigital, ProviderNotreBilletterie, ProviderCinemaSites, ProviderArinasoft}

// IndependentProviders returns the providers grouped under ChainIndependent.
func IndependentProviders() []Provider { return slices.Clone(independentProviders[:]) }

// PublicChain maps a cinema to its public chain: its provider, the brand of a
// cinema read through a ticketing platform, or ChainIndependent.
func PublicChain(provider Provider, theaterID string) Provider {
	if !slices.Contains(independentProviders[:], provider) {
		return provider
	}
	if brand, ok := brandByTheater[theaterID]; ok {
		return brand
	}
	return ChainIndependent
}

// validChain accepts a source provider or a public chain.
func validChain(value string) bool {
	return value == string(ChainIndependent) || isBrandChain(Provider(value)) || validProvider(Provider(value), false)
}

// chainMatches reports whether a cinema belongs to the requested chain, given
// as a provider or a public chain (case-insensitive); empty matches all.
func chainMatches(chain string, provider Provider, theaterID string) bool {
	return chain == "" || strings.EqualFold(chain, string(provider)) || strings.EqualFold(chain, string(PublicChain(provider, theaterID)))
}
