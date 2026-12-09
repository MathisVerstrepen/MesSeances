package enrichment

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

var homonymNow = time.Date(2026, 12, 2, 6, 0, 0, 0, time.UTC)

const (
	oldSouvenirsID = int64(316854)
	newSouvenirsID = int64(1637456)
)

func souvenirsMovie(runtime int) Movie {
	return Movie{SourceProvider: SourceMK2, ProviderID: "HO00006959", Title: "Les souvenirs", RuntimeMinutes: runtime, FirstShowingAt: time.Date(2027, 1, 7, 13, 0, 0, 0, time.UTC)}
}

func souvenirsUpcoming() []UpcomingTitle {
	return []UpcomingTitle{{TMDBID: newSouvenirsID, Title: "Les Souvenirs", OriginalTitle: "メモリィズ", FrenchReleaseDate: "2027-01-06"}}
}

// souvenirsProvider never returns the upcoming film from search, as on the
// day its TMDB entry had no French title yet.
func souvenirsProvider(newRuntime int) *fakeProvider {
	return &fakeProvider{
		search: []tmdb.Candidate{{ID: oldSouvenirsID, Title: "Les Souvenirs", OriginalTitle: "Les Souvenirs", ReleaseDate: "2014-08-23"}},
		details: map[int64]tmdb.Details{
			oldSouvenirsID: {ID: oldSouvenirsID, Title: "Les Souvenirs", OriginalTitle: "Les Souvenirs", OriginalLanguage: "fr", ReleaseDate: "2014-08-23", Runtime: 95, Genres: []string{}},
			newSouvenirsID: {ID: newSouvenirsID, Title: "Les Souvenirs", OriginalTitle: "メモリィズ", OriginalLanguage: "ja", ReleaseDate: "2026-06-12", Runtime: newRuntime, Genres: []string{}},
		},
	}
}

func souvenirsStoreWithOldMatch(origin string) *memoryStore {
	store := newMemoryStore()
	store.upcoming = souvenirsUpcoming()
	store.matches["HO00006959"] = Match{SourceProvider: SourceMK2, SourceMovieID: "HO00006959", MetadataProvider: ProviderTMDB, Status: StatusMatched, MetadataMovieID: oldSouvenirsID, Score: .96, NormalizedSourceTitle: NormalizeTitle("Les souvenirs"), SourceRuntimeMinutes: 99, Candidates: []Candidate{{ID: oldSouvenirsID, Title: "Les Souvenirs", OriginalTitle: "Les Souvenirs", Runtime: 95, Score: .96}}, EvaluatedAt: homonymNow.Add(-27 * 24 * time.Hour), RetryAfter: homonymNow.Add(3 * 24 * time.Hour), DecisionOrigin: origin}
	store.metadata[oldSouvenirsID] = Metadata{Provider: ProviderTMDB, ProviderMovieID: oldSouvenirsID, Locale: LocaleFrench, ProviderTitle: "Les Souvenirs", LocalizedTitle: "Les Souvenirs", RuntimeMinutes: 95, Genres: []string{}, FetchedAt: homonymNow, RefreshAfter: homonymNow.Add(24 * time.Hour)}
	return store
}

func candidateScore(match Match, id int64) (float64, bool) {
	for _, candidate := range match.Candidates {
		if candidate.ID == id {
			return candidate.Score, true
		}
	}
	return 0, false
}

func TestMatcherReevaluatesAutomaticMatchOnceAnUpcomingHomonymAppears(t *testing.T) {
	store, provider := souvenirsStoreWithOldMatch(DecisionOriginAutomatic), souvenirsProvider(97)
	matcher := NewMatcher(store, provider, func() time.Time { return homonymNow })
	summary, err := matcher.Run(context.Background(), []Movie{souvenirsMovie(99)})
	match := store.matches["HO00006959"]
	oldScore, oldListed := candidateScore(match, oldSouvenirsID)
	newScore, newListed := candidateScore(match, newSouvenirsID)
	if err != nil || summary.Matched != 1 || match.Status != StatusMatched || match.MetadataMovieID != newSouvenirsID || match.DecisionOrigin != DecisionOriginAutomatic || !oldListed || !newListed || math.Abs(oldScore-.91) > 1e-9 || math.Abs(newScore-.98) > 1e-9 {
		t.Fatalf("summary=%+v match=%+v err=%v", summary, match, err)
	}
	if !store.upcomingSince.Equal(homonymNow.Add(-upcomingHomonymLookback)) {
		t.Fatalf("upcoming lookback=%s", store.upcomingSince)
	}
	searches, details := provider.searches, provider.detailCalls
	summary, err = matcher.Run(context.Background(), []Movie{souvenirsMovie(99)})
	if err != nil || summary.Reused != 1 || provider.searches != searches || provider.detailCalls != details {
		t.Fatalf("weighed homonym was evaluated again: summary=%+v searches=%d details=%d err=%v", summary, provider.searches, provider.detailCalls, err)
	}
}

