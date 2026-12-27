package settings

import (
	"context"

	gomail "github.com/wneessen/go-mail"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
)

// EmailResult mirrors the TS EmailResult shape.
type EmailResult struct {
	MessageID string   `json:"messageId"`
	Accepted  []string `json:"accepted"`
	Rejected  []string `json:"rejected"`
}

// EmailError carries the TS ServiceResult error/code pair.
type EmailError struct {
	Code    string
	Message string
}

func (e *EmailError) Error() string { return e.Message }

type resolvedMailSettings struct {
	Enabled  bool
	Host     string
	Port     int
	Secure   bool
	User     string
	Password string
	From     string
}

func (s *Service) mailSettings(ctx context.Context) resolvedMailSettings {
	stored, _ := s.rawByCategory(ctx, "mail")
	out := resolvedMailSettings{
		Enabled:  s.cfg.Email.SMTPHost != "",
		Host:     s.cfg.Email.SMTPHost,
		Port:     s.cfg.Email.SMTPPort,
		Secure:   s.cfg.Email.SMTPSecure,
		User:     s.cfg.Email.SMTPUser,
		Password: s.cfg.Email.SMTPPass,
		From:     s.cfg.Email.SMTPFrom,
	}
	if out.From == "" {
		out.From = "noreply@example.com"
	}
	dbHost, _ := stored["host"].(string)
	dbEnabled, hasDBEnabled := stored["enabled"].(bool)
	// Seeded default rows (mail.enabled=false, mail.host="") must not clobber
	// explicit SMTP_* environment configuration unless mail settings were
	// actually configured in the database.
	dbConfigured := dbHost != "" || (hasDBEnabled && dbEnabled)
	if !dbConfigured && out.Host != "" {
		return out
	}
	if hasDBEnabled {
		out.Enabled = dbEnabled
	}
	if v, ok := stored["host"].(string); ok && (v != "" || out.Host == "") {
		out.Host = v
	}
	if v, ok := stored["port"].(int); ok && v > 0 {
		out.Port = v
	}
	if v, ok := stored["secure"].(bool); ok {
		out.Secure = v
	}
	if v, ok := stored["user"].(string); ok && (v != "" || out.User == "") {
		out.User = v
	}
	if v, ok := stored["password"].(string); ok && (v != "" || out.Password == "") {
		out.Password = v
	}
	if v, ok := stored["from"].(string); ok && v != "" {
		out.From = v
	}
	return out
}

func (s *Service) sendEmail(ctx context.Context, to, subject, text, html string) (*EmailResult, error) {
	settings := s.mailSettings(ctx)

	if !settings.Enabled {
		return nil, &EmailError{Code: "MAIL_DISABLED", Message: "Email is disabled"}
	}
	if settings.Host == "" {
		return nil, &EmailError{Code: "SMTP_NOT_CONFIGURED", Message: "SMTP host is not configured"}
	}

	opts := []gomail.Option{gomail.WithPort(settings.Port)}
	if settings.Secure {
		opts = append(opts, gomail.WithSSL())
	} else {
		// Match nodemailer's default STARTTLS-when-available behavior.
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSOpportunistic))
	}
	if settings.User != "" && settings.Password != "" {
		opts = append(opts,
			gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(settings.User),
			gomail.WithPassword(settings.Password),
		)
	}

	client, err := gomail.NewClient(settings.Host, opts...)
	if err != nil {
		s.log.Error("Failed to send email", "error", err, "to", to, "subject", subject)
		return nil, &EmailError{Code: "EMAIL_SEND_ERROR", Message: err.Error()}
	}

	msg := gomail.NewMsg()
	if err := msg.From(settings.From); err != nil {
		return nil, &EmailError{Code: "EMAIL_SEND_ERROR", Message: err.Error()}
	}
	if err := msg.To(to); err != nil {
		return nil, &EmailError{Code: "EMAIL_SEND_ERROR", Message: err.Error()}
	}
	msg.Subject(subject)
	msg.SetBodyString(gomail.TypeTextPlain, text)
	msg.AddAlternativeString(gomail.TypeTextHTML, html)

	// Block cloud metadata / link-local / reserved SSRF targets while still
	// allowing local/LAN SMTP relays configured by self-hosters.
	if err := netutil.ValidateHostWithResolver(ctx, settings.Host, true, nil); err != nil {
		s.log.Warn("Blocked outbound SMTP host", "host", sanitizeLog(settings.Host), "error", err)
		return nil, &EmailError{Code: "EMAIL_SEND_ERROR", Message: "Configured SMTP host is not permitted"}
	}

	if err := client.DialAndSendWithContext(ctx, msg); err != nil {
		s.log.Error("Failed to send email", "error", err, "to", sanitizeLog(to), "subject", sanitizeLog(subject))
		return nil, &EmailError{Code: "EMAIL_SEND_ERROR", Message: "Failed to deliver email via configured SMTP server"}
	}

	messageID := msg.GetMessageID()
	s.log.Info("Email sent successfully", "messageId", sanitizeLog(messageID), "to", sanitizeLog(to), "subject", sanitizeLog(subject))
	return &EmailResult{
		MessageID: messageID,
		Accepted:  []string{to},
		Rejected:  []string{},
	}, nil
}

// Send delivers an outbound email (ports generic send path for EmailRetry worker).
func (s *Service) Send(ctx context.Context, to, subject, text, html string) (*EmailResult, error) {
	return s.sendEmail(ctx, to, subject, text, html)
}

// SendTestEmail ports sendTestEmail from utils/email.ts.
func (s *Service) SendTestEmail(ctx context.Context, to string) (*EmailResult, error) {
	return s.sendEmail(ctx, to,
		"Test Email from Aelion Cloud",
		"This is a test email to verify your SMTP configuration is working correctly.",
		"<p>This is a test email to verify your SMTP configuration is working correctly.</p>",
	)
}
