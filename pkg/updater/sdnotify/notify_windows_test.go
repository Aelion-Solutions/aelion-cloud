//go:build windows

package sdnotify

import "testing"

func TestNotifyWindowsNoOp(t *testing.T) {
	t.Setenv("NOTIFY_SOCKET", "/run/systemd/notify")
	sent, err := Notify(StateReady)
	if sent || err != nil {
		t.Fatalf("Notify on Windows = (%v, %v), want (false, nil)", sent, err)
	}
}
