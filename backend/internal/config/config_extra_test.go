package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"AELION_ENV", "NODE_ENV", "HOST", "PORT", "HTTPS_PORT", "TRUST_PROXY", "SERVE_UI", "UI_DIR",
		"DATABASE_URL", "DATABASE_LOGGING", "REDIS_URL",
		"PARITY_DATABASE_URL", "PARITY_REDIS_URL", "PARITY_PORT", "PARITY_DAEMON_RPC_PORT",
		"JWT_SECRET", "JWT_REFRESH_SECRET", "JWT_EXPIRES_IN", "JWT_REFRESH_EXPIRES_IN",
		"CORS_ORIGINS", "CORS_CREDENTIALS", "PANEL_UI_URL", "FRONTEND_URL",
		"API_URL", "BACKEND_URL", "AELION_PUBLIC_URL",
		"DAEMON_RPC_PORT", "DAEMON_TIMEOUT", "DAEMON_RPC_BIND", "DAEMON_RPC_ALLOW_CLEARTEXT",
		"TLS_CERT", "TLS_KEY", "TLS_CA", "HTTPS_CERT", "HTTPS_KEY",
		"DAEMON_RPC_TLS_CERT", "DAEMON_RPC_TLS_KEY", "DAEMON_RPC_TLS_CA",
		"LOG_LEVEL", "LOG_FILE", "LOG_FILE_PATH", "LOG_MAX_FILE_SIZE", "LOG_MAX_FILES",
		"UPLOADS_PATH", "UPLOADS_MAX_FILE_SIZE", "AVATAR_MAX_DIMENSION",
		"RATE_LIMIT_ENABLED", "RATE_LIMIT_WINDOW_MS", "RATE_LIMIT_MAX_REQUESTS",
		"DEFAULT_JAVA_PATH", "DEFAULT_SERVER_MEMORY", "MAX_SERVER_MEMORY",
		"SERVER_STARTUP_TIMEOUT", "SERVER_SHUTDOWN_TIMEOUT",
		"BCRYPT_ROUNDS", "MIN_PASSWORD_LENGTH", "REQUIRE_PASSWORD_COMPLEXITY", "SESSION_TIMEOUT",
		"SMTP_HOST", "SMTP_PORT", "SMTP_SECURE", "SMTP_USER", "SMTP_PASS", "SMTP_FROM",
		"AERO_GITHUB_TOKEN",
	}
	for _, k := range keys {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	t.Setenv("AELION_DATA_DIR", t.TempDir())
}

func TestLoadDevelopmentAndOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("AELION_ENV", "development")
	t.Setenv("PARITY_DATABASE_URL", "postgresql://user:pass@localhost:5432/testdb")
	t.Setenv("PARITY_REDIS_URL", "redis://localhost:6379/2")
	t.Setenv("PARITY_PORT", "9090")
	t.Setenv("PARITY_DAEMON_RPC_PORT", "9091")
	t.Setenv("API_URL", "https://api.example.com")
	t.Setenv("CORS_ORIGINS", " https://a.example.com , , https://b.example.com ")
	t.Setenv("LOG_FILE", "0")
	t.Setenv("RATE_LIMIT_ENABLED", "true")
	t.Setenv("SMTP_PORT", "not-an-int")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Server.Env != EnvDevelopment {
		t.Fatalf("Env = %q", cfg.Server.Env)
	}
	if cfg.Server.Port != 9090 || cfg.Daemon.RPCPort != 9091 {
		t.Fatalf("ports = (%d, %d)", cfg.Server.Port, cfg.Daemon.RPCPort)
	}
	if cfg.Database.URL != "postgresql://user:pass@localhost:5432/testdb" {
		t.Fatalf("Database.URL = %q", cfg.Database.URL)
	}
	if cfg.Redis.URL != "redis://localhost:6379/2" {
		t.Fatalf("Redis.URL = %q", cfg.Redis.URL)
	}
	if cfg.Logging.File {
		t.Fatal("LOG_FILE=0 should disable file logging")
	}
	if !cfg.RateLimit.Enabled {
		t.Fatal("RATE_LIMIT_ENABLED=true should enable rate limit")
	}
	if cfg.Email.SMTPPort != 587 {
		t.Fatalf("invalid int should fall back to 587, got %d", cfg.Email.SMTPPort)
	}
	if len(cfg.CORS.Origins) != 2 || cfg.CORS.Origins[0] != "https://a.example.com" || cfg.CORS.Origins[1] != "https://b.example.com" {
		t.Fatalf("CORS.Origins = %v", cfg.CORS.Origins)
	}
	if cfg.URLs.PublicBackendURL != "https://api.example.com" {
		t.Fatalf("PublicBackendURL = %q", cfg.URLs.PublicBackendURL)
	}
}

