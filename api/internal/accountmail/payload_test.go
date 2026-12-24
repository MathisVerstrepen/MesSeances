package accountmail

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestMessagePayloadForms(t *testing.T) {
	small := Message{Recipient: "a@example.com", Subject: "Résumé", Text: "texte", HTML: "<p>é</p>", UnsubscribeURL: "https://example.com/u"}
	large := small
	large.HTML = strings.Repeat("<p>affiche</p>", 2000)
	for name, tc := range map[string]struct {
		message Message
		json    bool
	}{"small": {small, true}, "large": {large, false}} {
		payload, err := EncodeMessage(tc.message)
		if err != nil || len(payload) > MaxPayloadBytes || (payload[0] == '{') != tc.json {
			t.Fatalf("%s: %d bytes, %v", name, len(payload), err)
		}
		if got, err := DecodeMessage(payload); err != nil || got != tc.message {
			t.Fatalf("%s: round trip %v", name, err)
		}
	}
}

func TestMessagePayloadLimits(t *testing.T) {
	noise := make([]byte, 20*1024)
	if _, err := rand.Read(noise); err != nil {
		t.Fatal(err)
	}
	for name, html := range map[string]string{
		"message above the limit": strings.Repeat("a", maxMessageBytes),
		"incompressible":          hex.EncodeToString(noise),
	} {
		if _, err := EncodeMessage(Message{HTML: html}); !errors.Is(err, ErrMessageTooLarge) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var bomb bytes.Buffer
	writer := gzip.NewWriter(&bomb)
	_, _ = writer.Write([]byte(`{"HTML":"` + strings.Repeat("a", maxMessageBytes) + `"}`))
	_ = writer.Close()
	for name, payload := range map[string][]byte{"oversized": bomb.Bytes(), "truncated": bomb.Bytes()[:bomb.Len()/2], "not JSON": []byte("x"), "empty": nil} {
		if _, err := DecodeMessage(payload); !errors.Is(err, ErrPayload) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
