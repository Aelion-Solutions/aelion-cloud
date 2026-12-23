// Ports shared/tests/server-live-status.test.ts and
// backend/tests/services/server-live-status.test.ts (table-driven).
package livestatus

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestComputeServerLiveStatus(t *testing.T) {
	// hb / age pointers model the TS optional args (defaults: 0 / MAX).
	type tc struct {
		name    string
		desired string
		nodeID  string
		online  bool
		running []string
		hb      *int
		age     *int64
		want    types.ServerStatus
	}
	intp := func(v int) *int { return &v }
	agep := func(v int64) *int64 { return &v }

	cases := []tc{
		// --- shared suite (wire-form desired) ---
		{
			name: "returns stopped when node is offline regardless of desired running (wire)", desired: "running",
			nodeID: "node-1", online: false, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_STOPPED,
		},
		{
			name: "returns running when node is connected and server is in heartbeat list (wire)", desired: "running",
			nodeID: "node-1", online: true, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_RUNNING,
		},
		{
			name: "returns starting during reconnect grace when desired running but absent from heartbeat (wire)", desired: "running",
			nodeID: "node-1", online: true, running: []string{},
			hb: intp(1), age: agep(NodeReconnectGraceMs - 1),
			want: types.ServerStatus_SERVER_STATUS_STARTING,
		},
		{
			name: "returns crashed when desired running, node connected, grace expired (wire)", desired: "running",
			nodeID: "node-1", online: true, running: []string{},
			hb: intp(5), age: agep(NodeReconnectGraceMs + 1),
			want: types.ServerStatus_SERVER_STATUS_CRASHED,
		},
		{
			name: "passes through transitional starting when not in heartbeat list (wire)", desired: "starting",
			nodeID: "node-1", online: true, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_STARTING,
		},
		{
			name: "keeps stopping while heartbeat still lists the process (wire)", desired: "stopping",
			nodeID: "node-1", online: true, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_STOPPING,
		},
		{
			name: "clears sticky stopping when daemon no longer lists the process (wire)", desired: "stopping",
			nodeID: "node-1", online: true, running: []string{},
			hb: intp(5), age: agep(1_000),
			want: types.ServerStatus_SERVER_STATUS_STOPPED,
		},
		{
			name: "keeps stopping when desired is stopped but heartbeat still lists the process (wire)", desired: "stopped",
			nodeID: "node-1", online: true, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_STOPPING,
		},
		{
			name: "promotes starting to running when daemon reports the process (wire)", desired: "starting",
			nodeID: "node-1", online: true, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_RUNNING,
		},
		{
			name: "maps unassigned servers from desired status (wire)", desired: "provisioning",
			nodeID: "", online: false, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_PROVISIONING,
		},
		{
			name: "passes through provisioning when node is connected (wire)", desired: "provisioning",
			nodeID: "node-1", online: true, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_PROVISIONING,
		},
		{
			name: "passes through error when node is connected (wire)", desired: "error",
			nodeID: "node-1", online: true, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_ERROR,
		},

		// --- backend suite (DB SCREAMING desired) ---
		{
			name: "returns stopped when node is offline regardless of desired running (db)", desired: "RUNNING",
			nodeID: "node-1", online: false, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_STOPPED,
		},
		{
			name: "returns running when node is connected and server is in heartbeat list (db)", desired: "RUNNING",
			nodeID: "node-1", online: true, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_RUNNING,
		},
		{
			name: "returns starting during reconnect grace when desired running but absent from heartbeat (db)", desired: "RUNNING",
			nodeID: "node-1", online: true, running: []string{},
			hb: intp(1), age: agep(NodeReconnectGraceMs - 1),
			want: types.ServerStatus_SERVER_STATUS_STARTING,
		},
		{
			name: "returns crashed when desired running, node connected, grace expired (db)", desired: "RUNNING",
			nodeID: "node-1", online: true, running: []string{},
			hb: intp(5), age: agep(NodeReconnectGraceMs + 1),
			want: types.ServerStatus_SERVER_STATUS_CRASHED,
		},
		{
			name: "passes through transitional starting when not in heartbeat list (db)", desired: "STARTING",
			nodeID: "node-1", online: true, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_STARTING,
		},
		{
			name: "keeps stopping while heartbeat still lists the process (db)", desired: "STOPPING",
			nodeID: "node-1", online: true, running: []string{"srv-1"},
			want: types.ServerStatus_SERVER_STATUS_STOPPING,
		},
		{
			name: "clears sticky stopping when daemon no longer lists the process (db)", desired: "STOPPING",
			nodeID: "node-1", online: true, running: []string{},
			hb: intp(5), age: agep(1_000),
			want: types.ServerStatus_SERVER_STATUS_STOPPED,
		},
		{
			name: "maps unassigned servers from desired status (db)", desired: "PROVISIONING",
			nodeID: "", online: false, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_PROVISIONING,
		},
		{
			name: "passes through provisioning when node is connected (db)", desired: "PROVISIONING",
			nodeID: "node-1", online: true, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_PROVISIONING,
		},
		{
			name: "passes through error when node is connected (db)", desired: "ERROR",
			nodeID: "node-1", online: true, running: []string{},
			want: types.ServerStatus_SERVER_STATUS_ERROR,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := Input{
				ServerID:           "srv-1",
				NodeID:             c.nodeID,
				DesiredStatus:      c.desired,
				NodeConnected:      c.online,
				RunningServerIDs:   c.running,
				HeartbeatCount:     0,
				NodeReconnectAgeMs: UnknownReconnectAgeMs,
			}
			if c.hb != nil {
				in.HeartbeatCount = *c.hb
			}
			if c.age != nil {
				in.NodeReconnectAgeMs = *c.age
			}
			if got := Compute(in); got != c.want {
				t.Fatalf("Compute(%s desired=%q) = %v, want %v", c.name, c.desired, got, c.want)
			}
		})
	}
}

func TestGetEffectiveServerStatus(t *testing.T) {
	// getEffectiveServerStatus returns the JSON label for live status.
	got := Effective(Input{
		ServerID:           "srv-1",
		NodeID:             "node-1",
		DesiredStatus:      "RUNNING",
		NodeConnected:      false,
		RunningServerIDs:   []string{},
		NodeReconnectAgeMs: UnknownReconnectAgeMs,
	})
	if got != "stopped" {
		t.Fatalf("Effective = %q, want %q", got, "stopped")
	}
}

func TestIsGroupMemberUnhealthy(t *testing.T) {
	empty := RuntimeMap{}

	// Restart/start/stop transitions are not unhealthy.
	for _, status := range []string{"RESTARTING", "STARTING", "STOPPING"} {
		if IsGroupMemberUnhealthy("s1", "n1", status, empty) {
			t.Fatalf("IsGroupMemberUnhealthy(%q) = true, want false", status)
		}
	}

	// Crashed and error are unhealthy.
	for _, status := range []string{"CRASHED", "ERROR"} {
		if !IsGroupMemberUnhealthy("s1", "n1", status, empty) {
			t.Fatalf("IsGroupMemberUnhealthy(%q) = false, want true", status)
		}
	}
}
