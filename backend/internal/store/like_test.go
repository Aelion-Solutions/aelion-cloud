package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEscapeLikePattern(t *testing.T) {
	t.Parallel()
	if got := EscapeLikePattern(`100%_\test`, MaxLogSearchRunes); got != `100\%\_\\test` {
		t.Fatalf("EscapeLikePattern = %q, want %q", got, `100\%\_\\test`)
	}
	long := strings.Repeat("é", 200)
	got := EscapeLikePattern(long, MaxLogSearchRunes)
	if len([]rune(got)) != MaxLogSearchRunes {
		t.Fatalf("rune length = %d, want %d", len([]rune(got)), MaxLogSearchRunes)
	}
}

func TestLogsExtendedSQLUsesEscapeAndLengthCap(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("queries", "logs_extended.sql"))
	if err != nil {
		t.Fatalf("read logs_extended.sql: %v", err)
	}
	sqlText := string(raw)
	if strings.Count(sqlText, `ESCAPE '\'`) < 10 {
		t.Fatalf("expected ESCAPE '\\' on all audit/system log ILIKE predicates")
	}
	if strings.Count(sqlText, `left(sqlc.narg('search')::text, 128)`) < 10 {
		t.Fatalf("expected 128-rune cap on all audit/system log ILIKE predicates")
	}
	if strings.Contains(sqlText, `ILIKE '%' || sqlc.narg('search') || '%'`) {
		t.Fatalf("found unescaped raw ILIKE predicate in logs_extended.sql")
	}
}
