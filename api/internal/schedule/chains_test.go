package schedule

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPublicChainGroupsIndependentProviders(t *testing.T) {
	for _, provider := range SourceProviders() {
		want := provider
		if provider == ProviderTicketingcine || provider == ProviderScare || provider == ProviderWebedia || provider == ProviderCotecine || provider == ProviderCinedigital || provider == ProviderNotreBilletterie || provider == ProviderCinemaSites || provider == ProviderArinasoft {
			want = ChainIndependent
		}
		id := string(provider) + "-1"
		if got := PublicChain(provider, id); got != want {
			t.Fatalf("%s chain=%s", provider, got)
		}
		if !validChain(string(provider)) || !chainMatches("", provider, id) || !chainMatches(string(provider), provider, id) || !chainMatches(string(want), provider, id) {
			t.Fatalf("%s chain matching", provider)
		}
	}
	if !validChain("independants") || validChain("independent") || validChain("combined") {
		t.Fatal("chain validation")
	}
	if !chainMatches("INDEPENDANTS", ProviderScare, "scare-1") || chainMatches("independants", ProviderUGC, "ugc-1") || chainMatches("scare", ProviderWebedia, "webedia-1") {
		t.Fatal("chain matching")
	}
	if len(IndependentProviders()) != 8 {
		t.Fatal("independent providers")
	}
}

func TestBrandChainsNameCinemasOfTicketingPlatforms(t *testing.T) {
	seen := map[string]bool{}
	for _, brand := range BrandChains() {
		if !validChain(string(brand.Chain)) || slices.Contains(SourceProviders(), brand.Chain) || len(brand.TheaterIDs) == 0 {
			t.Fatalf("brand=%+v", brand)
		}
		for _, id := range brand.TheaterIDs {
			provider := recordProvider("", id)
			if seen[id] || !slices.Contains(IndependentProviders(), provider) {
				t.Fatalf("%s provider=%s duplicate=%v", id, provider, seen[id])
			}
			seen[id] = true
			if PublicChain(provider, id) != brand.Chain {
				t.Fatalf("%s chain=%s", id, PublicChain(provider, id))
			}
			// A branded cinema leaves the independent chain but keeps its source.
			if !chainMatches(strings.ToUpper(string(brand.Chain)), provider, id) || !chainMatches(string(provider), provider, id) || chainMatches("independants", provider, id) {
				t.Fatalf("%s chain matching", id)
			}
		}
	}
	if PublicChain(ProviderUGC, "scare-2408323") != ProviderUGC {
		t.Fatal("a chain provider must keep its chain")
	}
}

// The site resolves brands itself, so both tables must list the same cinemas.
func TestBrandChainsMatchFrontend(t *testing.T) {
	source, err := os.ReadFile("../../../web/app/utils/cinemaBrands.ts")
	if err != nil {
		t.Fatal(err)
	}
	table, _, found := strings.Cut(string(source), "} as const satisfies Record<CinemaBrand, readonly string[]>")
	if !found {
		t.Fatal("frontend brand table not found")
	}
	quoted := regexp.MustCompile(`'([^']+)'`)
	frontend := map[string][]string{}
	for _, m := range regexp.MustCompile(`(?s)\n  (\w+): \[(.*?)\]`).FindAllStringSubmatch(table, -1) {
		for _, id := range quoted.FindAllStringSubmatch(m[2], -1) {
			frontend[m[1]] = append(frontend[m[1]], id[1])
		}
	}
	brands := BrandChains()
	if len(frontend) != len(brands) {
		t.Fatalf("frontend brands=%d want=%d", len(frontend), len(brands))
	}
	for _, brand := range brands {
		got := frontend[string(brand.Chain)]
		slices.Sort(got)
		slices.Sort(brand.TheaterIDs)
		if !slices.Equal(got, brand.TheaterIDs) {
			t.Fatalf("%s frontend=%v api=%v", brand.Chain, got, brand.TheaterIDs)
		}
	}
}
