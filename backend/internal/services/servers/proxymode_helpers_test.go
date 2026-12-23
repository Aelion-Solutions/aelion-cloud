package servers

import "testing"

func TestOnlineModeDesired(t *testing.T) {
	if got := OnlineModeDesired(true); got != "false" {
		t.Fatalf("proxy mode on: got %q want false", got)
	}
	if got := OnlineModeDesired(false); got != "true" {
		t.Fatalf("proxy mode off: got %q want true", got)
	}
}

func TestUpsertPropertiesValue(t *testing.T) {
	cases := []struct {
		name    string
		content string
		key     string
		value   string
		want    string
	}{
		{
			name:    "append missing key",
			content: "motd=Aelion\n",
			key:     "online-mode",
			value:   "false",
			want:    "motd=Aelion\nonline-mode=false\n",
		},
		{
			name:    "replace existing key",
			content: "online-mode=true\nmotd=Aelion\n",
			key:     "online-mode",
			value:   "false",
			want:    "online-mode=false\nmotd=Aelion\n",
		},
		{
			name:    "empty content",
			content: "",
			key:     "online-mode",
			value:   "true",
			want:    "online-mode=true\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := UpsertPropertiesValue(tc.content, tc.key, tc.value); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestPropertiesHasOnlineMode(t *testing.T) {
	content := "motd=Aelion\r\nonline-mode=false\r\n"
	if !propertiesHasOnlineMode(content, "false") {
		t.Fatal("expected online-mode=false to be detected")
	}
	if propertiesHasOnlineMode(content, "true") {
		t.Fatal("did not expect online-mode=true")
	}
}

func TestNeedsForwardingConfig(t *testing.T) {
	if !NeedsForwardingConfig(ProxyForwardingOptions{ForwardingSecret: "abc"}) {
		t.Fatal("secret should require forwarding config")
	}
	if !NeedsForwardingConfig(ProxyForwardingOptions{LegacyBungee: true}) {
		t.Fatal("legacy bungee should require forwarding config")
	}
	if NeedsForwardingConfig(ProxyForwardingOptions{}) {
		t.Fatal("empty options should not require forwarding config")
	}
}
