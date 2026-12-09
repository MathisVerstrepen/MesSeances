package enrichment

import (
	"context"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

// sourceScare is a generic connector provider without an enrichment constant.
const sourceScare = "scare"

var unknownRuntimeShowing = time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)

const (
	fatherlandShortID = int64(1802918)
	fatherlandFilmID  = int64(1437696)
)

func fatherlandMovie() Movie {
	return Movie{SourceProvider: sourceScare, ProviderID: "8368801-3555", Title: "FATHERLAND", RuntimeMinutes: 0, FirstShowingAt: unknownRuntimeShowing}
}

// fatherlandProvider reproduces the TMDB search for « Fatherland »: a recent
// 4-minute short and older feature films, without the 2026 feature.
func fatherlandProvider() *fakeProvider {
	provider := &fakeProvider{details: map[int64]tmdb.Details{}}
	for _, film := range []struct {
		id      int64
		runtime int
		release string
	}{{fatherlandShortID, 4, "2026-08-03"}, {11248, 96, "1994-11-26"}, {129455, 111, "1987-01-01"}, {407959, 70, "2016-02-11"}} {
		provider.search = append(provider.search, tmdb.Candidate{ID: film.id, Title: "Fatherland", OriginalTitle: "Fatherland", ReleaseDate: film.release})
		provider.details[film.id] = tmdb.Details{ID: film.id, Title: "Fatherland", OriginalTitle: "Fatherland", ReleaseDate: film.release, Runtime: film.runtime, Genres: []string{}}
	}
	provider.details[fatherlandFilmID] = tmdb.Details{ID: fatherlandFilmID, Title: "Fatherland", OriginalTitle: "Ojczyzna", ReleaseDate: "2026-06-19", Runtime: 82, Genres: []string{}}
	return provider
}

func fatherlandPeers() []ReusableMetadataMatch {
	return []ReusableMetadataMatch{
		{SourceProvider: SourceUGC, NormalizedSourceTitle: "fatherland", SourceRuntimeMinutes: 82, MetadataMovieID: fatherlandFilmID, Score: 1},
		{SourceProvider: SourceMK2, NormalizedSourceTitle: "fatherland", SourceRuntimeMinutes: 82, MetadataMovieID: fatherlandFilmID, Score: .98},
	}
}

func TestMatcherUnknownSourceRuntimeNoLongerFavorsShortFilms(t *testing.T) {
	store, provider := newMemoryStore(), fatherlandProvider()
	summary, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{fatherlandMovie()})
	match := store.matches["8368801-3555"]
	if err != nil || summary.ReviewRequired != 1 || match.Status != StatusReviewRequired || len(match.Candidates) != 4 {
		t.Fatalf("summary=%+v match=%+v err=%v", summary, match, err)
	}
	for _, candidate := range match.Candidates {
		if candidate.Score != .90 || candidate.Runtime == 0 {
			t.Fatalf("candidate=%+v", candidate)
		}
	}
}

func TestMatcherSoleCandidateForSourceWithoutRuntime(t *testing.T) {
	tests := []struct {
		name          string
		sourceRuntime int
		runtime       int
		release       string
		wantStatus    string
	}{
		{"feature", 0, 95, "2026-10-01", StatusMatched},
		{"unknown runtimes", 0, 0, "2026-10-01", StatusMatched},
		{"undated feature", 0, 95, "", StatusMatched},
		{"programme of shorts", 0, 26, "2025-10-01", StatusMatched},
		{"short film", 0, 19, "2026-10-01", StatusReviewRequired},
		{"much older film", 0, 95, "1990-05-02", StatusReviewRequired},
		{"known source runtime keeps the TMDB fallback", 95, 0, "1990-05-02", StatusMatched},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newMemoryStore()
			provider := &fakeProvider{
				search:  []tmdb.Candidate{{ID: 1, Title: "Film", OriginalTitle: "Film"}},
				details: map[int64]tmdb.Details{1: {ID: 1, Title: "Film", OriginalTitle: "Film", ReleaseDate: test.release, Runtime: test.runtime, Genres: []string{}}},
			}
			_, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{{SourceProvider: sourceScare, ProviderID: "1-1", Title: "Film", RuntimeMinutes: test.sourceRuntime, FirstShowingAt: unknownRuntimeShowing}})
			if match := store.matches["1-1"]; err != nil || match.Status != test.wantStatus {
				t.Fatalf("match=%+v err=%v", match, err)
			}
		})
	}
}

func TestMatcherSourceWithoutRuntimeAdoptsOtherProvidersConsensus(t *testing.T) {
	tests := []struct {
		name       string
		peers      []ReusableMetadataMatch
		upcoming   []UpcomingTitle
		wantStatus string
		wantID     int64
		searches   int
	}{
		{"consensus", fatherlandPeers(), nil, StatusMatched, fatherlandFilmID, 0},
		{"same provider ignored", []ReusableMetadataMatch{{SourceProvider: sourceScare, NormalizedSourceTitle: "fatherland", SourceRuntimeMinutes: 82, MetadataMovieID: fatherlandFilmID, Score: 1}}, nil, StatusReviewRequired, 0, 1},
		{"disagreement", append(fatherlandPeers(), ReusableMetadataMatch{SourceProvider: SourcePathe, NormalizedSourceTitle: "fatherland", SourceRuntimeMinutes: 96, MetadataMovieID: 11248, Score: 1}), nil, StatusReviewRequired, 0, 1},
		{"unweighed upcoming homonym", fatherlandPeers(), []UpcomingTitle{{TMDBID: 9, Title: "Fatherland", OriginalTitle: "Fatherland", FrenchReleaseDate: "2027-02-03"}}, StatusReviewRequired, 0, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, provider := newMemoryStore(), fatherlandProvider()
			store.peers, store.upcoming = test.peers, test.upcoming
			provider.details[9] = tmdb.Details{ID: 9, Title: "Fatherland", OriginalTitle: "Fatherland", Runtime: 0, Genres: []string{}}
			_, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{fatherlandMovie()})
			match := store.matches["8368801-3555"]
			if err != nil || match.Status != test.wantStatus || match.MetadataMovieID != test.wantID || provider.searches != test.searches || store.peerLoads != 1 || !store.peersSince.Equal(homonymNow.Add(-peerRuntimeLookback)) {
				t.Fatalf("match=%+v searches=%d loads=%d since=%s err=%v", match, provider.searches, store.peerLoads, store.peersSince, err)
			}
		})
	}
}

