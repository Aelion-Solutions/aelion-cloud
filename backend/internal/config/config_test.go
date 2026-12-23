package config

import (
	"strings"
	"testing"
)

func TestValidateProductionJWTSecrets(t *testing.T) {
	base := func() *Config {
		return &Config{
			Server:   Server{Env: EnvProduction, TrustProxy: true},
			Database: Database{URL: "postgresql://aelion:x@localhost:5432/aelion"},
			Redis:    Redis{URL: "redis://localhost:6379"},
			Daemon:   Daemon{AllowCleartext: true},
			JWT: JWT{
				Secret:        "a-sufficiently-long-production-jwt-secret-value",
				RefreshSecret: "a-distinct-long-production-refresh-secret-ok",
			},
		}
	}

	t.Run("accepts strong distinct secrets", func(t *testing.T) {
		if err := base().validate(); err != nil {
			t.Fatalf("expected ok, got %v", err)
		}
	})

	t.Run("rejects empty secret", func(t *testing.T) {
		cfg := base()
		cfg.JWT.Secret = ""
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "JWT_SECRET must be set") {
			t.Fatalf("expected empty JWT_SECRET error, got %v", err)
		}
	})

	t.Run("rejects Dockerfile placeholder", func(t *testing.T) {
		cfg := base()
		cfg.JWT.Secret = "change-me-in-production"
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "documented default/placeholder") {
			t.Fatalf("expected placeholder rejection, got %v", err)
		}
	})

	t.Run("rejects compose placeholder", func(t *testing.T) {
		cfg := base()
		cfg.JWT.RefreshSecret = "change-this-refresh-secret-in-production"
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "JWT_REFRESH_SECRET") {
			t.Fatalf("expected refresh placeholder rejection, got %v", err)
		}
	})

	t.Run("rejects short secret", func(t *testing.T) {
		cfg := base()
		cfg.JWT.Secret = "short-but-not-placeholder"
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "at least 32 characters") {
			t.Fatalf("expected length rejection, got %v", err)
		}
	})

	t.Run("rejects identical secrets", func(t *testing.T) {
		cfg := base()
		cfg.JWT.RefreshSecret = cfg.JWT.Secret
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "must be distinct") {
			t.Fatalf("expected distinct rejection, got %v", err)
		}
	})

	t.Run("rejects env.example placeholder", func(t *testing.T) {
		cfg := base()
		cfg.JWT.Secret = "replace-with-a-unique-random-jwt-secret-value"
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "documented default/placeholder") {
			t.Fatalf("expected env.example placeholder rejection, got %v", err)
		}
	})

	t.Run("allows weak secrets outside production", func(t *testing.T) {
		cfg := base()
		cfg.Server.Env = EnvDevelopment
		cfg.JWT.Secret = "change-me-in-production"
		cfg.JWT.RefreshSecret = "change-me-in-production"
		if err := cfg.validate(); err != nil {
			t.Fatalf("expected non-production to allow weak secrets, got %v", err)
		}
	})
}

func TestValidateProductionCleartext(t *testing.T) {
	cfg := &Config{
		Server:   Server{Env: EnvProduction},
		Database: Database{URL: "postgresql://aelion:x@localhost:5432/aelion"},
		Redis:    Redis{URL: "redis://localhost:6379"},
		JWT: JWT{
			Secret:        "a-sufficiently-long-production-jwt-secret-value",
			RefreshSecret: "a-distinct-long-production-refresh-secret-ok",
		},
	}
	err := cfg.validate()
	if err == nil || !strings.Contains(err.Error(), "panel cleartext") {
		t.Fatalf("expected cleartext production error, got %v", err)
	}

	cfg.Server.TrustProxy = true
	if err := cfg.validate(); err != nil {
		t.Fatalf("TRUST_PROXY should allow cleartext behind a proxy: %v", err)
	}
}

func TestDefaultPortAndHTTPSPort(t *testing.T) {
	if got := defaultPort(EnvProduction); got != 80 {
		t.Fatalf("production PORT default %d, want 80", got)
	}
	if got := defaultPort(EnvDevelopment); got != 8080 {
		t.Fatalf("dev PORT default %d, want 8080", got)
	}
	if got := defaultHTTPSPort(EnvProduction); got != 443 {
		t.Fatalf("production HTTPS_PORT default %d, want 443", got)
	}
	if got := defaultHTTPSPort(EnvDevelopment); got != 0 {
		t.Fatalf("dev HTTPS_PORT default %d, want 0", got)
	}
}

func TestDefaultFrontendURL(t *testing.T) {
	t.Setenv("FRONTEND_URL", "")
	t.Setenv("PANEL_UI_URL", "")
	if got := defaultFrontendURL(EnvDevelopment, ""); got != "http://localhost:3000" {
		t.Fatalf("dev frontend default %q", got)
	}
	if got := defaultFrontendURL(EnvProduction, "https://panel.example.com"); got != "https://panel.example.com" {
		t.Fatalf("prod combined frontend default %q", got)
	}
	if got := defaultFrontendURL(EnvProduction, ""); got != "" {
		t.Fatalf("prod without public URL should be empty, got %q", got)
	}

	t.Setenv("FRONTEND_URL", "http://localhost:3000")
	t.Setenv("PANEL_UI_URL", "http://localhost:3001")
	if got := defaultFrontendURL(EnvDevelopment, ""); got != "http://localhost:3001" {
		t.Fatalf("PANEL_UI_URL should win over FRONTEND_URL, got %q", got)
	}
	t.Setenv("PANEL_UI_URL", "")
	if got := defaultFrontendURL(EnvDevelopment, ""); got != "http://localhost:3000" {
		t.Fatalf("FRONTEND_URL fallback %q", got)
	}
}
