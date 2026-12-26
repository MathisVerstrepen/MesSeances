package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestUnknownTheatersAreIgnoredAndReported(t *testing.T) {
	const slot = "/api/v1/search/slot?date=2026-08-15&start_after=08:00&finish_before=02:00&theaters="
	for _, target := range []string{
		"/api/v1/timeline?date=2026-08-15&theaters=",
		"/api/v1/movies?theaters=",
		"/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15&theaters=",
		slot,
	} {
		handler := testHandler(t)
		known := performRequest(t, handler, target+"ugc-25")
		partial := performRequest(t, handler, target+"gone-1,ugc-25,gone-2,gone-1")
		if known.Code != http.StatusOK || partial.Code != http.StatusOK {
			t.Fatalf("%s: known=%d partial=%d %s", target, known.Code, partial.Code, partial.Body)
		}
		if strings.Contains(known.Body.String(), "unknown_theaters") || known.Header().Get(unknownTheatersHeader) != "" {
			t.Fatalf("%s: a fully known list reports unknown cinemas", target)
		}
		body, report := partial.Body.String(), `"unknown_theaters":["gone-1","gone-2"]`
		if target == slot {
			if got := partial.Header().Get(unknownTheatersHeader); got != "gone-1,gone-2" {
				t.Fatalf("header=%q", got)
			}
		} else if !strings.Contains(body, report) {
			t.Fatalf("%s: %s", target, body)
		}
		// Apart from the report, the unknown cinemas change nothing.
		if strings.Replace(body, ","+report, "", 1) != known.Body.String() {
			t.Fatalf("%s:\n%s\n%s", target, body, known.Body)
		}
	}
}

func TestUnknownTheatersHeaderValueIsEscapedAndBounded(t *testing.T) {
	if got := unknownTheatersHeaderValue([]string{"a\r\nb", "c,d"}); got != "a%0D%0Ab,c%2Cd" {
		t.Fatalf("got %q", got)
	}
	ids := []string{strings.Repeat("a", 600), strings.Repeat("b", 600)}
	if got := unknownTheatersHeaderValue(ids); got != ids[0] {
		t.Fatalf("length=%d", len(got))
	}
}
