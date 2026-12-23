package groups

import "testing"

func TestDecideCapacityDegradation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name           string
		in             capacityDegradationInput
		wantAction     string
		wantErrorState bool
	}{
		{
			name: "all members stopped autoscaled",
			in: capacityDegradationInput{
				ScalingEnabled: true, TotalMembers: 3, HealthyCount: 0,
			},
			wantAction: "error", wantErrorState: true,
		},
		{
			name: "all members stopped manual scaling off",
			in: capacityDegradationInput{
				ScalingEnabled: false, TotalMembers: 2, HealthyCount: 0,
			},
			wantAction: "", wantErrorState: false,
		},
		{
			name: "reclaim failed below min",
			in: capacityDegradationInput{
				ScalingEnabled: true, MinInstances: 2, HealthyCount: 0, ReclaimFailed: 1,
			},
			wantAction: "error", wantErrorState: true,
		},
		{
			name: "reclaim failed at capacity",
			in: capacityDegradationInput{
				ScalingEnabled: true, MinInstances: 2, HealthyCount: 2, ReclaimFailed: 1,
			},
			wantAction: "warning", wantErrorState: false,
		},
		{
			name: "stale leftovers at capacity",
			in: capacityDegradationInput{
				ScalingEnabled: true, MinInstances: 2, HealthyCount: 2, StaleRemaining: 2,
			},
			wantAction: "warning", wantErrorState: false,
		},
		{
			name: "healthy group",
			in: capacityDegradationInput{
				ScalingEnabled: true, MinInstances: 1, TotalMembers: 2, HealthyCount: 2,
			},
			wantAction: "", wantErrorState: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := decideCapacityDegradation(tc.in)
			if got.Action != tc.wantAction {
				t.Fatalf("Action = %q, want %q", got.Action, tc.wantAction)
			}
			if got.SetErrorStatus != tc.wantErrorState {
				t.Fatalf("SetErrorStatus = %v, want %v", got.SetErrorStatus, tc.wantErrorState)
			}
		})
	}
}
