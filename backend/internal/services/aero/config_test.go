package aero

import (
	"strings"
	"testing"
)

// TestHashAeroPluginConfig_FixedVector locks the canonical JSON algorithm to
// TS's hashAeroPluginConfig: JSON.stringify({panelUrl, serverId, token,
// panelInsecureSsl, control: {enabled, bind, port, token}}) then SHA-256 hex.
// The expected hash below was computed independently via Node's
// JSON.stringify + crypto.createHash('sha256') on the same input - any
// change to field order, key names, or serialization (e.g. re-enabling HTML
// escaping) must not change this value, since deployed Aero plugins depend
// on byte-identical hashing between the TS and Go panels.
func TestHashAeroPluginConfig_FixedVector(t *testing.T) {
	cfg := AeroPluginConfig{
		PanelURL:         "https://panel.example.com",
		ServerID:         "srv_test123",
		Token:            "aero_abcd1234_secrettoken",
		PanelInsecureSSL: false,
		Control: AeroControlConfig{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "act_controltoken",
		},
	}

	const wantHash = "c3c58f05d9432e35687c6105b592d56441accb92198b136be066d68369b51106"

	canonical, err := canonicalConfigJSON(cfg)
	if err != nil {
		t.Fatalf("canonicalConfigJSON: %v", err)
	}
	wantCanonical := `{"panelUrl":"https://panel.example.com","serverId":"srv_test123","token":"aero_abcd1234_secrettoken","panelInsecureSsl":false,"control":{"enabled":true,"bind":"127.0.0.1","port":25580,"token":"act_controltoken"}}`
	if string(canonical) != wantCanonical {
		t.Fatalf("canonical JSON mismatch:\n got: %s\nwant: %s", canonical, wantCanonical)
	}

	got, err := HashAeroPluginConfig(cfg)
	if err != nil {
		t.Fatalf("HashAeroPluginConfig: %v", err)
	}
	if got != wantHash {
		t.Fatalf("hash mismatch: got %s want %s", got, wantHash)
	}
}

// TestHashAeroPluginConfig_HTMLCharsNotEscaped guards the SetEscapeHTML(false)
// requirement: TS's JSON.stringify never escapes '<', '>', '&', so neither
// may the Go canonicalizer (a naive json.Marshal would turn '&' into
// `\u0026`, diverging from TS and silently breaking already-deployed
// plugins' cached config hashes).
func TestHashAeroPluginConfig_HTMLCharsNotEscaped(t *testing.T) {
	cfg := AeroPluginConfig{
		PanelURL: "https://panel.example.com/a&b<c>d",
		ServerID: "srv",
		Token:    "tok",
		Control:  AeroControlConfig{Bind: "127.0.0.1", Port: 1, Token: "t"},
	}
	canonical, err := canonicalConfigJSON(cfg)
	if err != nil {
		t.Fatalf("canonicalConfigJSON: %v", err)
	}
	want := `"panelUrl":"https://panel.example.com/a&b<c>d"`
	if !strings.Contains(string(canonical), want) {
		t.Fatalf("expected unescaped HTML chars in canonical JSON, got: %s", canonical)
	}
}

// TestHashAeroToken_TokenPrefix locks the panel-token shape used for the
// aero_<prefix>_<secret> Bearer token / DB prefix column.
func TestHashAeroToken_TokenPrefix(t *testing.T) {
	generated := GenerateAeroPanelToken()
	if len(generated.Prefix) != len("aero_")+8 {
		t.Fatalf("unexpected prefix length: %q", generated.Prefix)
	}
	if generated.Hash != HashAeroToken(generated.Token) {
		t.Fatalf("hash mismatch for generated token")
	}
	if generated.Hash == "" || len(generated.Hash) != 64 {
		t.Fatalf("expected 64-char hex sha256, got %q", generated.Hash)
	}
	wantPrefixInToken := generated.Prefix + "_"
	if len(generated.Token) <= len(wantPrefixInToken) || generated.Token[:len(wantPrefixInToken)] != wantPrefixInToken {
		t.Fatalf("token %q does not start with prefix %q", generated.Token, wantPrefixInToken)
	}
}
