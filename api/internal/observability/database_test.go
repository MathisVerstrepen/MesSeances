package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// runStatement simulates pgx calling the tracer around one statement.
func runStatement(ctx context.Context, elapsed time.Duration) {
	tracer := DatabaseTracer{}
	ctx = tracer.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: "SELECT synthetic"})
	time.Sleep(elapsed)
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
}

func TestDatabaseTracerIgnoresStatementsOutsideRequests(t *testing.T) {
	ctx := t.Context()
	tracer := DatabaseTracer{}
	for _, traced := range []context.Context{
		tracer.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{}),
		tracer.TraceBatchStart(ctx, nil, pgx.TraceBatchStartData{}),
		tracer.TraceCopyFromStart(ctx, nil, pgx.TraceCopyFromStartData{}),
	} {
		if traced != ctx {
			t.Fatal("tracer changed a context without request statistics")
		}
	}
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
	tracer.TraceBatchQuery(ctx, nil, pgx.TraceBatchQueryData{})
	tracer.TraceBatchEnd(ctx, nil, pgx.TraceBatchEndData{})
	tracer.TraceCopyFromEnd(ctx, nil, pgx.TraceCopyFromEndData{})
}

func TestDatabaseTracerCountsQueriesBatchesAndCopies(t *testing.T) {
	ctx, stats := withRequestDatabaseStats(t.Context())
	tracer := DatabaseTracer{}
	runStatement(ctx, time.Millisecond)

	batch := tracer.TraceBatchStart(ctx, nil, pgx.TraceBatchStartData{})
	for range 3 {
		tracer.TraceBatchQuery(batch, nil, pgx.TraceBatchQueryData{})
	}
	time.Sleep(time.Millisecond)
	tracer.TraceBatchEnd(batch, nil, pgx.TraceBatchEndData{})

	copied := tracer.TraceCopyFromStart(ctx, nil, pgx.TraceCopyFromStartData{})
	tracer.TraceCopyFromEnd(copied, nil, pgx.TraceCopyFromEndData{})

	statements, duration := stats.snapshot()
	if statements != 5 || duration < 2*time.Millisecond {
		t.Fatalf("statements=%d duration=%s", statements, duration)
	}
}

func TestDatabaseTracerSumsConcurrentStatements(t *testing.T) {
	ctx, stats := withRequestDatabaseStats(t.Context())
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { runStatement(ctx, 0) })
	}
	wg.Wait()
	if statements, _ := stats.snapshot(); statements != 20 {
		t.Fatalf("statements=%d", statements)
	}
}

var serverTimingPattern = regexp.MustCompile(`^db;dur=[0-9]+\.[0-9]{3};desc="([0-9]+) statements"$`)

func serveWithDatabaseWork(t *testing.T, serverTiming bool, handler http.HandlerFunc) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var logs bytes.Buffer
	router := chi.NewRouter()
	router.Use(HTTPMiddleware(NewLogger(&logs), NewMetrics(), serverTiming))
	router.Get("/work", handler)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/work", nil))
	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("log=%q err=%v", logs.String(), err)
	}
	return response, entry
}

func TestHTTPMiddlewareLogsRequestDatabaseWork(t *testing.T) {
	response, entry := serveWithDatabaseWork(t, false, func(w http.ResponseWriter, r *http.Request) {
		runStatement(r.Context(), time.Millisecond)
		runStatement(r.Context(), 0)
		w.WriteHeader(http.StatusOK)
	})
	if response.Header().Values("Server-Timing") != nil {
		t.Fatalf("Server-Timing sent while disabled: %q", response.Header().Values("Server-Timing"))
	}
	duration, ok := entry["db_duration"].(float64)
	if entry["db_statements"] != float64(2) || !ok || duration < 0.001 {
		t.Fatalf("log=%v", entry)
	}
}

