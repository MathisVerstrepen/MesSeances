package accounts

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestTheaterFollowValidation(t *testing.T) {
	s := &Service{}
	for _, revision := range []string{"", "00", "01", "-1", "+1", "1.0", " 1", "18014398509481983", "9223372036854775808"} {
		if _, err := s.SaveTheaterFollows(t.Context(), "", "owner", revision, []string{"ugc-1"}, true); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("revision %q: %v", revision, err)
		}
	}
	for _, ids := range [][]string{nil, {}, {""}, {"-ugc"}, {"ugc/1"}, {"ugc.1"}, {"ugc 1"}, {"é"}, {strings.Repeat("a", 129)}, {"ugc-1", "ugc-1"}, {"ugc-1", ""}, make([]string, maxTheaterPreferences+1)} {
		if _, err := s.SaveTheaterFollows(t.Context(), "", "owner", "0", ids, false); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("ids %q: %v", ids, err)
		}
	}
	// The revision sums the selection and hidden-list revisions.
	for _, revision := range []string{"0", "1", "9007199254740991", strconv.FormatInt(2*maxTheaterPreferenceRevision, 10)} {
		for _, ids := range [][]string{{"ugc-1"}, {"Unknown_Z", "ugc-1"}, {strings.Repeat("a", 128)}} {
			if _, err := s.SaveTheaterFollows(t.Context(), "", "owner", revision, ids, true); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("valid input: %v", err)
			}
		}
	}
}
