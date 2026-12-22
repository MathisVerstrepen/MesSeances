package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetricsFamiliesUseExpectedBoundedLabels(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveScheduleRefresh("published", "none", "none", time.Second)
	metrics.SetScheduleRevision(7, 3)
	metrics.SetScheduleFreshness(time.Unix(100, 0), time.Unix(200, 0), time.Unix(300, 0))
	metrics.SetScheduleRefreshLastSuccess(time.Unix(400, 0))
	metrics.ObserveSync("ugc", "succeeded", "none", "none", "complete", time.Second, map[string]int{"showtimes": 12})
	metrics.ObserveSync("pathe", "succeeded", "none", "none", "degraded", time.Second, map[string]int{"showtimes": 7})
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	for _, expected := range []string{
		`messeances_schedule_refresh_total{reason="none",result="published",stage="none"} 1`,
		`messeances_schedule_revision{kind="schedule"} 7`,
		`messeances_schedule_revision{kind="enrichment"} 3`,
		`messeances_schedule_generated_timestamp_seconds 100`,
		`messeances_schedule_window_start_timestamp_seconds 200`,
		`messeances_schedule_window_end_timestamp_seconds 300`,
		`messeances_schedule_refresh_last_success_timestamp_seconds 400`,
		`messeances_sync_runs_total{error_code="none",provider="ugc",result="succeeded",stage="none"} 1`,
		`messeances_sync_enrichment_total{provider="ugc",status="complete"} 1`,
		`messeances_sync_last_records{kind="showtimes",provider="ugc"} 12`,
		`messeances_sync_runs_total{error_code="none",provider="pathe",result="succeeded",stage="none"} 1`,
		`messeances_sync_enrichment_total{provider="pathe",status="degraded"} 1`,
		`messeances_sync_last_records{kind="showtimes",provider="pathe"} 7`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics", expected)
		}
	}
}

func TestSyncFailureMetricsExposeOnlyBoundedLabels(t *testing.T) {
	metrics := NewMetrics()
	for _, labels := range [][4]string{
		{"ugc", "failed", "client_creation", "client_creation_failed"},
		{"ugc", "failed", "provider_fetch", "provider_sync_failed"},
		{"ugc", "failed", "dataset_validation", "dataset_rejected"},
		{"ugc", "failed", "publication", "replacement_failed"},
		{"ugc", "succeeded", "none", "none"},
	} {
		metrics.ObserveSync(labels[0], labels[1], labels[2], labels[3], "degraded", time.Second, map[string]int{})
	}
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	for _, expected := range []string{
		`error_code="client_creation_failed",provider="ugc",result="failed",stage="client_creation"`,
		`error_code="provider_sync_failed",provider="ugc",result="failed",stage="provider_fetch"`,
		`error_code="dataset_rejected",provider="ugc",result="failed",stage="dataset_validation"`,
		`error_code="replacement_failed",provider="ugc",result="failed",stage="publication"`,
		`error_code="none",provider="ugc",result="succeeded",stage="none"`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing bounded labels %q", expected)
		}
	}
	if strings.Contains(body, "synthetic-telemetry-secret") {
		t.Fatal("metric exposition leaked error cause")
	}
}

func TestHTTPDurationBucketsReachWriteTimeout(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveHTTP(http.MethodGet, "/slow", http.StatusOK, 25*time.Second)
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	for _, expected := range []string{
		`messeances_http_request_duration_seconds_bucket{method="GET",route="/slow",le="20"} 0`,
		`messeances_http_request_duration_seconds_bucket{method="GET",route="/slow",le="30"} 1`,
		`messeances_http_request_duration_seconds_bucket{method="GET",route="/slow",le="180"} 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics", expected)
		}
	}
}

func TestHTTPDatabaseMetricsCountRequestsWithoutStatements(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveHTTPDatabase(http.MethodGet, "/films", 3, 40*time.Millisecond)
	metrics.ObserveHTTPDatabase(http.MethodGet, "/films", 0, 0)
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	for _, expected := range []string{
		`messeances_http_request_db_statements_bucket{method="GET",route="/films",le="0"} 1`,
		`messeances_http_request_db_statements_bucket{method="GET",route="/films",le="2"} 1`,
		`messeances_http_request_db_statements_bucket{method="GET",route="/films",le="5"} 2`,
		`messeances_http_request_db_statements_sum{method="GET",route="/films"} 3`,
		`messeances_http_request_db_statements_count{method="GET",route="/films"} 2`,
		`messeances_http_request_db_duration_seconds_bucket{method="GET",route="/films",le="0.025"} 1`,
		`messeances_http_request_db_duration_seconds_bucket{method="GET",route="/films",le="0.05"} 2`,
		`messeances_http_request_db_duration_seconds_bucket{method="GET",route="/films",le="180"} 2`,
		`messeances_http_request_db_duration_seconds_count{method="GET",route="/films"} 2`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics", expected)
		}
	}
}

func scrape(t *testing.T, metrics *Metrics) string {
	t.Helper()
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	return response.Body.String()
}

func TestScheduleReloadMetricsExposeLastStagesAndLimit(t *testing.T) {
	metrics := NewMetrics()
	metrics.SetScheduleLoadLimit(10 * time.Second)
	metrics.ObserveScheduleReloadStage("load", 8*time.Second)
	metrics.ObserveScheduleReloadStage("load", 3500*time.Millisecond)
	body := scrape(t, metrics)
	for _, expected := range []string{
		`messeances_schedule_load_limit_seconds 10`,
		`messeances_schedule_reload_last_stage_duration_seconds{stage="load"} 3.5`,
		`messeances_schedule_reload_stage_duration_seconds_bucket{stage="load",le="4"} 1`,
		`messeances_schedule_reload_stage_duration_seconds_bucket{stage="load",le="8"} 2`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %q in metrics", expected)
		}
	}
}
