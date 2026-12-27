package cinedigital

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/syncproxy"
)

const testToken = "0a1b2c3d-token-0a1b2c3d"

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

func TestClientFetchesOnlySiteAndCatalogs(t *testing.T) {
	if _, err := NewClient(ClientConfig{Timeout: 10 * time.Second}); err == nil {
		t.Fatal("unproxied client accepted")
	}
	var requested []string
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		if got := r.Header.Get("User-Agent"); got != "MesSeances-schedule-sync/1.0" {
			t.Errorf("user agent %q", got)
		}
		media, body := "application/json; charset=utf-8", "[]"
		if r.URL.RawQuery == "" {
			media, body = "text/html; charset=UTF-8", "<html>"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {media}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if _, err := c.Site(t.Context(), "parisleciney"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Catalog(t.Context(), "parisleciney", "shows", testToken); err != nil {
		t.Fatal(err)
	}
	want := []string{"https://parisleciney.cine.boutique/", "https://parisleciney.cineoffice.fr/vad/shows?api_token=" + testToken}
	if !slices.Equal(requested, want) || c.RequestCount() != 2 {
		t.Fatalf("requested=%v", requested)
	}
	for name, call := range map[string]func() ([]byte, error){
		"payment settings": func() ([]byte, error) { return c.Catalog(t.Context(), "parisleciney", "cinemas", testToken) },
		"token":            func() ([]byte, error) { return c.Catalog(t.Context(), "parisleciney", "shows", "a&b=cdefghi") },
		"catalog cinema":   func() ([]byte, error) { return c.Catalog(t.Context(), "evil.example/x", "shows", testToken) },
		"site cinema":      func() ([]byte, error) { return c.Site(t.Context(), "evil.example/x") },
	} {
		_, err := call()
		var requestErr *syncproxy.RequestError
		if !errors.As(err, &requestErr) || requestErr.Kind != syncproxy.FailureInvalidURL {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	if len(requested) != 2 {
		t.Fatal("invalid request reached the network")
	}
	for _, raw := range []string{"http://parisleciney.cine.boutique/", "https://parisleciney.cine.boutique/media/1", "https://parisleciney.cine.boutique/?x=1", "https://parisleciney.cineoffice.fr/vad/shows", "https://parisleciney.cineoffice.fr:443/vad/shows?api_token=" + testToken} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if allowedURL(u) {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
}

// Request errors reach the admin journal: they must not hold the token.
func TestClientErrorsHideToken(t *testing.T) {
	for name, answer := range map[string]roundTripFunc{
		"transport": func(*http.Request) (*http.Response, error) { return nil, errors.New("connection reset") },
		"status": func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 500, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		},
		"refused": func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 403, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		},
		"redirect": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {r.URL.String() + "&x=1"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		},
	} {
		_, err := testClient(t, answer).Catalog(t.Context(), "parisleciney", "shows", testToken)
		var requestErr *syncproxy.RequestError
		if !errors.As(err, &requestErr) {
			t.Fatalf("%s err=%v", name, err)
		}
		if detail := fmt.Sprintf("%+v %+v", err, *requestErr); strings.Contains(detail, testToken) || !strings.Contains(detail, "https://parisleciney.cineoffice.fr/vad/shows") {
			t.Fatalf("%s detail=%s", name, detail)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		cancel()
		return nil, r.Context().Err()
	})
	if _, err := c.Catalog(ctx, "parisleciney", "shows", testToken); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), testToken) {
		t.Fatalf("canceled err=%v", err)
	}
}
