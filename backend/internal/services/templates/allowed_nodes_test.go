package templates

import "testing"

func TestMarshalStringSliceJSON(t *testing.T) {
	t.Parallel()

	if got := string(marshalStringSliceJSON(nil)); got != "[]" {
		t.Fatalf("nil slice marshaled as %q, want \"[]\"", got)
	}
	if got := string(marshalStringSliceJSON([]string{})); got != "[]" {
		t.Fatalf("empty slice marshaled as %q, want \"[]\"", got)
	}
	if got := string(marshalStringSliceJSON([]string{"node-1", "node-2"})); got != `["node-1","node-2"]` {
		t.Fatalf("non-empty slice marshaled as %q", got)
	}
}
