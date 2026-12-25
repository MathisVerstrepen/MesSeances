package enrichment

import (
	"context"
	"errors"
	"testing"

	"messeances/api/internal/tmdb"
)

type localMovieMemoryStore struct {
	groups         []LocalMovieGroup
	merged         []LocalMovieSource
	primary        LocalMovieSource
	addedMembers   []LocalMovieSource
	addedMembersID int64
	unmerge        int64
	mergeTarget    int64
	mergeSources   []int64
}

func (s *localMovieMemoryStore) LocalMovieGroups(context.Context, int, int) ([]LocalMovieGroup, error) {
	return s.groups, nil
}
func (s *localMovieMemoryStore) MergeLocalMovies(_ context.Context, members []LocalMovieSource, primary LocalMovieSource) (LocalMovieGroup, error) {
	s.merged, s.primary = members, primary
	return LocalMovieGroup{ID: 7, Primary: primary, Members: []LocalMovieMember{{LocalMovieSource: members[0], Available: true}, {LocalMovieSource: members[1], Available: true}}}, nil
}
func (s *localMovieMemoryStore) AddLocalMovieMembers(_ context.Context, id int64, members []LocalMovieSource) error {
	s.addedMembersID, s.addedMembers = id, members
	return nil
}
func (s *localMovieMemoryStore) UnmergeLocalMovie(_ context.Context, id int64) error {
	s.unmerge = id
	return nil
}
func (s *localMovieMemoryStore) MergeLocalMovieGroups(_ context.Context, target int64, sources []int64) error {
	s.mergeTarget, s.mergeSources = target, sources
	return nil
}

func TestLocalMovieServiceValidatesGroupMerge(t *testing.T) {
	tooMany := make([]string, MaxMergedLocalMovieGroups+1)
	for index := range tooMany {
		tooMany[index] = LocalMovieID(int64(index + 10))
	}
	tests := []struct {
		name    string
		target  string
		sources []string
	}{
		{name: "invalid target", target: "local-film-01", sources: []string{"local-film-2"}},
		{name: "empty", target: "local-film-1"},
		{name: "invalid source", target: "local-film-1", sources: []string{"ugc-film-2"}},
		{name: "target as source", target: "local-film-1", sources: []string{"local-film-2", "local-film-1"}},
		{name: "duplicate source", target: "local-film-1", sources: []string{"local-film-2", "local-film-2"}},
		{name: "too many", target: "local-film-1", sources: tooMany},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &localMovieMemoryStore{}
			err := NewLocalMovieService(store).MergeGroups(context.Background(), test.target, test.sources)
			if !errors.Is(err, ErrLocalMovieInvalid) || store.mergeTarget != 0 {
				t.Fatalf("target=%d error=%v", store.mergeTarget, err)
			}
		})
	}
	store := &localMovieMemoryStore{}
	if err := NewLocalMovieService(store).MergeGroups(context.Background(), "local-film-1", []string{"local-film-3", "local-film-2"}); err != nil || store.mergeTarget != 1 || len(store.mergeSources) != 2 || store.mergeSources[0] != 3 || store.mergeSources[1] != 2 {
		t.Fatalf("target=%d sources=%v error=%v", store.mergeTarget, store.mergeSources, err)
	}
}

func TestLocalMovieServiceValidatesMerge(t *testing.T) {
	ugc := LocalMovieSource{SourceProvider: SourceUGC, SourceMovieID: "10"}
	kinepolis := LocalMovieSource{SourceProvider: SourceKinepolis, SourceMovieID: "HO0001"}
	pathe := LocalMovieSource{SourceProvider: SourcePathe, SourceMovieID: "film-a"}
	tests := []struct {
		name    string
		members []LocalMovieSource
		primary LocalMovieSource
	}{
		{"too few", []LocalMovieSource{ugc}, ugc},
		{"duplicate", []LocalMovieSource{ugc, ugc}, ugc},
		{"primary outside members", []LocalMovieSource{ugc, kinepolis}, LocalMovieSource{SourceProvider: SourceUGC, SourceMovieID: "11"}},
		{"invalid member", []LocalMovieSource{ugc, {SourceProvider: SourceKinepolis, SourceMovieID: "bad id"}}, ugc},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &localMovieMemoryStore{}
			_, err := NewLocalMovieService(store).Merge(context.Background(), test.members, test.primary)
			if !errors.Is(err, ErrLocalMovieInvalid) || store.merged != nil {
				t.Fatalf("merged=%v error=%v", store.merged, err)
			}
		})
	}
	store := &localMovieMemoryStore{}
	group, err := NewLocalMovieService(store).Merge(context.Background(), []LocalMovieSource{ugc, kinepolis}, kinepolis)
	if err != nil || group.LocalMovieID != "local-film-7" || group.MetadataSource == nil || *group.MetadataSource != kinepolis {
		t.Fatalf("group=%+v error=%v", group, err)
	}
	if err := validateLocalMovieMerge([]LocalMovieSource{ugc, pathe}, pathe); err != nil {
		t.Fatalf("valid Pathé local movie member rejected: %v", err)
	}
}

