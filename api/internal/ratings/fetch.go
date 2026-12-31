package ratings

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"

	"messeances/api/internal/syncproxy"
)

const (
	userAgent        = "MesSeancesBot/1.0 (https://messeances.fr)"
	maxResponseBytes = 8 << 20

	// restorePeriod is how long a proxy that failed is passed over. Without it,
	// isolated failures would leave fewer and fewer proxies until a restart.
	restorePeriod = time.Hour
)

// fetcher reads one site through the proxies, one paced request at a time and
// under our own name. A refusal is final: no other proxy is tried.
type fetcher struct {
	executor *syncproxy.Executor
	wait     func(context.Context) error
	redirect bool // Follow redirects to the allowed URLs. They are failures otherwise.

	mu       sync.Mutex
	restored time.Time // Last time all proxies were put back in rotation.
}

// newFetcher accepts only the URLs that match allowed, redirects included.
func newFetcher(proxies []syncproxy.Proxy, timeout, gap time.Duration, allowed *regexp.Regexp) (*fetcher, error) {
	valid := func(u *url.URL) bool { return u != nil && allowed.MatchString(u.String()) }
	clients, err := syncproxy.NewHTTPClients(proxies, timeout, syncproxy.NewRedirectChecker(valid))
	if err != nil {
		return nil, errors.New("rating transport unavailable")
	}
	return newClientFetcher(clients, gap, valid)
}

func newClientFetcher(clients []*http.Client, gap time.Duration, valid func(*url.URL) bool) (*fetcher, error) {
	executor, err := syncproxy.NewExecutor(syncproxy.ExecutorConfig{
		Clients: clients, ProxyBacked: true, MaxResponseBytes: maxResponseBytes, CancelReadOnContext: true, ValidURL: valid,
		Headers: http.Header{"User-Agent": {userAgent}, "Accept-Language": {"fr-FR,fr;q=0.9,en;q=0.8"}},
		Retry:   syncproxy.RetryPolicy{RequestScopedFailures: true},
	})
	if err != nil {
		return nil, errors.New("rating transport unavailable")
	}
	return &fetcher{executor: executor, wait: pacer(gap), restored: time.Now()}, nil
}

// pacer spaces requests by at least gap.
func pacer(gap time.Duration) func(context.Context) error {
	var mu sync.Mutex
	var next time.Time
	return func(ctx context.Context) error {
		mu.Lock()
		now := time.Now()
		if next.Before(now) {
			next = now
		}
		delay := next.Sub(now)
		next = next.Add(gap)
		mu.Unlock()
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}
}

func (f *fetcher) page(ctx context.Context, rawURL string) ([]byte, error) {
	return f.do(ctx, syncproxy.Request{Method: http.MethodGet, URL: rawURL, MediaTypes: []string{"text/html"}, NoRedirect: !f.redirect, AllowRedirect: f.redirect})
}

func (f *fetcher) postJSON(ctx context.Context, rawURL string, body []byte) ([]byte, error) {
	return f.do(ctx, syncproxy.Request{Method: http.MethodPost, URL: rawURL, Body: body, Headers: http.Header{"Content-Type": {"application/json"}}, NoRedirect: true})
}

func (f *fetcher) restoreProxies() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Since(f.restored) >= restorePeriod {
		f.executor.RestoreAll()
		f.restored = time.Now()
	}
}

func (f *fetcher) do(ctx context.Context, request syncproxy.Request) ([]byte, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.restoreProxies()
	body, failure := f.executor.Do(ctx, request, syncproxy.ResponsePolicy{BeforeRead: statusFailure})
	switch {
	case failure == nil:
		return body, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case failure.Kind == syncproxy.FailureChallenge:
		return nil, fmt.Errorf("%w (status %d)", ErrBlocked, failure.StatusCode)
	case failure.StatusCode == http.StatusNotFound || failure.StatusCode == http.StatusGone:
		return nil, ErrNotFound
	}
	// The cause may name a proxy: only the kind and the status are kept.
	return nil, fmt.Errorf("request failed (kind %d, status %d)", failure.Kind, failure.StatusCode)
}

func statusFailure(status int) (*syncproxy.Failure, bool) {
	switch {
	case status == http.StatusOK:
		return nil, false
	case status >= 500:
		return &syncproxy.Failure{Kind: syncproxy.FailureServer, StatusCode: status}, true
	case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests:
		return &syncproxy.Failure{Kind: syncproxy.FailureChallenge, StatusCode: status}, false
	}
	return &syncproxy.Failure{Kind: syncproxy.FailureStatus, StatusCode: status}, false
}
