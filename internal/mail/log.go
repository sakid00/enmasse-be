package mail

import (
	"context"
	"log/slog"
)

type Log struct{}

func (Log) SendClaim(_ context.Context, to, setPasswordURL string) error {
	slog.Info("claim mail (MAIL_DRIVER=log)", "to", to, "url", setPasswordURL)
	return nil
}

func (Log) SendOTP(_ context.Context, to, code string) error {
	slog.Info("otp not emailed (MAIL_DRIVER=log)", "to", to, "code", code)
	return nil
}

func (Log) SendShortlisted(_ context.Context, to, artistName string) error {
	slog.Info("shortlist mail not emailed (MAIL_DRIVER=log)", "to", to, "artistName", artistName)
	return nil
}

func (Log) SendExternalCuratorInvite(
	_ context.Context,
	to, firstName, lastName, portalURL, selectionDeadline string,
) error {
	slog.Info(
		"external curator invite not emailed (MAIL_DRIVER=log)",
		"to", to,
		"firstName", firstName,
		"lastName", lastName,
		"portalUrl", portalURL,
		"selectionDeadline", selectionDeadline,
	)
	return nil
}
