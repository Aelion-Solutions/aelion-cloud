package routes

import (
	"testing"

	filessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
)

func TestParseMovePaths(t *testing.T) {
	cases := []struct {
		name       string
		body       map[string]any
		wantSource string
		wantDest   string
	}{
		{
			name:       "sourcePath and destPath",
			body:       map[string]any{"sourcePath": "a.txt", "destPath": "b.txt"},
			wantSource: "a.txt",
			wantDest:   "b.txt",
		},
		{
			name:       "sourcePath and targetPath alias",
			body:       map[string]any{"sourcePath": "a.txt", "targetPath": "b.txt"},
			wantSource: "a.txt",
			wantDest:   "b.txt",
		},
		{
			name:       "from and to aliases",
			body:       map[string]any{"from": "old/dir", "to": "new/dir"},
			wantSource: "old/dir",
			wantDest:   "new/dir",
		},
		{
			name:       "destPath preferred over targetPath",
			body:       map[string]any{"sourcePath": "a", "destPath": "primary", "targetPath": "alias"},
			wantSource: "a",
			wantDest:   "primary",
		},
		{
			name:       "trims whitespace",
			body:       map[string]any{"sourcePath": "  a.txt  ", "destPath": "  b.txt  "},
			wantSource: "a.txt",
			wantDest:   "b.txt",
		},
		{
			name:       "missing dest",
			body:       map[string]any{"sourcePath": "a.txt"},
			wantSource: "a.txt",
			wantDest:   "",
		},
		{
			name:       "empty strings ignored",
			body:       map[string]any{"sourcePath": "", "from": "x", "destPath": " ", "to": "y"},
			wantSource: "x",
			wantDest:   "y",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotSource, gotDest := filessvc.ParseMovePaths(tc.body)
			if gotSource != tc.wantSource || gotDest != tc.wantDest {
				t.Fatalf("ParseMovePaths() = (%q, %q), want (%q, %q)", gotSource, gotDest, tc.wantSource, tc.wantDest)
			}
		})
	}
}
