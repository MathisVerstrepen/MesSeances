package senscritique

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testIndex = `<sitemapindex><sitemap><loc>https://www.senscritique.com/sitemaps/products/film/film_0.xml.gz</loc></sitemap>
<sitemap><loc>https://www.senscritique.com/sitemaps/products/film/film_1.xml.gz</loc></sitemap>
<sitemap><loc>https://www.senscritique.com/sitemaps/products/serie/serie_0.xml.gz</loc></sitemap></sitemapindex>`
	testWikidata = `{"results":{"bindings":[
{"tmdb":{"value":"1"},"senscritique":{"value":"11"}},
{"tmdb":{"value":"1"},"senscritique":{"value":"11"}},
{"tmdb":{"value":"2"},"senscritique":{"value":"21"}},
{"tmdb":{"value":"2"},"senscritique":{"value":"22"}},
{"tmdb":{"value":"3"},"senscritique":{"value":"31"}},
{"tmdb":{"value":"4"},"senscritique":{"value":"31"}},
{"tmdb":{"value":"5"},"senscritique":{"value":"http://www.wikidata.org/.well-known/genid/a"}},
{"tmdb":{"value":"-6"},"senscritique":{"value":"61"}}]}}`
)

func gzipped(t *testing.T, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := io.WriteString(writer, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func testSource(t *testing.T, wikidataStatus int) *Source {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sparql" || !strings.Contains(r.URL.Query().Get("query"), "P10100") || r.UserAgent() != userAgent {
			t.Errorf("unexpected Wikidata request %s", r.URL)
		}
		w.WriteHeader(wikidataStatus)
		_, _ = io.WriteString(w, testWikidata)
	}))
	t.Cleanup(server.Close)
	files := map[string][]byte{
		sitemapIndex: []byte(testIndex),
		"https://www.senscritique.com/sitemaps/products/film/film_0.xml.gz": gzipped(t, `<url><loc>https://www.senscritique.com/film/claude/136179847</loc></url><url><loc>https://www.senscritique.com/film/jupiter/1</loc></url>`),
		"https://www.senscritique.com/sitemaps/products/film/film_1.xml.gz": gzipped(t, `<url><loc>https://www.senscritique.com/film/jupiter/2</loc></url><url><loc>https://www.senscritique.com/film/bad/0</loc></url>`),
	}
	return &Source{
		sitemap: func(_ context.Context, url string) ([]byte, error) {
			body, ok := files[url]
			if !ok {
				t.Errorf("unexpected sitemap %s", url)
			}
			return body, nil
		},
		wikidata: server.Client(), wikidataOrigin: server.URL, minPages: 3, minWikidata: 1,
	}
}

func TestSourceResolve(t *testing.T) {
	films := []Film{{1, "Un"}, {2, "Deux"}, {3, "Trois"}, {7, "Claude"}, {8, "Jupiter"}}
	got, err := testSource(t, http.StatusOK).Resolve(t.Context(), films)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[int64]int64{1: 11, 7: 136179847}; !maps.Equal(got, want) {
		t.Fatalf("resolved=%v want %v", got, want)
	}
}

func TestSourceRejectsIncompleteEvidence(t *testing.T) {
	for name, change := range map[string]func(*Source){
		"few pages": func(s *Source) { s.minPages = 4 },
		"few films": func(s *Source) { s.minWikidata = 2 },
		"empty index": func(s *Source) {
			s.sitemap = func(context.Context, string) ([]byte, error) { return []byte("<html>"), nil }
		},
		"corrupt file": func(s *Source) {
			s.sitemap = func(_ context.Context, url string) ([]byte, error) {
				if url == sitemapIndex {
					return []byte(testIndex), nil
				}
				return []byte{0x1f, 0x8b, 0}, nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			source := testSource(t, http.StatusOK)
			change(source)
			if ids, err := source.Resolve(t.Context(), []Film{{7, "Claude"}}); err == nil {
				t.Fatalf("accepted %v", ids)
			}
		})
	}
	if _, err := testSource(t, http.StatusTooManyRequests).Resolve(t.Context(), nil); err == nil {
		t.Fatal("Wikidata failure accepted")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSitemapFetcher(t *testing.T) {
	reply := func(r *http.Request, status int, contentType string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader("<xml>")), Request: r}
	}
	for _, tc := range []struct {
		name        string
		statuses    []int // By proxy; 0 is a transport failure.
		contentType string
		requests    int
		blocked, ok bool
	}{
		{"success", []int{200, 200}, "binary/octet-stream", 1, false, true},
		{"refusal is final", []int{403, 200}, "binary/octet-stream", 1, true, false},
		{"rate limit is final", []int{429, 200}, "binary/octet-stream", 1, true, false},
		{"missing file", []int{404, 200}, "binary/octet-stream", 1, false, false},
		{"broken proxy", []int{0, 200}, "binary/octet-stream", 2, false, true},
		{"challenge page", []int{200, 200}, "text/html", 1, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			clients := []*http.Client{}
			for _, status := range tc.statuses {
				clients = append(clients, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					requests++
					if r.UserAgent() != userAgent {
						t.Errorf("user agent %q", r.UserAgent())
					}
					if status == 0 {
						return nil, errors.New("proxy secret-host refused")
					}
					return reply(r, status, tc.contentType), nil
				})})
			}
			fetch, err := newSitemapFetcher(clients)
			if err != nil {
				t.Fatal(err)
			}
			_, err = fetch(t.Context(), sitemapIndex)
			if (err == nil) != tc.ok || errors.Is(err, ErrBlocked) != tc.blocked || requests != tc.requests {
				t.Fatalf("err=%v requests=%d", err, requests)
			}
			if _, err := fetch(t.Context(), "https://www.senscritique.com/film/-/1"); err == nil || requests != tc.requests {
				t.Fatal("fetched a page outside the sitemap")
			}
		})
	}
}
