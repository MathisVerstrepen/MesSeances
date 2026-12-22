package enrichment

import (
	"context"
	"errors"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

// sourceTicketingcine links its films to TMDB.
const sourceTicketingcine = "ticketingcine"

const claimedID = int64(1449737)

var claimShowing = matcherNow.Add(30 * 24 * time.Hour)

func claimMovie(title string, runtime int, claimed int64) Movie {
	return Movie{SourceProvider: sourceTicketingcine, ProviderID: "PQLMD", Title: title, RuntimeMinutes: runtime, FirstShowingAt: claimShowing, SourceTMDBID: claimed}
}

func claimProvider(claim tmdb.Details, found ...tmdb.Details) *fakeProvider {
	provider := &fakeProvider{details: map[int64]tmdb.Details{claim.ID: claim}}
	for _, film := range found {
		provider.search = append(provider.search, tmdb.Candidate{ID: film.ID, Title: film.Title, OriginalTitle: film.OriginalTitle})
		provider.details[film.ID] = film
	}
	return provider
}

func claimFilm(id int64, title, original string, runtime int, release string) tmdb.Details {
	return tmdb.Details{ID: id, Title: title, OriginalTitle: original, Runtime: runtime, ReleaseDate: release, Genres: []string{}}
}

func TestMatcherSourceClaim(t *testing.T) {
	tests := []struct {
		name, title string
		runtime     int
		claim       tmdb.Details
		found       []tmdb.Details
		wantStatus  string
		wantID      int64
	}{
		{"title the search misses", "Dernier coup de chapeau", 40, claimFilm(claimedID, "Dernier coup de chapeau", "Dernier coup de chapeau", 40, "2026-11-18"), nil, StatusMatched, claimedID},
		{"original title only, runtime agrees", "Trop chaud !", 79, claimFilm(claimedID, "KlimaSeniorinnen", "KlimaSeniorinnen", 78, "2025-05-08"), nil, StatusMatched, claimedID},
		{"original title only, runtime differs", "Peppa fête Noël", 49, claimFilm(claimedID, "Festive Fun with Peppa", "Festive Fun with Peppa", 60, "2026-11-14"), nil, StatusReviewRequired, 0},
		{"original title only, unknown runtime", "Mon film", 90, claimFilm(claimedID, "Mein Film", "Mein Film", 0, ""), nil, StatusReviewRequired, 0},
		{"same title, unknown runtime", "Mon film", 90, claimFilm(claimedID, "Mon film", "Mon film", 0, ""), nil, StatusMatched, claimedID},
		{"same title, other runtime", "Pat et Mat", 40, claimFilm(claimedID, "Pat et Mat", "Pat & Mat", 80, "2016-02-03"), nil, StatusReviewRequired, 0},
		{"source without runtime", "Mon film", 0, claimFilm(claimedID, "Mon film", "Mon film", 95, "1966-09-09"), nil, StatusMatched, claimedID},
		{"duplicate TMDB entries", "La petite fanfare", 40, claimFilm(claimedID, "La petite fanfare", "La petite fanfare", 41, "2025-11-26"), []tmdb.Details{claimFilm(7, "La petite fanfare", "La petite fanfare", 41, "2025-11-26"), claimFilm(claimedID, "La petite fanfare", "La petite fanfare", 41, "2025-11-26")}, StatusMatched, claimedID},
		{"classic among homonyms", "Les Misérables", 210, claimFilm(claimedID, "Les Misérables", "Les Misérables", 210, "1958-03-12"), []tmdb.Details{claimFilm(7, "Les Misérables", "Les Misérables", 208, "1982-10-20"), claimFilm(claimedID, "Les Misérables", "Les Misérables", 210, "1958-03-12")}, StatusMatched, claimedID},
		// The search confirms its own title and runtime: the link names another
		// film of the director or a duplicate entry.
		{"search confirmed by runtime", "100 Litres", 88, claimFilm(claimedID, "200 litraa sahtia", "200 litraa sahtia", 0, ""), []tmdb.Details{claimFilm(7, "100 Litres", "100 litraa sahtia", 88, "2025-03-28")}, StatusMatched, 7},
		{"both confirmed by runtime", "Okinawa", 119, claimFilm(claimedID, "Okinawa 2", "Okinawa 2", 119, ""), []tmdb.Details{claimFilm(7, "Okinawa", "Takarajima", 119, "2025-09-19")}, StatusMatched, 7},
		// A lone homonym of unknown runtime yields to the confirmed link.
		{"unconfirmed homonym", "Weed Eaters", 81, claimFilm(claimedID, "The Weed Eaters", "The Weed Eaters", 81, "2026-04-30"), []tmdb.Details{claimFilm(7, "Weed Eaters", "Weed Eaters", 0, "2016-10-07")}, StatusMatched, claimedID},
		{"unconfirmed homonym and link", "Weed Eaters", 81, claimFilm(claimedID, "The Weed Eaters", "The Weed Eaters", 60, "2026-04-30"), []tmdb.Details{claimFilm(7, "Weed Eaters", "Weed Eaters", 0, "2016-10-07")}, StatusMatched, 7},
		// A live show keeps an administrator's review, with the link listed.
		{"live show", "Silent Night (Metropolitan Opera)", 180, claimFilm(claimedID, "The Metropolitan Opera 2026/27: Silent Night", "The Metropolitan Opera 2026/27: Silent Night", 180, "2026-09-20"), nil, StatusReviewRequired, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, provider := newMemoryStore(), claimProvider(test.claim, test.found...)
			_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{claimMovie(test.title, test.runtime, claimedID)})
			match := store.matches["PQLMD"]
			if err != nil || match.Status != test.wantStatus || match.MetadataMovieID != test.wantID {
				t.Fatalf("match=%+v err=%v", match, err)
			}
			listed := false
			for _, candidate := range match.Candidates {
				listed = listed || candidate.ID == claimedID
			}
			if !listed || match.Status == StatusMatched && (match.Score < .95 || match.Candidates[0].Score > match.Score) {
				t.Fatalf("match=%+v", match)
			}
			if err := validateMatch(match); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// An unresolved decision is evaluated again once when the provider links a TMDB
// movie it never weighed, before its retry date.
func TestMatcherWeighsNewSourceClaimOnce(t *testing.T) {
	stored := func(status, origin string) Match {
		return Match{SourceProvider: sourceTicketingcine, SourceMovieID: "PQLMD", MetadataProvider: ProviderTMDB, Status: status, NormalizedSourceTitle: "les horizons disparus", SourceRuntimeMinutes: 100, Candidates: []Candidate{}, EvaluatedAt: matcherNow.Add(-time.Hour), RetryAfter: matcherNow.Add(24 * time.Hour), DecisionOrigin: origin}
	}
	confirmed := claimFilm(claimedID, "Shifting Baselines", "Shifting Baselines", 100, "2026-07-23")
	contradicted := claimFilm(claimedID, "Shifting Baselines", "Shifting Baselines", 60, "2026-07-23")
	run := func(store *memoryStore, provider *fakeProvider, claimed int64) (Summary, error) {
		return NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{claimMovie("Les Horizons disparus", 100, claimed)})
	}

	for _, status := range []string{StatusUnmatched, StatusReviewRequired} {
		store, provider := newMemoryStore(), claimProvider(confirmed)
		store.matches["PQLMD"] = stored(status, DecisionOriginAutomatic)
		if summary, err := run(store, provider, claimedID); err != nil || summary.Matched != 1 || store.matches["PQLMD"].MetadataMovieID != claimedID || provider.detailCalls != 1 {
			t.Fatalf("%s: summary=%+v match=%+v calls=%d err=%v", status, summary, store.matches["PQLMD"], provider.detailCalls, err)
		}
	}

	store, provider := newMemoryStore(), claimProvider(contradicted)
	store.matches["PQLMD"] = stored(StatusUnmatched, DecisionOriginAutomatic)
	if summary, err := run(store, provider, claimedID); err != nil || summary.ReviewRequired != 1 || len(store.matches["PQLMD"].Candidates) != 1 {
		t.Fatalf("summary=%+v match=%+v err=%v", summary, store.matches["PQLMD"], err)
	}
	searches, calls := provider.searches, provider.detailCalls
	if summary, err := run(store, provider, claimedID); err != nil || summary.Reused != 1 || provider.searches != searches || provider.detailCalls != calls {
		t.Fatalf("weighed again: summary=%+v err=%v", summary, err)
	}

	// Nothing to weigh: no link, a movie TMDB deleted, an administrator's or an
	// automatic decision that stands.
	matched := stored(StatusMatched, DecisionOriginAutomatic)
	matched.MetadataMovieID, matched.Score = 7, .95
	for _, test := range []struct {
		name    string
		match   Match
		claimed int64
	}{
		{"no link", stored(StatusUnmatched, DecisionOriginAutomatic), 0},
		{"deleted movie", stored(StatusUnmatched, DecisionOriginAutomatic), 99},
		{"rejected", stored(StatusRejected, DecisionOriginAdmin), claimedID},
		{"unmatched by an administrator", stored(StatusUnmatched, DecisionOriginAdmin), claimedID},
		{"matched", matched, claimedID},
	} {
		store, provider := newMemoryStore(), claimProvider(confirmed)
		provider.detailErrByID = map[int64]error{99: tmdb.ErrNotFound}
		store.matches["PQLMD"] = test.match
		store.metadata[7] = Metadata{Provider: ProviderTMDB, ProviderMovieID: 7, Locale: LocaleFrench, RefreshAfter: matcherNow.Add(time.Hour)}
		if summary, err := run(store, provider, test.claimed); err != nil || summary.Reused != 1 || provider.searches != 0 || store.decisions+store.publications != 0 {
			t.Fatalf("%s: summary=%+v err=%v", test.name, summary, err)
		}
	}
}

func TestMatcherSourceClaimProviderFailures(t *testing.T) {
	failure := errors.New("temporary")
	for _, test := range []struct {
		name       string
		err        error
		wantStatus string
		wantErr    bool
	}{
		{"deleted", tmdb.ErrNotFound, StatusUnmatched, false},
		{"temporary", failure, StatusReviewRequired, false},
		{"stop", tmdb.ErrStop, "", true},
	} {
		store, provider := newMemoryStore(), claimProvider(claimFilm(claimedID, "Film", "Film", 90, ""))
		provider.detailErrByID = map[int64]error{claimedID: test.err}
		summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{claimMovie("Film", 90, claimedID)})
		if (err != nil) != test.wantErr || store.matches["PQLMD"].Status != test.wantStatus {
			t.Fatalf("%s: summary=%+v match=%+v err=%v", test.name, summary, store.matches["PQLMD"], err)
		}
		// A temporary failure is tried again at the next sync.
		if errors.Is(test.err, failure) && (summary.Failed != 1 || store.matches["PQLMD"].RetryAfter.After(matcherNow)) {
			t.Fatalf("%s: summary=%+v match=%+v", test.name, summary, store.matches["PQLMD"])
		}
	}
	// An existing decision is kept when only its new link cannot be read.
	store, provider := newMemoryStore(), claimProvider(claimFilm(claimedID, "Film", "Film", 90, ""))
	provider.detailErrByID = map[int64]error{claimedID: failure}
	store.matches["PQLMD"] = Match{Status: StatusUnmatched, NormalizedSourceTitle: "film", SourceRuntimeMinutes: 90, RetryAfter: matcherNow.Add(time.Hour), DecisionOrigin: DecisionOriginAutomatic}
	if summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{claimMovie("Film", 90, claimedID)}); err != nil || summary.Failed != 1 || store.decisions != 0 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}

