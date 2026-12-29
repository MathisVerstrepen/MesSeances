package noecinemas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/schedule"
	"messeances/api/internal/sourcepages"
	"messeances/api/internal/syncproxy"
)

const (
	APIBaseURL = "https://www.noecinemas.com"
	// CinemasURL is the theater catalog static query of the 2026-12-29 build.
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
	OperationRoom     = syncproxy.Operation{Name: "room", Phase: syncproxy.PhaseShowings}
)

// sourceName labels Noé Cinémas request errors.
const sourceName = "Noé Cinémas"

type ClientConfig struct {
	Proxies []syncproxy.Proxy
	Timeout time.Duration
}
type Client struct{ json, room *syncproxy.Executor }

func NewClient(config ClientConfig) (*Client, error) {
	if err := syncproxy.ValidateSourceConfig("noecinemas", config.Proxies, config.Timeout); err != nil {
		return nil, err
	}
	clients, err := syncproxy.NewHTTPClients(config.Proxies, config.Timeout, syncproxy.NewRedirectChecker(allowedURL))
	if err != nil {
		return nil, fmt.Errorf("invalid Noé Cinémas proxy transport")
	}
	return newClient(clients, nil)
}
func newClient(clients []*http.Client, sleep func(context.Context, time.Duration) error) (*Client, error) {
	makeExecutor := func(limit int64, valid func(*url.URL) bool) (*syncproxy.Executor, error) {
		copies := make([]*http.Client, len(clients))
		for i, c := range clients {
			copy := *c
			copy.Jar = nil
			copy.CheckRedirect = syncproxy.NewRedirectChecker(valid)
			copies[i] = &copy
		}
		return syncproxy.NewExecutor(syncproxy.ExecutorConfig{Clients: copies, ProxyBacked: true, ValidURL: valid, MaxResponseBytes: limit, Headers: http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept": {"application/json"}}, AdvanceNextOnRetry: true, CancelReadOnContext: true, Retry: syncproxy.RetryPolicy{Sleep: sleep, PreserveFailureAfterWait: true}})
	}
	j, err := makeExecutor(MaxResponseBytes, allowedURL)
	if err != nil {
		return nil, err
	}
	r, err := makeExecutor(MaxHTMLBytes, roomURLAllowed)
	if err != nil {
		return nil, err
	}
	return &Client{json: j, room: r}, nil
}
func (c *Client) RequestCount() int { return c.json.RequestCount() + c.room.RequestCount() }
func (c *Client) Get(ctx context.Context, op Operation, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || !operationMatchesURL(op, u) {
		return nil, syncproxy.InvalidRequest(sourceName, op)
	}
	e := c.json
	r := syncproxy.Request{Method: http.MethodGet, URL: raw}
	if op == OperationRoom {
		e = c.room
		r.MediaTypes = []string{"text/html", "application/xhtml+xml"}
		r.Headers = http.Header{"Accept": {"text/html"}}
		r.AllowRedirect = true
	}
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
	return !strings.ContainsAny(u.Path, "%\\") && !strings.ContainsFunc(u.Path, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}
func allowedURL(u *url.URL) bool {
	if !safeURL(u) || u.Host != "www.noecinemas.com" {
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

var roomDestination = regexp.MustCompile(`^/reserver/F[0-9]+/D[0-9]{10}/(VF|VO)/[1-9][0-9]*/$`)

func roomURLAllowed(u *url.URL) bool {
	return safeURL(u) && len(u.String()) <= 4096 && u.Host == "achat.cinema-laigle.com" && u.RawQuery == "" && (schedule.ValidNoeCinemasBookingURL(u.String(), "P8088") || roomDestination.MatchString(u.Path))
}
func operationMatchesURL(op Operation, u *url.URL) bool {
	if op == OperationRoom {
		return u != nil && schedule.ValidNoeCinemasBookingURL(u.String(), "P8088")
	}
	return safeURL(u) && u.Host == "www.noecinemas.com" && jsonOperationMatchesURL(op, u)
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
		return u.Path == "/api/gatsby-source-boxofficeapi/scheduledMovies" && len(q) == 1 && len(q["theaterId"]) == 1 && schedule.ValidNoeCinemasIdentity("theater", q.Get("theaterId"))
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
		return string(compact) == q.Get("theaters") && schedule.ValidNoeCinemasIdentity("theater", theater.ID) && theater.TimeZone == schedule.Timezone && e1 == nil && e2 == nil && from.Format(layout) == q.Get("from") && to.Format(layout) == q.Get("to") && from.Format("15:04:05") == "03:00:00" && to.Format("15:04:05") == "03:00:00" && to.After(from)
	case OperationMovies:
		if u.Path != "/api/gatsby-source-boxofficeapi/movies" || len(q) != 3 || len(q["basic"]) != 1 || q.Get("basic") != "false" || len(q["castingLimit"]) != 1 || q.Get("castingLimit") != "3" || len(q["ids"]) == 0 || len(q["ids"]) > MovieBatchSize {
			return false
		}
		seen := map[string]bool{}
		for _, id := range q["ids"] {
			if !schedule.ValidNoeCinemasIdentity("movie", id) || seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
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
	return APIBaseURL + "/api/gatsby-source-boxofficeapi/schedule?" + url.Values{"theaters": {string(theater)}, "includeAllMovies": {"true"}, "from": {from + "T03:00:00"}, "to": {end.AddDate(0, 0, 1).Format(time.DateOnly) + "T03:00:00"}}.Encode()
}

func (c *Client) MoviePageIndex(ctx context.Context) ([]byte, error) {
	return sourcepages.Fetch(ctx, c.json, APIBaseURL+"/sitemap-0.xml")
}
