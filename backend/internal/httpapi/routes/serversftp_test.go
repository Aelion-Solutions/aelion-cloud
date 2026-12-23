package routes

import "testing"

func TestSftpErrStatus(t *testing.T) {
	cases := map[string]int{
		"NOT_FOUND":             404,
		"GROUP_MANAGED_SERVER":  403,
		"VALIDATION_ERROR":      400,
		"FILE_NODE_UNAVAILABLE": 503,
		"INTERNAL_ERROR":        500,
		"UNKNOWN":               500,
	}
	for code, want := range cases {
		if got := sftpErrStatus(code); got != want {
			t.Fatalf("%s: got %d want %d", code, got, want)
		}
	}
}
