package enrichment

import (
	"context"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

func TestMatcherSourceDirector(t *testing.T) {
	directed := func(film tmdb.Details, names ...string) tmdb.Details {
		for i, name := range names {
			film.Directors = append(film.Directors, tmdb.Person{ID: int64(i + 1), Name: name})
		}
		return film
	}
	wells := directed(claimFilm(7, "Aftersun", "Aftersun", 102, "2022-10-21"), "Charlotte Wells")
	other := directed(claimFilm(8, "Aftersun", "Aftersun", 70, "2022-04-22"), "Lluís Galter")
	hoblit := directed(claimFilm(claimedID, "La Faille", "Fracture", 113, "2007-04-19"), "Gregory Hoblit")
	fleischmann := directed(claimFilm(9, "La Faille", "La Faille", 110, "1975-05-01"), "Peter Fleischmann")
	for _, test := range []struct {
		name, title string
		runtime     int
		directors   []string
		claim       int64
		found       []tmdb.Details
		wantStatus  string
		wantID      int64
	}{
		{"homonyms told apart", "Aftersun", 0, []string{"WELLS Charlotte"}, 0, []tmdb.Details{wells, other}, StatusMatched, 7},
		{"one of several directors", "Aftersun", 0, []string{"Inconnu", "Lluis Galter"}, 0, []tmdb.Details{wells, other}, StatusMatched, 8},
		{"no director", "Aftersun", 0, nil, 0, []tmdb.Details{wells, other}, StatusReviewRequired, 0},
		{"unknown director", "Aftersun", 0, []string{"Collectif"}, 0, []tmdb.Details{wells, other}, StatusReviewRequired, 0},
		{"runtime contradicts", "Aftersun", 150, []string{"Charlotte Wells"}, 0, []tmdb.Details{wells, other}, StatusReviewRequired, 0},
		{"remake by the same director", "Funny Games", 0, []string{"Michael Haneke"}, 0, []tmdb.Details{
			directed(claimFilm(7, "Funny Games", "Funny Games", 109, "1997-09-11"), "Michael Haneke"),
			directed(claimFilm(8, "Funny Games", "Funny Games U.S.", 111, "2007-10-20"), "Michael Haneke"),
		}, StatusReviewRequired, 0},
		// The dataset looks its TMDB ID up by title.
		{"homonym's ID", "La Faille", 0, []string{"Peter Fleischmann"}, claimedID, []tmdb.Details{fleischmann, hoblit}, StatusMatched, 9},
		{"ID without director", "La Faille", 0, nil, claimedID, []tmdb.Details{hoblit, fleischmann}, StatusReviewRequired, 0},
		{"other title, unknown runtime", "Le Grand Titre", 0, []string{"Gregory Hoblit"}, claimedID, []tmdb.Details{hoblit}, StatusReviewRequired, 0},
		{"live show", "Aftersun (Metropolitan Opera)", 102, []string{"Charlotte Wells"}, 0, []tmdb.Details{wells, other}, StatusReviewRequired, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, provider := newMemoryStore(), claimProvider(test.found[0], test.found...)
			movie := Movie{SourceProvider: SourceScare, ProviderID: "1854-F1", Title: test.title, RuntimeMinutes: test.runtime, FirstShowingAt: claimShowing, SourceTMDBID: test.claim, SourceDirectors: test.directors}
			_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
			match := store.matches["1854-F1"]
			if err != nil || match.Status != test.wantStatus || match.MetadataMovieID != test.wantID {
				t.Fatalf("match=%+v err=%v", match, err)
			}
			if err := validateMatch(match); err != nil {
				t.Fatal(err)
			}
		})
	}

	// The ID names a film the search misses: its director and runtime confirm it.
	store, provider := newMemoryStore(), claimProvider(hoblit)
	movie := Movie{SourceProvider: SourceScare, ProviderID: "1854-F1", Title: "Le Grand Titre", RuntimeMinutes: 113, FirstShowingAt: claimShowing, SourceTMDBID: claimedID, SourceDirectors: []string{"Gregory Hoblit"}}
	if _, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie}); err != nil || store.matches["1854-F1"].MetadataMovieID != claimedID {
		t.Fatalf("match=%+v err=%v", store.matches["1854-F1"], err)
	}
}
