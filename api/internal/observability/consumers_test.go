package observability

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestKnownConsumerMatchesOnlyDeclaredPrefixes(t *testing.T) {
	for _, test := range []struct {
		userAgent string
		want      string
	}{
		{userAgent: "EXAMEDIA (+https://examedia.fr)", want: "examedia"},
		{userAgent: "examedia/2.0", want: "examedia"},
		{userAgent: "Examedia", want: "examedia"},
		{userAgent: "EXAMEDIAX (+https://example.test)", want: ""},
		{userAgent: "EXAMEDIA2", want: ""},
		{userAgent: "Mozilla/5.0 EXAMEDIA", want: ""},
		{userAgent: "EXAMED", want: ""},
		{userAgent: "Vixeo (+https://vixeo.app)", want: "vixeo"},
		{userAgent: "Vixeos/1.0", want: ""},
		{userAgent: "Raccord/1.0 (local cinema schedule reader)", want: "raccord"},
		{userAgent: "Raccordement/1.0", want: ""},
		{userAgent: "RadarCine/3.0 (outil personnel, usage prive non commercial)", want: "radarcine"},
		{userAgent: "CineNight/0.6 (cinema showtimes)", want: "cinenight"},
		{userAgent: "CineNightly/1.0", want: ""},
		{userAgent: "rues-de-paris.fr/1.0 (+https://rues-de-paris.fr)", want: "rues-de-paris"},
		{userAgent: "rues-de-paris.francais/1.0", want: ""},
		{userAgent: "", want: ""},
	} {
		if got := knownConsumer(test.userAgent); got != test.want {
			t.Errorf("knownConsumer(%q) = %q, want %q", test.userAgent, got, test.want)
		}
	}
}

func TestHTTPMiddlewareCountsKnownConsumersWithoutRawUserAgent(t *testing.T) {
	metrics := NewMetrics()
	router := chi.NewRouter()
	router.Use(HTTPMiddleware(NewLogger(&bytes.Buffer{}), metrics, false))
	router.Get("/items/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, userAgent := range []string{
		"EXAMEDIA (+https://examedia.fr)",
		"EXAMEDIA (+https://examedia.fr)",
		"Mozilla/5.0 (synthetic-browser)",
		"EXAMEDIAX (+https://synthetic-impostor.test)",
		"",
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/items/42", nil)
		request.Header.Set("User-Agent", userAgent)
		router.ServeHTTP(httptest.NewRecorder(), request)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", nil)
	request.Header.Set("User-Agent", "EXAMEDIA (+https://examedia.fr)")
	router.ServeHTTP(httptest.NewRecorder(), request)

	scrape := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(scrape, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()
	for _, expected := range []string{
		`messeances_http_consumer_requests_total{consumer="examedia",route="/items/{id}",status="204"} 2`,
		`messeances_http_consumer_requests_total{consumer="examedia",route="unmatched",status="404"} 1`,
		`messeances_http_requests_total{method="GET",route="/items/{id}",status="204"} 5`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics=%q", expected, body)
		}
	}
	if got := strings.Count(body, "\nmesseances_http_consumer_requests_total{"); got != 2 {
		t.Fatalf("consumer series = %d, want 2: %q", got, body)
	}
	for _, forbidden := range []string{"https://examedia.fr", "synthetic-browser", "synthetic-impostor", "Mozilla"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("metrics contain raw User-Agent marker %q: %q", forbidden, body)
		}
	}
}