func TestLoadProductionValidationAndTLS(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("NODE_ENV", "production")
	t.Setenv("DATABASE_URL", "postgresql://user:pass@localhost:5432/prod")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("JWT_SECRET", "production-jwt-signing-value-long-enough-1")
	t.Setenv("JWT_REFRESH_SECRET", "production-refresh-signing-value-long-enough-2")
	t.Setenv("TLS_CERT", filepath.Join(t.TempDir(), "cert.pem"))
	t.Setenv("TLS_KEY", filepath.Join(t.TempDir(), "key.pem"))
	t.Setenv("TLS_CA", filepath.Join(t.TempDir(), "ca.pem"))

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() in production with TLS failed: %v", err)
	}
	if cfg.Server.Env != EnvProduction || cfg.Server.Port != 80 || cfg.Server.HTTPSPort != 443 {
		t.Fatalf("unexpected prod server defaults: %+v", cfg.Server)
	}
	if cfg.Server.TLS == nil || cfg.Server.TLS.CAPath == "" {
		t.Fatalf("expected TLS with CA, got %+v", cfg.Server.TLS)
	}
	if cfg.Daemon.RPCBindHost != "127.0.0.1" || cfg.Logging.Level != "info" || !cfg.RateLimit.Enabled {
		t.Fatalf("unexpected prod defaults: bind=%q log=%q rl=%v", cfg.Daemon.RPCBindHost, cfg.Logging.Level, cfg.RateLimit.Enabled)
	}
	if cfg.CORS.Origins != nil {
		t.Fatalf("expected nil prod CORS origins when unset, got %v", cfg.CORS.Origins)
	}

	// Failing production Load returns error.
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected production Load failure, got %v", err)
	}
}

func TestApplyDevSecretsAndValidateEmptyURLs(t *testing.T) {
	t.Parallel()

	prodCfg := &Config{Server: Server{Env: EnvProduction}}
	prodCfg.ApplyDevSecrets(func() string { return "rand" })
	if prodCfg.JWT.Secret != "" || prodCfg.JWT.RefreshSecret != "" {
		t.Fatal("ApplyDevSecrets must be a no-op in production")
	}

	devCfg := &Config{Server: Server{Env: EnvDevelopment}}
	devCfg.ApplyDevSecrets(func() string { return "abc123" })
	if devCfg.JWT.Secret != "dev-secret-abc123" || devCfg.JWT.RefreshSecret != "dev-refresh-secret-abc123" {
		t.Fatalf("unexpected dev secrets: %+v", devCfg.JWT)
	}
	// Already-set secrets are preserved.
	devCfg.ApplyDevSecrets(func() string { return "other" })
	if devCfg.JWT.Secret != "dev-secret-abc123" {
		t.Fatal("existing secret should not be overwritten")
	}

	emptyURLs := &Config{Server: Server{Env: EnvTest}}
	err := emptyURLs.validate()
	if err == nil || !strings.Contains(err.Error(), "REDIS_URL") || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected missing REDIS_URL and DATABASE_URL errors, got %v", err)
	}
}

func TestConfigHelpers(t *testing.T) {
	clearConfigEnv(t)

	for _, tc := range []struct {
		in   string
		want Environment
	}{
		{"production", EnvProduction},
		{"test", EnvTest},
		{"development", EnvDevelopment},
		{"", EnvDevelopment},
		{"staging", EnvDevelopment},
	} {
		if got := parseEnvironment(tc.in); got != tc.want {
			t.Errorf("parseEnvironment(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if defaultDaemonBind(EnvProduction) != "127.0.0.1" || defaultDaemonBind(EnvDevelopment) != "0.0.0.0" {
		t.Fatal("defaultDaemonBind mismatch")
	}
	if defaultLogLevel(EnvProduction) != "info" || defaultLogLevel(EnvDevelopment) != "debug" {
		t.Fatal("defaultLogLevel mismatch")
	}
	if firstNonEmpty("", "", "x", "y") != "x" || firstNonEmpty("", "") != "" {
		t.Fatal("firstNonEmpty mismatch")
	}

	// TLS fallbacks.
	if loadPanelTLS() != nil || daemonTLS() != nil {
		t.Fatal("expected nil TLS when env vars unset")
	}
	t.Setenv("HTTPS_CERT", "c.pem")
	if loadPanelTLS() != nil {
		t.Fatal("partial TLS config should return nil")
	}
	t.Setenv("HTTPS_KEY", "k.pem")
	t.Setenv("DAEMON_RPC_TLS_CA", "ca.pem")
	if tlsCfg := loadPanelTLS(); tlsCfg == nil || tlsCfg.CertPath != "c.pem" || tlsCfg.KeyPath != "k.pem" || tlsCfg.CAPath != "ca.pem" {
		t.Fatalf("unexpected HTTPS TLS fallback: %+v", tlsCfg)
	}

	t.Setenv("DAEMON_RPC_TLS_CERT", "dc.pem")
	t.Setenv("DAEMON_RPC_TLS_KEY", "dk.pem")
	if dTLS := daemonTLS(); dTLS == nil || dTLS.CertPath != "dc.pem" || dTLS.KeyPath != "dk.pem" || dTLS.CAPath != "ca.pem" {
		t.Fatalf("unexpected daemonTLS: %+v", dTLS)
	}

	// corsOrigins fallback chain.
	t.Setenv("FRONTEND_URL", "https://ui.example.com")
	if origins := corsOrigins(EnvProduction); len(origins) != 1 || origins[0] != "https://ui.example.com" {
		t.Fatalf("FRONTEND_URL CORS fallback = %v", origins)
	}
	t.Setenv("PANEL_UI_URL", "https://panel.example.com")
	if origins := corsOrigins(EnvProduction); len(origins) != 1 || origins[0] != "https://panel.example.com" {
		t.Fatalf("PANEL_UI_URL CORS override = %v", origins)
	}

	// envBool variations.
	t.Setenv("TEST_BOOL_VAR", "1")
	if !envBool("TEST_BOOL_VAR", false) {
		t.Fatal("envBool(1) should be true")
	}
	t.Setenv("TEST_BOOL_VAR", "false")
	if envBool("TEST_BOOL_VAR", true) {
		t.Fatal("envBool(false) should be false")
	}
	if !envBool("TEST_UNSET_BOOL_VAR", true) {
		t.Fatal("envBool(unset) should use fallback")
	}
}
