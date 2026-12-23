package jobs

import "testing"

func TestMapPriority(t *testing.T) {
	t.Parallel()

	cases := []struct {
		ts   int
		want int
	}{
		{0, 4},
		{10, 1},
		{5, 3},
		{-1, 4},
		{99, 1},
	}

	for _, tc := range cases {
		if got := MapPriority(tc.ts); got != tc.want {
			t.Fatalf("MapPriority(%d) = %d, want %d", tc.ts, got, tc.want)
		}
	}
}
