package enrichment

import (
	"context"
	"errors"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

func TestIsLiveShow(t *testing.T) {
	tests := []struct {
		provider, title string
		genres          []string
		want            bool
	}{
		{SourceUGC, "LE CID (COMEDIE-FRANCAISE)", nil, true},
		{SourceKinepolis, "Comédie Française 2027 : Le Cid - Rediffusion", nil, true},
		{SourcePathe, "EUGÈNE ONÉGUINE (Opéra National de Paris)", nil, true},
		{SourceCGR, "Carmen (Opéra de Paris-FRA Cinéma)", nil, true},
		{SourceUGC, "NOTRE DAME DE PARIS OPERA BASTILLE 2025", nil, true},
		{SourceUGC, "TOSCA (THE ROYAL OPERA)", nil, true},
		{SourceUGC, "CASSE-NOISETTE (THE ROYAL BALLET)", nil, true},
		{SourceCineville, "Alice aux Pays des Merveilles (Royal Opera House)", nil, true},
		{SourceUGC, "Manon (Metropolitan Opera)", nil, true},
		{SourcePathe, "Silent Night (MET)", nil, true},
		{SourcePathe, "La Bayadère (Pathé Live)", nil, true},
		{SourceCinewest, "Cosi Fan Tutte (UGC VIVA L'OPERA-FRA CINEMA)", nil, true},
		{SourceUGC, "BTS WORLD TOUR 'ARIRANG' IN JAKARTA: LIVE VIEWING", nil, true},
		{SourceCinewest, "RBO 2027 TOSCA", nil, true},
		{SourceCinewest, "ROH CASSE NOISETTE 2025", nil, true},
		{SourceKinepolis, "Saison 26/27 : Macbeth", nil, true},
		{SourceKinepolis, "Saison 2027 : Don Giovanni", nil, true},
		{SourceCineville, "DON GIOVANNI", []string{"Opéra"}, true},
		{sourceScare, "RUY BLAS", []string{"Théâtre"}, true},
		{SourceGrandEcran, "Les Femmes Savantes", []string{"Spectacle"}, true},
		{SourceCGR, "Casse-Noisette", []string{"Ballet"}, true},

		{SourceUGC, "DON GIOVANNI", nil, false},
		{SourcePathe, "Peking Opera Blues", nil, false},
		{SourceUGC, "Le Fantôme de l'Opéra", nil, false},
		{SourceUGC, "Il met les voiles", nil, false},
		{SourceUGC, "Metropolitan", nil, false},
		{SourceUGC, "RBO", nil, false},
		{SourceUGC, "Saison 2027 : Don Giovanni", nil, false},
		{SourceKinepolis, "Saison 2", nil, false},
		{SourcePathe, "Queen Budapest", []string{"Concert"}, false},
		{SourceCGR, "Grease", []string{"Comédie musicale"}, false},
		{sourceScare, "Notre-Dame de Paris", []string{"Show"}, false},
	}
	for _, test := range tests {
		if got := isLiveShow(test.provider, test.title, test.genres); got != test.want {
			t.Errorf("isLiveShow(%q, %q, %q)=%v, want %v", test.provider, test.title, test.genres, got, test.want)
		}
	}
}

var liveShowBroadcast = time.Date(2027, 3, 7, 16, 0, 0, 0, time.UTC)

// leCidProvider reproduces the TMDB search for « Le Cid »: an unrelated 2021
// entry and the 2026 Comédie-Française production.
func leCidProvider() *fakeProvider {
	provider := &fakeProvider{details: map[int64]tmdb.Details{}}
	for _, film := range []struct {
		id      int64
		runtime int
		release string
	}{{1341468, 138, "2021-06-07"}, {1681418, 150, "2026-04-26"}} {
		provider.search = append(provider.search, tmdb.Candidate{ID: film.id, Title: "Le Cid", OriginalTitle: "Le Cid", ReleaseDate: film.release})
		provider.details[film.id] = tmdb.Details{ID: film.id, Title: "Le Cid", OriginalTitle: "Le Cid", ReleaseDate: film.release, Runtime: film.runtime, Genres: []string{}}
	}
	return provider
}

func TestMatcherLiveShowNeedsProductionDatedCloseToBroadcast(t *testing.T) {
	tests := []struct {
		name, title string
		genres      []string
		runtime     int
		wantStatus  string
		wantID      int64
	}{
		// A film keeps the usual runtime rule, even with an old homonym.
		{"film", "LE CID", nil, 140, StatusMatched, 1341468},
		// The broadcast's runtime fits the 2021 entry best, but it is too old.
		{"older production", "LE CID (COMEDIE-FRANCAISE)", nil, 140, StatusReviewRequired, 0},
		{"older production by genre", "LE CID", []string{"Théâtre"}, 140, StatusReviewRequired, 0},
		// The production dated before the broadcast wins on runtime.
		{"dated production", "LE CID (COMEDIE-FRANCAISE)", nil, 150, StatusMatched, 1681418},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, provider := newMemoryStore(), leCidProvider()
			movie := Movie{SourceProvider: SourceUGC, ProviderID: "18001", Title: test.title, Genres: test.genres, RuntimeMinutes: test.runtime, FirstShowingAt: liveShowBroadcast}
			_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
			match := store.matches["18001"]
			if err != nil || match.Status != test.wantStatus || match.MetadataMovieID != test.wantID || len(match.Candidates) != 2 {
				t.Fatalf("match=%+v err=%v", match, err)
			}
			if test.wantStatus == StatusReviewRequired {
				for _, candidate := range match.Candidates {
					if candidate.Score > liveShowScoreCap {
						t.Fatalf("candidate=%+v", candidate)
					}
				}
			}
		})
	}
}

