package schedule

import (
	"strings"
	"testing"
	"time"
)

func TestCinemaSiteIdentitiesAndURLs(t *testing.T) {
	for _, test := range []struct {
		kind, value string
		valid       bool
	}{
		{"theater", "cosmograph", true}, {"theater", "lepalace-martigues", true}, {"theater", "Cosmograph", false}, {"theater", "cosmograph-", false}, {"theater", strings.Repeat("a", 33), false},
		{"movie", "cosmograph-la-bola-negra", true}, {"movie", "cosmograph-28-ans-plus-tard", true}, {"movie", "cosmograph", false}, {"movie", "cosmograph-a--b", false}, {"movie", "cosmograph-" + strings.Repeat("a", 120), false},
		{"showing", "lepalace-martigues-108569", true}, {"showing", "lepalace-martigues-0108569", false}, {"showing", "lepalace-martigues-", false}, {"showing", "108569", false},
		{"other", "cosmograph", false},
	} {
		if got := ValidCinemaSiteIdentity(test.kind, test.value); got != test.valid {
			t.Fatalf("%s %q valid=%t", test.kind, test.value, got)
		}
	}
	if recordProvider("", "cinemasites-cosmograph") != ProviderCinemaSites {
		t.Fatal("identity prefix resolution")
	}
	for _, test := range []struct {
		theater, showing, raw string
		valid                 bool
	}{
		{"lepalace-martigues", "lepalace-martigues-108569", "https://www.cinema-lepalace.com/reservation/108569", true},
		{"lepalace-martigues", "lepalace-martigues-108569", "https://www.cinema-lepalace.com/reservation/108570", false},
		{"lepalace-martigues", "lepalace-martigues-108569", "http://www.cinema-lepalace.com/reservation/108569", false},
		{"lepalace-martigues", "lepalace-martigues-108569", "", false},
		{"cosmograph", "cosmograph-2026122312101", "", true},
		{"cosmograph", "cosmograph-2026122312101", "https://www.american-cosmograph.fr/", false},
		{"cosmograph", "lepalace-martigues-108569", "", false},
	} {
		if got := validBookingURL(ProviderCinemaSites, test.raw, test.showing, test.theater); got != test.valid {
			t.Fatalf("%+v valid=%t", test, got)
		}
	}
}

func TestCinemaSiteShowingRule(t *testing.T) {
	start := time.Date(2026, 12, 23, 11, 10, 0, 0, time.UTC)
	theater := TheaterRecord{ProviderID: "cosmograph"}
	valid := ShowtimeRecord{ProviderShowingID: "cosmograph-2026122312101", Movie: MovieRecord{ProviderID: "cosmograph-la-bola-negra"}, StartTime: start, EndTime: start}
	if ok, err := cinemaSiteShowingRule(valid, theater, false); err != nil || !ok {
		t.Fatalf("valid showing ok=%t err=%v", ok, err)
	}
	showing, movie, early := valid, valid, valid
	showing.ProviderShowingID, movie.Movie.ProviderID, early.EndTime = "autre-1", "autre-film", start.Add(-time.Minute)
	for _, s := range []ShowtimeRecord{showing, movie} {
		if _, err := cinemaSiteShowingRule(s, theater, true); err == nil {
			t.Fatalf("foreign record accepted: %+v", s)
		}
	}
	if ok, _ := cinemaSiteShowingRule(early, theater, true); ok {
		t.Fatal("end before start accepted")
	}
}
