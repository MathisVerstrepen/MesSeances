package arinasoft

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const sourceName = "ArinaSoft"

// MaxResponseBytes bounds one response; the largest observed programme, 32
// films, stays under 200 kB.
const MaxResponseBytes = 4 << 20

var (
	operationProgramme = syncproxy.Operation{Name: "programme", Phase: syncproxy.PhaseProgram}
	operationWeek      = syncproxy.Operation{Name: "week", Phase: syncproxy.PhaseProgram}
	operationIndex     = syncproxy.Operation{Name: "index", Phase: syncproxy.PhaseProgram}
	operationFilm      = syncproxy.Operation{Name: "film", Phase: syncproxy.PhaseProgram}
)

// route is the programme of a site, its home page, one of its films, or a week
// of one of its films.
var route = regexp.MustCompile(`^(?:horaires\.php|index\.php|film_detail\.php\?id_film=[1-9][0-9]{0,18}|film_detail_ajax\.php\?lepremierjour=[0-9]{4}-[0-9]{2}-[0-9]{2}&id_film=[1-9][0-9]{0,18})$`)

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}

// Client reads ArinaSoft programmes through the proxies.
type Client struct{ executor *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("arinasoft", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid ArinaSoft proxy transport")
	}
	return newClient(clients, nil)
}

func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	e, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: clients, ProxyBacked: true, ValidURL: allowedURL, MaxResponseBytes: MaxResponseBytes, Headers: http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept-Language": {"fr-FR,fr;q=0.9"}}, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true, RequestScopedFailures: true}})
	if err != nil {
		return nil, fmt.Errorf("invalid ArinaSoft executor")
	}
	return &Client{executor: e}, nil
}

// allowedURL accepts the programme routes of any valid site; Sync only builds
// URLs from configured sources.
func allowedURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	raw := u.String()
	i := strings.LastIndexByte(raw, '/') + 1
	return route.MatchString(raw[i:]) && schedule.ValidArinasoftWebsite(raw[:i])
}

func (c *Client) RequestCount() int { return c.executor.RequestCount() }

// Programme fetches every film of a site, with its first week of sessions.
func (c *Client) Programme(ctx context.Context, website string) ([]byte, error) {
	return c.get(ctx, operationProgramme, website+"horaires.php")
}

// Week fetches the seven days of sessions of a film from a day.
func (c *Client) Week(ctx context.Context, website, film, day string) ([]byte, error) {
	return c.get(ctx, operationWeek, website+"film_detail_ajax.php?lepremierjour="+day+"&id_film="+film)
}

// Index fetches the home page, which on some sites lists every film.
func (c *Client) Index(ctx context.Context, website string) ([]byte, error) {
	return c.get(ctx, operationIndex, website+"index.php")
}

// Film fetches the page of a film, with its first week of sessions.
func (c *Client) Film(ctx context.Context, website, film string) ([]byte, error) {
	return c.get(ctx, operationFilm, website+"film_detail.php?id_film="+film)
}

func (c *Client) get(ctx context.Context, operation syncproxy.Operation, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || !allowedURL(u) {
		return nil, syncproxy.InvalidRequest(sourceName, operation)
	}
	body, failure := c.executor.Do(ctx, syncproxy.Request{Method: http.MethodGet, URL: raw, MediaTypes: []string{"text/html"}, NoRedirect: true}, syncproxy.StandardResponsePolicy())
	if failure == nil {
		return body, nil
	}
	return nil, syncproxy.NewRequestError(sourceName, operation, http.MethodGet, raw, failure)
}
