package syncproxy

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// RequestDiagnostic retains request context for the authenticated admin journal.
// It deliberately does not change Error or Unwrap, which are also used by
// process logs and provider cancellation/retry decisions.
type RequestDiagnostic struct {
	detail string
	proxy  bool
}

func NewRequestDiagnostic(method, requestURL string, failure *Failure) RequestDiagnostic {
	var detail strings.Builder
	fmt.Fprintf(&detail, "%s %s", method, requestURL)
	if failure.Attempt > 0 {
		fmt.Fprintf(&detail, "; attempt %d/4", failure.Attempt)
	}
	if failure.StatusCode != 0 {
		fmt.Fprintf(&detail, "; HTTP %d", failure.StatusCode)
	}
	if failure.Cause != nil {
		fmt.Fprintf(&detail, "; %v", failure.Cause)
	}
	return RequestDiagnostic{detail: detail.String(), proxy: proxyRefused(failure.Cause)}
}

func (d RequestDiagnostic) SyncFailureDetail() string { return d.detail }

// ProxyRefused reports a request that never left the proxy: the requested site
// is not to blame.
func (d RequestDiagnostic) ProxyRefused() bool { return d.proxy }

func proxyRefused(cause error) bool {
	if cause == nil {
		return false
	}
	var network *net.OpError
	if errors.As(cause, &network) && network.Op == "proxyconnect" {
		return true
	}
	// net/http reports a refused CONNECT with the bare status text.
	return strings.HasSuffix(cause.Error(), http.StatusText(http.StatusProxyAuthRequired))
}
