package groups

import "testing"

func TestScaleDownNeedToStop(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name            string
		healthy         int
		desired         int
		alreadyStopping int
		wantNeedToStop  int
	}{
		{name: "plain", healthy: 6, desired: 2, alreadyStopping: 0, wantNeedToStop: 4},
		{name: "stopping_counts", healthy: 6, desired: 2, alreadyStopping: 2, wantNeedToStop: 2},
		{name: "stopped_must_not_count", healthy: 4, desired: 2, alreadyStopping: 0, wantNeedToStop: 2},
		{name: "already_at_desired", healthy: 2, desired: 2, alreadyStopping: 0, wantNeedToStop: 0},
		{name: "over_stopping", healthy: 3, desired: 2, alreadyStopping: 5, wantNeedToStop: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := scaleDownNeedToStop(tc.healthy, tc.desired, tc.alreadyStopping)
			if got != tc.wantNeedToStop {
				t.Fatalf("needToStop = %d, want %d", got, tc.wantNeedToStop)
			}
		})
	}
}
