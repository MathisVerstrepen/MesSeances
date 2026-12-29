package cinemovida

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/schedule"
	"messeances/api/internal/sourcepages"
	"messeances/api/internal/syncproxy"
)

const (
	APIBaseURL = "https://www.cine-movida.com"
	// CinemasURL is the theater catalog static query published on 2026-12-29.
	// A rebuild can change its hash; discovery then finds the new one.
	CinemasURL         = APIBaseURL + "/page-data/sq/d/2379724323.json"
	PageDataURL        = APIBaseURL + boxoffice.PageDataIndexPath
	MaxResponseBytes   = 16 << 20
	MaxHTMLBytes       = 2 << 20
	MaxRequestURLBytes = 8 << 10
	MovieBatchSize     = 50
	WorkerCount        = 16
)

// Operation names one kind of request; its phase drives sync classification.
type Operation = syncproxy.Operation

var (
	OperationCinemas  = syncproxy.Operation{Name: "cinemas", Phase: syncproxy.PhaseCinemas}
	OperationProgram  = syncproxy.Operation{Name: "scheduled movies", Phase: syncproxy.PhaseProgram}
	OperationSchedule = syncproxy.Operation{Name: "schedule", Phase: syncproxy.PhaseShowings}
	OperationMovies   = syncproxy.Operation{Name: "movies", Phase: syncproxy.PhaseMovies}
	OperationCheckout = syncproxy.Operation{Name: "checkout", Phase: syncproxy.PhaseShowings}
)

// sourceName labels Ciné-Movida request errors.
const sourceName = "Ciné-Movida"

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}
type Client struct{ json, checkout *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("cinemovida", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid Ciné-Movida proxy transport")
	}
	return newClient(clients, nil)
}

func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	makeExecutor := func(checkout bool) (*syncproxy.Executor, error) {
		valid, limit := allowedURL, int64(MaxResponseBytes)
		if checkout {
			valid, limit = checkoutURLAllowed, MaxHTMLBytes
		}
		copies := make([]*http.Client, len(clients))
		for i, c := range clients {
			copy := *c
			copy.Jar = nil
			copy.CheckRedirect = syncproxy.NewRedirectChecker(valid)
			if checkout {
				base := copy.Transport
				if base == nil {
					base = http.DefaultTransport
				}
				copy.Transport = checkoutTransport{base: base}
				copy.CheckRedirect = checkoutRedirect
			}
			copies[i] = &copy
		}
		return syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: copies, ProxyBacked: true, ValidURL: valid, MaxResponseBytes: limit, Headers: http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept": {"application/json"}}, AdvanceNextOnRetry: true, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true}})
	}
	j, err := makeExecutor(false)
	if err != nil {
		return nil, err
	}
	c, err := makeExecutor(true)
	if err != nil {
		return nil, err
	}
	return &Client{json: j, checkout: c}, nil
}
func (c *Client) RequestCount() int { return c.json.RequestCount() + c.checkout.RequestCount() }
func (c *Client) Get(ctx context.Context, op Operation, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || u.String() != raw || strings.Contains(raw, "#") || !allowedURL(u) || !jsonOperationMatchesURL(op, u) {
		return nil, syncproxy.InvalidRequest(sourceName, op)
	}
	return request(ctx, c.json, op, syncproxy.Request{Method: http.MethodGet, URL: raw})
}
func (c *Client) Checkout(ctx context.Context, raw string, start time.Time) ([]byte, error) {
	b := checkoutBinding{source: raw, start: start}
	u, err := url.Parse(raw)
	if err != nil || !originalCheckoutURL(u) || !boundCheckoutURL(u, b) || start.IsZero() || start.Nanosecond() != 0 {
		return nil, syncproxy.InvalidRequest(sourceName, OperationCheckout)
	}
	ctx = context.WithValue(ctx, checkoutKey{}, b)
	return request(ctx, c.checkout, OperationCheckout, syncproxy.Request{Method: http.MethodGet, URL: raw, AllowRedirect: true, MediaTypes: []string{"text/html", "application/xhtml+xml"}, Headers: http.Header{"Accept": {"text/html"}}})
}
func request(ctx context.Context, e *syncproxy.Executor, op Operation, r syncproxy.Request) ([]byte, error) {
	body, failure := e.Do(ctx, r, syncproxy.StandardResponsePolicy())
	if failure == nil {
		return body, nil
	}
	return nil, syncproxy.NewRequestError(sourceName, op, r.Method, r.URL, failure)
}

