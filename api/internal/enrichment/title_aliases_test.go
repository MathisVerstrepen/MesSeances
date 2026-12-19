package enrichment

import (
	"context"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

func TestMatcherProductionTitleAliases(t *testing.T) {
	for _, test := range []struct {
		provider, source, query, candidate string
		id                                 string
	}{
		{SourceKinepolis, "EV : Ready Player One", "ready player one", "Ready Player One", ""},
		{SourceKinepolis, "EV : AP : Cœur secret", "coeur secret", "Coeur secret", ""},
		{SourceKinepolis, "EV AP : Teenage Sex and Death at Camp Miasma", "teenage sex and death at camp miasma", "Teenage Sex and Death at Camp Miasma", ""},
		{SourceKinepolis, "Silent Movie EV : Vive le sport!", "vive le sport", "Vive le sport !", ""},
		{SourceKinepolis, "Halloween : Coco", "coco", "Coco", ""},
		{SourcePathe, "La Séance Ciné Hits : SKYFALL", "skyfall", "Skyfall", ""},
		{SourcePathe, "Il était une fois... Casino", "casino", "Casino", ""},
		{SourcePathe, "Elle(s) au cinéma : Garance", "garance", "Garance", ""},
		{SourcePathe, "Le pape en France, au coeur d'un voyage historique", "Le pape en France, au coeur d'un voyage historique", "Le Pape en France, au cœur d’un voyage historique", ""},
		{SourceCGR, "Thelma et Louise", "Thelma et Louise", "Thelma & Louise", ""},
		{SourceCGR, "Master and Commander", "master et commander", "Master & Commander", ""},
		{SourceCGR, "Wallace & Gromit", "Wallace & Gromit", "Wallace et Gromit", ""},
		{SourceKinepolis, "Kultissime : Fast & Furious", "fast furious", "Fast & Furious", ""},
		{SourceUGC, "Wallace et Gromit", "Wallace et Gromit", "Royal Ballet & Opera 2026/27: Wallace & Gromit", ""},
		// Labels found in administrators' manual matches, 2026-12.
		{SourcePathe, "Les Rendez-vous de l'Anime : Akira", "akira", "Akira", ""},
		{SourcePathe, "Ma mini-séance Le merveilleux hiver de Tom le chat", "le merveilleux hiver de tom le chat", "Le Merveilleux Hiver de Tom le chat", ""},
		{SourcePathe, "Ma Mini-Séance : Superasticot", "superasticot", "Superasticot", ""},
		{SourcePathe, "Les Vendredis de l'Horreur : Kraken", "kraken", "Kraken", ""},
		{SourcePathe, "La Séance 70mm : Kill Bill - The Whole Bloody Affair", "kill bill the whole bloody affair", "Kill Bill : The Whole Bloody Affair", ""},
		{SourcePathe, "La Séance Club Palace : Habemus Papam", "habemus papam", "Habemus Papam", ""},
		{SourcePathe, "Ciné Hits : Mourir peut attendre", "mourir peut attendre", "Mourir peut attendre", ""},
		{SourcePathe, "Séance spéciale : Moulin (avant-première, suivie d'un débat retransmis en direct)", "moulin", "Moulin", ""},
		{SourcePathe, "Kiki la petite sorcière : La Grande Journée Des Enfants", "kiki la petite sorciere", "Kiki la petite sorcière", ""},
		{SourcePathe, "L'Odyssée : Projection IMAX 70mm", "l odyssee", "L'Odyssée", ""},
		{SourcePathe, "Le Labyrinthe de Pan, séance spéciale", "le labyrinthe de pan", "Le Labyrinthe de Pan", ""},
		{SourcePathe, "Dune : Deuxième Partie - ressortie", "dune deuxieme partie", "Dune : Deuxième partie", ""},
		{SourcePathe, "Avengers Endgame Extended", "avengers endgame", "Avengers : Endgame", ""},
		{SourceWebedia, "Precious • Ciné-club Pop & Psy", "precious", "Precious", "1000012542"},
		{SourceWebedia, "Adalen 31• Ciné-club La Nouvelle Séance", "adalen 31", "Ådalen 31", "1000012542"},
		{SourceWebedia, "We are coming - Chronique d'une révolution féministe • Séance spéciale", "we are coming chronique d une revolution feministe", "We Are Coming, chronique d’une révolution féministe", "1000012542"},
		{SourceUGC, "JAILER 2 - TAMOUL", "jailer 2", "Jailer 2", ""},
		{SourceUGC, "EETHA - HINDI", "eetha", "Eetha", ""},
		{SourceUGC, "I'M GAME - TAMOUL - SOUS-TITRE ANGLAIS", "i m game", "I'm Game", ""},
		{SourceUGC, "37.2 LE MATIN - L'INTEGRALE", "37 2 le matin", "37°2 le matin", ""},
		{SourceKinepolis, "Séance Super Fan : I Play Rocky", "i play rocky", "I Play Rocky", ""},
		{SourceKinepolis, "Séance unique : Le dernier jaguar", "le dernier jaguar", "Le Dernier Jaguar", ""},
		{SourceKinepolis, "Séance + : Verity", "verity", "Verity", ""},
		{SourceKinepolis, "Cycle Lautner : Le pacha", "le pacha", "Le Pacha", ""},
		{SourceKinepolis, "Ciné d'ailleurs : King", "king", "King", ""},
		{SourceKinepolis, "Silent Movie Ciné Concert : L'Aurore", "l aurore", "L'Aurore", ""},
		{SourceKinepolis, "Avengers : Endgame IMAX Extended", "avengers endgame", "Avengers : Endgame", ""},
		{SourceKinepolis, "Telerama : Du fioul dans les artères", "du fioul dans les arteres", "Du fioul dans les artères", ""},
		{SourceKinepolis, "Telerama : La vie d'une femme", "la vie d une femme", "La Vie d'une femme", ""},
		{SourceKinepolis, "Telerama AP : Voilà, c'est fini", "voila c est fini", "Voilà, c'est fini", ""},
		{SourceScare, "CM-WILDWOOD", "wildwood", "Wildwood", "3095006-1277"},
		{SourceScare, "CM- UN BON PATRON", "un bon patron", "Un Bon Patron", "3095006-1277"},
		{SourceScare, "CAPITAINES LES FILMS DU PREAU", "capitaines", "Capitaines !", "3095006-1277"},
		{SourceCineode, "Le bon, la brute et le truand, version intégrale", "le bon la brute et le truand", "Le Bon, la Brute et le Truand", "600352"},
		{SourceCineode, "Frankenweenie en 3D", "frankenweenie", "Frankenweenie", "600352"},
		{SourceVeo, "Cars 20th Anniversary", "cars", "Cars", "1000040172"},
		{SourceCGR, "L'Etrange Noël de Mr Jack", "l etrange noel de monsieur jack", "L'Étrange Noël de monsieur Jack", ""},
		{SourceCGR, "Nelly et Monsieur Arnaud", "Nelly et Monsieur Arnaud", "Nelly et Mr. Arnaud", ""},
	} {
		t.Run(test.source, func(t *testing.T) {
			store := newMemoryStore()
			provider := &fakeProvider{
				searchByQuery: map[string][]tmdb.Candidate{test.query: {{ID: 42, Title: test.candidate}}},
				details:       map[int64]tmdb.Details{42: {ID: 42, Title: test.candidate, Runtime: 100}},
			}
			id := test.id
			if id == "" {
				id = "10"
			}
			movie := Movie{SourceProvider: test.provider, ProviderID: id, Title: test.source, RuntimeMinutes: 100}
			summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
			match := store.matches[id]
			if err != nil || summary.Matched != 1 || match.MetadataMovieID != 42 || provider.detailCalls != 1 {
				t.Fatalf("summary=%+v match=%+v queries=%v err=%v", summary, match, provider.searchQueries, err)
			}
			if match.NormalizedSourceTitle != NormalizeTitle(test.source) || match.Candidates[0].Title != test.candidate || store.metadata[42].LocalizedTitle != test.candidate {
				t.Fatalf("fingerprint or display title changed: match=%+v metadata=%+v", match, store.metadata[42])
			}
		})
	}
}

func TestSourceEventLabelBoundaries(t *testing.T) {
	for _, test := range []struct{ provider, source, want string }{
		{SourceKinepolis, "EV : AP : Film", "film"},
		{SourceKinepolis, "EV AP : Film", "film"},
		{SourceKinepolis, "Horror Night : Film", "film"},
		{SourceKinepolis, "Avt 1ère + Direct : Film", "film"},
		{SourcePathe, "Il était une fois… Film", "film"},
		{SourcePathe, "Avant-première nationale : Film", "film"},
		{SourcePathe, "Horror Cinema Club : Film", "film"},
		{SourceKinepolis, "Halloween Ends", "halloween ends"},
		{SourceKinepolis, "Halloween", "halloween"},
		{SourceKinepolis, "EV :", "ev"},
		{SourceKinepolis, "EV Film", "ev film"},
		{SourceKinepolis, "EV : CM : Film", "cm film"},
		{SourceKinepolis, "Festival : Film", "festival film"},
		{SourceKinepolis, "Film : Halloween", "film halloween"},
		{SourceUGC, "EV : Film", "ev film"},
		{SourcePathe, "Halloween : Film", "halloween film"},
		{SourceUGC, "Il était une fois... Film", "il etait une fois film"},
		{SourcePathe, "Il était une fois dans l'Ouest", "il etait une fois dans l ouest"},
		{SourceKinepolis, "Séance + : Film", "film"},
		{SourceKinepolis, "Séance : Film", "film"},
		{SourceKinepolis, "Cycle Lautner : Film", "film"},
		{SourceKinepolis, "Cycle : Film", "cycle film"},
		{SourceKinepolis, "Recycle Lautner : Film", "recycle lautner film"},
		{SourceKinepolis, "Télérama : Film", "film"},
		{SourceKinepolis, "Telerama AP : Film", "film"},
		{SourceKinepolis, "Telerama Film", "telerama film"},
		{SourceKinepolis, "Telerama :", "telerama"},
		{SourceKinepolis, "Festival Télérama : Film", "festival telerama film"},
		{SourceWebedia, "Telerama : Film", "telerama film"},
		{SourceKinepolis, "Cycle Lautner :", "cycle lautner"},
		{SourcePathe, "Cycle Lautner : Film", "cycle lautner film"},
		{SourceWebedia, "Film • Ciné-club Pop & Psy", "film"},
		{SourceWebedia, "Film• Ciné-club", "film"},
		{SourceWebedia, "Film • Ciné-club • Marathon", "film"},
		{SourceWebedia, "• Ciné-club Têtu", "cine club tetu"},
		{SourceWebedia, "Film", "film"},
		{SourceUGC, "Film • Ciné-club", "film cine club"},
	} {
		t.Run(test.provider+"/"+test.source, func(t *testing.T) {
			if got := CanonicalTitle(test.provider, test.source); got != test.want {
				t.Fatalf("canonical=%q want=%q", got, test.want)
			}
		})
	}
	if got := NormalizeTitle("Cœur & Âme (VF)"); got != "cœur ame vf" {
		t.Fatalf("persisted fingerprint changed: %q", got)
	}
}

func TestComparisonTitleMister(t *testing.T) {
	for _, test := range []struct{ title, want string }{
		{"Nelly et Mr. Arnaud", "nelly et monsieur arnaud"},
		{"Les Vacances de Mr Hulot", "les vacances de monsieur hulot"},
		{"Mr Bhaarath", "monsieur bhaarath"},
		{"Fantastic Mr. Fox", "fantastic monsieur fox"},
		{"Mrs Doubtfire", "mrs doubtfire"},
		{"Le Talentueux M. Ripley", "le talentueux m ripley"},
		{"And maintenant", "and maintenant"},
		{"Mr and Mrs Smith", "monsieur et mrs smith"},
	} {
		t.Run(test.title, func(t *testing.T) {
			if got := comparisonTitle(test.title); got != test.want {
				t.Fatalf("comparison=%q want=%q", got, test.want)
			}
		})
	}
	if got := NormalizeTitle("Les Vacances de Mr Hulot"); got != "les vacances de mr hulot" {
		t.Fatalf("persisted fingerprint changed: %q", got)
	}
}

func TestMatcherTitleAliasesPreserveSafeguards(t *testing.T) {
	for _, test := range []struct {
		name, source string
		titles       []string
		runtime      int
	}{
		{"six minute mismatch", "EV : Cœur secret", []string{"Coeur secret"}, 106},
		{"equivalent IDs remain ambiguous", "EV : Thelma et Louise", []string{"Thelma et Louise", "Thelma & Louise"}, 100},
		{"sequel number", "EV : Film 2", []string{"Film 1"}, 100},
		{"part number", "EV : Film Partie 2", []string{"Film Partie 1"}, 100},
		{"year", "EV : Film 2026", []string{"Film 2025"}, 100},
		{"truncated title", "EV : Ducobu et le fantôme de...", []string{"Ducobu et le fantôme de Saint-Potache"}, 100},
		{"additional subtitle", "EV : Cœur secret", []string{"Coeur secret : Le retour"}, 100},
		{"leading connector is meaningful", "Et maintenant", []string{"And maintenant"}, 100},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newMemoryStore()
			provider := &fakeProvider{details: map[int64]tmdb.Details{}}
			for index, title := range test.titles {
				id := int64(index + 1)
				provider.search = append(provider.search, tmdb.Candidate{ID: id, Title: title})
				provider.details[id] = tmdb.Details{ID: id, Title: title, Runtime: test.runtime}
			}
			summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{{SourceProvider: SourceKinepolis, ProviderID: "10", Title: test.source, RuntimeMinutes: 100}})
			if err != nil || summary.ReviewRequired != 1 || store.publications != 0 {
				t.Fatalf("summary=%+v match=%+v err=%v", summary, store.matches["10"], err)
			}
		})
	}

	t.Run("sticky rejection", func(t *testing.T) {
		const title = "EV : Cœur & Âme"
		store := newMemoryStore()
		store.matches["10"] = Match{Status: StatusRejected, NormalizedSourceTitle: NormalizeTitle(title), SourceRuntimeMinutes: 100}
		provider := &fakeProvider{}
		summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).ForceRun(context.Background(), []Movie{{SourceProvider: SourceKinepolis, ProviderID: "10", Title: title, RuntimeMinutes: 100}})
		if err != nil || summary.Reused != 1 || provider.searches != 0 || store.publications != 0 || store.decisions != 0 {
			t.Fatalf("summary=%+v err=%v", summary, err)
		}
	})
}

