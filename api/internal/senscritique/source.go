package senscritique

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"

	"messeances/api/internal/syncproxy"
)

const (
	userAgent      = "MesSeancesBot/1.0 (https://messeances.fr)"
	sitemapIndex   = "https://www.senscritique.com/sitemaps/products.xml"
	wikidataOrigin = "https://query.wikidata.org"
	// P10100 is the SensCritique work ID and P4947 the TMDB movie ID. Direct
	// claims leave deprecated statements out.
	wikidataQuery = `SELECT ?tmdb ?senscritique WHERE { ?film wdt:P10100 ?senscritique ; wdt:P4947 ?tmdb }`

	maxSitemapFiles   = 40
	maxSitemapBytes   = 64 << 20
	maxResponseBytes  = 16 << 20
	wikidataTimeout   = 90 * time.Second
	minFilmPages      = 100_000 // About 282,000 pages in December 2026.
	minWikidataFilms  = 1_000   // About 6,800 films in December 2026.
	maxIdentifierSize = 18      // Digits; always fits an int64.
)

// ErrBlocked reports that SensCritique refused the request. The refusal is
// final for the run: no other proxy is tried.
var ErrBlocked = errors.New("SensCritique access blocked")

var (
	filmSitemap = regexp.MustCompile(`<loc>(https://www\.senscritique\.com/sitemaps/products/film/film_[0-9]{1,4}\.xml\.gz)</loc>`)
	filmPage    = regexp.MustCompile(`<loc>https://www\.senscritique\.com/film/([A-Za-z0-9_-]+)/([1-9][0-9]*)</loc>`)
	validFile   = regexp.MustCompile(`^https://www\.senscritique\.com/sitemaps/products/film/film_[0-9]{1,4}\.xml\.gz$`)
)

// Source reads the public SensCritique sitemap through the sync proxies, and
// Wikidata directly.
type Source struct {
	sitemap        func(context.Context, string) ([]byte, error)
	wikidata       *http.Client
	wikidataOrigin string
	minPages       int
	minWikidata    int
}

func NewSource(proxies []syncproxy.Proxy, timeout time.Duration) (*Source, error) {
	clients, err := syncproxy.NewHTTPClients(proxies, timeout, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
	if err != nil {
		return nil, errors.New("SensCritique transport unavailable")
	}
	fetch, err := newSitemapFetcher(clients)
	if err != nil {
		return nil, err
	}
	return &Source{sitemap: fetch, wikidata: &http.Client{Timeout: wikidataTimeout}, wikidataOrigin: wikidataOrigin, minPages: minFilmPages, minWikidata: minWikidataFilms}, nil
}

func newSitemapFetcher(clients []*http.Client) (func(context.Context, string) ([]byte, error), error) {
	executor, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{
		Clients: clients, ProxyBacked: true, MaxResponseBytes: maxResponseBytes, CancelReadOnContext: true,
		ValidURL: func(u *url.URL) bool {
			return u != nil && (u.String() == sitemapIndex || validFile.MatchString(u.String()))
		},
		Headers: http.Header{"User-Agent": {userAgent}},
		Retry:   syncproxy.RetryPolicy{RequestScopedFailures: true},
	})
	if err != nil {
		return nil, errors.New("SensCritique transport unavailable")
	}
	policy := syncproxy.ResponsePolicy{BeforeRead: func(status int) (*syncproxy.Failure, bool) {
		switch {
		case status == http.StatusOK:
			return nil, false
		case status >= 500:
			return &syncproxy.Failure{Kind: syncproxy.FailureServer, StatusCode: status}, true
		case status == http.StatusForbidden || status == http.StatusTooManyRequests:
			return &syncproxy.Failure{Kind: syncproxy.FailureChallenge, StatusCode: status}, false
		}
		return &syncproxy.Failure{Kind: syncproxy.FailureStatus, StatusCode: status}, false
	}}
	mediaTypes := []string{"binary/octet-stream", "application/octet-stream", "application/gzip", "application/x-gzip", "application/xml", "text/xml"}
	return func(ctx context.Context, rawURL string) ([]byte, error) {
		body, failure := executor.Do(ctx, syncproxy.Request{Method: http.MethodGet, URL: rawURL, MediaTypes: mediaTypes, NoRedirect: true}, policy)
		if failure == nil {
			return body, nil
		}
		if failure.Kind == syncproxy.FailureChallenge {
			return nil, ErrBlocked
		}
		// The cause may name a proxy: only the kind and the status are kept.
		return nil, fmt.Errorf("SensCritique sitemap unavailable (kind %d, status %d)", failure.Kind, failure.StatusCode)
	}, nil
}

