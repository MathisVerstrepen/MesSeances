package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"messeances/api/internal/contact"
)

const (
	// 5,000 characters of up to four bytes, with room for JSON escapes.
	maxContactBody     = 32 << 10
	contactSendTimeout = 15 * time.Second

	contactBurst       = 5
	contactRefillRate  = 5.0 / 3600
	contactIdleHorizon = time.Hour

	// Shared ceiling: whatever the number of addresses used, the mailbox and
	// the sending reputation of account emails stay protected.
	contactGlobalBurst      = 30
	contactGlobalRefillRate = 30.0 / 3600
	contactGlobalKey        = "contact"
)

// ContactService delivers a visitor message. Nil answers 503.
type ContactService interface {
	Send(context.Context, contact.Message) error
}

type contactHTTP struct {
	service         ContactService
	logger          *slog.Logger
	clients, global *tokenBucketLimiter
}

func newContactHTTP(service ContactService, logger *slog.Logger, now func() time.Time) *contactHTTP {
	return &contactHTTP{
		service: service,
		logger:  logger,
		clients: newTokenBucketLimiter(contactBurst, contactRefillRate, contactIdleHorizon, maxRateLimitClients, now),
		global:  newTokenBucketLimiter(contactGlobalBurst, contactGlobalRefillRate, contactIdleHorizon, 1, now),
	}
}

func (h *contactHTTP) send(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email   string `json:"email"`
		Message string `json:"message"`
		// Website is a field people never see; only form-filling bots set it.
		Website string `json:"website"`
	}
	if r.Header.Get("Content-Type") != "application/json" || decodeContactJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	message, err := contact.NewMessage(input.Email, input.Message)
	switch {
	case errors.Is(err, contact.ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, "invalid_email", "Adresse e-mail invalide.")
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_message", "Le message doit contenir entre 10 et 5 000 caractères.")
		return
	}
	if input.Website != "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if h.service == nil {
		writeContactUnavailable(w)
		return
	}
	// Limits apply to valid messages only, so correcting a typo costs nothing.
	allowed, retryAfter := h.clients.allow(requestIdentityFromContext(r.Context()).publicKey)
	if allowed {
		allowed, retryAfter = h.global.allow(contactGlobalKey)
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Trop de messages envoyés. Réessayez plus tard.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), contactSendTimeout)
	defer cancel()
	if err := h.service.Send(ctx, message); err != nil {
		h.logger.WarnContext(r.Context(), "contact_message_failed", "component", "contact", "error_code", "mail_unavailable")
		writeContactUnavailable(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeContactJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxContactBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("multiple JSON values")
	}
	return nil
}

func writeContactUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "contact_unavailable", "L’envoi de messages est momentanément indisponible.")
}
