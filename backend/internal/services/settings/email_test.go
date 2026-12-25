package settings

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type mailRow struct{ scan func(...any) error }

func (r mailRow) Scan(dest ...any) error { return r.scan(dest...) }

type mailRows struct {
	items []db.SystemSetting
	idx   int
}

func (r *mailRows) Close()                                       {}
func (r *mailRows) Err() error                                   { return nil }
func (r *mailRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *mailRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *mailRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *mailRows) Scan(dest ...any) error {
	rv := reflect.ValueOf(r.items[r.idx-1])
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}
func (r *mailRows) Values() ([]any, error) { return nil, nil }
func (r *mailRows) RawValues() [][]byte    { return nil }
func (r *mailRows) Conn() *pgx.Conn        { return nil }

type mailStubDB struct {
	rows []db.SystemSetting
}

func (d *mailStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *mailStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &mailRows{items: d.rows}, nil
}
func (d *mailStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return mailRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestEmailSettingsAndValidation(t *testing.T) {
	applog.InitTest()
	stub := &mailStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	cfg := &config.Config{}
	svc := NewService(st, cfg)
	ctx := context.Background()

	// Disabled by default
	_, err := svc.SendTestEmail(ctx, "user@example.com")
	var emailErr *EmailError
	if !errors.As(err, &emailErr) || emailErr.Code != "MAIL_DISABLED" || emailErr.Error() == "" {
		t.Fatalf("expected MAIL_DISABLED, got %v", err)
	}

	// Enabled without host
	stub.rows = []db.SystemSetting{
		{Key: "mail.enabled", Value: "true", Type: "boolean", Category: "mail"},
		{Key: "mail.host", Value: "", Type: "string", Category: "mail"},
	}
	_, err = svc.Send(ctx, "user@example.com", "Subj", "Text", "<p>Hi</p>")
	if !errors.As(err, &emailErr) || emailErr.Code != "SMTP_NOT_CONFIGURED" {
		t.Fatalf("expected SMTP_NOT_CONFIGURED, got %v", err)
	}

	// Invalid From address triggers EMAIL_SEND_ERROR before network dial
	stub.rows = []db.SystemSetting{
		{Key: "mail.enabled", Value: "true", Type: "boolean", Category: "mail"},
		{Key: "mail.host", Value: "smtp.example.com", Type: "string", Category: "mail"},
		{Key: "mail.port", Value: "465", Type: "number", Category: "mail"},
		{Key: "mail.secure", Value: "true", Type: "boolean", Category: "mail"},
		{Key: "mail.user", Value: "bot", Type: "string", Category: "mail"},
		{Key: "mail.password", Value: "secret", Type: "string", Category: "mail"},
		{Key: "mail.from", Value: "not-a-valid-email", Type: "string", Category: "mail"},
	}
	_, err = svc.Send(ctx, "user@example.com", "Subj", "Text", "<p>Hi</p>")
	if !errors.As(err, &emailErr) || emailErr.Code != "EMAIL_SEND_ERROR" {
		t.Fatalf("expected invalid From EMAIL_SEND_ERROR, got %v", err)
	}

	// Invalid To address triggers EMAIL_SEND_ERROR before network dial
	stub.rows[len(stub.rows)-1].Value = "noreply@example.com"
	_, err = svc.Send(ctx, "invalid-to-address", "Subj", "Text", "<p>Hi</p>")
	if !errors.As(err, &emailErr) || emailErr.Code != "EMAIL_SEND_ERROR" {
		t.Fatalf("expected invalid To EMAIL_SEND_ERROR, got %v", err)
	}

	// mailSettings must read the real unredacted password, not "[redacted]"
	resolved := svc.mailSettings(ctx)
	if resolved.Password != "secret" {
		t.Fatalf("expected raw mail password 'secret', got %q", resolved.Password)
	}

	// Cloud metadata SMTP host is blocked by SSRF validation before dial
	stub.rows[1].Value = "169.254.169.254"
	_, err = svc.Send(ctx, "user@example.com", "Subj", "Text", "<p>Hi</p>")
	if !errors.As(err, &emailErr) || emailErr.Code != "EMAIL_SEND_ERROR" || emailErr.Message != "Configured SMTP host is not permitted" {
		t.Fatalf("expected blocked metadata SMTP host error, got %v", err)
	}

	// Legacy plaintext history rows for mail.password are redacted on read
	oldSecret := "legacy-plaintext"
	histStub := &settingsStubDB{
		history: []db.ListSettingHistoryWithUserRow{
			{ID: "h-mail", Key: "mail.password", Category: "mail", OldValue: &oldSecret, NewValue: "new-plaintext"},
		},
	}
	histSvc := NewService(&store.Store{Queries: db.New(histStub)}, cfg)
	entries, herr := histSvc.History(ctx, "mail.password", "mail", 10)
	if herr != nil || len(entries) != 1 {
		t.Fatalf("History: %+v err=%v", entries, herr)
	}
	if entries[0].NewValue != RedactedSecretPlaceholder || entries[0].OldValue == nil || *entries[0].OldValue != RedactedSecretPlaceholder {
		t.Fatalf("expected redacted history read for mail.password, got %+v", entries[0])
	}
}
