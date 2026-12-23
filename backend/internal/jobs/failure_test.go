package jobs

import "testing"

func TestClassifyFailureReason(t *testing.T) {
	t.Parallel()

	cases := []struct {
		msg  string
		want string
	}{
		{"process killed with signal 137", "OOM_KILLED"},
		{"java heap OOM", "OOM_KILLED"},
		{"request timed out waiting for daemon", "TIMEOUT"},
		{"permission denied opening jar", "PERMISSION_DENIED"},
		{"file not found: server.jar", "NOT_FOUND"},
		{"network error: ECONNREFUSED", "NETWORK_ERROR"},
		{"something unexpected", "UNKNOWN_ERROR"},
	}

	for _, tc := range cases {
		if got := ClassifyFailureReason(tc.msg); got != tc.want {
			t.Fatalf("ClassifyFailureReason(%q) = %q, want %q", tc.msg, got, tc.want)
		}
	}
}