// An AlloCiné ID names the TMDB movie other providers matched to it.
func TestMatcherAllocineClaim(t *testing.T) {
	const allocineID = "1000014027"
	for _, test := range []struct {
		name, title string
		runtime     int
		claim       tmdb.Details
		wantStatus  string
	}{
		{"same title, programme runtime", "TIMIOCHE", 41, claimFilm(claimedID, "Timioche", "The Snail and the Whale", 23, "2024-12-25"), StatusMatched},
		{"other title, same runtime", "SPIDER MAN BRAND NEW BRAND NEW DAY", 152, claimFilm(claimedID, "Spider-Man : Brand New Day", "Spider-Man: Brand New Day", 150, "2026-07-29"), StatusMatched},
		{"reused ID of the previous film", "AVENGERS DOOMSDAY", 186, claimFilm(claimedID, "Avengers : Endgame", "Avengers: Endgame", 181, "2019-04-24"), StatusReviewRequired},
		{"other title, unknown runtime", "AVENGERS DOOMSDAY", 0, claimFilm(claimedID, "Avengers : Endgame", "Avengers: Endgame", 181, "2019-04-24"), StatusReviewRequired},
	} {
		store, provider := newMemoryStore(), claimProvider(test.claim)
		store.allocine = map[string]int64{allocineID: claimedID}
		movie := claimMovie(test.title, test.runtime, 0)
		movie.SourceAllocineID = allocineID
		_, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{movie})
		if match := store.matches["PQLMD"]; err != nil || match.Status != test.wantStatus || test.wantStatus == StatusMatched && match.MetadataMovieID != claimedID {
			t.Fatalf("%s: match=%+v err=%v", test.name, match, err)
		}
	}

	// The provider's own TMDB link goes first, an ID nobody matched claims
	// nothing, and nothing is loaded without an ID.
	store, provider := newMemoryStore(), claimProvider(claimFilm(claimedID, "Film", "Film", 90, ""))
	provider.details[7] = claimFilm(7, "Autre", "Autre", 200, "")
	store.allocine = map[string]int64{allocineID: 7}
	linked, unknown := claimMovie("Film", 90, claimedID), claimMovie("Film", 90, 0)
	linked.SourceAllocineID = allocineID
	unknown.ProviderID, unknown.SourceAllocineID = "OTHER", "12"
	if _, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), []Movie{linked, unknown}); err != nil || store.matches["PQLMD"].MetadataMovieID != claimedID || store.matches["OTHER"].Status != StatusUnmatched {
		t.Fatalf("matches=%+v err=%v", store.matches, err)
	}
	store.allocineLoads = 0
	if _, err := NewMatcher(store, provider, nil).Run(context.Background(), []Movie{claimMovie("Film", 90, 0)}); err != nil || store.allocineLoads != 0 {
		t.Fatalf("loads=%d err=%v", store.allocineLoads, err)
	}
}
