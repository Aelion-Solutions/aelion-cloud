package settings

import "testing"

func TestValidateSetting(t *testing.T) {
	bad := []struct {
		key string
		val any
	}{
		{"security.maxLoginAttempts", float64(-5)},
		{"security.maxLoginAttempts", float64(21)},
		{"security.sessionTimeout", float64(0)},
		{"security.refreshTokenDays", float64(-1)},
		{"servers.maxMemory", float64(-100)},
		{"servers.defaultDisk", float64(0)},
		{"aero.githubRepo", "https://evil.example/x"},
		{"plugins.party.githubRepo", "not a repo"},
		{"aero.githubRepo", "../../orgs/secret"},
		{"plugins.party.githubRepo", "owner/.."},
	}
	for _, c := range bad {
		if err := validateSetting(c.key, c.val); err == nil {
			t.Errorf("expected %s=%v to be rejected", c.key, c.val)
		}
	}

	good := []struct {
		key string
		val any
	}{
		{"security.maxLoginAttempts", float64(5)},
		{"security.maxLoginAttempts", "5"}, // internal callers persist as strings
		{"security.sessionTimeout", float64(15)},
		{"servers.maxMemory", float64(8192)},
		{"servers.backupRetention", float64(0)}, // 0 = keep none, allowed
		{"aero.githubRepo", "Aelion-Solutions/aelion-aero"},
		{"plugins.party.githubRepo", ""}, // empty clears, allowed
		{"branding.siteName", "anything goes"},
	}
	for _, c := range good {
		if err := validateSetting(c.key, c.val); err != nil {
			t.Errorf("expected %s=%v to pass, got %v", c.key, c.val, err)
		}
	}
}
