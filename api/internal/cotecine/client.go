package cotecine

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

const sourceName = "Cotecine"

// MaxResponseBytes bounds one programme page; the largest observed pages
// list two weeks of sessions in under 1 MiB.
const MaxResponseBytes = 8 << 20

const (
	// programmeRoute is the Cinegroup page listing the whole programme.
	programmeRoute = "seances/"
	// ticketingRoute is the ticketing funnel page listing the films on sale and
	// the prefix of its booking pages.
	ticketingRoute = "reserver/"
	// posterHost serves the posters cinemas upload; the others are on the
	// AlloCiné CDN.
	posterHost = "static.cotecine.fr"
	// ticketingDataRoute answers the days of a film and the sessions of a day.
	ticketingDataRoute = "reserver/ajax/"
)

var (
	// OperationProgramme covers the page listing a site's programme or films.
	OperationProgramme = syncproxy.Operation{Name: "programme", Phase: syncproxy.PhaseProgram}
	// OperationTicketing covers the days, sessions and booking pages of a
	// ticketing funnel.
	OperationTicketing = syncproxy.Operation{Name: "ticketing", Phase: syncproxy.PhaseShowings}
)

// ticketingQuery selects a film, then one of its days.
var ticketingQuery = regexp.MustCompile(`^modresa_film=[1-9][0-9]{0,9}(?:&modresa_jour=[0-9]{4}-[0-9]{2}-[0-9]{2})?$`)

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}

// Client fetches Cinegroup programmes and ticketing funnels through the proxies.
type Client struct{ executor *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("cotecine", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid Cotecine proxy transport")
	}
	return newClient(clients, nil)
}

// ProgrammeURL is the programme page of a configured site.
func ProgrammeURL(website string) string { return website + programmeRoute }

// allowedURL accepts the programme, ticketing and booking pages of any valid
// Cinegroup site, the ticketing data of one film and an uploaded poster; Sync only builds URLs from
// configured sources.
func allowedURL(u *url.URL) bool {
	if u == nil || u.User != nil || u.Opaque != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	raw, query, hasQuery := strings.Cut(u.String(), "?")
	if u.Host == posterHost {
		return !hasQuery && strings.HasPrefix(u.Path, "/tb/Affiches/") && schedule.ValidCotecinePosterURL(raw)
	}
	if hasQuery {
		website, ok := strings.CutSuffix(raw, ticketingDataRoute)
		return ok && ticketingQuery.MatchString(query) && schedule.ValidCotecineWebsite(website)
	}
	if i := strings.LastIndex(raw, ticketingRoute+"F"); i > 0 && bookingPattern.MatchString(raw[i:]) {
		return schedule.ValidCotecineWebsite(raw[:i])
	}
	for _, route := range []string{programmeRoute, ticketingRoute} {
		if website, ok := strings.CutSuffix(raw, route); ok {
			return schedule.ValidCotecineWebsite(website)
		}
	}
	return false
}

func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	e, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: clients, ProxyBacked: true, ValidURL: allowedURL, MaxResponseBytes: MaxResponseBytes, Headers: http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept-Language": {"fr-FR,fr;q=0.9"}}, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true, RequestScopedFailures: true}})
	if err != nil {
		return nil, fmt.Errorf("invalid Cotecine executor")
	}
	return &Client{executor: e}, nil
}

func (c *Client) RequestCount() int { return c.executor.RequestCount() }

// Programme fetches the programme page of a configured site.
func (c *Client) Programme(ctx context.Context, website string) ([]byte, error) {
	return c.get(ctx, OperationProgramme, website, ProgrammeURL(website), pageRequest)
}

// Ticketing fetches the page listing the films on sale of a ticketing funnel.
func (c *Client) Ticketing(ctx context.Context, website string) ([]byte, error) {
	return c.get(ctx, OperationProgramme, website, website+ticketingRoute, pageRequest)
}

// TicketingDays fetches the days a film is on sale.
func (c *Client) TicketingDays(ctx context.Context, website, film string) ([]byte, error) {
	return c.get(ctx, OperationTicketing, website, website+ticketingDataRoute+"?modresa_film="+film, dataRequest)
}

// TicketingSessions fetches the sessions of a film on one of its days.
func (c *Client) TicketingSessions(ctx context.Context, website, film, day string) ([]byte, error) {
	return c.get(ctx, OperationTicketing, website, website+ticketingDataRoute+"?modresa_film="+film+"&modresa_jour="+day, dataRequest)
}

// Booking fetches the booking page of a session.
func (c *Client) Booking(ctx context.Context, website, booking string) ([]byte, error) {
	if !strings.HasPrefix(booking, website+ticketingRoute) {
		return nil, syncproxy.InvalidRequest(sourceName, OperationTicketing)
	}
	return c.get(ctx, OperationTicketing, website, booking, pageRequest)
}

// Poster fetches a poster on posterHost. A missing one is refused with a 404,
// whose body is an "Affiche à venir" image browsers would display.
func (c *Client) Poster(ctx context.Context, poster string) error {
	u, err := url.Parse(poster)
	if err != nil || u.Host != posterHost || !allowedURL(u) {
		return syncproxy.InvalidRequest(sourceName, OperationTicketing)
	}
	request := syncproxy.Request{Method: http.MethodGet, URL: poster, NoRedirect: true, MediaTypes: []string{"image/jpeg", "image/png", "image/webp"}}
	if _, failure := c.executor.Do(ctx, request, syncproxy.StandardResponsePolicy()); failure != nil {
		return syncproxy.NewRequestError(sourceName, OperationTicketing, http.MethodGet, poster, failure)
	}
	return nil
}

var (
	pageRequest = syncproxy.Request{MediaTypes: []string{"text/html", "application/xhtml+xml"}}
	// dataRequest accepts HTML because a film without session is answered in
	// plain text under that type.
	dataRequest = syncproxy.Request{MediaTypes: []string{"application/json", "text/html"}, Headers: http.Header{"X-Requested-With": {"XMLHttpRequest"}}}
)

func (c *Client) get(ctx context.Context, operation syncproxy.Operation, website, raw string, request syncproxy.Request) ([]byte, error) {
	u, err := url.Parse(raw)
	if !schedule.ValidCotecineWebsite(website) || err != nil || !allowedURL(u) {
		return nil, syncproxy.InvalidRequest(sourceName, operation)
	}
	request.Method, request.URL, request.NoRedirect = http.MethodGet, raw, true
	body, failure := c.executor.Do(ctx, request, syncproxy.StandardResponsePolicy())
	if failure == nil {
		return body, nil
	}
	return nil, syncproxy.NewRequestError(sourceName, operation, http.MethodGet, raw, failure)
}
