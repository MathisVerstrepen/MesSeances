package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/contact"
	"messeances/api/internal/observability"
)

const contactTestOrigin = "http://localhost:3000"
const validContactBody = `{"email":"visiteur@example.com","message":"Bonjour, il manque un cinéma.","website":""}`

type stubContact struct {
	sent int
	err  error
}

func (s *stubContact) Send(context.Context, contact.Message) error {
	s.sent++
	return s.err
}

func postContact(handler http.Handler, origin, contentType, body, remote string) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/contact", strings.NewReader(body))
	request.RemoteAddr = remote
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestContactRequests(t *testing.T) {
	message := func(text string) string {
		return fmt.Sprintf(`{"email":"visiteur@example.com","message":%q,"website":""}`, text)
	}
	for name, tc := range map[string]struct {
		origin, contentType, body string
		status, sent              int
		code                      string
	}{
		"valid":          {contactTestOrigin, "application/json", validContactBody, 204, 1, ""},
		"longest":        {contactTestOrigin, "application/json", message(strings.Repeat("é", contact.MaxMessageLength)), 204, 1, ""},
		"honeypot":       {contactTestOrigin, "application/json", strings.Replace(validContactBody, `"website":""`, `"website":"https://spam.example"`, 1), 204, 0, ""},
		"other origin":   {"https://other.example", "application/json", validContactBody, 403, 0, "origin_forbidden"},
		"no origin":      {"", "application/json", validContactBody, 403, 0, "origin_forbidden"},
		"form encoded":   {contactTestOrigin, "application/x-www-form-urlencoded", "email=a", 400, 0, "invalid_request"},
		"unknown field":  {contactTestOrigin, "application/json", `{"email":"a@example.com","to":"b@example.com"}`, 400, 0, "invalid_request"},
		"two values":     {contactTestOrigin, "application/json", validContactBody + `{}`, 400, 0, "invalid_request"},
		"oversized body": {contactTestOrigin, "application/json", message(strings.Repeat("a", maxContactBody)), 400, 0, "invalid_request"},
		"bad email":      {contactTestOrigin, "application/json", `{"email":"visiteur","message":"Bonjour, il manque un cinéma."}`, 400, 0, "invalid_email"},
		"short message":  {contactTestOrigin, "application/json", message("Bonjour"), 400, 0, "invalid_message"},
	} {
		t.Run(name, func(t *testing.T) {
			service := &stubContact{}
			handler := NewHandlerWithOptions(nil, contactTestOrigin, HandlerOptions{Contact: service})
			response := postContact(handler, tc.origin, tc.contentType, tc.body, "203.0.113.4:1234")
			if response.Code != tc.status || service.sent != tc.sent || !strings.Contains(response.Body.String(), tc.code) {
				t.Fatalf("status=%d sent=%d body=%s", response.Code, service.sent, response.Body)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("response may be cached")
			}
		})
	}
}

func TestContactUnavailableLogsNoVisitorData(t *testing.T) {
	var logs bytes.Buffer
	handler := NewHandlerWithOptions(nil, contactTestOrigin, HandlerOptions{
		Contact: &stubContact{err: contact.ErrUnavailable},
		Admin:   AdminOptions{Logger: observability.NewLogger(&logs)},
	})
	response := postContact(handler, contactTestOrigin, "application/json", validContactBody, "203.0.113.4:1234")
	assertAPIError(t, response, http.StatusServiceUnavailable, "contact_unavailable", "L’envoi de messages est momentanément indisponible.")
	if !strings.Contains(logs.String(), "contact_message_failed") {
		t.Fatal("failure not logged")
	}
	for _, private := range []string{"visiteur", "cinéma", "203.0.113.4"} {
		if strings.Contains(logs.String(), private) {
			t.Fatalf("log contains %q", private)
		}
	}

	response = postContact(NewHandlerWithOptions(nil, contactTestOrigin, HandlerOptions{}), contactTestOrigin, "application/json", validContactBody, "203.0.113.4:1234")
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured status=%d", response.Code)
	}
}

func TestContactRateLimits(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	service := &stubContact{}
	handler := NewHandlerWithOptions(nil, contactTestOrigin, HandlerOptions{Contact: service, RateLimitClock: func() time.Time { return now }})
	post := func(body, remote string) *httptest.ResponseRecorder {
		return postContact(handler, contactTestOrigin, "application/json", body, remote)
	}
	// Rejected input never spends the allowance.
	for range contactBurst + 1 {
		if response := post(`{"email":"visiteur","message":""}`, "203.0.113.4:1"); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid status=%d", response.Code)
		}
	}
	for range contactBurst {
		if response := post(validContactBody, "203.0.113.4:1"); response.Code != http.StatusNoContent {
			t.Fatalf("status=%d", response.Code)
		}
	}
	limited := post(validContactBody, "203.0.113.4:1")
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "720" {
		t.Fatalf("status=%d retry=%q", limited.Code, limited.Header().Get("Retry-After"))
	}
	// Distinct visitors share the global ceiling.
	for i := range contactGlobalBurst - contactBurst {
		if response := post(validContactBody, fmt.Sprintf("198.51.100.%d:1", i+1)); response.Code != http.StatusNoContent {
			t.Fatalf("visitor %d status=%d", i, response.Code)
		}
	}
	if response := post(validContactBody, "192.0.2.1:1"); response.Code != http.StatusTooManyRequests {
		t.Fatalf("global status=%d", response.Code)
	}
	if service.sent != contactGlobalBurst {
		t.Fatalf("sent=%d", service.sent)
	}
	now = now.Add(12 * time.Minute)
	if response := post(validContactBody, "203.0.113.4:1"); response.Code != http.StatusNoContent {
		t.Fatalf("after wait status=%d", response.Code)
	}
}
