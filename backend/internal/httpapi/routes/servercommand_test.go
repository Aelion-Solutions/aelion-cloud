package routes

import "testing"

func TestTrimConsoleCommand(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{name: "empty", raw: "", want: "", ok: false},
		{name: "whitespace", raw: "   \t\n ", want: "", ok: false},
		{name: "trimmed", raw: "  say hello world  ", want: "say hello world", ok: true},
		{name: "plain", raw: "list", want: "list", ok: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := trimConsoleCommand(tc.raw)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("trimConsoleCommand(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}
