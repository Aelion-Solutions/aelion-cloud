package topology

import "testing"

func TestExtractProxyConfig(t *testing.T) {
	t.Parallel()

	id, role, ok := ExtractProxyConfig(nil)
	if ok || id != "" || role != "" {
		t.Fatalf("nil config: got id=%q role=%q ok=%v", id, role, ok)
	}

	id, role, ok = ExtractProxyConfig([]byte(`{}`))
	if ok || id != "" || role != "" {
		t.Fatalf("empty object: got id=%q role=%q ok=%v", id, role, ok)
	}

	id, role, ok = ExtractProxyConfig([]byte(`{"proxyServerId":"px1"}`))
	if !ok || id != "px1" || role != "backend" {
		t.Fatalf("default role: got id=%q role=%q ok=%v", id, role, ok)
	}

	id, role, ok = ExtractProxyConfig([]byte(`{"proxyServerId":"px1","proxyRole":"lobby"}`))
	if !ok || id != "px1" || role != "lobby" {
		t.Fatalf("lobby role: got id=%q role=%q ok=%v", id, role, ok)
	}

	id, role, ok = ExtractProxyConfig([]byte(`{"proxyServerId":"px1","proxyRole":"nope"}`))
	if !ok || id != "px1" || role != "backend" {
		t.Fatalf("invalid role falls back: got id=%q role=%q ok=%v", id, role, ok)
	}
}
