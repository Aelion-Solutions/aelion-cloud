package files

import "testing"

func TestFilesCanonicalServerPropertiesAndProtectedPaths(t *testing.T) {
	for _, p := range []string{"server.properties", "./server.properties", "././server.properties", "sub/../server.properties", "/SERVER.PROPERTIES"} {
		if !IsServerPropertiesPath(p) {
			t.Errorf("IsServerPropertiesPath(%q) = false, want true", p)
		}
	}
	if IsServerPropertiesPath("sub/server.properties") {
		t.Error("sub/server.properties should not match root server.properties")
	}

	for _, p := range []string{"forwarding.secret", "sub/forwarding.secret", "plugins/aero.ae", ".aelion-runtime.ae"} {
		if !IsProtectedInternalPath(p) {
			t.Errorf("IsProtectedInternalPath(%q) = false, want true", p)
		}
	}
}
