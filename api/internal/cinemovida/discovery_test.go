package cinemovida

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/syncproxy"
)

// A site rebuild moves the theater catalog to another static query hash.
func TestSyncDiscoversRebuiltCatalogQuery(t *testing.T) {
	const (
		events   = `{"data":{"allEvent":{"nodes":[]}}}`
		settings = `{"data":{"settings":{},"allTheater":{"nodes":[{"id":"P0176","ticketingProvider":"default"},{"id":"P0218","ticketingProvider":"default"},{"id":"P7951","ticketingProvider":"default"},{"id":"P0876","ticketingProvider":"default"}]}}}`
	)
	index := []string{CinemasURL, PageDataURL}
	walk := append(slices.Clone(index), APIBaseURL+boxoffice.StaticQueryPath("1575531621"), APIBaseURL+boxoffice.StaticQueryPath("677546327"), APIBaseURL+boxoffice.StaticQueryPath("906269967"))
	for _, tc := range []struct {
		name string
		// known is the status of CinemasURL when it does not serve the catalog.
		known   int
		page    string
		catalog bool
		gone    string
		want    []string
		ok      bool
	}{
		{name: "known", catalog: true, want: walk[:1], ok: true},
		{name: "rebuilt", known: 404, catalog: true, want: walk, ok: true},
		{name: "rebuilt during discovery", known: 404, catalog: true, gone: walk[3], want: append(slices.Clone(walk[:4]), walk...), ok: true},
		{name: "only bare theater ids", known: 404, want: walk},
		{name: "invalid page data", known: 404, page: `{"staticQueryHashes":["../secret"]}`, catalog: true, want: index},
		{name: "server error", known: 503, catalog: true, want: walk[:1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := goodFixture()
			original := f.get
			requests, gone := []string{}, tc.gone
			f.get = func(ctx context.Context, op Operation, raw string) ([]byte, error) {
				if op != OperationCinemas {
					return original(ctx, op, raw)
				}
				if u, err := url.Parse(raw); err != nil || !allowedURL(u) || !jsonOperationMatchesURL(op, u) {
					t.Errorf("client refuses %s", raw)
				}
				requests = append(requests, raw)
				if raw == gone {
					gone = ""
					return nil, &syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404}
				}
				switch raw {
				case CinemasURL:
					if tc.known == 404 {
						return nil, &syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404}
					}
					if tc.known != 0 {
						return nil, &syncproxy.RequestError{Kind: syncproxy.FailureServer, StatusCode: tc.known}
					}
					return cinemaBody(census()), nil
				case PageDataURL:
					if tc.page != "" {
						return []byte(tc.page), nil
					}
					return []byte(`{"path":"/","staticQueryHashes":["1575531621","2379724323","677546327","906269967"]}`), nil
				case walk[3]:
					return []byte(settings), nil
				case walk[4]:
					if tc.catalog {
						return cinemaBody(census()), nil
					}
				}
				return []byte(events), nil
			}
			d, s, err := Sync(t.Context(), f, SyncOptions{From: "2026-10-17", Now: time.Date(2026, 10, 17, 9, 0, 0, 0, time.UTC)})
			if !slices.Equal(requests, tc.want) {
				t.Fatalf("requests=%v", requests)
			}
			if tc.ok != (err == nil) {
				t.Fatalf("err=%v", err)
			}
			if tc.ok && (s.Cinemas != 4 || len(d.Theaters) != 4 || len(d.Showtimes) != 6) || !tc.ok && (len(d.Theaters) != 0 || len(d.Showtimes) != 0) {
				t.Fatalf("summary=%+v", s)
			}
		})
	}
}

func TestCatalogOperationURLs(t *testing.T) {
	for raw, want := range map[string]bool{
		CinemasURL: true,
		APIBaseURL + "/page-data/sq/d/906269967.json": true,
		PageDataURL: true,
		APIBaseURL + "/page-data/sq/d/12345678901.json":                             false,
		APIBaseURL + "/page-data/sq/d/abc.json":                                     false,
		APIBaseURL + "/page-data/films/page-data.json":                              false,
		PageDataURL + "?x=1":                                                        false,
		CinemasURL + "?x=1":                                                         false,
		strings.Replace(PageDataURL, "www.cine-movida.com", "www.cgrcinemas.fr", 1): false,
	} {
		u, err := url.Parse(raw)
		if err != nil || allowedURL(u) != want {
			t.Errorf("%s: want allowed=%t", raw, want)
		}
	}
}