func TestHTTPMiddlewareLogsZeroDatabaseWork(t *testing.T) {
	_, entry := serveWithDatabaseWork(t, false, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	if entry["db_statements"] != float64(0) || entry["db_duration"] != float64(0) {
		t.Fatalf("log=%v", entry)
	}
}

func TestHTTPMiddlewareServerTimingReportsWorkBeforeFirstWrite(t *testing.T) {
	response, entry := serveWithDatabaseWork(t, true, func(w http.ResponseWriter, r *http.Request) {
		runStatement(r.Context(), 0)
		runStatement(r.Context(), 0)
		_, _ = w.Write([]byte(`{}`))
		runStatement(r.Context(), 0)
	})
	values := response.Header().Values("Server-Timing")
	if len(values) != 1 {
		t.Fatalf("Server-Timing=%q", values)
	}
	match := serverTimingPattern.FindStringSubmatch(values[0])
	if match == nil || match[1] != "2" || entry["db_statements"] != float64(3) {
		t.Fatalf("Server-Timing=%q log=%v", values[0], entry)
	}
}

func TestHTTPMiddlewareServerTimingCoversResponsesWithoutBody(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"explicit status": func(w http.ResponseWriter, r *http.Request) {
			runStatement(r.Context(), 0)
			w.WriteHeader(http.StatusNoContent)
		},
		"implicit status": func(_ http.ResponseWriter, r *http.Request) {
			runStatement(r.Context(), 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			response, _ := serveWithDatabaseWork(t, true, handler)
			values := response.Header().Values("Server-Timing")
			if len(values) != 1 {
				t.Fatalf("Server-Timing=%q", values)
			}
			if match := serverTimingPattern.FindStringSubmatch(values[0]); match == nil || match[1] != "1" {
				t.Fatalf("Server-Timing=%q", values[0])
			}
		})
	}
}

func TestHTTPMiddlewareServerTimingKeepsResponseController(t *testing.T) {
	server := httptest.NewServer(func() http.Handler {
		router := chi.NewRouter()
		router.Use(HTTPMiddleware(NewLogger(&bytes.Buffer{}), NewMetrics(), true))
		router.Get("/", func(w http.ResponseWriter, _ *http.Request) {
			if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(time.Second)); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		return router
	}())
	defer server.Close()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent || response.Header.Get("Server-Timing") == "" {
		t.Fatalf("status=%d Server-Timing=%q", response.StatusCode, response.Header.Get("Server-Timing"))
	}
}

func TestHTTPMiddlewareRecordsDatabaseWorkPerRoute(t *testing.T) {
	metrics := NewMetrics()
	router := chi.NewRouter()
	router.Use(HTTPMiddleware(NewLogger(&bytes.Buffer{}), metrics, false))
	router.Get("/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		runStatement(r.Context(), 0)
		runStatement(r.Context(), 0)
		w.WriteHeader(http.StatusNoContent)
	})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/items/42", nil))
	scrape := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(scrape, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()
	for _, expected := range []string{
		`messeances_http_request_db_statements_sum{method="GET",route="/items/{id}"} 2`,
		`messeances_http_request_db_duration_seconds_count{method="GET",route="/items/{id}"} 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics=%q", expected, body)
		}
	}
}

func TestDatabaseTracerReportsBackgroundWorkByTask(t *testing.T) {
	metrics := NewMetrics()
	tracer := DatabaseTracer{Metrics: metrics}
	query := func(ctx context.Context) {
		ctx = tracer.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: "SELECT synthetic"})
		time.Sleep(time.Millisecond)
		tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
	}
	worker := WithBackgroundTask(t.Context(), "history_cache")
	query(worker)
	batch := tracer.TraceBatchStart(worker, nil, pgx.TraceBatchStartData{})
	tracer.TraceBatchQuery(batch, nil, pgx.TraceBatchQueryData{})
	tracer.TraceBatchQuery(batch, nil, pgx.TraceBatchQueryData{})
	tracer.TraceBatchEnd(batch, nil, pgx.TraceBatchEndData{})
	query(t.Context())
	// A request keeps its own work, even under a worker's context.
	request, stats := withRequestDatabaseStats(worker)
	query(request)

	if statements, _ := stats.snapshot(); statements != 1 {
		t.Fatalf("request statements=%d", statements)
	}
	body := scrape(t, metrics)
	for _, expected := range []string{
		`messeances_background_db_statements_total{task="history_cache"} 3`,
		`messeances_background_db_statements_total{task="other"} 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics", expected)
		}
	}
	duration := regexp.MustCompile(`messeances_background_db_duration_seconds_total\{task="history_cache"\} 0\.00[1-9]`)
	if !duration.MatchString(body) {
		t.Fatal("background duration is missing")
	}
}
