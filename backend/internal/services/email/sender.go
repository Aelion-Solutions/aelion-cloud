package email

import (
	"context"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
)

// Sender implements jobs.EmailSender using the settings mailer.
type Sender struct {
	Settings *settings.Service
}

func (s *Sender) SendEmail(ctx context.Context, args jobs.EmailRetryArgs) error {
	html := args.Body
	if html == "" {
		html = "<p></p>"
	}
	_, err := s.Settings.Send(ctx, args.To, args.Subject, args.Body, html)
	return err
}