func TestMatcherNeverReevaluatesAdminDecisionsForUpcomingHomonyms(t *testing.T) {
	store, provider := souvenirsStoreWithOldMatch(DecisionOriginAdmin), souvenirsProvider(97)
	summary, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{souvenirsMovie(99)})
	if err != nil || summary.Reused != 1 || provider.searches != 0 || store.publications != 0 || store.matches["HO00006959"].MetadataMovieID != oldSouvenirsID {
		t.Fatalf("summary=%+v searches=%d match=%+v err=%v", summary, provider.searches, store.matches["HO00006959"], err)
	}
}

func TestMatcherKeepsMatchWhenHomonymReevaluationFails(t *testing.T) {
	for name, configure := range map[string]func(*fakeProvider){
		"search": func(provider *fakeProvider) { provider.searchErr = errors.New("tmdb unavailable") },
		"details": func(provider *fakeProvider) {
			provider.detailErrByID = map[int64]error{oldSouvenirsID: errors.New("tmdb unavailable")}
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, provider := souvenirsStoreWithOldMatch(DecisionOriginAutomatic), souvenirsProvider(97)
			configure(provider)
			before := store.matches["HO00006959"]
			summary, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{souvenirsMovie(99)})
			after := store.matches["HO00006959"]
			if err != nil || summary.Failed != 1 || store.decisions != 0 || store.publications != 0 || after.Status != StatusMatched || after.MetadataMovieID != before.MetadataMovieID {
				t.Fatalf("summary=%+v decisions=%d publications=%d match=%+v err=%v", summary, store.decisions, store.publications, after, err)
			}
		})
	}
}

func TestMatcherSendsHomonymWithUnknownRuntimeToReview(t *testing.T) {
	store, provider := souvenirsStoreWithOldMatch(DecisionOriginAutomatic), souvenirsProvider(0)
	matcher := NewMatcher(store, provider, func() time.Time { return homonymNow })
	summary, err := matcher.Run(context.Background(), []Movie{souvenirsMovie(99)})
	match := store.matches["HO00006959"]
	_, newListed := candidateScore(match, newSouvenirsID)
	if err != nil || summary.ReviewRequired != 1 || match.Status != StatusReviewRequired || !newListed {
		t.Fatalf("summary=%+v match=%+v err=%v", summary, match, err)
	}
	searches := provider.searches
	summary, err = matcher.Run(context.Background(), []Movie{souvenirsMovie(99)})
	if err != nil || summary.Reused != 1 || provider.searches != searches {
		t.Fatalf("review decision was evaluated again: summary=%+v searches=%d err=%v", summary, provider.searches, err)
	}
}

func TestMatcherSkipsReuseThatIgnoresAnUpcomingHomonym(t *testing.T) {
	reusable := []ReusableMetadataMatch{{SourceProvider: SourceUGC, NormalizedSourceTitle: "les souvenirs", SourceRuntimeMinutes: 97, MetadataMovieID: oldSouvenirsID, Score: .96}}
	for name, test := range map[string]struct {
		upcoming []UpcomingTitle
		wantID   int64
		searches int
	}{
		"homonym announced": {souvenirsUpcoming(), newSouvenirsID, 1},
		"no homonym":        {nil, oldSouvenirsID, 0},
	} {
		t.Run(name, func(t *testing.T) {
			store, provider := newMemoryStore(), souvenirsProvider(97)
			store.reusable, store.upcoming = reusable, test.upcoming
			store.metadata[oldSouvenirsID] = Metadata{Provider: ProviderTMDB, ProviderMovieID: oldSouvenirsID, Locale: LocaleFrench, ProviderTitle: "Les Souvenirs", LocalizedTitle: "Les Souvenirs", RuntimeMinutes: 95, Genres: []string{}, FetchedAt: homonymNow, RefreshAfter: homonymNow.Add(time.Hour)}
			movie := Movie{SourceProvider: SourcePathe, ProviderID: "les-souvenirs-56995", Title: "Les souvenirs", RuntimeMinutes: 97, FirstShowingAt: time.Date(2027, 1, 7, 13, 0, 0, 0, time.UTC)}
			summary, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{movie})
			match := store.matches["les-souvenirs-56995"]
			if err != nil || summary.Matched != 1 || match.MetadataMovieID != test.wantID || provider.searches != test.searches {
				t.Fatalf("summary=%+v searches=%d match=%+v err=%v", summary, provider.searches, match, err)
			}
		})
	}
}

