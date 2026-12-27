package cinewest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	v, e := f(r)
	if v != nil {
		v.Request = r
	}
	return v, e
}
func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}
func noSleep(context.Context, time.Duration) error { return nil }

func TestClientProxyOnlyAndRequestContracts(t *testing.T) {
	if _, err := NewClient(ClientConfig{Timeout: 10 * time.Second}); err == nil {
		t.Fatal("direct fallback")
	}
	calls := 0
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if got := r.Header.Get("User-Agent"); got != "MesSeances-schedule-sync/1.0" {
			t.Fatalf("user agent %q", got)
		}
		switch r.URL.Host {
		case "ws.ticketingcine.com":
			var body struct {
				JSONRPC string
				Method  string
				Params  map[string]string
				ID      int
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.JSONRPC != "2.0" || body.ID != 1 || body.Method != "get_prog" || len(body.Params) != 1 || r.URL.String() != "https://ws.ticketingcine.com/site" || r.Header.Get("Content-Type") != "application/json" || r.Method != "POST" || r.Referer() != schedule.CinewestWebsite("ticketingcine-"+body.Params["site_id"]) {
				t.Fatal("wrong RPC or referer")
			}
		case "cinewest.cineoffice.fr":
			if r.URL.Query().Get("api_token") != "synthetic-cinema" || r.Referer() != "" {
				t.Fatal("wrong token scope")
			}
		default:
			t.Fatal("obsolete acquisition")
		}
		return response(200, `[]`), nil
	})}}, noSleep)
	if err != nil {
		t.Fatal(err)
	}
	for _, site := range []string{"EMS1185", "EMS1317", "EMS0042", "EMS1378"} {
		if _, err := c.Program(t.Context(), site); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Catalog(t.Context(), "shows", "synthetic-cinema"); err != nil {
		t.Fatal(err)
	}
	if calls != 5 || c.RequestCount() != 5 {
		t.Fatal("request count")
	}
	for _, raw := range []string{officeURL + "shows?api_token=x&next=evil", officeURL + "shows?api_token=x&api_token=y", officeURL + "shows?api_token=", officeURL + "../shows?api_token=x", "http://cinewest.cineoffice.fr/vad/shows?api_token=x", "https://user@cinewest.cineoffice.fr/vad/shows?api_token=x", "https://cinewest.cineoffice.fr:443/vad/shows?api_token=x", "https://www.capitolestudios.com/", "https://www.capitolestudios.com/page-data/sq/d/2506275789.json", "https://www.capitolestudios.com/api/gatsby-source-boxofficeapi/schedule", "https://www.capitolestudios.com/api/gatsby-source-boxofficeapi/movies?ids=1&basic=false&castingLimit=3"} {
		u, _ := url.Parse(raw)
		if allowedURL(u) {
			t.Fatal("unsafe acquisition")
		}
	}
}
func TestClientSafeFailuresAndDistinctRetries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		want     syncproxy.FailureKind
		attempts int
	}{
		{"forbidden", 403, "synthetic-secret", syncproxy.FailureChallenge, 1},
		{"throttled", 429, "synthetic-secret", syncproxy.FailureChallenge, 1},
		{"challenge", 200, `<html><title>Just a moment...</title><div id="challenge-form">cloudflare challenge</div></html>`, syncproxy.FailureChallenge, 1},
		{"server", 503, "synthetic-secret", syncproxy.FailureServer, 4},
		{"transport", 0, "", syncproxy.FailureTransport, 4},
		{"redirect", 302, "", syncproxy.FailureRedirect, 1},
		{"oversized", 200, strings.Repeat(" ", MaxResponseBytes+1), syncproxy.FailureResponseLarge, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen := map[int]bool{}
			clients := make([]*http.Client, 5)
			for i := range clients {
				clients[i] = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					if seen[i] {
						t.Fatal("proxy repeated")
					}
					seen[i] = true
					if tc.status == 0 {
						return nil, errors.New("https://user:synthetic-secret@proxy.invalid")
					}
					r := response(tc.status, tc.body)
					if tc.status == 302 {
						r.Header.Set("Location", "https://evil.invalid/?token=synthetic-secret")
					}
					return r, nil
				})}
			}
			c, err := newClient(clients, noSleep)
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.Catalog(t.Context(), "shows", "synthetic-secret")
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Kind != tc.want || len(seen) != tc.attempts || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "http") {
				t.Fatalf("wrong bounded failure: %v", err)
			}
		})
	}
}

func TestBootstrapAcceptsNotAcceptableOnlyWithToken(t *testing.T) {
	const page = `<html><head><meta name="api_token" content="synthetic-company"></head></html>`
	for _, tc := range []struct {
		name   string
		status int
		media  string
		body   string
		want   syncproxy.FailureKind
	}{
		{"usual page", 200, "text/html; charset=utf-8", page, 0},
		{"complete page", 406, "text/html; charset=utf-8", page, 0},
		{"no token", 406, "text/html", `<html><title>Not Acceptable</title></html>`, syncproxy.FailureStatus},
		{"empty token", 406, "text/html", `<meta name="api_token" content="">`, syncproxy.FailureStatus},
		{"challenge", 406, "text/html", page + `<div id="challenge-form"></div>`, syncproxy.FailureChallenge},
		{"wrong media", 406, "application/json", page, syncproxy.FailureContentType},
		{"forbidden", 403, "text/html", page, syncproxy.FailureChallenge},
		{"missing", 404, "text/html", page, syncproxy.FailureStatus},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				r := response(tc.status, tc.body)
				r.Header.Set("Content-Type", tc.media)
				return r, nil
			})}}, noSleep)
			if err != nil {
				t.Fatal(err)
			}
			body, err := c.Bootstrap(t.Context())
			if tc.want == 0 {
				if err != nil || string(body) != tc.body {
					t.Fatalf("complete page refused: %v", err)
				}
				return
			}
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Kind != tc.want || body != nil {
				t.Fatalf("wrong failure: %v", err)
			}
		})
	}
	// The data API keeps refusing the status, whatever it returns.
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(406, `[]`), nil
	})}}, noSleep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Catalog(t.Context(), "shows", "synthetic-cinema"); err == nil {
		t.Fatal("catalog status accepted")
	}
}
