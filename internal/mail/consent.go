package mail

import (
	"context"
	"log/slog"
)

const consentSubject = "Review your EnMasse consignment offer"

type ConsentEmail struct {
	ArtistName string
	PlaceName  string
	URL        string
	Details    string
}

func consentBody(e ConsentEmail) string {
	return "Hello " + e.ArtistName + ",\n\n" +
		"We'd like to offer your work on consignment at " + e.PlaceName + ".\n\n" +
		e.Details + "\n" +
		"Approve or decline this offer at " + e.URL + ".\n" +
		"If you do not respond within 168 hours of this email, the offer is approved automatically.\n"
}

func (Log) SendConsignmentConsent(_ context.Context, _ string, e ConsentEmail) error {
	slog.Info("consignment consent mail not emailed (MAIL_DRIVER=log)", "place", e.PlaceName, "url", e.URL)
	return nil
}

func (s SMTP) SendConsignmentConsent(ctx context.Context, to string, e ConsentEmail) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.send(to, consentSubject, consentBody(e))
}

func (m *ResendMailer) SendConsignmentConsent(ctx context.Context, to string, e ConsentEmail) error {
	return m.send(ctx, resendEmailRequest{
		From: m.from, To: []string{to}, Subject: consentSubject, Text: consentBody(e),
	})
}
