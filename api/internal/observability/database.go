package observability

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

// DatabaseTracer attributes PostgreSQL work to the HTTP request whose context
// runs it, or to the background task named by WithBackgroundTask. Install it as
// the pool's connection tracer. It never reads SQL text or arguments.
type DatabaseTracer struct {
	// Metrics receives the work run outside requests; nil ignores that work.
	Metrics *Metrics
}

var (
	_ pgx.QueryTracer    = DatabaseTracer{}
	_ pgx.BatchTracer    = DatabaseTracer{}
	_ pgx.CopyFromTracer = DatabaseTracer{}
)

// requestDatabaseStats sums the statements one request ran. Handlers may run
// statements concurrently, so the summed duration can exceed wall time.
type requestDatabaseStats struct {
	statements  atomic.Int64
	nanoseconds atomic.Int64
}

type requestDatabaseStatsContextKey struct{}

type databaseCallContextKey struct{}

// databaseCall belongs to a request (stats) or to a background task (metrics).
type databaseCall struct {
	stats   *requestDatabaseStats
	metrics *Metrics
	task    string
	started time.Time
}

func (c databaseCall) addStatements(count int64) {
	if c.stats != nil {
		c.stats.statements.Add(count)
		return
	}
	c.metrics.backgroundDBStatements.WithLabelValues(c.task).Add(float64(count))
}

func (c databaseCall) finish() {
	elapsed := time.Since(c.started)
	if c.stats != nil {
		c.stats.nanoseconds.Add(int64(elapsed))
		return
	}
	c.metrics.backgroundDBDuration.WithLabelValues(c.task).Add(elapsed.Seconds())
}

type backgroundTaskContextKey struct{}

// WithBackgroundTask names the worker that owns ctx, so its PostgreSQL time is
// reported under that name. Use a fixed name: it becomes a metric label.
func WithBackgroundTask(ctx context.Context, task string) context.Context {
	return context.WithValue(ctx, backgroundTaskContextKey{}, task)
}

func backgroundTask(ctx context.Context) string {
	if task, ok := ctx.Value(backgroundTaskContextKey{}).(string); ok {
		return task
	}
	return "other"
}

func withRequestDatabaseStats(ctx context.Context) (context.Context, *requestDatabaseStats) {
	stats := &requestDatabaseStats{}
	return context.WithValue(ctx, requestDatabaseStatsContextKey{}, stats), stats
}

func (s *requestDatabaseStats) snapshot() (int64, time.Duration) {
	return s.statements.Load(), time.Duration(s.nanoseconds.Load())
}

func (t DatabaseTracer) startCall(ctx context.Context, statements int64) context.Context {
	call := databaseCall{started: time.Now()}
	if stats, ok := ctx.Value(requestDatabaseStatsContextKey{}).(*requestDatabaseStats); ok {
		call.stats = stats
	} else if t.Metrics != nil {
		call.metrics, call.task = t.Metrics, backgroundTask(ctx)
	} else {
		return ctx
	}
	call.addStatements(statements)
	return context.WithValue(ctx, databaseCallContextKey{}, call)
}

func endDatabaseCall(ctx context.Context) {
	if call, ok := ctx.Value(databaseCallContextKey{}).(databaseCall); ok {
		call.finish()
	}
}

// TraceQueryStart covers Query, QueryRow and Exec, including BEGIN and COMMIT.
// The call ends when the rows are closed, so its duration includes row reads.
func (t DatabaseTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return t.startCall(ctx, 1)
}

func (DatabaseTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	endDatabaseCall(ctx)
}

// TraceBatchStart times a whole batch; TraceBatchQuery counts its statements.
func (t DatabaseTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return t.startCall(ctx, 0)
}

func (DatabaseTracer) TraceBatchQuery(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchQueryData) {
	if call, ok := ctx.Value(databaseCallContextKey{}).(databaseCall); ok {
		call.addStatements(1)
	}
}

func (DatabaseTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchEndData) {
	endDatabaseCall(ctx)
}

func (t DatabaseTracer) TraceCopyFromStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceCopyFromStartData) context.Context {
	return t.startCall(ctx, 1)
}

func (DatabaseTracer) TraceCopyFromEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceCopyFromEndData) {
	endDatabaseCall(ctx)
}

// serverTimingWriter adds the request's database work as a Server-Timing
// header just before the response headers are sent. Statements that run after
// the first write appear only in the request log.
type serverTimingWriter struct {
	http.ResponseWriter
	database *requestDatabaseStats
	added    bool
}

func (w *serverTimingWriter) WriteHeader(status int) {
	// Informational responses precede the final headers.
	if status >= http.StatusOK {
		w.addHeader()
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *serverTimingWriter) Write(body []byte) (int, error) {
	w.addHeader()
	return w.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach the server's writer.
func (w *serverTimingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *serverTimingWriter) addHeader() {
	if w.added {
		return
	}
	w.added = true
	statements, duration := w.database.snapshot()
	w.Header().Add("Server-Timing", fmt.Sprintf(`db;dur=%.3f;desc="%d statements"`, float64(duration)/float64(time.Millisecond), statements))
}