func TestMatcherLiveShowRejectsUndatedSoleCandidate(t *testing.T) {
	store := newMemoryStore()
	provider := &fakeProvider{search: []tmdb.Candidate{{ID: 7, Title: "Tosca", OriginalTitle: "Tosca"}}, details: map[int64]tmdb.Details{7: {ID: 7, Title: "Tosca", OriginalTitle: "Tosca", Runtime: 0, Genres: []string{}}}}
	movie := Movie{SourceProvider: SourceUGC, ProviderID: "18002", Title: "TOSCA (THE ROYAL OPERA)", RuntimeMinutes: 180, FirstShowingAt: liveShowBroadcast}
	_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
	if match := store.matches["18002"]; err != nil || match.Status != StatusReviewRequired || match.Candidates[0].Score != liveShowScoreCap {
		t.Fatalf("match=%+v err=%v", match, err)
	}
}

func TestMatcherLiveShowReusesOnlyProductionsDatedCloseToBroadcast(t *testing.T) {
	tests := []struct {
		name, release string
		reused        bool
	}{
		{"dated", "2026-04-26", true},
		{"older production", "2021-06-07", false},
		{"undated", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newMemoryStore()
			store.reusable = []ReusableMetadataMatch{{SourceProvider: SourceKinepolis, NormalizedSourceTitle: "comedie francaise 2027 le cid", SourceRuntimeMinutes: 140, MetadataMovieID: 42, Score: .98}}
			store.metadata[42] = Metadata{Provider: ProviderTMDB, ProviderMovieID: 42, Locale: LocaleFrench, ProviderTitle: "Le Cid", LocalizedTitle: "Le Cid", ReleaseDate: test.release, RuntimeMinutes: 140, Genres: []string{}, FetchedAt: matcherNow, RefreshAfter: matcherNow.Add(time.Hour)}
			provider := &fakeProvider{searchErr: errors.New("search failed")}
			movie := Movie{SourceProvider: SourceUGC, ProviderID: "18003", Title: "LE CID (COMEDIE-FRANCAISE)", RuntimeMinutes: 140, FirstShowingAt: liveShowBroadcast}
			_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
			match := store.matches["18003"]
			if test.reused && (err != nil || provider.searches != 0 || match.Status != StatusMatched || match.MetadataMovieID != 42) {
				t.Fatalf("match=%+v searches=%d err=%v", match, provider.searches, err)
			}
			if !test.reused && (provider.searches == 0 || match.Status == StatusMatched) {
				t.Fatalf("match=%+v searches=%d err=%v", match, provider.searches, err)
			}
		})
	}
}

func TestMatcherLiveShowWithoutRuntimeIgnoresOlderPeerConsensus(t *testing.T) {
	store := newMemoryStore()
	store.peers = []ReusableMetadataMatch{
		{SourceProvider: SourceUGC, NormalizedSourceTitle: "don giovanni opera de paris", SourceRuntimeMinutes: 200, MetadataMovieID: 143978, Score: .98},
		{SourceProvider: SourceCineville, NormalizedSourceTitle: "don giovanni", SourceRuntimeMinutes: 200, MetadataMovieID: 143978, Score: .98},
	}
	store.metadata[143978] = Metadata{Provider: ProviderTMDB, ProviderMovieID: 143978, Locale: LocaleFrench, ProviderTitle: "Don Giovanni", LocalizedTitle: "Don Giovanni", ReleaseDate: "2008-09-12", RuntimeMinutes: 202, Genres: []string{}, FetchedAt: matcherNow, RefreshAfter: matcherNow.Add(time.Hour)}
	provider := &fakeProvider{details: map[int64]tmdb.Details{}}
	movie := Movie{SourceProvider: sourceScare, ProviderID: "8368801-1", Title: "Don Giovanni (Opéra de Paris)", RuntimeMinutes: 0, FirstShowingAt: liveShowBroadcast}
	_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
	if match := store.matches["8368801-1"]; err != nil || provider.searches == 0 || match.Status == StatusMatched {
		t.Fatalf("match=%+v searches=%d err=%v", match, provider.searches, err)
	}
}
