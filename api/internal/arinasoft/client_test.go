package arinasoft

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

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientFetchesOnlyProgrammes(t *testing.T) {
	if _, err := NewClient(ClientConfig{Timeout: 10 * time.Second}); err == nil {
		t.Fatal("unproxied client accepted")
	}
	var requested []string
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		return &http.Response{StatusCode: 200, Request: r, Header: http.Header{"Content-Type": {"text/html; charset=UTF-8"}}, Body: io.NopCloser(strings.NewReader("<html>"))}, nil
	})}}, func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if body, err := c.Programme(t.Context(), site); err != nil || len(body) == 0 {
		t.Fatalf("body=%q err=%v", body, err)
	}
	if body, err := c.Week(t.Context(), site, "3355", "2027-01-06"); err != nil || len(body) == 0 {
		t.Fatalf("body=%q err=%v", body, err)
	}
	if body, err := c.Index(t.Context(), site); err != nil || len(body) == 0 {
		t.Fatalf("body=%q err=%v", body, err)
	}
	if body, err := c.Film(t.Context(), site, "3355"); err != nil || len(body) == 0 {
		t.Fatalf("body=%q err=%v", body, err)
	}
	if want := []string{site + "horaires.php", site + "film_detail_ajax.php?lepremierjour=2027-01-06&id_film=3355", site + "index.php", site + "film_detail.php?id_film=3355"}; !slices.Equal(requested, want) || c.RequestCount() != 4 {
		t.Fatalf("requested=%v", requested)
	}
	for name, call := range map[string]func() ([]byte, error){
		"insecure": func() ([]byte, error) { return c.Programme(t.Context(), "http://concordemitry.webticket.fr/") },
		"path":     func() ([]byte, error) { return c.Programme(t.Context(), site+"admin/") },
		"film":     func() ([]byte, error) { return c.Week(t.Context(), site, "3355&x=1", "2027-01-06") },
		"own page": func() ([]byte, error) { return c.Film(t.Context(), site, "3355&x=1") },
		"day":      func() ([]byte, error) { return c.Week(t.Context(), site, "3355", "demain") },
	} {
		_, err := call()
		var failure *syncproxy.RequestError
		if !errors.As(err, &failure) || failure.Kind != syncproxy.FailureInvalidURL {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	if len(requested) != 4 {
		t.Fatal("invalid request reached the network")
	}
	for _, raw := range []string{site + "login.php?first=login", site + "summary.php", site + "horaires.php?x=1", site + "horaires.php#x", "https://user@concordemitry.webticket.fr/horaires.php", "https://127.0.0.1/horaires.php"} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if allowedURL(u) {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
}
