package cotecine

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/syncproxy"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := f(r)
	if response != nil && response.Request == nil {
		response.Request = r
	}
	return response, err
}

func TestClientFetchesOnlyConfiguredProgrammePages(t *testing.T) {
	if _, err := NewClient(ClientConfig{Timeout: 10 * time.Second}); err == nil {
		t.Fatal("unproxied client accepted")
	}
	var requested []string
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		if r.Method != http.MethodGet || !allowedURL(r.URL) {
			t.Error("request contract")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=iso-8859-1"}}, Body: io.NopCloser(strings.NewReader("source"))}, nil
	})}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, website := range []string{"https://www.cinema-arvor.fr/", "https://www.cinema-confluences.com/sable-sur-sarthe/"} {
		if _, err := c.Programme(t.Context(), website); err != nil {
			t.Fatal(err)
		}
	}
	if len(requested) != 2 || requested[1] != "https://www.cinema-confluences.com/sable-sur-sarthe/seances/" || c.RequestCount() != 2 {
		t.Fatalf("requested=%v", requested)
	}
	for _, website := range []string{"https://www.cinema-arvor.fr", "http://www.cinema-arvor.fr/", "https://www.cinema-arvor.fr:443/", "https://user@www.cinema-arvor.fr/", "https://www.cinema-arvor.fr/?x=1", "https://www.cinema-arvor.fr/Sable/", "https://www.cinema-arvor.fr/a/../", "https://127.0.0.1/"} {
		_, err := c.Programme(t.Context(), website)
		var requestErr *syncproxy.RequestError
		if !errors.As(err, &requestErr) || requestErr.Kind != syncproxy.FailureInvalidURL {
			t.Fatalf("website %q err=%v", website, err)
		}
	}
	if len(requested) != 2 {
		t.Fatal("invalid website reached the network")
	}
	for _, raw := range []string{"https://www.cinema-arvor.fr/seances/?x=1", "https://www.cinema-arvor.fr/seances/#x", "https://www.cinema-arvor.fr/film/1/", "https://www.cinema-arvor.fr/seances",
		"https://www.cinema-arvor.fr/reserver/?modresa_film=1", "https://www.cinema-arvor.fr/reserver/F1/D1/VF/1/?x=1", "https://www.cinema-arvor.fr/reserver/F1/D1/VF/1/paiement/", "https://www.cinema-arvor.fr/reserver/F1/", "http://www.cinema-arvor.fr/reserver/F1/D1/VF/1/", "https://www.cinema-arvor.fr/reserver/ajax/", "https://www.cinema-arvor.fr/reserver/ajax/?modresa_jour=2026-11-25",
		"https://www.cinema-arvor.fr/reserver/ajax/?modresa_film=1&modresa_jour=", "https://www.cinema-arvor.fr/reserver/ajax/?modresa_film=1&x=1", "http://www.cinema-arvor.fr/reserver/ajax/?modresa_film=1"} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if allowedURL(u) {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
}

func TestClientFetchesTicketingFunnel(t *testing.T) {
	var requested []string
	answer := func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String()+" "+r.Header.Get("X-Requested-With"))
		media, body := "application/json", "{}"
		if r.URL.RawQuery == "" || strings.Contains(r.URL.RawQuery, "=2") {
			media, body = "text/html; charset=iso-8859-1", "oups"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {media}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	// The first proxy always fails and must not exhaust the later requests.
	failures := 0
	c, err := newClient([]*http.Client{
		{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { failures++; return nil, errors.New("proxy down") })},
		{Transport: roundTripFunc(answer)},
	}, func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	const website = "https://cinema-vad.cotecine.fr/"
	for _, fetch := range []func() ([]byte, error){
		func() ([]byte, error) { return c.Ticketing(t.Context(), website) },
		func() ([]byte, error) { return c.TicketingDays(t.Context(), website, "1") },
		func() ([]byte, error) { return c.TicketingDays(t.Context(), website, "2") },
		func() ([]byte, error) { return c.TicketingSessions(t.Context(), website, "1", "2026-11-25") },
	} {
		if _, err := fetch(); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		website + "reserver/ ",
		website + "reserver/ajax/?modresa_film=1 XMLHttpRequest",
		website + "reserver/ajax/?modresa_film=2 XMLHttpRequest",
		website + "reserver/ajax/?modresa_film=1&modresa_jour=2026-11-25 XMLHttpRequest",
	}
	if !slices.Equal(requested, want) || failures != 1 {
		t.Fatalf("requested=%q failures=%d", requested, failures)
	}
	if _, err := c.TicketingDays(t.Context(), website, "1&x=1"); err == nil || len(requested) != len(want) {
		t.Fatal("invalid film reached the network")
	}
}

func TestClientFetchesBookingPagesOfTheSite(t *testing.T) {
	var requested []string
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=iso-8859-1"}}, Body: io.NopCloser(strings.NewReader("page"))}, nil
	})}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const website, booking = "https://www.cinema-confluences.com/varennes/", "https://www.cinema-confluences.com/varennes/reserver/F628177/D1792175400/VO/188300/"
	if _, err := c.Booking(t.Context(), website, booking); err != nil || !slices.Equal(requested, []string{booking}) {
		t.Fatalf("requested=%q err=%v", requested, err)
	}
	for _, other := range []string{"https://other.example/reserver/F1/D1/VF/1/", website + "seances/", website + "reserver/F1/D1/VF/1/../", ""} {
		if _, err := c.Booking(t.Context(), website, other); err == nil {
			t.Fatalf("booking %q accepted", other)
		}
	}
	if len(requested) != 1 {
		t.Fatalf("requested=%q", requested)
	}
}

func TestClientChecksUploadedPosters(t *testing.T) {
	status := http.StatusOK
	requests := 0
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"image/jpeg"}}, Body: io.NopCloser(strings.NewReader("image"))}, nil
	})}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const poster = "https://static.cotecine.fr/tb/Affiches/340x453/TIGER+5.JPG"
	if err := c.Poster(t.Context(), poster); err != nil {
		t.Fatal(err)
	}
	status = http.StatusNotFound
	if c.Poster(t.Context(), poster) == nil || requests != 2 {
		t.Fatalf("missing poster accepted after %d requests", requests)
	}
	for _, other := range []string{"https://static.cotecine.fr/img/tags/tag_vf_new.png", poster + "?x=1", "https://fr.web.img6.acsta.net/pictures/1.jpg", "https://evil.example/tb/Affiches/1.jpg"} {
		if c.Poster(t.Context(), other) == nil {
			t.Fatalf("poster %q accepted", other)
		}
	}
	if requests != 2 {
		t.Fatalf("requests=%d", requests)
	}
}
