package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func cachedRequest(t *testing.T, handler http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestPublicReadCacheValidatesBodies(t *testing.T) {
	body := `{"items":[1,2,3]}` + "\n"
	handler := publicReadCache(revalidatedPublicRead)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	first := cachedRequest(t, handler, http.MethodGet, "/x", nil)
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || first.Body.String() != body || first.Header().Get("Cache-Control") != "no-cache" || len(tag) != 24 || !strings.HasPrefix(tag, `"`) {
		t.Fatal(first.Code, first.Header(), first.Body.String())
	}
	if first.Header().Get("Content-Length") != "" {
		t.Fatal("Content-Length must stay unset so the proxy keeps compressing", first.Header())
	}
	for _, match := range []string{tag, "W/" + tag, `"other", ` + tag, `W/"other",W/` + tag, "*"} {
		response := cachedRequest(t, handler, http.MethodGet, "/x", map[string]string{"If-None-Match": match})
		if response.Code != http.StatusNotModified || response.Body.Len() != 0 || response.Header().Get("ETag") != tag || response.Header().Get("Cache-Control") != "no-cache" {
			t.Fatal(match, response.Code, response.Header())
		}
	}
	for _, match := range []string{`"other"`, strings.TrimSuffix(tag, `"`) + `x"`, strings.Trim(tag, `"`)} {
		if response := cachedRequest(t, handler, http.MethodGet, "/x", map[string]string{"If-None-Match": match}); response.Code != http.StatusOK || response.Body.String() != body {
			t.Fatal(match, response.Code)
		}
	}
	head := cachedRequest(t, handler, http.MethodHead, "/x", nil)
	if head.Header().Get("ETag") != tag {
		t.Fatal("HEAD validator", head.Header())
	}
}

func TestPublicReadCacheLeavesErrorsAndOwnPoliciesAlone(t *testing.T) {
	for _, test := range []struct {
		name    string
		method  string
		handler http.HandlerFunc
		status  int
		policy  string
	}{
		{name: "error", method: http.MethodGet, status: http.StatusBadRequest, handler: func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusBadRequest, "invalid_query", "Requête invalide.")
		}},
		{name: "own policy", method: http.MethodGet, status: http.StatusOK, policy: "no-store", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
		}},
		{name: "unavailable", method: http.MethodGet, status: http.StatusServiceUnavailable, policy: "no-store", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusServiceUnavailable, "schedule_unavailable", "Indisponible.")
		}},
		{name: "write method", method: http.MethodPost, status: http.StatusOK, handler: func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
		}},
	} {
		response := cachedRequest(t, publicReadCache(briefPublicRead)(test.handler), test.method, "/x", map[string]string{"If-None-Match": "*"})
		if response.Code != test.status || response.Body.Len() == 0 || response.Header().Get("ETag") != "" || response.Header().Get("Cache-Control") != test.policy {
			t.Fatal(test.name, response.Code, response.Header(), response.Body.String())
		}
	}
}

func TestPublicCatalogReadsCarryCachePolicies(t *testing.T) {
	handler := testHandler(t)
	for _, test := range []struct {
		target string
		policy string
	}{
		{target: "/api/v1/movies?page_size=1", policy: "no-cache"},
		{target: "/api/v1/movies/tmdb-film-42/showtimes?date=2026-08-15", policy: "no-cache"},
		{target: "/api/v1/cities/lille", policy: "no-cache"},
		{target: "/api/v1/cities/lille/programme?date=2026-08-15", policy: "max-age=60"},
		{target: "/api/v1/timeline?date=2026-08-15&theaters=ugc-25,ugc-26,ugc-99", policy: "max-age=60"},
		{target: "/api/v1/search/slot?theaters=ugc-25,ugc-99&date=2026-08-15&start_after=12:00&finish_before=15:00&buffer_ads=0", policy: "max-age=60"},
		{target: "/api/v1/cities", policy: "max-age=60"},
		{target: "/api/v1/theaters/ugc-lille/showtimes?date=2026-08-15", policy: "max-age=60"},
	} {
		first := cachedRequest(t, handler, http.MethodGet, test.target, map[string]string{"Origin": "http://localhost:3000"})
		tag := first.Header().Get("ETag")
		if first.Code != http.StatusOK || tag == "" || first.Header().Get("Cache-Control") != test.policy {
			t.Fatal(test.target, first.Code, first.Header())
		}
		again := cachedRequest(t, handler, http.MethodGet, test.target, map[string]string{"Origin": "http://localhost:3000", "If-None-Match": "W/" + tag})
		if again.Code != http.StatusNotModified || again.Body.Len() != 0 || again.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
			t.Fatal(test.target, again.Code, again.Header())
		}
	}
	// Invalid queries keep their error without a validator.
	invalid := cachedRequest(t, handler, http.MethodGet, "/api/v1/movies?facets=actors", nil)
	if invalid.Code != http.StatusBadRequest || invalid.Header().Get("ETag") != "" || invalid.Header().Get("Cache-Control") != "" {
		t.Fatal(invalid.Code, invalid.Header())
	}
}
