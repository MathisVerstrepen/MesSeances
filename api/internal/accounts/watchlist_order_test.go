package accounts

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestWatchlistOrderInputBounds(t *testing.T) {
	// Syntax must fail before accessing quota/storage.
	s := &Service{}
	for _, mode := range []string{"", "List", "TAGS", "list ", "grouped", "\xff"} {
		if _, err := s.SaveWatchlistOrder(t.Context(), "", "owner", "0", mode, nil, true); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid view accepted", err)
		}
	}
	for _, slug := range []string{"", "film-0", "film-01", "film-1 ", " film-1", "film-", "film-x", "film-12345678901234567890", "1", "https://evil.example", "\xff"} {
		if _, err := s.SaveWatchlistOrder(t.Context(), "", "owner", "0", "list", []string{"film-2", slug}, true); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid slug %q accepted: %v", slug, err)
		}
	}
	if _, err := s.SaveWatchlistOrder(t.Context(), "", "owner", "0", "list", []string{"film-1", "film-2", "film-1"}, true); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("duplicate slug accepted", err)
	}
	tooMany := make([]string, maxWatchlistItems+1)
	for i := range tooMany {
		tooMany[i] = "film-" + strconv.Itoa(i+1)
	}
	if _, err := s.SaveWatchlistOrder(t.Context(), "", "owner", "0", "list", tooMany, true); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("unbounded order accepted", err)
	}
	for _, revision := range []string{"", "01", "-1", " 1", "9007199254740992"} {
		if _, err := s.SaveWatchlistOrder(t.Context(), "", "owner", revision, "tags", nil, true); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid order revision accepted", err)
		}
	}
	if _, err := s.SaveWatchlistSort(t.Context(), "", "owner", "0", "Custom"); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("custom sort alias accepted", err)
	}
}

func TestWatchlistOrderDTOBoundaries(t *testing.T) {
	position := 0
	for _, item := range []WatchlistItem{{TagIDs: []string{}}, {TagIDs: []string{}, ListPosition: &position, TagsPosition: &position}} {
		data, err := json.Marshal(WatchlistView{SortOrder: "custom", Items: []WatchlistItem{item}})
		if err != nil || !strings.Contains(string(data), `"custom_order_shared":false`) {
			t.Fatal("sharing flag must always be present", err)
		}
		positioned := strings.Contains(string(data), `"list_position":0`) && strings.Contains(string(data), `"tags_position":0`)
		if positioned != (item.ListPosition != nil) || (item.ListPosition == nil && strings.Contains(string(data), "_position")) {
			t.Fatal("positions must be numbers when stored and omitted otherwise", string(data))
		}
	}
	for _, value := range []any{WatchlistMovie{}, WatchlistSearchView{}, WatchlistTag{}} {
		data, err := json.Marshal(value)
		if err != nil || strings.Contains(string(data), "position") || strings.Contains(string(data), "custom_order") {
			t.Fatal("custom order leaked outside private snapshot", err)
		}
	}
}
