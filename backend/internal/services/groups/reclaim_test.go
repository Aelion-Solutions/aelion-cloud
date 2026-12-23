package groups

import "testing"

func TestShouldReclaimGroupMember(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name           string
		currentPlayers int
		liveStopped    bool
		want           bool
	}{
		{name: "empty stopped", currentPlayers: 0, liveStopped: true, want: true},
		{name: "has players", currentPlayers: 2, liveStopped: true, want: false},
		{name: "live running", currentPlayers: 0, liveStopped: false, want: false},
		{name: "stopping with live stopped", currentPlayers: 0, liveStopped: true, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := shouldReclaimGroupMember(tc.currentPlayers, tc.liveStopped)
			if got != tc.want {
				t.Fatalf("shouldReclaimGroupMember() = %v, want %v", got, tc.want)
			}
		})
	}
}
