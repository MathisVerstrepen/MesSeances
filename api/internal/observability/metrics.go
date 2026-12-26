package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// httpDurationBuckets extends the Prometheus defaults, which stop at 10 s, up
// to the API's 3-minute write timeout so slow routes keep a measurable p95.
var httpDurationBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 20, 30, 60, 180}

// databaseStatementBuckets starts at 0 so requests that never reach
// PostgreSQL stay distinguishable; high counts usually mean one query per item.
var databaseStatementBuckets = []float64{0, 1, 2, 5, 10, 20, 50, 100, 200, 500, 1000}

// reloadDurationBuckets is precise around the usual few seconds and the 10 s
// load limit, where the Prometheus defaults only have 5 s and 10 s.
var reloadDurationBuckets = []float64{.005, .05, .25, .5, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 7, 8, 9, 10, 12.5, 15, 20}

type Metrics struct {
	registry               *prometheus.Registry
	httpRequests           *prometheus.CounterVec
	consumerRequests       *prometheus.CounterVec
	internalReads          *prometheus.CounterVec
	internalReadLimit      prometheus.Gauge
	httpDuration           *prometheus.HistogramVec
	httpDBDuration         *prometheus.HistogramVec
	httpDBStatements       *prometheus.HistogramVec
	backgroundDBDuration   *prometheus.CounterVec
	backgroundDBStatements *prometheus.CounterVec
	refreshes              *prometheus.CounterVec
	refreshDuration        *prometheus.HistogramVec
	reloadStages           *prometheus.HistogramVec
	reloadLastStages       *prometheus.GaugeVec
	loadLimit              prometheus.Gauge
	revisions              *prometheus.GaugeVec
	syncRuns               *prometheus.CounterVec
	syncDuration           *prometheus.HistogramVec
	syncEnrichment         *prometheus.CounterVec
	syncLastSuccess        *prometheus.GaugeVec
	syncLastRecords        *prometheus.GaugeVec
	scheduleGenerated      prometheus.Gauge
	scheduleWindowStart    prometheus.Gauge
	scheduleWindowEnd      prometheus.Gauge
	refreshLastSuccess     prometheus.Gauge
}

func NewMetrics() *Metrics {
	registry := prometheus.NewRegistry()
	metrics := &Metrics{
		registry:               registry,
		httpRequests:           prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_http_requests_total", Help: "Completed HTTP requests."}, []string{"method", "route", "status"}),
		consumerRequests:       prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_http_consumer_requests_total", Help: "Completed HTTP requests from known third-party API consumers, identified by their declared User-Agent."}, []string{"consumer", "route", "status"}),
		internalReads:          prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_internal_reads_total", Help: "Rate-limited API reads made by server rendering, by admission result."}, []string{"result"}),
		internalReadLimit:      prometheus.NewGauge(prometheus.GaugeOpts{Name: "messeances_internal_read_limit_per_second", Help: "Sustained reads per second that all server rendering shares."}),
		httpDuration:           prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "messeances_http_request_duration_seconds", Help: "HTTP request duration.", Buckets: httpDurationBuckets}, []string{"method", "route"}),
		httpDBDuration:         prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "messeances_http_request_db_duration_seconds", Help: "PostgreSQL time summed over the statements of an HTTP request.", Buckets: httpDurationBuckets}, []string{"method", "route"}),
		httpDBStatements:       prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "messeances_http_request_db_statements", Help: "PostgreSQL statements run by an HTTP request.", Buckets: databaseStatementBuckets}, []string{"method", "route"}),
		backgroundDBDuration:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_background_db_duration_seconds_total", Help: "PostgreSQL time of the statements run outside HTTP requests."}, []string{"task"}),
		backgroundDBStatements: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_background_db_statements_total", Help: "PostgreSQL statements run outside HTTP requests."}, []string{"task"}),
		refreshes:              prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_schedule_refresh_total", Help: "Schedule refresh attempts."}, []string{"result", "stage", "reason"}),
		refreshDuration:        prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "messeances_schedule_refresh_duration_seconds", Help: "Schedule refresh duration.", Buckets: reloadDurationBuckets}, []string{"result"}),
		reloadStages:           prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "messeances_schedule_reload_stage_duration_seconds", Help: "Schedule reload duration by stage.", Buckets: reloadDurationBuckets}, []string{"stage"}),
		reloadLastStages:       prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "messeances_schedule_reload_last_stage_duration_seconds", Help: "Stage durations of the last schedule reload."}, []string{"stage"}),
		loadLimit:              prometheus.NewGauge(prometheus.GaugeOpts{Name: "messeances_schedule_load_limit_seconds", Help: "Longest load stage before a schedule reload fails."}),
		revisions:              prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "messeances_schedule_revision", Help: "Published schedule revisions."}, []string{"kind"}),
		syncRuns:               prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_sync_runs_total", Help: "Provider sync runs."}, []string{"provider", "result", "stage", "error_code"}),
		syncDuration:           prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "messeances_sync_duration_seconds", Help: "Provider sync duration."}, []string{"provider", "result"}),
		syncEnrichment:         prometheus.NewCounterVec(prometheus.CounterOpts{Name: "messeances_sync_enrichment_total", Help: "Provider sync enrichment outcomes."}, []string{"provider", "status"}),
		syncLastSuccess:        prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "messeances_sync_last_success_timestamp_seconds", Help: "Last successful provider sync timestamp."}, []string{"provider"}),
		syncLastRecords:        prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "messeances_sync_last_records", Help: "Records in last successful provider sync."}, []string{"provider", "kind"}),
		scheduleGenerated:      prometheus.NewGauge(prometheus.GaugeOpts{Name: "messeances_schedule_generated_timestamp_seconds", Help: "Active schedule generation timestamp."}),
		scheduleWindowStart:    prometheus.NewGauge(prometheus.GaugeOpts{Name: "messeances_schedule_window_start_timestamp_seconds", Help: "Active schedule window start timestamp."}),
		scheduleWindowEnd:      prometheus.NewGauge(prometheus.GaugeOpts{Name: "messeances_schedule_window_end_timestamp_seconds", Help: "Exclusive active schedule window end timestamp."}),
		refreshLastSuccess:     prometheus.NewGauge(prometheus.GaugeOpts{Name: "messeances_schedule_refresh_last_success_timestamp_seconds", Help: "Last successful schedule refresh check timestamp."}),
	}
	registry.MustRegister(
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		metrics.httpRequests, metrics.consumerRequests, metrics.internalReads, metrics.internalReadLimit, metrics.httpDuration, metrics.httpDBDuration, metrics.httpDBStatements,
		metrics.backgroundDBDuration, metrics.backgroundDBStatements,
		metrics.refreshes, metrics.refreshDuration, metrics.reloadStages, metrics.reloadLastStages, metrics.loadLimit,
		metrics.revisions, metrics.syncRuns, metrics.syncDuration, metrics.syncEnrichment,
		metrics.syncLastSuccess, metrics.syncLastRecords,
		metrics.scheduleGenerated, metrics.scheduleWindowStart, metrics.scheduleWindowEnd, metrics.refreshLastSuccess,
	)
	// Counters that start with their first event hide it from rate().
	for _, result := range []InternalReadResult{InternalReadAllowed, InternalReadVisitorLimited, InternalReadGlobalLimited} {
		metrics.internalReads.WithLabelValues(string(result))
	}
	return metrics
}

