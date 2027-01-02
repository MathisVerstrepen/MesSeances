// Package webhook posts signed JSON events to an operator's own receiver.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
)

const timeout = 10 * time.Second

// Poster signs each event with the generic format Hermes Agent expects:
// X-Webhook-Signature-V2 is the hex HMAC-SHA256 of "<timestamp>.<body>".
type Poster struct {
	// Now is replaced by tests.
	Now func() time.Time

	url    string
	secret []byte
	client *http.Client
}

func NewPoster(url, secret string) *Poster {
	return &Poster{
		Now: time.Now, url: url, secret: []byte(secret),
		client: &http.Client{
			Timeout: timeout,
			// A redirect would hand the signed event to another endpoint.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Post returns an empty code once the receiver accepted the event. Transport
// errors are reduced to a code because they contain the configured URL.
func (p *Poster) Post(ctx context.Context, payload any) string {
	body, err := json.Marshal(payload)
	if err != nil {
		return "encoding_error"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return "request_error"
	}
	timestamp := strconv.FormatInt(p.Now().Unix(), 10)
	signature := hmac.New(sha256.New, p.secret)
	signature.Write([]byte(timestamp + "."))
	signature.Write(body)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Webhook-Timestamp", timestamp)
	request.Header.Set("X-Webhook-Signature-V2", hex.EncodeToString(signature.Sum(nil)))
	response, err := p.client.Do(request)
	if err != nil {
		return "transport_error"
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return "http_status_" + strconv.Itoa(response.StatusCode)
	}
	return ""
}
