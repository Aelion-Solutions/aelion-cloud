package email

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type emailStubDB struct{}
type emailStubRow struct{}
type emailStubRows struct{}

func (emailStubRow) Scan(...any) error                             { return pgx.ErrNoRows }
func (emailStubRows) Close()                                       {}
func (emailStubRows) Err() error                                   { return nil }
func (emailStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (emailStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (emailStubRows) Next() bool                                   { return false }
func (emailStubRows) Scan(...any) error                            { return nil }
func (emailStubRows) Values() ([]any, error)                       { return nil, nil }
func (emailStubRows) RawValues() [][]byte                          { return nil }
func (emailStubRows) Conn() *pgx.Conn                              { return nil }

func (emailStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (emailStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return emailStubRows{}, nil
}
func (emailStubDB) QueryRow(context.Context, string, ...any) pgx.Row { return emailStubRow{} }

func TestSenderDelegatesToSettings(t *testing.T) {
	st := &store.Store{Queries: db.New(emailStubDB{})}
	s := &Sender{Settings: settings.NewService(st, &config.Config{})}
	err := s.SendEmail(context.Background(), jobs.EmailRetryArgs{To: "user@example.com", Subject: "Hi", Body: ""})
	if err == nil {
		t.Fatal("expected MAIL_DISABLED error when mail is disabled")
	}
}
