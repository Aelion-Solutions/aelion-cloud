package groups

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// allowlistStubDB returns a fixed error (or ErrNoRows) from every QueryRow, so
// we can exercise the template allowlist read-error handling in isolation.
type allowlistStubDB struct{ err error }

func (allowlistStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (allowlistStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return provEmptyRows{}, nil
}

func (d allowlistStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return provStubRow{scan: func(...any) error { return d.err }}
}

func newAllowlistStubService(err error) *Service {
	st := &store.Store{Queries: db.New(allowlistStubDB{err: err})}
	return &Service{q: st.Queries, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// A transient read error must not drop the restriction: placement is held with
// an allowlist that matches no node, rather than falling open onto any node.
func TestTemplateAllowedNodesFailsClosedOnReadError(t *testing.T) {
	svc := newAllowlistStubService(errors.New("connection reset by peer"))

	allowed := svc.templateAllowedNodes(context.Background(), "tpl-1")
	if len(allowed) != 1 || allowed[0] != unresolvableAllowlistNodeID {
		t.Fatalf("expected fail-closed sentinel allowlist, got %v", allowed)
	}

	sel := svc.nodeSelectorForTemplate(context.Background(), nil, "tpl-1")
	if sel == nil || len(sel.AllowedNodes) != 1 || sel.AllowedNodes[0] != unresolvableAllowlistNodeID {
		t.Fatalf("expected selector pinned to the unresolvable sentinel, got %+v", sel)
	}
}

// No allowlist row means the template sets no restriction, so placement stays
// unrestricted (prior behavior).
func TestTemplateAllowedNodesNoRestrictionOnNoRows(t *testing.T) {
	svc := newAllowlistStubService(pgx.ErrNoRows)

	if allowed := svc.templateAllowedNodes(context.Background(), "tpl-1"); allowed != nil {
		t.Fatalf("ErrNoRows should mean no restriction, got %v", allowed)
	}
	if sel := svc.nodeSelectorForTemplate(context.Background(), nil, "tpl-1"); sel != nil {
		t.Fatalf("expected no selector restriction, got %+v", sel)
	}
}
