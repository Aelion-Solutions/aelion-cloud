package common

import (
	"encoding/json"
	"testing"
)

func TestOptionalStringUnmarshalJSON(t *testing.T) {
	t.Parallel()

	type payload struct {
		GroupID OptionalString `json:"groupId"`
	}

	t.Run("absent key leaves Set false and Value nil", func(t *testing.T) {
		t.Parallel()
		var p payload
		if err := json.Unmarshal([]byte(`{}`), &p); err != nil {
			t.Fatalf("unmarshal absent key: %v", err)
		}
		if p.GroupID.Set {
			t.Fatal("expected Set=false for absent key")
		}
		if p.GroupID.Value != nil {
			t.Fatalf("expected Value=nil, got %q", *p.GroupID.Value)
		}
	})

	t.Run("explicit null sets Set true and Value nil", func(t *testing.T) {
		t.Parallel()
		var p payload
		if err := json.Unmarshal([]byte(`{"groupId":null}`), &p); err != nil {
			t.Fatalf("unmarshal null: %v", err)
		}
		if !p.GroupID.Set {
			t.Fatal("expected Set=true for explicit null")
		}
		if p.GroupID.Value != nil {
			t.Fatalf("expected Value=nil for explicit null, got %q", *p.GroupID.Value)
		}
	})

	t.Run("explicit string sets Set true and pointer to string", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			raw  string
			want string
		}{
			{name: "non-empty", raw: `{"groupId":"grp-123"}`, want: "grp-123"},
			{name: "empty string", raw: `{"groupId":""}`, want: ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				var p payload
				if err := json.Unmarshal([]byte(tc.raw), &p); err != nil {
					t.Fatalf("unmarshal %s: %v", tc.raw, err)
				}
				if !p.GroupID.Set {
					t.Fatal("expected Set=true")
				}
				if p.GroupID.Value == nil || *p.GroupID.Value != tc.want {
					t.Fatalf("got Value=%v, want %q", p.GroupID.Value, tc.want)
				}
			})
		}
	})

	t.Run("non-string JSON returns error", func(t *testing.T) {
		t.Parallel()
		for _, raw := range []string{`{"groupId":123}`, `{"groupId":true}`, `{"groupId":{}}`, `{"groupId":[]}`} {
			var p payload
			if err := json.Unmarshal([]byte(raw), &p); err == nil {
				t.Fatalf("expected error for %s", raw)
			}
			if !p.GroupID.Set || p.GroupID.Value != nil {
				t.Fatalf("unexpected state after failed unmarshal of %s: %+v", raw, p.GroupID)
			}
		}
	})
}
