package aero

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

// TestNotifyStatuses_MatchesTSSet locks the Go notifyStatuses map to TS's
// NOTIFY_STATUSES set (fleet-notify.ts) - an addition/removal here changes
// which server-status transitions the Aero plugin registry receives.
func TestNotifyStatuses_MatchesTSSet(t *testing.T) {
	want := []string{
		"starting", "running", "stopping", "stopped", "restarting",
		"crashed", "error", "provisioning", "removed",
	}
	if len(notifyStatuses) != len(want) {
		t.Fatalf("notifyStatuses has %d entries, want %d", len(notifyStatuses), len(want))
	}
	for _, status := range want {
		if !notifyStatuses[status] {
			t.Errorf("notifyStatuses missing %q", status)
		}
	}
	for _, unexpected := range []string{"unknown", "", "RUNNING", "queued"} {
		if notifyStatuses[unexpected] {
			t.Errorf("notifyStatuses unexpectedly contains %q", unexpected)
		}
	}
}

// TestStatusEnumToNotifyWire_LowercasesServerStatus ports
// statusEnumToNotifyWire's enum branch: the wire status handed to the Aero
// plugin registry must be the lowercase JSON form.
func TestStatusEnumToNotifyWire_LowercasesServerStatus(t *testing.T) {
	cases := map[types.ServerStatus]string{
		types.ServerStatus_SERVER_STATUS_RUNNING:      "running",
		types.ServerStatus_SERVER_STATUS_STARTING:     "starting",
		types.ServerStatus_SERVER_STATUS_STOPPED:      "stopped",
		types.ServerStatus_SERVER_STATUS_STOPPING:     "stopping",
		types.ServerStatus_SERVER_STATUS_RESTARTING:   "restarting",
		types.ServerStatus_SERVER_STATUS_CRASHED:      "crashed",
		types.ServerStatus_SERVER_STATUS_ERROR:        "error",
		types.ServerStatus_SERVER_STATUS_PROVISIONING: "provisioning",
	}
	for status, want := range cases {
		if got := StatusEnumToNotifyWire(status); got != want {
			t.Errorf("StatusEnumToNotifyWire(%v) = %q, want %q", status, got, want)
		}
		if !notifyStatuses[want] {
			t.Errorf("wire status %q for %v is not in notifyStatuses", want, status)
		}
	}
}
