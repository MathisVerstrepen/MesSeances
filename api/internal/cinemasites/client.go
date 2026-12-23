package cinemasites

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"messeances/api/internal/syncproxy"
)

const sourceName = "Cinema sites"

// MaxResponseBytes bounds one response; the largest observed page, a week of
// the American Cosmograph, stays under 300 kB.
const MaxResponseBytes = 4 << 20

var operationPage = syncproxy.Operation{Name: "page", Phase: syncproxy.PhaseProgram}

// pages lists the pages read on each site, as path and query.
var pages = map[string]*regexp.Regexp{
	cosmographHost: regexp.MustCompile(`^/(?:component/progseances/\?view=seances&week=[0-9]{4}-[0-9]{2}-[0-9]{2}|[A-Za-z0-9_-]+\.html)$`),
	lePalaceHost:   regexp.MustCompile(`^/films(?:/[A-Za-z0-9_-]+)?$`),
}

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}

// Client reads the pages of the cinemas' own sites through the proxies.
type Client struct{ executor *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("cinemasites", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid cinema sites proxy transport")
	}
	return newClient(clients, nil)
}

func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	e, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: clients, ProxyBacked: true, ValidURL: allowedURL, MaxResponseBytes: MaxResponseBytes, Headers: http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept-Language": {"fr-FR,fr;q=0.9"}}, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true, RequestScopedFailures: true}})
	if err != nil {
		return nil, fmt.Errorf("invalid cinema sites executor")
	}
	return &Client{executor: e}, nil
}

func allowedURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	page, ok := pages[u.Host]
	return ok && page.MatchString(u.RequestURI())
}

func (c *Client) RequestCount() int { return c.executor.RequestCount() }

// Page fetches a page of a cinema site.
func (c *Client) Page(ctx context.Context, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || !allowedURL(u) {
		return nil, syncproxy.InvalidRequest(sourceName, operationPage)
	}
	body, failure := c.executor.Do(ctx, syncproxy.Request{Method: http.MethodGet, URL: raw, MediaTypes: []string{"text/html"}, NoRedirect: true}, syncproxy.StandardResponsePolicy())
	if failure == nil {
		return body, nil
	}
	return nil, syncproxy.NewRequestError(sourceName, operationPage, http.MethodGet, raw, failure)
}