func TestMatcherReleaseDatesOnlySeparatePlausibleHomonyms(t *testing.T) {
	showing := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		oldRuntime int
		newRuntime int
		wantStatus string
		wantID     int64
	}{
		// Runtime alone is ambiguous; the fresh film wins once the 2010 one is penalized.
		{"fresh homonym wins", 98, 100, StatusMatched, 2},
		// Runtime alone accepted the 2010 film; a plausible fresh homonym makes it ambiguous.
		{"stale lead becomes ambiguous", 100, 95, StatusReviewRequired, 0},
		// An unknown-runtime search result is not plausible enough to penalize a re-release.
		{"re-release kept", 100, 0, StatusMatched, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newMemoryStore()
			provider := &fakeProvider{
				search: []tmdb.Candidate{{ID: 1, Title: "Film", OriginalTitle: "Film"}, {ID: 2, Title: "Film", OriginalTitle: "Film"}},
				details: map[int64]tmdb.Details{
					1: {ID: 1, Title: "Film", OriginalTitle: "Film", ReleaseDate: "2010-03-03", Runtime: test.oldRuntime, Genres: []string{}},
					2: {ID: 2, Title: "Film", OriginalTitle: "Film", ReleaseDate: "2026-11-18", Runtime: test.newRuntime, Genres: []string{}},
				},
			}
			summary, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{{ProviderID: "10", Title: "Film", RuntimeMinutes: 100, FirstShowingAt: showing}})
			match := store.matches["10"]
			if err != nil || match.Status != test.wantStatus || match.MetadataMovieID != test.wantID {
				t.Fatalf("summary=%+v match=%+v err=%v", summary, match, err)
			}
		})
	}
}

func TestReleaseFreshnessBoundaries(t *testing.T) {
	showing := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for release, want := range map[string]int{
		"":           0,
		"invalid":    0,
		"2014-08-23": -1,
		showing.Add(-freshReleaseBefore - 24*time.Hour).Format(time.DateOnly): -1,
		showing.Add(-freshReleaseBefore).Format(time.DateOnly):                1,
		"2026-12-10": 1,
		showing.Add(freshReleaseAfter).Format(time.DateOnly):                1,
		showing.Add(freshReleaseAfter + 24*time.Hour).Format(time.DateOnly): 0,
	} {
		if got := releaseFreshness(release, showing); got != want {
			t.Fatalf("releaseFreshness(%q)=%d want %d", release, got, want)
		}
	}
}

func TestHomonymIndexUsesCandidateTitleComparison(t *testing.T) {
	index := newHomonymIndex([]UpcomingTitle{
		{TMDBID: 1, Title: "Les Souvenirs", OriginalTitle: "メモリィズ"},
		{TMDBID: 2, Title: "Autre film", OriginalTitle: "Les souvenirs"},
		{TMDBID: 3, Title: "Les Souvenirs d'été", OriginalTitle: "Les Souvenirs d'été"},
		{TMDBID: 0, Title: "Les Souvenirs"},
	})
	_, exact := searchQueries("LES SOUVENIRS", SourceUGC)
	got := index.lookup(exact)
	if len(got) != 2 || got[0].TMDBID != 1 || got[1].TMDBID != 2 {
		t.Fatalf("homonyms=%+v", got)
	}
	_, memories := searchQueries("メモリィズ", SourceMK2)
	if got := index.lookup(memories); len(got) != 1 || got[0].TMDBID != 1 {
		t.Fatalf("original-title homonyms=%+v", got)
	}
}

func TestFinalizeCandidatesKeepsPinnedHomonyms(t *testing.T) {
	candidates := []Candidate{{ID: 1, Title: "A", Score: 1}, {ID: 2, Title: "B", Score: .99}, {ID: 3, Title: "C", Score: .98}, {ID: 4, Title: "D", Score: .97}, {ID: 5, Title: "E", Score: .96}, {ID: 6, Title: "F", Score: .95}, {ID: 7, Title: "G"}}
	got := finalizeCandidates(candidates, map[int64]bool{7: true})
	if len(got) != maxStoredCandidates || got[0].ID != 1 || got[3].ID != 4 || got[4].ID != 7 {
		t.Fatalf("candidates=%+v", got)
	}
	if got := finalizeCandidates(candidates, nil); len(got) != maxStoredCandidates || got[4].ID != 5 {
		t.Fatalf("unpinned candidates=%+v", got)
	}
}
