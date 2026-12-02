package veo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

// Production 2026-12-02: Guéret publishes its own /r/ alias under the default
// provider instead of the relay route.
func gueretDirectFixture(t *testing.T) gueretFixtureGetter {
	t.Helper()
	relay := regexp.MustCompile(`https://relay\.mvtx\.us/ticketing/dbz\?[^"]*`)
	n := 0
	g := newGueretFixture(t, func(op Operation, raw string, b []byte) []byte {
		if op != OperationSchedule || !strings.HasPrefix(raw, GueretOrigin) {
			return b
		}
		text := strings.ReplaceAll(string(b), `"provider":"relay"`, `"provider":"default"`)
		return []byte(relay.ReplaceAllStringFunc(text, func(string) string { n++; return fmt.Sprintf("https://achat.cinema-senechal.com/r/%d", 47444+n) }))
	})
	g.checkout = func(ctx context.Context, raw string, start time.Time) (CheckoutResult, error) {
		if !schedule.ValidVeoGueretAliasURL(raw) {
			return g.fixtureGetter.Checkout(ctx, raw, start)
		}
		canonical := gueretTestChain(start)[3]
		return CheckoutResult{Body: []byte(gueretTestPage(canonical)), canonicalURL: canonical}, nil
	}
	return g
}

func TestGueretDirectAliasAcquisitionKeepsCheckoutFacts(t *testing.T) {
	d, _, err := Sync(t.Context(), gueretDirectFixture(t), fixtureOptions())
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, r := range d.Showtimes {
		if r.TheaterID != "veo-G06DB" {
			continue
		}
		count++
		if !schedule.ValidVeoGueretAliasURL(r.BookingURL) || r.Room != "SENECHAL5" || r.EndTime.Format("15:04") != "16:30" {
			t.Fatal("direct alias row/checkout facts lost", r.BookingURL, r.Room, r.EndTime)
		}
	}
	if count != 2 {
		t.Fatal("dedicated rows missing", count)
	}
}

func gueretAliasClient(t *testing.T, status int, location string, final int) (*Client, *int) {
	t.Helper()
	calls := 0
	source := gueretAliasSource
	c := testClient(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			if req.URL.String() != source {
				t.Fatal("wrong alias request", req.URL)
			}
			r := fixtureResponse(status, "", "text/html")
			r.Header.Set("Location", location)
			return r, nil
		}
		if calls > 2 || req.URL.String() != location {
			t.Fatal("unbound follow", req.URL)
		}
		return fixtureResponse(final, gueretTestPage(location), "text/html"), nil
	})
	return c, &calls
}

const gueretAliasSource = "https://achat.cinema-senechal.com/r/47445"

func TestGueretDirectAliasCheckoutChain(t *testing.T) {
	start := gueretTestStart()
	canonical := gueretTestChain(start)[3]
	t.Run("canonical", func(t *testing.T) {
		c, calls := gueretAliasClient(t, 307, canonical, 200)
		result, err := c.Checkout(t.Context(), gueretAliasSource, start)
		if err != nil || *calls != 2 || result.canonicalURL != canonical || result.unavailableEnrichment {
			t.Fatal("alias chain failed", *calls, err)
		}
		facts, err := parseCheckoutForTheater(result.Body, result.canonicalURL, "veo-G06DB")
		if err != nil || !facts.hasEnd || facts.room != "Salle 5" {
			t.Fatal("terminal facts", facts, err)
		}
	})
	t.Run("not sold online", func(t *testing.T) {
		c, calls := gueretAliasClient(t, 307, gueretEntry, 200)
		result, err := c.Checkout(t.Context(), gueretAliasSource, start)
		if err != nil || *calls != 1 || !result.unavailableEnrichment {
			t.Fatal("entry redirect not unavailable", *calls, err)
		}
	})
	t.Run("final 404", func(t *testing.T) {
		c, calls := gueretAliasClient(t, 307, canonical, 404)
		result, err := c.Checkout(t.Context(), gueretAliasSource, start)
		if err != nil || *calls != 2 || !result.unavailableEnrichment {
			t.Fatal("final 404 not unavailable", *calls, err)
		}
	})
	t.Run("start mismatch", func(t *testing.T) {
		other := gueretTestChain(start.Add(time.Hour))[3]
		c, calls := gueretAliasClient(t, 307, other, 200)
		_, err := c.Checkout(t.Context(), gueretAliasSource, start)
		row := schedule.ShowtimeRecord{TheaterID: "veo-G06DB", ProviderShowingID: schedule.VeoShowingID("G06DB", "s"), BookingURL: gueretAliasSource, StartTime: start}
		if err == nil || *calls != 1 || !checkoutStartMismatch(err, row) {
			t.Fatal("start mismatch not attested", *calls, err)
		}
	})
	for _, bad := range []string{
		"https://achat.veocinemas.fr/fixture/reserver/F34/D" + fmt.Sprint(start.Unix()) + "/VF/78/",
		strings.Replace(canonical, "achat.cinema-senechal.com", "evil.test", 1),
		canonical + "?x=1",
		"https://achat.cinema-senechal.com/r/47446",
	} {
		t.Run("reject "+bad, func(t *testing.T) {
			c, calls := gueretAliasClient(t, 307, bad, 200)
			if _, err := c.Checkout(t.Context(), gueretAliasSource, start); err == nil || *calls != 1 {
				t.Fatal("unbound alias target followed", *calls, err)
			}
		})
	}
}

// Production 2026-12-02: Saint-Affrique sessions carry no ticketing entry.
func TestSessionWithoutTicketingKeepsShowingWithoutBooking(t *testing.T) {
	loc, _ := time.LoadLocation(schedule.Timezone)
	m := schedule.MovieRecord{Provider: schedule.ProviderVeo, ProviderID: "1", Slug: "veo-film-1", Title: "Film"}
	parse := func(raw string, id string) (schedule.ShowtimeRecord, error) {
		var s showtimeResponse
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatal(err)
		}
		return parseShowtime(s, cinema{ID: id}, m, "2026-12-02", loc)
	}
	const empty = `{"id":"s1","startsAt":"2026-12-02T15:00:00","tags":["Localization.Language.French","Format.Projection.Digital"],"data":{"ticketing":[]}}`
	for _, id := range []string{"P0793", "W0067"} {
		row, err := parse(empty, id)
		if err != nil || row.BookingURL != "" {
			t.Fatal("session without ticketing rejected", id, err)
		}
	}
	for _, raw := range []string{
		strings.Replace(empty, `"ticketing":[]`, `"ticketing":[{"provider":"partner","type":"DESKTOP","urls":["https://achat.veocinemas.fr/fixture/r/1"]}]`, 1),
		strings.Replace(empty, `"ticketing":[]`, `"ticketing":[{"provider":"default","type":"DESKTOP","urls":[""]}]`, 1),
	} {
		if _, err := parse(raw, "P0793"); err == nil {
			t.Fatal("unknown or empty ticketing entry accepted", raw)
		}
	}
	rows := []schedule.ShowtimeRecord{{TheaterID: "veo-P0793", StartTime: time.Date(2026, 12, 3, 15, 0, 0, 0, loc)}}
	g := gueretFixtureGetter{fixtureGetter: &fixtureGetter{}, checkout: func(context.Context, string, time.Time) (CheckoutResult, error) {
		t.Fatal("checkout requested without booking")
		return CheckoutResult{}, nil
	}}
	if err := enrichCheckouts(t.Context(), g, rows, &SyncSummary{}, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)); err != nil || !rows[0].EndTime.Equal(rows[0].StartTime) {
		t.Fatal("booking-less row enrichment", err)
	}
}
