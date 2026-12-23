package notrebilletterie

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const sourceName = "Notre-Billetterie"

// MaxResponseBytes bounds one response; the largest observed catalog, a past
// season of Le Méliès, stays under 1 MiB.
const MaxResponseBytes = 8 << 20

var (
	operationCatalog  = syncproxy.Operation{Name: "catalog", Phase: syncproxy.PhaseProgram}
	operationFilmPage = syncproxy.Operation{Name: "film_page", Phase: syncproxy.PhaseProgram}
)

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}

// Client reads ticketing catalogs and larose.fr pages through the proxies.
type Client struct{ executor *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("notrebilletterie", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid Notre-Billetterie proxy transport")
	}
	return newClient(clients, nil)
}

func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	e, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: clients, ProxyBacked: true, ValidURL: allowedURL, MaxResponseBytes: MaxResponseBytes, Headers: http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept-Language": {"fr-FR,fr;q=0.9"}}, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true, RequestScopedFailures: true}})
	if err != nil {
		return nil, fmt.Errorf("invalid Notre-Billetterie executor")
	}
	return &Client{executor: e}, nil
}

// allowedURL accepts the show catalog of a venue's calendar and the cinema
// pages of larose.fr.
func allowedURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	if u.Host == laRoseHost {
		slug, film := strings.CutPrefix(u.Path, laRoseIndex+"/")
		return u.RawQuery == "" && (u.Path == laRoseIndex || film && laRoseSlug.MatchString(slug))
	}
	cinema, ok := strings.CutSuffix(u.Host, ".notre-billetterie.fr")
	calendar, okCalendar := strings.CutPrefix(u.RawQuery, "kld=")
	return ok && okCalendar && u.Path == "/api/load/shows" && schedule.ValidNotreBilletterieIdentity("theater", cinema) && schedule.ValidNotreBilletterieCalendar(calendar)
}

func (c *Client) RequestCount() int { return c.executor.RequestCount() }

// Catalog fetches the shows of a venue's calendar. A closed or unknown calendar
// answers a short text instead of JSON, which parseCatalog recognizes.
func (c *Client) Catalog(ctx context.Context, cinema, calendar string) ([]byte, error) {
	return c.get(ctx, operationCatalog, schedule.NotreBilletterieWebsite(cinema)+"api/load/shows?kld="+calendar, "application/json", "text/html")
}

// FilmPage fetches a page of larose.fr from its path.
func (c *Client) FilmPage(ctx context.Context, path string) ([]byte, error) {
	return c.get(ctx, operationFilmPage, "https://"+laRoseHost+path, "text/html")
}

func (c *Client) get(ctx context.Context, operation syncproxy.Operation, raw string, media ...string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || !allowedURL(u) {
		return nil, syncproxy.InvalidRequest(sourceName, operation)
	}
	body, failure := c.executor.Do(ctx, syncproxy.Request{Method: http.MethodGet, URL: raw, MediaTypes: media, NoRedirect: true}, syncproxy.StandardResponsePolicy())
	if failure == nil {
		return body, nil
	}
	return nil, syncproxy.NewRequestError(sourceName, operation, http.MethodGet, raw, failure)
}
