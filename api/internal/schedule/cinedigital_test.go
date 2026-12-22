package schedule

import (
	"testing"
	"time"
)

func TestCinedigitalIdentitiesAndURLs(t *testing.T) {
	for _, test := range []struct {
		kind, value string
		valid       bool
	}{
		{"theater", "parisleciney", true}, {"theater", "18paris", false}, {"theater", "Paris", false}, {"theater", "paris-ney", false}, {"theater", "pa", false},
		{"movie", "parisleciney-41", true}, {"movie", "parisleciney-041", false}, {"movie", "41", false},
		{"showing", "parisleciney-90", true}, {"showing", "parisleciney-", false}, {"showing", "parisleciney-90-1", false},
		{"other", "parisleciney", false},
	} {
		if got := ValidCinedigitalIdentity(test.kind, test.value); got != test.valid {
			t.Fatalf("%s %q valid=%t", test.kind, test.value, got)
		}
	}
	if recordProvider("", "cinedigital-parisleciney") != ProviderCinedigital {
		t.Fatal("identity prefix resolution")
	}
	valid := CinedigitalBookingURL("parisleciney", "41", "90")
	if valid != "https://parisleciney.cine.boutique/media/41?showId=90" {
		t.Fatal(valid)
	}
	for raw, want := range map[string]bool{
		"": true, valid: true, valid + "1": false, valid + "#x": false,
		"http://parisleciney.cine.boutique/media/41?showId=90":     false,
		"https://autrecinema.cine.boutique/media/41?showId=90":     false,
		"https://parisleciney.cine.boutique/media/x/41?showId=90":  false,
		"https://parisleciney.cine.boutique/media/?showId=90":      false,
		"https://parisleciney.cine.boutique/media/41?showId=91":    false,
		"https://parisleciney.cine.boutique/media/41":              false,
		"https://parisleciney.cine.boutique:443/media/41?showId=9": false,
	} {
		if got := cinedigitalBooking(raw, "parisleciney-90", "parisleciney"); got != want {
			t.Fatalf("%q valid=%t", raw, got)
		}
	}
	if cinedigitalBooking("", "autrecinema-90", "parisleciney") {
		t.Fatal("showing of another cinema accepted")
	}
	const image = "/1a/1a2b3c4d-1111-2222-3333-444455556666.jpeg"
	for raw, want := range map[string]bool{
		"https://cinemedia.cine.digital/medias/1" + image:       true,
		"https://parisleciney.cineoffice.fr/img" + image:        true,
		"http://parisleciney.cineoffice.fr/img" + image:         false,
		"https://parisleciney.cineoffice.fr/vad" + image:        false,
		"https://parisleciney.cineoffice.fr/img" + image + "?x": false,
		"https://cineoffice.fr/img" + image:                     false,
	} {
		if got := ValidCinedigitalPosterURL(raw); got != want {
			t.Fatalf("%q poster=%t", raw, got)
		}
	}
}

func TestCinedigitalShowingAndVersionRules(t *testing.T) {
	start := time.Date(2026, 12, 26, 19, 0, 0, 0, time.UTC)
	theater := TheaterRecord{ProviderID: "parisleciney"}
	valid := ShowtimeRecord{ProviderShowingID: "parisleciney-90", Movie: MovieRecord{ProviderID: "parisleciney-41"}, BookingURL: CinedigitalBookingURL("parisleciney", "41", "90"), StartTime: start, FirstPartDurationMinutes: 5, EndTime: start.Add(5 * time.Minute)}
	if ok, err := cinedigitalShowingRule(valid, theater, false); err != nil || !ok {
		t.Fatalf("valid showing ok=%t err=%v", ok, err)
	}
	for name, change := range map[string]func(*ShowtimeRecord){
		"cinema":       func(s *ShowtimeRecord) { s.ProviderShowingID = "autrecinema-90" },
		"film cinema":  func(s *ShowtimeRecord) { s.Movie.ProviderID = "autrecinema-41" },
		"film booking": func(s *ShowtimeRecord) { s.BookingURL = CinedigitalBookingURL("parisleciney", "42", "90") },
	} {
		s := valid
		change(&s)
		if _, err := cinedigitalShowingRule(s, theater, true); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	short := valid
	short.EndTime = start.Add(4 * time.Minute)
	if ok, _ := cinedigitalShowingRule(short, theater, true); ok {
		t.Fatal("end before the film accepted")
	}
	if silent, unknown, err := cinedigitalVersionRule(ShowtimeRecord{ProviderVersion: "VERSION_MUET"}); !silent || unknown || err != nil {
		t.Fatal("silent version")
	}
	if silent, _, err := cinedigitalVersionRule(ShowtimeRecord{Language: LanguageVF, ProviderVersion: "VERSION_LOCAL"}); silent || err != nil {
		t.Fatal("spoken version")
	}
	if _, _, err := cinedigitalVersionRule(ShowtimeRecord{}); err == nil {
		t.Fatal("missing version accepted")
	}
}
