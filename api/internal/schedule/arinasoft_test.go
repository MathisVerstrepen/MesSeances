package schedule

import (
	"testing"
	"time"
)

func TestArinasoftIdentitiesAndURLs(t *testing.T) {
	for _, test := range []struct {
		kind, value string
		valid       bool
	}{
		{"theater", "concordemitry", true}, {"theater", "Concorde", false},
		{"movie", "concordemitry-3365", true}, {"movie", "3365", false},
		{"showing", "concordemitry-13110", true}, {"showing", "concordemitry-013110", false},
	} {
		if got := ValidArinasoftIdentity(test.kind, test.value); got != test.valid {
			t.Fatalf("%s %q valid=%t", test.kind, test.value, got)
		}
	}
	if recordProvider("", "arinasoft-concordemitry") != ProviderArinasoft {
		t.Fatal("identity prefix resolution")
	}
	valid := ArinasoftBookingURL("https://concordemitry.webticket.fr/", "3365")
	if valid != "https://concordemitry.webticket.fr/film_detail.php?id_film=3365#acheter" {
		t.Fatal(valid)
	}
	for raw, want := range map[string]bool{
		valid: true, "": false, valid + "x": false,
		"http://concordemitry.webticket.fr/film_detail.php?id_film=3365#acheter":    false,
		"https://concordemitry.webticket.fr/film_detail.php?id_film=3365":           false,
		"https://concordemitry.webticket.fr/film_detail.php?id_film=03365#acheter":  false,
		"https://concordemitry.webticket.fr/x/film_detail.php?id_film=3365#acheter": false,
		"https://concordemitry.webticket.fr/login.php?first=login":                  false,
	} {
		if got := validBookingURL(ProviderArinasoft, raw, "concordemitry-13110", "concordemitry"); got != want {
			t.Fatalf("%q valid=%t", raw, got)
		}
	}
	if validBookingURL(ProviderArinasoft, valid, "florida-1", "concordemitry") {
		t.Fatal("showing of another cinema accepted")
	}
	for raw, want := range map[string]bool{
		"https://fr.web.img5.acsta.net/img/1d/00/1d00ae58.jpg":                true,
		"https://concordemitry.webticket.fr/upload/affiche/pasimage.jpg":      false,
		"http://fr.web.img5.acsta.net/img/1d/00/1d00ae58.jpg":                 false,
		"https://fr.web.img5.acsta.net.evil.example/img/1d/00/1d00ae58.jpg":   false,
		"https://fr.web.img5.acsta.net/img/1d/00/1d00ae58.jpg?redirect=other": false,
	} {
		if got := ValidProviderPosterURL(ProviderArinasoft, raw); got != want {
			t.Fatalf("poster %q valid=%t", raw, got)
		}
	}
}

func TestArinasoftShowingRule(t *testing.T) {
	start := time.Date(2026, 12, 30, 15, 15, 0, 0, time.UTC)
	theater := TheaterRecord{ProviderID: "florida"}
	valid := ShowtimeRecord{ProviderShowingID: "florida-1", Movie: MovieRecord{ProviderID: "florida-1985"}, BookingURL: ArinasoftBookingURL("https://cinemaflorida.fr/", "1985"), StartTime: start, EndTime: start}
	if ok, err := arinasoftShowingRule(valid, theater, false); err != nil || !ok {
		t.Fatalf("valid showing ok=%t err=%v", ok, err)
	}
	for name, change := range map[string]func(*ShowtimeRecord){
		"cinema":       func(s *ShowtimeRecord) { s.ProviderShowingID = "autre-1" },
		"film cinema":  func(s *ShowtimeRecord) { s.Movie.ProviderID = "autre-1985" },
		"film booking": func(s *ShowtimeRecord) { s.Movie.ProviderID = "florida-1986" },
	} {
		s := valid
		change(&s)
		if _, err := arinasoftShowingRule(s, theater, true); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestSessionStart(t *testing.T) {
	location, err := SyncLocation("2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for clock, want := range map[[2]string]string{{"20", "30"}: "2026-12-31 20:30", {"0", "15"}: "2027-01-01 00:15", {"3", "00"}: "2026-12-31 03:00", {"24", "00"}: "", {"20", "60"}: "", {"x", "00"}: ""} {
		start, ok := SessionStart("2026-12-31", clock[0], clock[1], location)
		if ok != (want != "") || ok && start.Format("2006-01-02 15:04") != want {
			t.Fatalf("%v start=%s ok=%t", clock, start, ok)
		}
	}
}
