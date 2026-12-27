package users

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type fakeBackupTx struct {
	pgx.Tx
	lockedCodes []byte
	updated     []byte
	sawForUpd   bool
	committed   bool
	rolledBack  bool
}

type fakeBackupRow struct {
	val []byte
	err error
}

func (r fakeBackupRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*[]byte) = append([]byte(nil), r.val...)
	return nil
}

func (t *fakeBackupTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "FOR UPDATE") {
		t.sawForUpd = true
	}
	return fakeBackupRow{val: t.lockedCodes}
}

func (t *fakeBackupTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "UpdateTwoFactorBackupCodes") && len(args) >= 2 {
		t.updated = append([]byte(nil), args[1].([]byte)...)
		t.lockedCodes = append([]byte(nil), t.updated...)
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (t *fakeBackupTx) Commit(context.Context) error {
	t.committed = true
	return nil
}

func (t *fakeBackupTx) Rollback(context.Context) error {
	t.rolledBack = true
	return nil
}

type fakeBackupTxBeginner struct {
	tx *fakeBackupTx
}

func (b *fakeBackupTxBeginner) Begin(context.Context) (pgx.Tx, error) {
	return b.tx, nil
}

func TestConsumeBackupCodeTransactionalForUpdate(t *testing.T) {
	h1, err := bcrypt.GenerateFromPassword([]byte("CODE1111"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := bcrypt.GenerateFromPassword([]byte("CODE2222"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]string{string(h1), string(h2)})
	if err != nil {
		t.Fatal(err)
	}

	ftx := &fakeBackupTx{lockedCodes: raw}
	svc := &Service{
		q:        db.New(ftx),
		backupTx: &fakeBackupTxBeginner{tx: ftx},
	}

	ok, err := svc.ConsumeBackupCode(context.Background(), "u-tx", nil, "CODE1111")
	if err != nil || !ok {
		t.Fatalf("first ConsumeBackupCode = (%v, %v), want (true, nil)", ok, err)
	}
	if !ftx.sawForUpd || !ftx.committed {
		t.Fatalf("expected SELECT ... FOR UPDATE and commit; sawForUpd=%v committed=%v", ftx.sawForUpd, ftx.committed)
	}

	// Second attempt with the same code must fail because it was removed in tx.
	ftx.committed = false
	ok2, err := svc.ConsumeBackupCode(context.Background(), "u-tx", nil, "CODE1111")
	if err != nil || ok2 {
		t.Fatalf("reused backup code = (%v, %v), want (false, nil)", ok2, err)
	}
}
