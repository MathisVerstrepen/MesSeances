package main

import (
	"context"
	"log/slog"
	"time"

	"messeances/api/internal/accountmail"
	runtimeconfig "messeances/api/internal/config"
	"messeances/api/internal/contact"
	"messeances/api/internal/httpapi"
)

// newContactService reuses the SES sender of account emails. Without it the
// form answers 503 and the contact page still shows the email address.
func newContactService(ctx context.Context, cfg runtimeconfig.AccountsConfig, logger *slog.Logger) httpapi.ContactService {
	if !cfg.Enabled {
		return nil
	}
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ses, _, err := accountmail.NewAWS(initCtx, cfg.AWSRegion)
	if err != nil {
		logger.Warn("contact_mail_unavailable")
		return nil
	}
	return &contact.Service{Sender: newSESSender(ses, cfg)}
}

func newSESSender(client accountmail.SESClient, cfg runtimeconfig.AccountsConfig) *accountmail.SESSender {
	return &accountmail.SESSender{Client: client, From: cfg.SESFromEmail, FromName: cfg.SESFromName, IdentityARN: cfg.SESIdentityARN, ConfigurationSet: cfg.SESConfigurationSet}
}
