package enrichment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"messeances/api/internal/tmdb"
)

// batchMovies returns films the provider matches on their title and runtime.
func batchMovies(count int) ([]Movie, *fakeProvider) {
	provider := &fakeProvider{searchByQuery: map[string][]tmdb.Candidate{}, details: map[int64]tmdb.Details{}}
	movies := make([]Movie, count)
	for i := range movies {
		id, title := int64(i+1), fmt.Sprintf("Film %d", i+1)
		movies[i] = Movie{ProviderID: fmt.Sprintf("M%03d", i+1), Title: title, RuntimeMinutes: 90}
		provider.searchByQuery[title] = []tmdb.Candidate{{ID: id, Title: title}}
		provider.details[id] = claimFilm(id, title, title, 90, "2026-08-01")
	}
	return movies, provider
}

func TestMatcherPublishesInBatches(t *testing.T) {
	movies, provider := batchMovies(2*publicationBatchSize + 3)
	store := newMemoryStore()
	summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), movies)
	if err != nil || summary.Matched != len(movies) || summary.Failed != 0 || len(store.matches) != len(movies) || !slices.Equal(store.batches, []int{publicationBatchSize, publicationBatchSize, 3}) {
		t.Fatalf("summary=%+v batches=%v err=%v", summary, store.batches, err)
	}
}

// deadlineProvider ends the run while it matches a film, as its timeout does.
type deadlineProvider struct {
	*fakeProvider
	cancel context.CancelFunc
	after  int
}

func (p *deadlineProvider) Search(ctx context.Context, query string) ([]tmdb.Candidate, error) {
	if p.searches == p.after {
		p.cancel()
		return nil, ctx.Err()
	}
	return p.fakeProvider.Search(ctx, query)
}

// cancelledStore refuses writes under a finished context, as PostgreSQL does.
type cancelledStore struct{ *memoryStore }

func (s cancelledStore) Publish(ctx context.Context, items ...Publication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.memoryStore.Publish(ctx, items...)
}

func TestMatcherKeepsMatchesFoundBeforeTheDeadline(t *testing.T) {
	movies, films := batchMovies(5)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := cancelledStore{newMemoryStore()}
	summary, err := NewMatcher(store, &deadlineProvider{fakeProvider: films, cancel: cancel, after: 3}, func() time.Time { return matcherNow }).Run(ctx, movies)
	if !errors.Is(err, context.Canceled) || summary.Matched != 3 || store.publications != 3 {
		t.Fatalf("summary=%+v publications=%d err=%v", summary, store.publications, err)
	}
}

func TestMatcherPublishesTheRestOfARefusedBatch(t *testing.T) {
	for _, force := range []bool{false, true} {
		movies, provider := batchMovies(3)
		store := newMemoryStore()
		store.publishErrByID = map[string]error{"M002": ErrLocalMovieConflict}
		matcher := NewMatcher(store, provider, func() time.Time { return matcherNow })
		run := matcher.Run
		if force {
			run = matcher.ForceRun
		}
		summary, err := run(context.Background(), movies)
		if errors.Is(err, ErrLocalMovieConflict) != force || summary.Matched != 2 || summary.Failed != 1 || !slices.Equal(store.batches, []int{3, 1, 1, 1}) {
			t.Fatalf("force=%t summary=%+v batches=%v err=%v", force, summary, store.batches, err)
		}
	}
}

// Many cinemas list the same film: its expired metadata is fetched once, even
// while its publication waits.
func TestMatcherRefreshesWaitingMetadataOnce(t *testing.T) {
	store, provider := newMemoryStore(), &fakeProvider{details: map[int64]tmdb.Details{42: claimFilm(42, "Film", "Film", 90, "2026-08-01")}}
	movies := []Movie{}
	for _, id := range []string{"a", "b", "c"} {
		movies = append(movies, Movie{ProviderID: id, Title: "Film", RuntimeMinutes: 90})
		store.matches[id] = Match{Status: StatusMatched, MetadataMovieID: 42, Score: 1, NormalizedSourceTitle: "film", SourceRuntimeMinutes: 90}
	}
	store.metadata[42] = Metadata{ProviderMovieID: 42, RefreshAfter: matcherNow.Add(-time.Hour)}
	summary, err := NewMatcher(store, provider, func() time.Time { return matcherNow }).Run(context.Background(), movies)
	if err != nil || summary.Matched != 1 || summary.Reused != 2 || provider.detailCalls != 1 {
		t.Fatalf("summary=%+v calls=%d err=%v", summary, provider.detailCalls, err)
	}
}
