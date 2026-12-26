// Package contact delivers messages from the public contact form to the site
// mailbox. Nothing is stored: the mailbox holds the only copy.
package contact

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"messeances/api/internal/accountmail"
	"messeances/api/internal/accounts"
)

// Recipient is the public address already printed on the contact and legal pages.
const Recipient = "contact@messeances.fr"

// Message bounds in characters, mirrored by web/app/utils/contactForm.ts.
const (
	MinMessageLength = 10
	MaxMessageLength = 5000
)

var (
	ErrInvalidEmail   = errors.New("contact email invalid")
	ErrInvalidMessage = errors.New("contact message invalid")
	ErrUnavailable    = errors.New("contact mail unavailable")
)

// Message is a validated visitor message; build it with NewMessage.
type Message struct {
	email, text string
}

// NewMessage validates the visitor input. The email becomes the Reply-To
// address, so it must be a plain mailbox.
func NewMessage(email, text string) (Message, error) {
	address, err := accounts.NormalizeEmail(email)
	if err != nil {
		return Message{}, ErrInvalidEmail
	}
	if !utf8.ValidString(text) {
		return Message{}, ErrInvalidMessage
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text))
	if length := utf8.RuneCountInString(text); length < MinMessageLength || length > MaxMessageLength {
		return Message{}, ErrInvalidMessage
	}
	return Message{email: address, text: text}, nil
}

type Service struct {
	Sender accountmail.Sender
}

// Send reports success once the provider accepts the message. Only
// classifications escape, never provider text or visitor data.
func (s *Service) Send(ctx context.Context, message Message) error {
	if s == nil || s.Sender == nil || message.email == "" {
		return ErrUnavailable
	}
	// The sender address in the subject keeps mail clients from grouping
	// different visitors into one conversation.
	err := s.Sender.Send(ctx, accountmail.Message{
		Recipient: Recipient,
		ReplyTo:   message.email,
		Subject:   "Contact MesSeances : " + message.email,
		Text:      message.text + "\n\n-- \nEnvoyé par " + message.email + " depuis le formulaire de contact.\nL’adresse n’a pas été vérifiée.\n",
	})
	if err != nil {
		return ErrUnavailable
	}
	return nil
}
