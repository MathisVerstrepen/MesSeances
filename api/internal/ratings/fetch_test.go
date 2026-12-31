package ratings

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"messeances/api/internal/syncproxy"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetcherStopsOnRefusal(t *testing.T) {
	const page = "https://site.test/film/one/"
	valid := func(u *url.URL) bool { return strings.HasPrefix(u.String(), "https://site.test/film/") }
	for name, tc := range map[string]struct {
		statuses []int // By proxy; 0 is a transport failure.
		location string
		requests int
		want     error // Nil accepts success only when ok.
		ok       bool
	}{
		"success":             {statuses: []int{200, 200}, requests: 1, ok: true},
		"refusal is final":    {statuses: []int{403, 200}, requests: 1, want: ErrBlocked},
		"rate limit is final": {statuses: []int{429, 200}, requests: 1, want: ErrBlocked},
		"missing page":        {statuses: []int{404, 200}, requests: 1, want: ErrNotFound},
		"broken proxy":        {statuses: []int{0, 200}, requests: 2, ok: true},
		"server error":        {statuses: []int{500, 200}, requests: 2, ok: true},
		"unexpected redirect": {statuses: []int{301}, location: "https://site.test/film/two/", requests: 1},
	} {
		t.Run(name, func(t *testing.T) {
			requests, clients := 0, []*http.Client{}
			for _, status := range tc.statuses {
				clients = append(clients, &http.Client{CheckRedirect: syncproxy.NewRedirectChecker(valid), Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					requests++
					if r.UserAgent() != userAgent {
						t.Errorf("user agent %q", r.UserAgent())
					}
					if status == 0 {
						return nil, errors.New("proxy secret-host refused")
					}
					return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"text/html"}, "Location": {tc.location}}, Body: io.NopCloser(strings.NewReader("<html>")), Request: r}, nil
				})})
			}
			fetch, err := newClientFetcher(clients, 0, valid)
			if err != nil {
				t.Fatal(err)
			}
			_, err = fetch.page(t.Context(), page)
			if (err == nil) != tc.ok || tc.want != nil && !errors.Is(err, tc.want) || requests != tc.requests || err != nil && strings.Contains(err.Error(), "secret") {
				t.Fatalf("err=%v requests=%d", err, requests)
			}
			if _, err := fetch.page(t.Context(), "https://site.test/api/"); err == nil || requests != tc.requests {
				t.Fatal("fetched a page outside the source")
			}
		})
	}
}

func TestFetcherFollowsAllowedRedirects(t *testing.T) {
	valid := func(u *url.URL) bool { return strings.HasPrefix(u.String(), "https://site.test/film/") }
	for location, ok := range map[string]bool{"https://site.test/film/new/": true, "https://site.test/login/": false} {
		client := &http.Client{CheckRedirect: syncproxy.NewRedirectChecker(valid), Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(r.URL.Path)), Request: r}
			if r.URL.Path == "/film/old/" {
				response.StatusCode = 301
				response.Header.Set("Location", location)
			}
			return response, nil
		})}
		fetch, err := newClientFetcher([]*http.Client{client}, 0, valid)
		if err != nil {
			t.Fatal(err)
		}
		fetch.redirect = true
		if body, err := fetch.page(t.Context(), "https://site.test/film/old/"); (err == nil) != ok || ok && string(body) != "/film/new/" {
			t.Errorf("%s: body=%q err=%v", location, body, err)
		}
	}
}

func TestFetcherRestoresProxies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		broken, used := true, [2]int{}
		clients := []*http.Client{}
		for i := range used {
			clients = append(clients, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				used[i]++
				if i == 0 && broken {
					return nil, errors.New("proxy refused")
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>")), Request: r}, nil
			})})
		}
		fetch, err := newClientFetcher(clients, 0, func(*url.URL) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		read := func(want [2]int) {
			t.Helper()
			for range 4 {
				if _, err := fetch.page(t.Context(), "https://site.test/film/one/"); err != nil {
					t.Fatal(err)
				}
			}
			if used != want {
				t.Fatalf("requests by proxy = %v, want %v", used, want)
			}
		}
		read([2]int{1, 4})
		broken = false
		read([2]int{1, 8})
		time.Sleep(restorePeriod)
		read([2]int{3, 10})
	})
}

func TestPacerSpacesRequests(t *testing.T) {
	wait, start := pacer(20*time.Millisecond), time.Now()
	for range 4 {
		if err := wait(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 60*time.Millisecond {
		t.Fatalf("four requests in %s", elapsed)
	}
}

func TestWikidataLinks(t *testing.T) {
	status, body := http.StatusOK, "tmdb,id\r\n1,11\r\n1,12\r\n2,not an ID\r\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if query := r.PostFormValue("query"); r.UserAgent() != userAgent || !strings.Contains(query, `"1" "2"`) || !strings.Contains(query, "wdt:P1265") {
			t.Errorf("unexpected query %q", query)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	links := wikidataLinks(server.Client(), server.URL, "P1265", regexp.MustCompile(`^[0-9]+$`))
	if got, err := links(t.Context(), []int64{1, 2}); err != nil || !reflect.DeepEqual(got, map[int64][]string{1: {"11", "12"}}) {
		t.Fatalf("links=%v err=%v", got, err)
	}
	for name, change := range map[string]func(){
		"unexpected answer": func() { body = "<html>" },
		"failure":           func() { status = http.StatusTooManyRequests },
	} {
		change()
		if got, err := links(t.Context(), []int64{1, 2}); err == nil {
			t.Errorf("%s: links=%v", name, got)
		}
	}
}

func TestSources(t *testing.T) {
	proxies, err := syncproxy.Parse(strings.NewReader("http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	deps := Dependencies{Proxies: proxies, Timeout: time.Second}
	for names, want := range map[string]int{"": 0, "ugc": 1, "ugc, senscritique,allocine,imdb,letterboxd": 5} {
		if sources, err := Sources(names, deps); err != nil || len(sources) != want {
			t.Errorf("%q: %d sources, err=%v", names, len(sources), err)
		}
	}
	for _, names := range []string{"unknown", "ugc,ugc", "ugc,"} {
		if _, err := Sources(names, deps); err == nil {
			t.Errorf("%q accepted", names)
		}
	}
	for name, build := range registry {
		if source, err := build(deps); err != nil || source.Key != name || source.Every <= 0 || len(source.Links) == 0 || source.Extract == nil {
			t.Errorf("%s: source=%+v err=%v", name, source, err)
		}
	}
}

func TestPageRefresh(t *testing.T) {
	now := released(2026)
	for name, tc := range map[string]struct {
		release time.Time
		want    time.Duration
	}{
		"coming": {now.Add(30 * day), 20 * time.Hour}, "recent": {now.Add(-30 * day), 20 * time.Hour},
		"this year": {now.Add(-200 * day), 7 * day}, "old": {released(1959), 30 * day}, "unknown": {time.Time{}, 7 * day},
	} {
		if got := pageRefresh(Film{ReleaseDate: tc.release}, now); got != tc.want {
			t.Errorf("%s: %s", name, got)
		}
	}
}
