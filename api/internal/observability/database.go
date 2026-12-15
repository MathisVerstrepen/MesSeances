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
// runs it. Install it as the pool's connection tracer. Statements run outside
// a request context, such as syncs and background workers, are not recorded,
// and it never reads SQL text or arguments.
type DatabaseTracer struct{}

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

type databaseCall struct {
	stats   *requestDatabaseStats
	started time.Time
}

func withRequestDatabaseStats(ctx context.Context) (context.Context, *requestDatabaseStats) {
	stats := &requestDatabaseStats{}
	return context.WithValue(ctx, requestDatabaseStatsContextKey{}, stats), stats
}

func (s *requestDatabaseStats) snapshot() (int64, time.Duration) {
	return s.statements.Load(), time.Duration(s.nanoseconds.Load())
}

func startDatabaseCall(ctx context.Context, statements int64) context.Context {
	stats, ok := ctx.Value(requestDatabaseStatsContextKey{}).(*requestDatabaseStats)
	if !ok {
		return ctx
	}
	stats.statements.Add(statements)
	return context.WithValue(ctx, databaseCallContextKey{}, databaseCall{stats: stats, started: time.Now()})
}

func endDatabaseCall(ctx context.Context) {
	if call, ok := ctx.Value(databaseCallContextKey{}).(databaseCall); ok {
		call.stats.nanoseconds.Add(int64(time.Since(call.started)))
	}
}

// TraceQueryStart covers Query, QueryRow and Exec, including BEGIN and COMMIT.
// The call ends when the rows are closed, so its duration includes row reads.
func (DatabaseTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return startDatabaseCall(ctx, 1)
}

func (DatabaseTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	endDatabaseCall(ctx)
}

// TraceBatchStart times a whole batch; TraceBatchQuery counts its statements.
func (DatabaseTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return startDatabaseCall(ctx, 0)
}

func (DatabaseTracer) TraceBatchQuery(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchQueryData) {
	if call, ok := ctx.Value(databaseCallContextKey{}).(databaseCall); ok {
		call.stats.statements.Add(1)
	}
}

func (DatabaseTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchEndData) {
	endDatabaseCall(ctx)
}

func (DatabaseTracer) TraceCopyFromStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceCopyFromStartData) context.Context {
	return startDatabaseCall(ctx, 1)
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
