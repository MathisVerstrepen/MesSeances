package observability

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type RateLimitKeyClass string

const (
	RateLimitKeyInternalService     RateLimitKeyClass = "internal_service"
	RateLimitKeyForwardedClient     RateLimitKeyClass = "forwarded_client"
	RateLimitKeyDirectClient        RateLimitKeyClass = "direct_client"
	RateLimitKeyTrustedPeerFallback RateLimitKeyClass = "trusted_peer_fallback"
	RateLimitKeyUnknownPeer         RateLimitKeyClass = "unknown_peer"
)

type httpRequestMetadata struct {
	requestID         string
	rateLimitKeyClass RateLimitKeyClass
}

type httpRequestMetadataContextKey struct{}

func WithHTTPRequestMetadata(ctx context.Context, requestID string, keyClass RateLimitKeyClass) context.Context {
	return context.WithValue(ctx, httpRequestMetadataContextKey{}, httpRequestMetadata{
		requestID:         boundedRequestID(requestID),
		rateLimitKeyClass: boundedRateLimitKeyClass(keyClass),
	})
}

// statusClientClosedRequest is the status nginx logs for a client that left
// before its response. The server only cancels a request context in that case,
// and handlers then fail with a 5xx that nobody receives: it is not an error of
// the API or of a service it calls. It is recorded, never sent.
const statusClientClosedRequest = 499

// HTTPMiddleware logs and measures each request, including the PostgreSQL work
// that DatabaseTracer attributes to it. serverTiming also exposes that work in
// a Server-Timing response header. Statement counts can reveal which code path
// ran (for example whether an account exists), so keep it to local diagnostics.
func HTTPMiddleware(logger *slog.Logger, metrics *Metrics, serverTiming bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			ctx, database := withRequestDatabaseStats(r.Context())
			var timing *serverTimingWriter
			if serverTiming {
				timing = &serverTimingWriter{ResponseWriter: w, database: database}
				w = timing
			}
			wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(wrapped, r.WithContext(ctx))
			if timing != nil {
				// Headers of a response without a body are sent after this returns.
				timing.addHeader()
			}
			status := wrapped.Status()
			if status == 0 {
				status = http.StatusOK
			}
			if status >= 500 && errors.Is(r.Context().Err(), context.Canceled) {
				status = statusClientClosedRequest
			}
			method := normalizeMethod(r.Method)
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			duration := time.Since(started)
			statements, databaseDuration := database.snapshot()
			metadata := requestMetadata(r.Context())
			metrics.ObserveHTTP(method, route, status, duration)
			if consumer := knownConsumer(r.UserAgent()); consumer != "" {
				metrics.ObserveHTTPConsumer(consumer, route, status)
			}
			metrics.ObserveHTTPDatabase(method, route, statements, databaseDuration)
			level := slog.LevelInfo
			if status >= 500 {
				level = slog.LevelError
			} else if status >= 400 {
				level = slog.LevelWarn
			}
			logger.Log(r.Context(), level, "http_request_completed",
				"component", "http", "method", method, "route", route,
				"status", status, "duration", duration.Seconds(),
				"db_statements", statements, "db_duration", databaseDuration.Seconds(),
				"request_id", metadata.requestID,
				"rate_limit_key_class", metadata.rateLimitKeyClass)
		})
	}
}

func requestMetadata(ctx context.Context) httpRequestMetadata {
	metadata, ok := ctx.Value(httpRequestMetadataContextKey{}).(httpRequestMetadata)
	if !ok {
		return httpRequestMetadata{requestID: "unknown", rateLimitKeyClass: RateLimitKeyUnknownPeer}
	}
	metadata.requestID = boundedRequestID(metadata.requestID)
	metadata.rateLimitKeyClass = boundedRateLimitKeyClass(metadata.rateLimitKeyClass)
	return metadata
}

func boundedRequestID(value string) string {
	if len(value) != 32 || strings.Trim(value, "0123456789abcdef") != "" {
		return "unknown"
	}
	return value
}

func boundedRateLimitKeyClass(value RateLimitKeyClass) RateLimitKeyClass {
	switch value {
	case RateLimitKeyInternalService, RateLimitKeyForwardedClient, RateLimitKeyDirectClient, RateLimitKeyTrustedPeerFallback, RateLimitKeyUnknownPeer:
		return value
	default:
		return RateLimitKeyUnknownPeer
	}
}

func normalizeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}
