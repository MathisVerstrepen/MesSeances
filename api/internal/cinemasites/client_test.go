package cinemasites

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/syncproxy"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientFetchesOnlyProgrammePages(t *testing.T) {
	if _, err := NewClient(ClientConfig{Timeout: 10 * time.Second}); err == nil {
		t.Fatal("unproxied client accepted")
	}
	var requested []string
	c, err := newClient([]*http.Client{{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		status := http.StatusOK
		if strings.HasSuffix(r.URL.Path, "/retire") {
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Request: r, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader("<html>"))}, nil
	})}}, func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://www.american-cosmograph.fr/component/progseances/?view=seances&week=2026-12-23", "https://www.american-cosmograph.fr/la-bola-negra.html",
		"https://www.cinema-lepalace.com/films", "https://www.cinema-lepalace.com/films/avengers-doomsday",
	}
	for _, url := range want {
		if body, err := c.Page(t.Context(), url); err != nil || len(body) == 0 {
			t.Fatalf("%s body=%q err=%v", url, body, err)
		}
	}
	if !slices.Equal(requested, want) || c.RequestCount() != len(want) {
		t.Fatalf("requested=%v", requested)
	}
	if _, err := c.Page(t.Context(), "https://www.cinema-lepalace.com/films/retire"); !removed(err) {
		t.Fatalf("missing page err=%v", err)
	}
	requested = nil
	for _, url := range []string{
		"http://www.cinema-lepalace.com/films", "https://www.cinema-lepalace.com/reservation/1", "https://www.cinema-lepalace.com/films?page=2", "https://www.cinema-lepalace.com:443/films",
		"https://www.american-cosmograph.fr/administrator/", "https://www.american-cosmograph.fr/component/progseances/?view=seances", "https://www.american-cosmograph.fr/films",
		"https://user@www.cinema-lepalace.com/films", "https://evil.example/films",
	} {
		_, err := c.Page(t.Context(), url)
		var failure *syncproxy.RequestError
		if !errors.As(err, &failure) || failure.Kind != syncproxy.FailureInvalidURL {
			t.Fatalf("%s err=%v", url, err)
		}
	}
	if len(requested) != 0 {
		t.Fatalf("invalid request reached the network: %v", requested)
	}
}
