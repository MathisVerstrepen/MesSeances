package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
)

// Cache policies for public catalog reads. Clients walk paginated catalogs
// and check that every page carries the same catalog revision, and some
// responses depend on the current time (showtimes in progress, release
// status): those are revalidated on every use, so a cached page is never
// combined with a fresher one. Responses that depend only on the published
// schedule and its query may be reused for a minute.
const (
	revalidatedPublicRead = "no-cache"
	briefPublicRead       = "max-age=60"
)

// publicReadCache gives successful public reads the given Cache-Control and a
// strong ETag derived from the body, and answers 304 when the client already
// holds that body. Errors and responses that set their own Cache-Control pass
// through unchanged. The server still computes every response: the validator
// saves the transfer, not the work.
func publicReadCache(cacheControl string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			response := &bufferedResponse{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(response, r)
			header := w.Header()
			if response.status != http.StatusOK || header.Get("Cache-Control") != "" {
				w.WriteHeader(response.status)
				_, _ = w.Write(response.body.Bytes())
				return
			}
			sum := sha256.Sum256(response.body.Bytes())
			tag := base64.RawURLEncoding.EncodeToString(sum[:16])
			header.Set("Cache-Control", cacheControl)
			header.Set("ETag", `"`+tag+`"`)
			if entityTagMatches(r.Header.Values("If-None-Match"), tag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			// No Content-Length: the reverse proxy keeps compressing like before.
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(response.body.Bytes())
		})
	}
}

// entityTagMatches applies the weak comparison If-None-Match requires. The
// reverse proxy marks the strong tag weak when it compresses the body.
func entityTagMatches(values []string, tag string) bool {
	for _, value := range values {
		for candidate := range strings.SplitSeq(value, ",") {
			candidate = strings.TrimSpace(candidate)
			if candidate == "*" || strings.TrimPrefix(candidate, "W/") == `"`+tag+`"` {
				return true
			}
		}
	}
	return false
}

// bufferedResponse holds the status and body until the ETag is known. Headers
// go straight to the wrapped writer.
type bufferedResponse struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        bytes.Buffer
}

func (b *bufferedResponse) WriteHeader(status int) {
	if b.wroteHeader {
		return
	}
	b.status, b.wroteHeader = status, true
}

func (b *bufferedResponse) Write(data []byte) (int, error) {
	b.wroteHeader = true
	return b.body.Write(data)
}
