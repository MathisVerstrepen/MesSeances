package schedule

import (
	"testing"
	"time"
)

func TestNotreBilletterieIdentitiesAndURLs(t *testing.T) {
	for _, test := range []struct {
		kind, value string
		valid       bool
	}{
		{"theater", "larose", true}, {"theater", "ville-barentin", true}, {"theater", "cda95", true}, {"theater", "95cda", false}, {"theater", "ville--barentin", false},
		{"theater", "ville-", false}, {"theater", "La", false}, {"theater", "larose.evil", false},
		{"movie", "larose-1455", true}, {"movie", "ville-barentin-568", true}, {"movie", "larose-01455", false}, {"movie", "1455", false}, {"movie", "-1455", false},
		{"showing", "larose-4488", true}, {"showing", "larose-", false}, {"showing", "larose-x", false},
		{"other", "larose", false},
	} {
		if got := ValidNotreBilletterieIdentity(test.kind, test.value); got != test.valid {
			t.Fatalf("%s %q valid=%t", test.kind, test.value, got)
		}
	}
	if recordProvider("", "notrebilletterie-larose") != ProviderNotreBilletterie {
		t.Fatal("identity prefix resolution")
	}
	valid := NotreBilletterieBookingURL("ville-barentin", "CINE", "568", "701")
	if valid != "https://ville-barentin.notre-billetterie.fr/billets?kld=CINE&spec=568&seance=701" {
		t.Fatal(valid)
	}
	for raw, want := range map[string]bool{
		"": true, valid: true, valid + "1": false, valid + "#x": false, valid + "&x=1": false,
		"http://ville-barentin.notre-billetterie.fr/billets?kld=CINE&spec=568&seance=701":    false,
		"https://larose.notre-billetterie.fr/billets?kld=CINE&spec=568&seance=701":           false,
		"https://ville-barentin.notre-billetterie.fr/billets?kld=&spec=568&seance=701":       false,
		"https://ville-barentin.notre-billetterie.fr/billets?spec=568&seance=701":            false,
		"https://ville-barentin.notre-billetterie.fr/formulaire?kld=C&spec=568&seance=701":   false,
		"https://ville-barentin.notre-billetterie.fr:443/billets?kld=C&spec=568&seance=701":  false,
		"https://ville-barentin.notre-billetterie.fr/billets?kld=C%26a&spec=568&seance=701":  false,
		"https://ville-barentin.notre-billetterie.fr/billets?kld=CINE&spec=568&seance=0701":  false,
		"https://x@ville-barentin.notre-billetterie.fr/billets?kld=CINE&spec=568&seance=701": false,
	} {
		if got := validBookingURL(ProviderNotreBilletterie, raw, "ville-barentin-701", "ville-barentin"); got != want {
			t.Fatalf("%q valid=%t", raw, got)
		}
	}
	if validBookingURL(ProviderNotreBilletterie, "", "larose-701", "ville-barentin") {
		t.Fatal("showing of another cinema accepted")
	}
	if ValidProviderPosterURL(ProviderNotreBilletterie, "https://ville-barentin.notre-billetterie.fr/11029/_img2627/sp568.jpg") {
		t.Fatal("still accepted as a poster")
	}
}

func TestNotreBilletterieShowingAndVersionRules(t *testing.T) {
	start := time.Date(2026, 12, 30, 15, 45, 0, 0, time.UTC)
	theater := TheaterRecord{ProviderID: "larose"}
	valid := ShowtimeRecord{ProviderShowingID: "larose-4926", Movie: MovieRecord{ProviderID: "larose-1609"}, BookingURL: NotreBilletterieBookingURL("larose", "CINE2627", "1609", "4926"), StartTime: start, EndTime: start}
	if ok, err := notreBilletterieShowingRule(valid, theater, false); err != nil || !ok {
		t.Fatalf("valid showing ok=%t err=%v", ok, err)
	}
	for name, change := range map[string]func(*ShowtimeRecord){
		"cinema":       func(s *ShowtimeRecord) { s.ProviderShowingID = "autre-4926" },
		"film cinema":  func(s *ShowtimeRecord) { s.Movie.ProviderID = "autre-1609" },
		"film booking": func(s *ShowtimeRecord) { s.Movie.ProviderID = "larose-1610" },
	} {
		s := valid
		change(&s)
		if _, err := notreBilletterieShowingRule(s, theater, true); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	early := valid
	early.EndTime = start.Add(-time.Minute)
	if ok, _ := notreBilletterieShowingRule(early, theater, true); ok {
		t.Fatal("end before start accepted")
	}
	if silent, unknown, err := notreBilletterieVersionRule(ShowtimeRecord{}); silent || !unknown || err != nil {
		t.Fatal("unknown version")
	}
	if _, unknown, err := notreBilletterieVersionRule(ShowtimeRecord{Language: LanguageVOSTFR, ProviderVersion: "VOSTFR"}); unknown || err != nil {
		t.Fatal("known version")
	}
	for _, s := range []ShowtimeRecord{{Language: LanguageVF}, {ProviderVersion: "VF"}} {
		if _, _, err := notreBilletterieVersionRule(s); err == nil {
			t.Fatalf("partial version accepted: %+v", s)
		}
	}
}
