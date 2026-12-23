package strutil

import (
	"strings"
	"testing"
)

func TestToValidUTF8(t *testing.T) {
	t.Parallel()

	valid := "hello 世界"
	if got := ToValidUTF8(valid); got != valid {
		t.Fatalf("valid input changed: %q -> %q", valid, got)
	}

	invalid := "ok\xff\xfe bad"
	got := ToValidUTF8(invalid)
	if !strings.Contains(got, "ok") || !strings.Contains(got, "bad") {
		t.Fatalf("expected preserved ASCII around replacements, got %q", got)
	}
	if strings.ContainsRune(got, '\xff') {
		t.Fatalf("invalid bytes remained: %q", got)
	}
	if strings.ToValidUTF8(got, "") != got {
		t.Fatalf("result still invalid UTF-8: %q", got)
	}
}
