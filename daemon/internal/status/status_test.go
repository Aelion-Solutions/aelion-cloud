package status

import (
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
)

func TestFormatTimestamp(t *testing.T) {
	if got := formatTimestamp(""); got != "-" {
		t.Fatalf("empty = %q", got)
	}
	if got := formatTimestamp("not-a-date"); got != "not-a-date" {
		t.Fatalf("invalid = %q", got)
	}
	iso := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	got := formatTimestamp(iso)
	want := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC).Local().Format(time.RFC1123)
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestConnectionLabel(t *testing.T) {
	cases := []struct {
		name    string
		st      *admin.RuntimeStatus
		running bool
		want    string
	}{
		{"stopped", nil, false, "Process stopped"},
		{"unreachable", nil, true, "Unknown (admin API unreachable)"},
		{"connected", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusConnected}, true, "Connected"},
		{"connecting", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusConnecting}, true, "Connecting…"},
		{"reconnecting", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusReconnecting}, true, "Reconnecting…"},
		{"auth_failed", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusAuthFailed}, true, "Auth failed"},
		{"auth_failed_err", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusAuthFailed, LastError: "bad key"}, true, "Auth failed (bad key)"},
		{"shutdown", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusShutdown}, true, "Shutting down"},
		{"disconnected", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusDisconnected}, true, "Disconnected"},
		{"disconnected_err", &admin.RuntimeStatus{RpcStatus: admin.RpcStatusDisconnected, LastError: "eof"}, true, "Disconnected (eof)"},
		{"unknown", &admin.RuntimeStatus{RpcStatus: "weird"}, true, "Unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := connectionLabel(tc.st, tc.running); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDefaultDataDir(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	if got := DefaultDataDir(); got == "" {
		t.Fatal("DefaultDataDir empty")
	}
}