func TestMatcherReevaluatesShortFilmMatchContradictedByOtherProviders(t *testing.T) {
	for _, origin := range []string{DecisionOriginAutomatic, DecisionOriginAdmin} {
		t.Run(origin, func(t *testing.T) {
			store, provider := newMemoryStore(), fatherlandProvider()
			store.peers = fatherlandPeers()
			store.matches["8368801-3555"] = Match{SourceProvider: sourceScare, SourceMovieID: "8368801-3555", MetadataProvider: ProviderTMDB, Status: StatusMatched, MetadataMovieID: fatherlandShortID, Score: .96, NormalizedSourceTitle: "fatherland", SourceRuntimeMinutes: 0, Candidates: []Candidate{{ID: fatherlandShortID, Title: "Fatherland", Runtime: 4, Score: .96}}, EvaluatedAt: homonymNow.Add(-24 * time.Hour), RetryAfter: homonymNow.Add(29 * 24 * time.Hour), DecisionOrigin: origin}
			store.metadata[fatherlandShortID] = Metadata{Provider: ProviderTMDB, ProviderMovieID: fatherlandShortID, Locale: LocaleFrench, ProviderTitle: "Fatherland", LocalizedTitle: "Fatherland", RuntimeMinutes: 4, Genres: []string{}, FetchedAt: homonymNow, RefreshAfter: homonymNow.Add(24 * time.Hour)}
			matcher := NewMatcher(store, provider, func() time.Time { return homonymNow })
			summary, err := matcher.Run(context.Background(), []Movie{fatherlandMovie()})
			match := store.matches["8368801-3555"]
			if origin == DecisionOriginAdmin {
				if err != nil || summary.Reused != 1 || match.MetadataMovieID != fatherlandShortID || store.publications != 0 {
					t.Fatalf("admin decision changed: summary=%+v match=%+v err=%v", summary, match, err)
				}
				return
			}
			if err != nil || summary.Matched != 1 || match.MetadataMovieID != fatherlandFilmID || match.DecisionOrigin != DecisionOriginAutomatic || provider.searches != 0 {
				t.Fatalf("summary=%+v match=%+v searches=%d err=%v", summary, match, provider.searches, err)
			}
			publications := store.publications
			summary, err = matcher.Run(context.Background(), []Movie{fatherlandMovie()})
			if err != nil || summary.Reused != 1 || store.publications != publications {
				t.Fatalf("adopted match evaluated again: summary=%+v err=%v", summary, err)
			}
		})
	}
}

func TestMatcherLoadsOtherProvidersOnlyForSourcesWithoutRuntime(t *testing.T) {
	store := newMemoryStore()
	provider := &fakeProvider{details: map[int64]tmdb.Details{}}
	if _, err := NewMatcher(store, provider, func() time.Time { return homonymNow }).Run(context.Background(), []Movie{{ProviderID: "10", Title: "Film", RuntimeMinutes: 90}}); err != nil || store.peerLoads != 0 {
		t.Fatalf("peer loads=%d err=%v", store.peerLoads, err)
	}
}

func TestPeerIndexConsensus(t *testing.T) {
	index := newPeerIndex([]ReusableMetadataMatch{
		{SourceProvider: SourceKinepolis, NormalizedSourceTitle: "avant premiere film", SourceRuntimeMinutes: 100, MetadataMovieID: 1, Score: .97},
		{SourceProvider: SourceUGC, NormalizedSourceTitle: "film", SourceRuntimeMinutes: 101, MetadataMovieID: 1, Score: .99},
		{SourceProvider: SourcePathe, NormalizedSourceTitle: "film", SourceRuntimeMinutes: 0, MetadataMovieID: 2, Score: 1},
		{SourceProvider: SourceCGR, NormalizedSourceTitle: "autre", SourceRuntimeMinutes: 90, MetadataMovieID: 3, Score: 1},
	})
	if got := index.consensus(sourceScare, "film"); got == nil || got.MetadataMovieID != 1 || got.Score != .99 {
		t.Fatalf("consensus=%+v", got)
	}
	if got := index.consensus(sourceScare, ""); got != nil {
		t.Fatalf("empty title consensus=%+v", got)
	}
	if got := index.consensus(sourceScare, "inconnu"); got != nil {
		t.Fatalf("unknown title consensus=%+v", got)
	}
	if got := peerIndex(nil).consensus(sourceScare, "film"); got != nil {
		t.Fatalf("unloaded consensus=%+v", got)
	}
}