// Resolve returns the SensCritique ID of each film it can identify, by TMDB ID.
func (s *Source) Resolve(ctx context.Context, films []Film) (map[int64]int64, error) {
	wikidata, err := s.wikidataFilms(ctx)
	if err != nil {
		return nil, err
	}
	index := newTitleIndex(films)
	if err := s.readSitemap(ctx, index); err != nil {
		return nil, err
	}
	return resolve(films, wikidata, index), nil
}

func (s *Source) readSitemap(ctx context.Context, index titleIndex) error {
	body, err := s.sitemap(ctx, sitemapIndex)
	if err != nil {
		return err
	}
	files := []string{}
	for _, match := range filmSitemap.FindAllSubmatch(body, -1) {
		files = append(files, string(match[1]))
	}
	slices.Sort(files)
	files = slices.Compact(files)
	if len(files) == 0 || len(files) > maxSitemapFiles {
		return fmt.Errorf("unexpected SensCritique sitemap index: %d film files", len(files))
	}
	pages := 0
	for _, file := range files {
		body, err := s.sitemap(ctx, file)
		if err != nil {
			return err
		}
		if body, err = decompress(body); err != nil {
			return err
		}
		for _, match := range filmPage.FindAllSubmatch(body, -1) {
			if id, ok := parseID(string(match[2])); ok {
				index.add(string(match[1]), id)
				pages++
			}
		}
	}
	// A partial sitemap hides homonyms, which would make wrong titles unique.
	if pages < s.minPages {
		return fmt.Errorf("incomplete SensCritique sitemap: %d film pages", pages)
	}
	return nil
}

func decompress(body []byte) ([]byte, error) {
	if !bytes.HasPrefix(body, []byte{0x1f, 0x8b}) {
		return body, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid SensCritique sitemap file")
	}
	content, err := io.ReadAll(io.LimitReader(reader, maxSitemapBytes+1))
	if err != nil || len(content) > maxSitemapBytes {
		return nil, errors.New("invalid SensCritique sitemap file")
	}
	return content, nil
}

// wikidataFilms maps TMDB IDs to SensCritique IDs, without the films or pages
// Wikidata associates several times.
func (s *Source) wikidataFilms(ctx context.Context) (map[int64]int64, error) {
	unavailable := errors.New("read SensCritique IDs from Wikidata failed")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.wikidataOrigin+"/sparql?"+url.Values{"query": {wikidataQuery}}.Encode(), nil)
	if err != nil {
		return nil, unavailable
	}
	request.Header.Set("Accept", "application/sparql-results+json")
	request.Header.Set("User-Agent", userAgent)
	response, err := s.wikidata.Do(request)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", unavailable, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(body) > maxResponseBytes {
		return nil, unavailable
	}
	var result struct {
		Results struct {
			Bindings []struct {
				TMDB         struct{ Value string } `json:"tmdb"`
				SensCritique struct{ Value string } `json:"senscritique"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &result) != nil {
		return nil, unavailable
	}
	films := make(map[int64]int64, len(result.Results.Bindings))
	pages := make(map[int64]int64, len(result.Results.Bindings))
	for _, binding := range result.Results.Bindings {
		tmdbID, validTMDB := parseID(binding.TMDB.Value)
		id, validID := parseID(binding.SensCritique.Value)
		if !validTMDB || !validID {
			continue
		}
		claim(films, tmdbID, id)
		claim(pages, id, tmdbID)
	}
	for tmdbID, id := range films {
		if id == ambiguous || pages[id] == ambiguous {
			delete(films, tmdbID)
		}
	}
	if len(films) < s.minWikidata {
		return nil, fmt.Errorf("incomplete Wikidata SensCritique IDs: %d films", len(films))
	}
	return films, nil
}

func claim(owners map[int64]int64, key, value int64) {
	if current, exists := owners[key]; exists && current != value {
		value = ambiguous
	}
	owners[key] = value
}

func parseID(value string) (int64, bool) {
	if len(value) == 0 || len(value) > maxIdentifierSize {
		return 0, false
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}
