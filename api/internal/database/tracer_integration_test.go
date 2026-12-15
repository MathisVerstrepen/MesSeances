package database

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"messeances/api/internal/observability"
)

// TestOpenPoolTracesRequestStatementsIntegration checks that pgx hands the
// request context to the pool tracer for every statement shape the API uses.
func TestOpenPoolTracesRequestStatementsIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := OpenPool(t.Context(), databaseURL, observability.DatabaseTracer{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// OpenPool's own ping runs outside any request and must not be counted.

	var logs bytes.Buffer
	metrics := observability.NewMetrics()
	router := chi.NewRouter()
	router.Use(observability.HTTPMiddleware(observability.NewLogger(&logs), metrics, true))
	router.Get("/work", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var one int
		if err := pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil { // 1
			t.Error(err)
		}
		rows, err := pool.Query(ctx, `SELECT generate_series(1, 3)`) // 2
		if err != nil {
			t.Error(err)
		} else {
			rows.Close()
		}
		tx, err := pool.Begin(ctx) // 3: BEGIN
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := tx.Exec(ctx, `SELECT 1`); err != nil { // 4
			t.Error(err)
		}
		batch := &pgx.Batch{}
		batch.Queue(`SELECT 1`)
		batch.Queue(`SELECT 2`)
		if err := tx.SendBatch(ctx, batch).Close(); err != nil { // 5, 6
			t.Error(err)
		}
		if err := tx.Commit(ctx); err != nil { // 7: COMMIT
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/work", nil))

	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("log=%q err=%v", logs.String(), err)
	}
	duration, ok := entry["db_duration"].(float64)
	if response.Code != http.StatusNoContent || entry["db_statements"] != float64(7) || !ok || duration <= 0 {
		t.Fatalf("status=%d log=%v", response.Code, entry)
	}
	if timing := response.Header().Get("Server-Timing"); !strings.HasSuffix(timing, `;desc="7 statements"`) {
		t.Fatalf("Server-Timing=%q", timing)
	}
	scrape := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(scrape, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	if !strings.Contains(scrape.Body.String(), `messeances_http_request_db_statements_sum{method="GET",route="/work"} 7`) {
		t.Fatalf("metrics=%q", scrape.Body.String())
	}
}
