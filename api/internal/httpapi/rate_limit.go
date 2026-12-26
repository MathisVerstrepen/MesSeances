package httpapi

import (
	"container/list"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"messeances/api/internal/observability"
)

const (
	maxRateLimitClients = 10_000

	expensiveReadBurst       = 20
	expensiveReadRefillRate  = 1.0
	expensiveReadIdleHorizon = 20 * time.Second

	// Server rendering forwards the visitor address with the internal token:
	// each visitor gets its own budget, so one crawler cannot drain the pages
	// of everyone else, and the global ceiling still protects the API.
	internalVisitorReadBurst       = 30
	internalVisitorReadRefillRate  = 2.0
	internalVisitorReadIdleHorizon = 15 * time.Second

	internalExpensiveReadBurst       = 320
	internalExpensiveReadRefillRate  = 40.0
	internalExpensiveReadIdleHorizon = 8 * time.Second
	internalRateLimitClients         = 1
	// Shared key for the global ceiling and for internal calls made without a
	// visitor, such as sitemap generation.
	internalRateLimitKey = "internal-service"

	shortlinkCreationBurst       = 5
	shortlinkCreationRefillRate  = 1.0 / 144.0
	shortlinkCreationIdleHorizon = 12 * time.Minute
)

type rateLimitEntry struct {
	key        string
	tokens     float64
	updatedAt  time.Time
	lastAccess time.Time
}

type tokenBucketLimiter struct {
	mu          sync.Mutex
	clients     map[string]*list.Element
	recent      *list.List // of *rateLimitEntry, most recent access first
	burst       float64
	refillRate  float64
	idleHorizon time.Duration
	maxClients  int
	now         func() time.Time
}

func newTokenBucketLimiter(burst int, refillRate float64, idleHorizon time.Duration, maxClients int, now func() time.Time) *tokenBucketLimiter {
	return &tokenBucketLimiter{
		clients:     make(map[string]*list.Element),
		recent:      list.New(),
		burst:       float64(burst),
		refillRate:  refillRate,
		idleHorizon: idleHorizon,
		maxClients:  maxClients,
		now:         now,
	}
}

func (l *tokenBucketLimiter) allow(key string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if element, exists := l.clients[key]; exists {
		entry := element.Value.(*rateLimitEntry)
		if now.After(entry.updatedAt) {
			entry.tokens = math.Min(l.burst, entry.tokens+now.Sub(entry.updatedAt).Seconds()*l.refillRate)
			entry.updatedAt = now
		}
		entry.lastAccess = now
		l.recent.MoveToFront(element)
		if entry.tokens >= 1 {
			entry.tokens--
			return true, 0
		}
		return false, retryAfterSeconds((1 - entry.tokens) / l.refillRate)
	}

	l.makeRoom(now)
	l.clients[key] = l.recent.PushFront(&rateLimitEntry{key: key, tokens: l.burst - 1, updatedAt: now, lastAccess: now})
	return true, 0
}

// makeRoom forgets idle clients, whose bucket is full again. When every client
// is active, it forgets the least recent one: refusing newcomers instead would
// let whoever fills the table lock out everyone else.
func (l *tokenBucketLimiter) makeRoom(now time.Time) {
	cutoff := now.Add(-l.idleHorizon)
	for oldest := l.recent.Back(); oldest != nil; oldest = l.recent.Back() {
		entry := oldest.Value.(*rateLimitEntry)
		if len(l.clients) < l.maxClients && entry.lastAccess.After(cutoff) {
			return
		}
		l.recent.Remove(oldest)
		delete(l.clients, entry.key)
	}
}

func retryAfterSeconds(seconds float64) int {
	if seconds <= 1 {
		return 1
	}
	return int(math.Ceil(seconds))
}

func rateLimit(limiter *tokenBucketLimiter, key func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retryAfter := limiter.allow(key(r))
			if !allowed {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Trop de requêtes. Réessayez plus tard.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func expensiveReadRateLimit(public, visitors, internal *tokenBucketLimiter, metrics *observability.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity := requestIdentityFromContext(r.Context())
			var allowed bool
			var retryAfter int
			if identity.internalService {
				visitor := identity.internalVisitorKey
				if visitor == "" {
					visitor = internalRateLimitKey
				}
				// The visitor budget is checked first so a throttled visitor
				// never spends the global ceiling.
				result := observability.InternalReadVisitorLimited
				allowed, retryAfter = visitors.allow(visitor)
				if allowed {
					result = observability.InternalReadAllowed
					allowed, retryAfter = internal.allow(internalRateLimitKey)
					if !allowed {
						result = observability.InternalReadGlobalLimited
					}
				}
				metrics.ObserveInternalRead(result)
			} else {
				allowed, retryAfter = public.allow(identity.publicKey)
			}
			if !allowed {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Trop de requêtes. Réessayez plus tard.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
