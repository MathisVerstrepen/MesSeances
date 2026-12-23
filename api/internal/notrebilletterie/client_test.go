package notrebilletterie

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

func testClient(t *testing.T, f roundTripFunc) *Client {
	t.Helper()
	c, err := newClient([]*http.Client{{Transport: f}}, func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClientFetchesOnlyCatalogsAndFilmPages(t *testing.T) {
	if _, err := NewClient(ClientConfig{Timeout: 10 * time.Second}); err == nil {
		t.Fatal("unproxied client accepted")
	}
	var requested []string
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		media, body := "application/json", `{"shows":[]}`
		if r.URL.Host == "larose.fr" {
			media, body = "text/html; charset=utf-8", "<html>"
		}
		if r.URL.Host == "cda95.notre-billetterie.fr" {
			media, body = "text/html; charset=UTF-8", "why..."
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {media}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, call := range []func() ([]byte, error){
		func() ([]byte, error) { return c.Catalog(t.Context(), "larose", "CINE2627") },
		// An unknown calendar answers a text, left to the catalog parser.
		func() ([]byte, error) { return c.Catalog(t.Context(), "cda95", "CINE2526") },
		func() ([]byte, error) { return c.FilmPage(t.Context(), laRoseIndex) },
		func() ([]byte, error) { return c.FilmPage(t.Context(), laRoseIndex+"/3670") },
	} {
		if body, err := call(); err != nil || len(body) == 0 {
			t.Fatalf("body=%q err=%v", body, err)
		}
	}
	want := []string{"https://larose.notre-billetterie.fr/api/load/shows?kld=CINE2627", "https://cda95.notre-billetterie.fr/api/load/shows?kld=CINE2526", "https://larose.fr/cinema-le-melies", "https://larose.fr/cinema-le-melies/3670"}
	if !slices.Equal(requested, want) || c.RequestCount() != 4 {
		t.Fatalf("requested=%v", requested)
	}
	for name, call := range map[string]func() ([]byte, error){
		"calendar": func() ([]byte, error) { return c.Catalog(t.Context(), "larose", "CINE&x=1") },
		"cinema":   func() ([]byte, error) { return c.Catalog(t.Context(), "evil.example/x", "CINE") },
		"page":     func() ([]byte, error) { return c.FilmPage(t.Context(), "/billetterie") },
		"host":     func() ([]byte, error) { return c.FilmPage(t.Context(), ".evil.example/cinema-le-melies") },
	} {
		_, err := call()
		var requestErr *syncproxy.RequestError
		if !errors.As(err, &requestErr) || requestErr.Kind != syncproxy.FailureInvalidURL {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	if len(requested) != 4 {
		t.Fatal("invalid request reached the network")
	}
	for _, raw := range []string{"http://larose.notre-billetterie.fr/api/load/shows?kld=CINE", "https://larose.notre-billetterie.fr/api/load/cart?kld=CINE", "https://larose.notre-billetterie.fr/api/load/shows", "https://larose.notre-billetterie.fr:443/api/load/shows?kld=CINE", "https://larose.fr/cinema-le-melies/a/b", "https://larose.fr/cinema-le-melies?x=1"} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if allowedURL(u) {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
}
