package app

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunResetPasswordNeedsAUser(t *testing.T) {
	for _, args := range [][]string{nil, {""}, {"--help"}, {"admin", "other"}} {
		var out bytes.Buffer
		if err := runResetPassword(args, &out); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatalf("args %q: got %v", args, err)
		}
		if out.Len() != 0 {
			t.Fatalf("args %q printed %q", args, out.String())
		}
	}
}
