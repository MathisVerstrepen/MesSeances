package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

type sitemapObserverFunc func(context.Context) (schedule.SitemapData, error)

func (f sitemapObserverFunc) ObserveSitemapData(ctx context.Context) (schedule.SitemapData, error) {
	return f(ctx)
}

var sitemapTestSecret = strings.Repeat("a", 64)

func sitemapTestHandler(options HandlerOptions) http.Handler {
	options.InternalSharedSecret = sitemapTestSecret
	return NewHandlerWithOptions(nil, "http://localhost:3000", options)
}

func internalSitemapRequest(t *testing.T, method, target string) *http.Request {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	request.Header.Set(internalServiceTokenHeader, sitemapTestSecret)
	return request
}

func TestSitemapDataCoherentContractWithoutSchedule(t *testing.T) {
	now := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	observer := sitemapObserverFunc(func(ctx context.Context) (schedule.SitemapData, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > sitemapReadTimeout {
			t.Fatal("missing bounded context")
		}
		return schedule.SitemapData{AsOf: now, Revision: "schedule:0;enrichment:9007199254740993;location:4", Movies: []schedule.MovieCatalogItem{{Slug: "film-1", Title: "Catalogue only"}}, MovieTotal: 1, LastmodByPath: map[string]*time.Time{"/film/film-1": nil}}, nil
	})
	handler := sitemapTestHandler(HandlerOptions{Sitemap: observer})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, internalSitemapRequest(t, http.MethodGet, "/api/v1/sitemap-data"))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d body=%s", response.Code, response.Body)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 7 || string(body["cities"]) != "null" || string(body["lastmod_by_path"]) != `{"/film/film-1":null}` || !strings.Contains(string(body["revision"]), "9007199254740993") {
		t.Fatalf("body=%s", response.Body)
	}
	if strings.Contains(response.Body.String(), "fingerprint") {
		t.Fatal("fingerprints exposed")
	}
}

func TestSitemapDataErrorsAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name, url string
		observer  SitemapObserver
		cancel    bool
		status    int
	}{
		{name: "missing repository", url: "/api/v1/sitemap-data", status: http.StatusServiceUnavailable},
		{name: "load failed", url: "/api/v1/sitemap-data", observer: sitemapObserverFunc(func(context.Context) (schedule.SitemapData, error) {
			return schedule.SitemapData{}, errors.New("private-failure")
		}), status: http.StatusServiceUnavailable},
		{name: "query rejected", url: "/api/v1/sitemap-data?path=/film/evil", status: http.StatusBadRequest},
		{name: "cancelled", url: "/api/v1/sitemap-data", observer: sitemapObserverFunc(func(ctx context.Context) (schedule.SitemapData, error) {
			if ctx.Err() == nil {
				t.Fatal("request cancellation lost")
			}
			return schedule.SitemapData{}, ctx.Err()
		}), cancel: true, status: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := sitemapTestHandler(HandlerOptions{Sitemap: tc.observer})
			request := internalSitemapRequest(t, http.MethodGet, tc.url)
			if tc.cancel {
				ctx, cancel := context.WithCancel(request.Context())
				cancel()
				request = request.WithContext(ctx)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.status || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "private-failure") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body)
			}
		})
	}
}

func TestSitemapDataRequiresInternalService(t *testing.T) {
	calls := 0
	observer := sitemapObserverFunc(func(context.Context) (schedule.SitemapData, error) {
		calls++
		return schedule.SitemapData{Movies: []schedule.MovieCatalogItem{}, LastmodByPath: map[string]*time.Time{}}, nil
	})
	configured := sitemapTestHandler(HandlerOptions{Sitemap: observer})
	for _, tc := range []struct {
		name    string
		handler http.Handler
		method  string
		token   string
		status  int
		code    string
		message string
	}{
		{name: "anonymous GET", handler: configured, method: http.MethodGet, status: http.StatusUnauthorized, code: "unauthorized", message: "Non autorisé."},
		{name: "anonymous HEAD", handler: configured, method: http.MethodHead, status: http.StatusUnauthorized},
		{name: "wrong token", handler: configured, method: http.MethodGet, token: strings.Repeat("b", 64), status: http.StatusUnauthorized, code: "unauthorized", message: "Non autorisé."},
		{name: "unconfigured", handler: NewHandlerWithOptions(nil, "http://localhost:3000", HandlerOptions{Sitemap: observer}), method: http.MethodGet, token: sitemapTestSecret, status: http.StatusServiceUnavailable, code: "internal_service_unavailable", message: "Service interne indisponible."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := http.Header{}
			if tc.token != "" {
				headers.Set(internalServiceTokenHeader, tc.token)
			}
			response := requestFrom(t, tc.handler, tc.method, "/api/v1/sitemap-data", "192.0.2.7:4321", headers)
			if tc.code != "" {
				assertAPIError(t, response, tc.status, tc.code, tc.message)
			} else if response.Code != tc.status {
				t.Fatalf("status=%d", response.Code)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("cache-control=%q", response.Header().Get("Cache-Control"))
			}
		})
	}
	if calls != 0 {
		t.Fatalf("rejected requests reached the repository %d times", calls)
	}
}

func TestSitemapDataInternalReadLimiterAndMethod(t *testing.T) {
	now := time.Now()
	calls := 0
	observer := sitemapObserverFunc(func(context.Context) (schedule.SitemapData, error) {
		calls++
		return schedule.SitemapData{Movies: []schedule.MovieCatalogItem{}, LastmodByPath: map[string]*time.Time{}}, nil
	})
	handler := sitemapTestHandler(HandlerOptions{Sitemap: observer, RateLimitClock: func() time.Time { return now }})
	// Internal calls without a visitor address share one visitor budget.
	for i := 0; i <= internalVisitorReadBurst; i++ {
		response := httptest.NewRecorder()
		request := internalSitemapRequest(t, http.MethodGet, "/api/v1/sitemap-data")
		request.RemoteAddr = "192.0.2.7:4321"
		handler.ServeHTTP(response, request)
		want := http.StatusOK
		if i == internalVisitorReadBurst {
			want = http.StatusTooManyRequests
		}
		if response.Code != want {
			t.Fatalf("request %d status %d", i, response.Code)
		}
		if want == http.StatusTooManyRequests && response.Header().Get("Retry-After") == "" {
			t.Fatal("retry absent")
		}
	}
	if calls != internalVisitorReadBurst {
		t.Fatal("limited request reached repository")
	}
	response := httptest.NewRecorder()
	request := internalSitemapRequest(t, http.MethodPost, "/api/v1/sitemap-data")
	request.Body = io.NopCloser(strings.NewReader(`{"path":"evil"}`))
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status=%d", response.Code)
	}
}
