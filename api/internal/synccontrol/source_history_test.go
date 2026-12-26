package synccontrol

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
	"messeances/api/internal/webedia"
)

func TestFailedSourceNamesOnlyTheCinemaAtFault(t *testing.T) {
	request := func(kind syncproxy.FailureKind, status int, cause error) error {
		return &syncproxy.RequestError{Kind: kind, StatusCode: status, RequestDiagnostic: syncproxy.NewRequestDiagnostic("GET", "https://cinema.example/", &syncproxy.Failure{Attempt: 1, StatusCode: status, Cause: cause})}
	}
	about := func(err error) error {
		wrapped := fmt.Errorf("site P3757: %w", err)
		source := &schedule.SourceError{Key: "P3757", Err: wrapped}
		if source.Error() != wrapped.Error() {
			t.Fatalf("the error text changed: %v", source)
		}
		return newProviderRunError(TargetWebedia, StageProviderFetch, FailureProviderSync, source)
	}
	for name, test := range map[string]struct {
		err  error
		want string
	}{
		"site refuses":     {about(request(syncproxy.FailureStatus, 404, nil)), "P3757"},
		"site unreadable":  {about(webedia.ErrShape), "P3757"},
		"site unreachable": {about(request(syncproxy.FailureTransport, 0, errors.New("connection reset by peer"))), "P3757"},
		"proxy down":       {about(request(syncproxy.FailureTransport, 0, &net.OpError{Op: "proxyconnect", Err: errors.New("connection refused")})), ""},
		"proxy refuses":    {about(request(syncproxy.FailureTransport, 0, errors.New("Proxy Authentication Required"))), ""},
		"interrupted":      {about(context.Canceled), ""},
		"no cinema":        {newProviderRunError(TargetWebedia, StageProviderFetch, FailureProviderSync, webedia.ErrNoSources), ""},
	} {
		if got := failedSource(TargetWebedia, StageProviderFetch, test.err); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
