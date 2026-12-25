package ugc

import "testing"

func TestActivityAcquisitionCoverage(t *testing.T) {
	for _, tc := range []struct {
		file, cinema, date string
		complete           bool
	}{{"showings.html", "25", "2026-08-15", true}, {"showings-identityless-package.html", "25", "2026-08-15", false}, {"showings-next-session-only.html", "11", "2026-08-14", false}} {
		_, page, err := parseShowings(fixture(t, tc.file), Cinema{ProviderID: tc.cinema}, tc.date)
		if err != nil || page.complete != tc.complete {
			t.Fatal(tc, page, err)
		}
	}
}
