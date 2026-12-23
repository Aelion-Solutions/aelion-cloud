package aero

import "testing"

// TestAggregateGroupLiveStatus ports aggregateGroupLiveStatus's wall-oriented
// aggregate rules from backend/services/aero/servers.ts.
func TestAggregateGroupLiveStatus(t *testing.T) {
	cases := []struct {
		name    string
		members []AeroGroupMemberPayload
		want    string
	}{
		{name: "empty group", members: nil, want: "searching"},
		{
			name: "no running, one starting",
			members: []AeroGroupMemberPayload{
				{LiveStatus: "starting", CurrentPlayers: 0, MaxPlayers: 20},
			},
			want: "starting",
		},
		{
			name: "no running, no starting",
			members: []AeroGroupMemberPayload{
				{LiveStatus: "stopped", CurrentPlayers: 0, MaxPlayers: 20},
			},
			want: "searching",
		},
		{
			name: "running but empty",
			members: []AeroGroupMemberPayload{
				{LiveStatus: "running", CurrentPlayers: 0, MaxPlayers: 20},
			},
			want: "empty",
		},
		{
			name: "running with players, not full",
			members: []AeroGroupMemberPayload{
				{LiveStatus: "running", CurrentPlayers: 5, MaxPlayers: 20},
				{LiveStatus: "stopped", CurrentPlayers: 0, MaxPlayers: 20},
			},
			want: "online",
		},
		{
			name: "all running members full",
			members: []AeroGroupMemberPayload{
				{LiveStatus: "running", CurrentPlayers: 20, MaxPlayers: 20},
				{LiveStatus: "running", CurrentPlayers: 10, MaxPlayers: 10},
			},
			want: "full",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := aggregateGroupLiveStatus(tc.members); got != tc.want {
				t.Errorf("aggregateGroupLiveStatus() = %q, want %q", got, tc.want)
			}
		})
	}
}