func safeURL(u *url.URL) bool {
	if u == nil || len(u.String()) > MaxRequestURLBytes || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.ForceQuery || u.Host != u.Hostname() || u.RawPath != "" || strings.ContainsAny(u.String(), "\\#") || strings.ContainsFunc(u.String(), func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return !strings.ContainsAny(u.Path, "%\\")
}
func allowedURL(u *url.URL) bool {
	if !safeURL(u) || u.Host != "www.cine-movida.com" {
		return false
	}
	if u.String() == APIBaseURL+"/sitemap-0.xml" {
		return true
	}
	for _, op := range []Operation{OperationCinemas, OperationProgram, OperationSchedule, OperationMovies} {
		if jsonOperationMatchesURL(op, u) {
			return true
		}
	}
	return false
}
func jsonOperationMatchesURL(op Operation, u *url.URL) bool {
	if op == OperationCinemas {
		// The catalog is one of the static queries the home page data lists.
		return u.String() == PageDataURL || u.String() == APIBaseURL+u.Path && boxoffice.IsStaticQueryPath(u.Path)
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Encode() != u.RawQuery {
		return false
	}
	switch op {
	case OperationProgram:
		return u.Path == "/api/gatsby-source-boxofficeapi/scheduledMovies" && len(q) == 1 && len(q["theaterId"]) == 1 && schedule.ValidCinemovidaIdentity("theater", q.Get("theaterId"))
	case OperationMovies:
		if u.Path != "/api/gatsby-source-boxofficeapi/movies" || len(q) != 3 || len(q["basic"]) != 1 || q.Get("basic") != "false" || len(q["castingLimit"]) != 1 || q.Get("castingLimit") != "3" || len(q["ids"]) == 0 || len(q["ids"]) > MovieBatchSize {
			return false
		}
		seen := map[string]bool{}
		for _, id := range q["ids"] {
			if !schedule.ValidCinemovidaIdentity("movie", id) || seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
	case OperationSchedule:
		var theater struct {
			ID       string `json:"id"`
			TimeZone string `json:"timeZone"`
		}
		if u.Path != "/api/gatsby-source-boxofficeapi/schedule" || len(q) != 4 || len(q["theaters"]) != 1 || len(q["includeAllMovies"]) != 1 || q.Get("includeAllMovies") != "true" || len(q["from"]) != 1 || len(q["to"]) != 1 || json.Unmarshal([]byte(q.Get("theaters")), &theater) != nil {
			return false
		}
		compact, _ := json.Marshal(theater)
		const layout = "2006-01-02T15:04:05"
		from, e1 := time.Parse(layout, q.Get("from"))
		to, e2 := time.Parse(layout, q.Get("to"))
		return string(compact) == q.Get("theaters") && schedule.ValidCinemovidaIdentity("theater", theater.ID) && theater.TimeZone == schedule.Timezone && e1 == nil && e2 == nil && from.Format(layout) == q.Get("from") && to.Format(layout) == q.Get("to") && from.Format("15:04:05") == "00:00:00" && to.Format("15:04:05") == "00:00:00" && to.After(from)
	}
	return false
}
func programURL(id string) string {
	return APIBaseURL + "/api/gatsby-source-boxofficeapi/scheduledMovies?" + url.Values{"theaterId": {id}}.Encode()
}
func moviesURL(ids []string) string {
	return APIBaseURL + "/api/gatsby-source-boxofficeapi/movies?" + url.Values{"basic": {"false"}, "castingLimit": {"3"}, "ids": ids}.Encode()
}
func scheduleURL(id, from, through string) string {
	theater, _ := json.Marshal(struct {
		ID       string `json:"id"`
		TimeZone string `json:"timeZone"`
	}{id, schedule.Timezone})
	end, _ := time.Parse(time.DateOnly, through)
	// Include the final source bucket's next-calendar-day starts without
	// excluding valid same-calendar midnight starts at the leading boundary.
	return APIBaseURL + "/api/gatsby-source-boxofficeapi/schedule?" + url.Values{"theaters": {string(theater)}, "includeAllMovies": {"true"}, "from": {from + "T00:00:00"}, "to": {end.AddDate(0, 0, 2).Format(time.DateOnly) + "T00:00:00"}}.Encode()
}

var checkoutDestination = regexp.MustCompile(`^/reserver/F[1-9][0-9]*/D([1-9][0-9]*)/(VF|VO)/[1-9][0-9]*/$`)

type checkoutKey struct{}
type checkoutBinding struct {
	source string
	start  time.Time
}

func originalCheckoutURL(u *url.URL) bool {
	if !safeURL(u) {
		return false
	}
	for _, id := range []string{"P0176", "P0218", "P7951", "P0876"} {
		if schedule.ValidCinemovidaBookingURL(u.String(), id) {
			return true
		}
	}
	return false
}
func checkoutURLAllowed(u *url.URL) bool {
	if originalCheckoutURL(u) {
		return true
	}
	if !safeURL(u) || len(u.String()) > 4096 || u.RawQuery != "" || !checkoutDestination.MatchString(u.Path) {
		return false
	}
	for _, id := range []string{"P0176", "P0218", "P7951", "P0876"} {
		if u.Host == schedule.CinemovidaBookingHost(id) {
			return true
		}
	}
	return false
}
func boundCheckoutURL(u *url.URL, b checkoutBinding) bool {
	if !checkoutURLAllowed(u) {
		return false
	}
	source, err := url.Parse(b.source)
	if err != nil || !originalCheckoutURL(source) || source.Host != u.Host {
		return false
	}
	if u.String() == b.source {
		return true
	}
	parts := checkoutDestination.FindStringSubmatch(u.Path)
	return len(parts) != 0 && parts[1] == strconv.FormatInt(b.start.Unix(), 10)
}
func checkoutRedirect(r *http.Request, via []*http.Request) error {
	valid := false
	if r != nil && len(via) == 1 && via[0] != nil && via[0].Method == http.MethodGet && r.Method == http.MethodGet {
		b, ok := via[0].Context().Value(checkoutKey{}).(checkoutBinding)
		valid = ok && via[0].URL.String() == b.source && r.URL.String() != b.source && boundCheckoutURL(r.URL, b)
	}
	return syncproxy.NewRedirectChecker(func(*url.URL) bool { return valid })(r, via)
}

type checkoutTransport struct{ base http.RoundTripper }

func (t checkoutTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	b, ok := req.Context().Value(checkoutKey{}).(checkoutBinding)
	reject := func() (*http.Response, error) {
		return nil, syncproxy.NewRedirectChecker(func(*url.URL) bool { return false })(req, nil)
	}
	if !ok || !boundCheckoutURL(req.URL, b) {
		return reject()
	}
	r, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if r.StatusCode >= 300 && r.StatusCode <= 399 {
		raw := r.Header.Get("Location")
		u, err := url.Parse(raw)
		valid := err == nil && len(r.Header.Values("Location")) == 1 && u.String() == raw && !strings.Contains(raw, "#")
		if valid && u.Host == "" && u.Scheme == "" && strings.HasPrefix(raw, "/reserver/") {
			u.Scheme, u.Host = "https", req.URL.Host
		}
		if !valid || !checkoutDestination.MatchString(u.Path) || !boundCheckoutURL(u, b) {
			if r.Body != nil {
				_ = r.Body.Close()
			}
			return reject()
		}
	}
	return r, nil
}

func (c *Client) MoviePageIndex(ctx context.Context) ([]byte, error) {
	return sourcepages.Fetch(ctx, c.json, APIBaseURL+"/sitemap-0.xml")
}