func TestLocalMovieServiceIDsAndFallback(t *testing.T) {
	for _, invalid := range []string{"", "local-film-0", "local-film--1", "local-film-01", "ugc-film-1"} {
		if _, err := ParseLocalMovieID(invalid); !errors.Is(err, ErrLocalMovieInvalid) {
			t.Fatalf("value=%q error=%v", invalid, err)
		}
	}
	primary := LocalMovieSource{SourceProvider: SourceUGC, SourceMovieID: "10"}
	fallback := LocalMovieSource{SourceProvider: SourceKinepolis, SourceMovieID: "A1"}
	store := &localMovieMemoryStore{groups: []LocalMovieGroup{{ID: 9, Primary: primary, Members: []LocalMovieMember{{LocalMovieSource: fallback, Available: true}, {LocalMovieSource: primary}}}}}
	groups, err := NewLocalMovieService(store).Groups(context.Background(), 20, 0)
	if err != nil || len(groups) != 1 || groups[0].LocalMovieID != "local-film-9" || groups[0].MetadataSource == nil || *groups[0].MetadataSource != fallback {
		t.Fatalf("groups=%+v error=%v", groups, err)
	}
	if err := NewLocalMovieService(store).Unmerge(context.Background(), "local-film-9"); err != nil || store.unmerge != 9 {
		t.Fatalf("unmerge=%d error=%v", store.unmerge, err)
	}
}

func TestLocalMovieServiceValidatesAddedMembers(t *testing.T) {
	ugc := LocalMovieSource{SourceProvider: SourceUGC, SourceMovieID: "10"}
	kinepolis := LocalMovieSource{SourceProvider: SourceKinepolis, SourceMovieID: "HO0001"}
	tests := []struct {
		name    string
		groupID string
		members []LocalMovieSource
	}{
		{name: "invalid group ID", groupID: "local-film-01", members: []LocalMovieSource{ugc}},
		{name: "empty", groupID: "local-film-7"},
		{name: "duplicate", groupID: "local-film-7", members: []LocalMovieSource{ugc, ugc}},
		{name: "invalid member", groupID: "local-film-7", members: []LocalMovieSource{{SourceProvider: SourceKinepolis, SourceMovieID: "bad id"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &localMovieMemoryStore{}
			err := NewLocalMovieService(store).AddMembers(context.Background(), test.groupID, test.members)
			if !errors.Is(err, ErrLocalMovieInvalid) || store.addedMembers != nil {
				t.Fatalf("added=%v error=%v", store.addedMembers, err)
			}
		})
	}

	members := []LocalMovieSource{ugc, kinepolis}
	store := &localMovieMemoryStore{}
	if err := NewLocalMovieService(store).AddMembers(context.Background(), "local-film-7", members); err != nil || store.addedMembersID != 7 || len(store.addedMembers) != 2 {
		t.Fatalf("id=%d members=%+v error=%v", store.addedMembersID, store.addedMembers, err)
	}
	members[0].SourceMovieID = "changed"
	if store.addedMembers[0] != ugc {
		t.Fatalf("store members share caller backing array: %+v", store.addedMembers)
	}
}

func TestReviewServiceMatchGroup(t *testing.T) {
	store := &reviewStoreStub{}
	provider := &reviewProviderStub{details: tmdb.Details{ID: 42, Title: "Film", OriginalTitle: "Film", Runtime: 40}}
	service := NewReviewService(store, provider, nil)
	for _, test := range []struct {
		group  string
		tmdbID int64
	}{{"7", 42}, {"local-film-0", 42}, {"local-film-7", 0}} {
		if err := service.MatchGroup(context.Background(), test.group, test.tmdbID); !errors.Is(err, ErrLocalMovieInvalid) || provider.calls != 0 {
			t.Fatalf("group=%q tmdb=%d calls=%d err=%v", test.group, test.tmdbID, provider.calls, err)
		}
	}
	if err := service.MatchGroup(context.Background(), "local-film-7", 43); err == nil || store.matchedGroupID != 0 {
		t.Fatalf("mismatched details group=%d err=%v", store.matchedGroupID, err)
	}
	if err := service.MatchGroup(context.Background(), "local-film-7", 42); err != nil || store.matchedGroupID != 7 || store.approved.ProviderMovieID != 42 {
		t.Fatalf("group=%d metadata=%+v err=%v", store.matchedGroupID, store.approved, err)
	}
	if err := NewReviewService(store, nil, nil).MatchGroup(context.Background(), "local-film-7", 42); !errors.Is(err, ErrReviewUnavailable) {
		t.Fatalf("missing provider err=%v", err)
	}
}
