//go:build integration

package console_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestAddMessagesAgainstPostgres(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()
	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := st.Pool.Exec(ctx, `
		INSERT INTO nodes (id, name, hostname) VALUES ('n1', 'n1', 'n1');
		INSERT INTO servers (id, name, node_id, port) VALUES ('s1', 's1', 'n1', 25565);`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc := console.New(st.Queries)

	lines := make([]console.Line, 150)
	for i := range lines {
		lines[i] = console.Line{ServerID: "s1", Type: types.ConsoleLineType_CONSOLE_LINE_STDERR, Content: fmt.Sprintf("line %d, with \"quotes\" and {braces}", i)}
	}
	if err := svc.AddMessages(ctx, lines); err != nil {
		t.Fatalf("batch: %v", err)
	}
	// Postgres text cannot hold a NUL byte, and "gone" is no server.
	err = svc.AddMessages(ctx, []console.Line{
		{ServerID: "s1", Content: "before"}, {ServerID: "s1", Content: "nul \x00"},
		{ServerID: "gone", Content: "x"}, {ServerID: "s1", Content: "after"},
	})
	if err == nil {
		t.Fatal("the rejected lines must be reported")
	}

	history, err := svc.GetHistory(ctx, "s1", console.HistoryOptions{})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 152 || history[150].Content != "before" || history[151].Content != "after" {
		t.Fatalf("got %d lines, ending %+v", len(history), history[max(0, len(history)-2):])
	}
	for i, line := range lines {
		if history[i].Content != line.Content || history[i].Type != line.Type {
			t.Fatalf("line %d is %+v, want %+v", i, history[i], line)
		}
	}
}
