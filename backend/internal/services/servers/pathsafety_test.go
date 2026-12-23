package servers

import "testing"

// TestIsServerRelativePathSafe ports every case from
// backend/services/servers/path-safety.ts's expected behaviour.
func TestIsServerRelativePathSafe(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"empty is allowed", "", true},
		{"dot is allowed", ".", true},
		{"simple relative file", "plugins/config.yml", true},
		{"nested relative dir", "world/region/r.0.0.mca", true},
		{"leading ./ is allowed", "./server.properties", true},
		{"backslashes normalized", "plugins\\config.yml", true},
		{"trims whitespace", "  server.properties  ", true},
		{"posix absolute rejected", "/etc/passwd", false},
		{"windows drive absolute rejected", "C:\\Windows\\System32", false},
		{"windows drive lowercase rejected", "c:/windows", false},
		{"parent traversal rejected", "../secrets.txt", false},
		{"nested parent traversal rejected", "plugins/../../etc/passwd", false},
		{"trailing parent traversal rejected", "plugins/..", false},
		{"null byte rejected", "plugins/config.yml\x00.txt", false},
		{"double-dot-only segment allowed as filename-like but rejected as traversal", "..", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsServerRelativePathSafe(tc.path); got != tc.want {
				t.Errorf("IsServerRelativePathSafe(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestIsServerPropertiesPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"server.properties", true},
		{"./server.properties", true},
		{"/server.properties", true},
		{"Server.Properties", true},
		{"plugins/server.properties", false},
		{"server.properties.bak", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsServerPropertiesPath(tc.path); got != tc.want {
			t.Errorf("IsServerPropertiesPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestPropertiesRequestsOnlineModeTrue(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{"true", "server-port=25565\nonline-mode=true\nmotd=Hi\n", true},
		{"false", "online-mode=false\n", false},
		{"missing", "server-port=25565\n", false},
		{"crlf line endings", "server-port=25565\r\nonline-mode=true\r\n", true},
		{"case insensitive key/value", "Online-Mode=TRUE\n", true},
		{"whitespace around value", "online-mode = true \n", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PropertiesRequestsOnlineModeTrue(tc.content); got != tc.want {
				t.Errorf("PropertiesRequestsOnlineModeTrue(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}
