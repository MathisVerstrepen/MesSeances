package contact

import (
	"context"
	"errors"
	"strings"
	"testing"

	"messeances/api/internal/accountmail"
)

type fakeSender struct {
	sent []accountmail.Message
	err  error
}

func (s *fakeSender) Send(_ context.Context, m accountmail.Message) error {
	s.sent = append(s.sent, m)
	return s.err
}

func TestNewMessageValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		email, text string
		want        error
	}{
		"valid":             {"visiteur@example.com", "Bonjour, il manque un cinéma.", nil},
		"longest":           {"visiteur@example.com", strings.Repeat("é", MaxMessageLength), nil},
		"no email":          {"", "Bonjour, il manque un cinéma.", ErrInvalidEmail},
		"header injection":  {"a@example.com\r\nBcc: b@example.com", "Bonjour, il manque un cinéma.", ErrInvalidEmail},
		"several addresses": {"a@example.com,b@example.com", "Bonjour, il manque un cinéma.", ErrInvalidEmail},
		"blank":             {"visiteur@example.com", strings.Repeat(" \n", 20), ErrInvalidMessage},
		"too short":         {"visiteur@example.com", "Bonjour", ErrInvalidMessage},
		"too long":          {"visiteur@example.com", strings.Repeat("é", MaxMessageLength+1), ErrInvalidMessage},
		"invalid UTF-8":     {"visiteur@example.com", "Bonjour à tous \xff", ErrInvalidMessage},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewMessage(tc.email, tc.text); !errors.Is(err, tc.want) {
				t.Fatalf("err=%v, want %v", err, tc.want)
			}
		})
	}
}

func TestSendAddressesTheSiteMailboxAndRepliesToTheVisitor(t *testing.T) {
	sender := &fakeSender{}
	message, err := NewMessage(" Visiteur@Example.com ", "  Première ligne\r\nDeuxième\x00 ligne  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := (&Service{Sender: sender}).Send(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("sent %d messages", len(sender.sent))
	}
	got := sender.sent[0]
	if got.Recipient != Recipient || got.ReplyTo != "visiteur@example.com" || got.HTML != "" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
	if !strings.HasPrefix(got.Text, "Première ligne\nDeuxième ligne\n\n-- \n") {
		t.Fatalf("text=%q", got.Text)
	}
}

func TestSendHidesProviderFailures(t *testing.T) {
	message, err := NewMessage("visiteur@example.com", "Bonjour, il manque un cinéma.")
	if err != nil {
		t.Fatal(err)
	}
	for name, service := range map[string]*Service{
		"nil service": nil,
		"no sender":   {},
		"rejected":    {Sender: &fakeSender{err: accountmail.ErrRejected}},
	} {
		if err := service.Send(context.Background(), message); !errors.Is(err, ErrUnavailable) || err.Error() != ErrUnavailable.Error() {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}