func TestMatcherEventLabelCrossProviderReuse(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(map[bool]string{false: "unique identity", true: "conflicting identities"}[conflict], func(t *testing.T) {
			store := newMemoryStore()
			store.reusable = []ReusableMetadataMatch{{SourceProvider: SourceCGR, NormalizedSourceTitle: "ready player one", SourceRuntimeMinutes: 140, MetadataMovieID: 42, Score: 1}}
			store.metadata[42] = Metadata{ProviderMovieID: 42, LocalizedTitle: "Ready Player One", RuntimeMinutes: 140, RefreshAfter: matcherNow.Add(time.Hour)}
			if conflict {
				store.reusable = append(store.reusable, ReusableMetadataMatch{SourceProvider: SourcePathe, NormalizedSourceTitle: "ready player one", SourceRuntimeMinutes: 140, MetadataMovieID: 43, Score: 1})
			}
			provider := &fakeProvider{}
			summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{{SourceProvider: SourceKinepolis, ProviderID: "10", Title: "EV : Ready Player One", RuntimeMinutes: 140}})
			if err != nil {
				t.Fatal(err)
			}
			if conflict {
				if summary.Unmatched != 1 || store.publications != 0 || provider.searches == 0 {
					t.Fatalf("conflicting match reused: summary=%+v", summary)
				}
			} else if summary.Matched != 1 || store.matches["10"].MetadataMovieID != 42 || provider.searches != 0 || provider.detailCalls != 0 {
				t.Fatalf("confirmed match not reused: summary=%+v provider=%+v", summary, provider)
			}
		})
	}
}