// InternalReadResult tells which budget decided a server-rendering read.
type InternalReadResult string

const (
	InternalReadAllowed        InternalReadResult = "allowed"
	InternalReadVisitorLimited InternalReadResult = "visitor_limited"
	InternalReadGlobalLimited  InternalReadResult = "global_limited"
)

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveHTTP(method, route string, status int, duration time.Duration) {
	m.httpRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.httpDuration.WithLabelValues(method, route).Observe(duration.Seconds())
}

// ObserveHTTPConsumer counts one request from a known third-party consumer.
// Callers pass a name from knownConsumers, never a raw User-Agent.
func (m *Metrics) ObserveHTTPConsumer(consumer, route string, status int) {
	m.consumerRequests.WithLabelValues(consumer, route, strconv.Itoa(status)).Inc()
}

func (m *Metrics) ObserveInternalRead(result InternalReadResult) {
	m.internalReads.WithLabelValues(string(result)).Inc()
}

// SetInternalReadLimit publishes the budget shared by server rendering, so that
// alerts follow it when it changes.
func (m *Metrics) SetInternalReadLimit(perSecond float64) {
	m.internalReadLimit.Set(perSecond)
}

// ObserveHTTPDatabase records the PostgreSQL work of one HTTP request,
// including requests that ran no statement.
func (m *Metrics) ObserveHTTPDatabase(method, route string, statements int64, duration time.Duration) {
	m.httpDBDuration.WithLabelValues(method, route).Observe(duration.Seconds())
	m.httpDBStatements.WithLabelValues(method, route).Observe(float64(statements))
}

func (m *Metrics) ObserveScheduleRefresh(result, stage, reason string, duration time.Duration) {
	m.refreshes.WithLabelValues(result, stage, reason).Inc()
	m.refreshDuration.WithLabelValues(result).Observe(duration.Seconds())
}

// ObserveScheduleReloadStage records one stage of a reload: load, week_history,
// view (validation and indexes) or prepare (encoded theater catalog).
func (m *Metrics) ObserveScheduleReloadStage(stage string, duration time.Duration) {
	m.reloadStages.WithLabelValues(stage).Observe(duration.Seconds())
	m.reloadLastStages.WithLabelValues(stage).Set(duration.Seconds())
}

// SetScheduleLoadLimit publishes the load stage's time limit, so that alerts
// follow it when it changes.
func (m *Metrics) SetScheduleLoadLimit(limit time.Duration) {
	m.loadLimit.Set(limit.Seconds())
}

func (m *Metrics) SetScheduleFreshness(generatedAt, windowStart, windowEnd time.Time) {
	m.scheduleGenerated.Set(float64(generatedAt.Unix()))
	m.scheduleWindowStart.Set(float64(windowStart.Unix()))
	m.scheduleWindowEnd.Set(float64(windowEnd.Unix()))
}

func (m *Metrics) SetScheduleRefreshLastSuccess(at time.Time) {
	m.refreshLastSuccess.Set(float64(at.Unix()))
}

func (m *Metrics) SetScheduleRevision(schedule, enrichment int64) {
	m.revisions.WithLabelValues("schedule").Set(float64(schedule))
	m.revisions.WithLabelValues("enrichment").Set(float64(enrichment))
}

func (m *Metrics) ObserveSync(provider, result, stage, errorCode, enrichmentStatus string, duration time.Duration, records map[string]int) {
	m.syncRuns.WithLabelValues(provider, result, stage, errorCode).Inc()
	m.syncDuration.WithLabelValues(provider, result).Observe(duration.Seconds())
	if result != "succeeded" {
		return
	}
	m.syncEnrichment.WithLabelValues(provider, enrichmentStatus).Inc()
	m.syncLastSuccess.WithLabelValues(provider).Set(float64(time.Now().Unix()))
	for kind, count := range records {
		m.syncLastRecords.WithLabelValues(provider, kind).Set(float64(count))
	}
}
