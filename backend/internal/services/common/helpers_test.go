package common

import (
	"strings"
	"testing"
	"time"
)

func TestISOAndISOPtr(t *testing.T) {
	loc := time.FixedZone("UTC+2", 2*3600)
	ts := time.Date(2026, 5, 14, 15, 30, 45, 123456789, loc)
	if got := ISO(ts); got != "2026-05-14T13:30:45.123Z" {
		t.Fatalf("ISO = %q, want 2026-05-14T13:30:45.123Z", got)
	}
	if ISOPtr(nil) != nil {
		t.Fatal("ISOPtr(nil) should be nil")
	}
	ptr := ISOPtr(&ts)
	if ptr == nil || *ptr != "2026-05-14T13:30:45.123Z" {
		t.Fatalf("ISOPtr = %v", ptr)
	}
}

func TestJSONHelpers(t *testing.T) {
	if got := StringsFromJSON(nil); len(got) != 0 {
		t.Fatalf("nil -> %v", got)
	}
	if got := StringsFromJSON([]byte("null")); len(got) != 0 {
		t.Fatalf("null -> %v", got)
	}
	if got := StringsFromJSON([]byte("{invalid")); len(got) != 0 {
		t.Fatalf("invalid -> %v", got)
	}
	if got := StringsFromJSON([]byte(`["a","b"]`)); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("valid -> %v", got)
	}

	if got := string(StringsToJSON(nil)); got != "[]" {
		t.Fatalf("StringsToJSON(nil) = %q", got)
	}
	if got := string(StringsToJSON([]string{"x", "y"})); got != `["x","y"]` {
		t.Fatalf("StringsToJSON = %q", got)
	}

	if got := Int32sFromJSON(nil); len(got) != 0 {
		t.Fatalf("Int32sFromJSON(nil) = %v", got)
	}
	if got := Int32sFromJSON([]byte("null")); len(got) != 0 {
		t.Fatalf("Int32sFromJSON(null) = %v", got)
	}
	if got := Int32sFromJSON([]byte("not-json")); len(got) != 0 {
		t.Fatalf("Int32sFromJSON(bad) = %v", got)
	}
	if got := Int32sFromJSON([]byte("[25565,25566]")); len(got) != 2 || got[0] != 25565 || got[1] != 25566 {
		t.Fatalf("Int32sFromJSON(valid) = %v", got)
	}

	if got := StringMapFromJSON(nil); len(got) != 0 {
		t.Fatalf("StringMapFromJSON(nil) = %v", got)
	}
	if got := StringMapFromJSON([]byte("null")); len(got) != 0 {
		t.Fatalf("StringMapFromJSON(null) = %v", got)
	}
	if got := StringMapFromJSON([]byte("[1,2]")); len(got) != 0 {
		t.Fatalf("StringMapFromJSON(bad) = %v", got)
	}
	if got := StringMapFromJSON([]byte(`{"K":"V"}`)); got["K"] != "V" {
		t.Fatalf("StringMapFromJSON(valid) = %v", got)
	}

	if got := string(StringMapToJSON(nil)); got != "{}" {
		t.Fatalf("StringMapToJSON(nil) = %q", got)
	}
	if got := string(StringMapToJSON(map[string]string{"A": "1"})); got != `{"A":"1"}` {
		t.Fatalf("StringMapToJSON = %q", got)
	}
}

func TestDeviceDisplayName(t *testing.T) {
	tests := []struct {
		name string
		ua   string
		want string
	}{
		{"empty", "", "Unknown Device"},
		{"edge win11", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0", "Edge 120 on Windows 11"},
		{"chrome win10", "Mozilla/5.0 (Windows NT 10.0; WOW64) Chrome/124.0.0.0 Safari/537.36", "Chrome 124 on Windows 10"},
		{"firefox linux", "Mozilla/5.0 (X11; Linux x86_64; rv:125.0) Gecko/20100101 Firefox/125.0", "Firefox 125 on Linux"},
		{"safari macos", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) AppleWebKit/605.1.15 Version/17.5 Safari/605.1.15", "Safari 17 on macOS 14.5"},
		{"safari ios", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) Version/17.4 Mobile Safari/604.1", "Safari 17 on iOS 17.4"},
		{"chrome android", "Mozilla/5.0 (Linux; Android 14.1; Pixel 8) Chrome/123.0.0.0 Mobile", "Chrome 123 on Android 14.1"},
		{"opera win7", "Mozilla/5.0 (Windows NT 6.1) OPR/108.0.0.0", "Opera 108 on Windows 7"},
		{"ie win81", "Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko", "IE 11 on Windows 8.1"},
		{"win8 unknown browser", "CustomClient/1.0 (Windows NT 6.2)", "Unknown on Windows 8"},
		{"chromeos", "Mozilla/5.0 (X11; CrOS x86_64) Chrome/122.0.0.0", "Chrome 122 on Chrome OS"},
		{"unknown both", "curl/8.7.1", "Unknown on Unknown"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeviceDisplayName(tc.ua); got != tc.want {
				t.Fatalf("DeviceDisplayName(%q) = %q, want %q", tc.ua, got, tc.want)
			}
		})
	}
}

func TestValidateHostnameAndMiscValidators(t *testing.T) {
	hostTests := []struct {
		name  string
		host  string
		valid bool
	}{
		{"localhost", "localhost", true},
		{"valid ipv4 doc range", "203.0.113.10", true},
		{"invalid ipv4 octet", "203.0.113.300", false},
		{"valid ipv6 loopback", "::1", true},
		{"valid ipv6 doc range", "2001:db8::1", true},
		{"invalid ipv6 double double-colon", "2001::db8::1", false},
		{"invalid ipv6 chars", "2001:db8::zzzz", false},
		{"valid domain", "node-1.example.com", true},
		{"single char label", "a.b.c", true},
		{"empty", "   ", false},
		{"too long hostname", strings.Repeat("a.", 130) + "com", false},
		{"label too long", strings.Repeat("a", MaxLabelLength+1) + ".com", false},
		{"empty label dot", "a..b.com", false},
		{"leading dash label", "-bad.example.com", false},
		{"underscore label", "bad_host.example.com", false},
	}

	for _, tc := range hostTests {
		t.Run(tc.name, func(t *testing.T) {
			got := ValidateHostname(tc.host)
			if got.Valid != tc.valid {
				t.Fatalf("ValidateHostname(%q) valid=%v (err=%q), want %v", tc.host, got.Valid, got.Error, tc.valid)
			}
		})
	}

	if r := ValidateName("Server A", ""); !r.Valid {
		t.Fatalf("expected valid default field name, got %+v", r)
	}
	if r := ValidateName("", ""); r.Valid || r.Error != "Name is required" {
		t.Fatalf("expected default field name error, got %+v", r)
	}
	if r := ValidatePositiveNumber(0, "Memory"); !r.Valid {
		t.Fatalf("0 should be valid: %+v", r)
	}
	if r := ValidatePositiveNumber(42.5, "Memory"); !r.Valid {
		t.Fatalf("positive should be valid: %+v", r)
	}
	if r := ValidatePositiveNumber(-1, "Memory"); r.Valid || r.Error != "Memory cannot be negative" {
		t.Fatalf("negative should fail: %+v", r)
	}
}
