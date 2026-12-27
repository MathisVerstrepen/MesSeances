package cinedigital

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const sourceName = "Ciné Digital"

// MaxResponseBytes bounds one response; the largest observed catalogs stay
// under 2 MiB.
const MaxResponseBytes = 16 << 20

var (
	operationSite    = syncproxy.Operation{Name: "site", Phase: syncproxy.PhaseCinemas}
	operationCatalog = syncproxy.Operation{Name: "catalog", Phase: syncproxy.PhaseProgram}
)

// catalogs lists the only API routes ever requested. "cinemas" must stay out:
// it also returns payment settings.
var catalogs = map[string]bool{"media": true, "shows": true, "mediaoptions": true, "screens": true}

// tokenPattern is the public API token a ticketing site gives its visitors.
var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

// userAgent names the sync openly. o2switch, which hosts these sites, answers
// HTTP 406 to a bare "Mozilla/5.0".
const userAgent = "MesSeances-schedule-sync/1.0"

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}

// Client reads ticketing sites and their API through the proxies.
type Client struct{ executor *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("cinedigital", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid Ciné Digital proxy transport")
	}
	return newClient(clients, nil)
}

func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	e, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: clients, ProxyBacked: true, ValidURL: allowedURL, MaxResponseBytes: MaxResponseBytes, Headers: http.Header{"User-Agent": {userAgent}, "Accept-Language": {"fr-FR,fr;q=0.9"}}, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true, RequestScopedFailures: true}})
	if err != nil {
		return nil, fmt.Errorf("invalid Ciné Digital executor")
	}
	return &Client{executor: e}, nil
}

// allowedURL accepts a ticketing site's home page and the listed catalogs of
// the API with a token.
func allowedURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	if cinema, ok := strings.CutSuffix(u.Host, ".cine.boutique"); ok {
		return schedule.ValidCinedigitalIdentity("theater", cinema) && u.Path == "/" && u.RawQuery == ""
	}
	cinema, ok := strings.CutSuffix(u.Host, ".cineoffice.fr")
	kind, okKind := strings.CutPrefix(u.Path, "/vad/")
	token, okToken := strings.CutPrefix(u.RawQuery, "api_token=")
	return ok && okKind && okToken && schedule.ValidCinedigitalIdentity("theater", cinema) && catalogs[kind] && tokenPattern.MatchString(token)
}

func (c *Client) RequestCount() int { return c.executor.RequestCount() }

// Site fetches the home page of a cinema's ticketing site.
func (c *Client) Site(ctx context.Context, cinema string) ([]byte, error) {
	return c.get(ctx, operationSite, schedule.CinedigitalWebsite(cinema), "", []string{"text/html"})
}

// Catalog fetches one catalog of an API host.
func (c *Client) Catalog(ctx context.Context, api, kind, token string) ([]byte, error) {
	return c.get(ctx, operationCatalog, "https://"+api+".cineoffice.fr/vad/"+kind, "?api_token="+token, nil)
}

// get fetches base+query. Errors only ever name base: the query holds a token.
func (c *Client) get(ctx context.Context, operation syncproxy.Operation, base, query string, media []string) ([]byte, error) {
	u, err := url.Parse(base + query)
	if err != nil || !allowedURL(u) {
		return nil, syncproxy.InvalidRequest(sourceName, operation)
	}
	body, failure := c.executor.Do(ctx, syncproxy.Request{Method: http.MethodGet, URL: base + query, MediaTypes: media, NoRedirect: true}, syncproxy.StandardResponsePolicy())
	if failure == nil {
		return body, nil
	}
	// A transport error also quotes the requested URL.
	safe := *failure
	var transport *url.Error
	if errors.As(safe.Cause, &transport) {
		safe.Cause = transport.Err
	}
	return nil, syncproxy.NewRequestError(sourceName, operation, http.MethodGet, base, &safe)
}
