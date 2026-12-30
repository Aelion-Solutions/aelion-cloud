package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestMCPAndCustomPluginPrivateEndpointDefaults(t *testing.T) {
	t.Setenv("AELION_ENV", "test")
	t.Setenv("MCP_ENABLED", "")
	t.Setenv("MCP_ALLOW_MUTATIONS", "")
	t.Setenv("PLUGINS_ALLOW_PRIVATE_ENDPOINTS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if cfg.MCP.Enabled || cfg.MCP.AllowMutations || cfg.Plugins.AllowPrivateEndpoints {
		t.Fatalf("expected opt-in flags to default false, got mcp=%+v plugins=%+v", cfg.MCP, cfg.Plugins)
	}

	t.Setenv("MCP_ENABLED", "true")
	t.Setenv("MCP_ALLOW_MUTATIONS", "1")
	t.Setenv("PLUGINS_ALLOW_PRIVATE_ENDPOINTS", "true")
	cfg2, err := Load()
	if err != nil {
		t.Fatalf("Load enabled: %v", err)
	}
	if !cfg2.MCP.Enabled || !cfg2.MCP.AllowMutations || !cfg2.Plugins.AllowPrivateEndpoints {
		t.Fatalf("expected opt-in flags true, got mcp=%+v plugins=%+v", cfg2.MCP, cfg2.Plugins)
	}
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

func TestValidateCORSWildcardWithCredentialsAndTrustedProxies(t *testing.T) {
	base := func() *Config {
		return &Config{
			Server:   Server{Env: EnvDevelopment},
			Database: Database{URL: "postgresql://aelion:aelion_dev@localhost:5432/aelion_dev"},
			Redis:    Redis{URL: "redis://:aelion_redis_dev@localhost:6380"},
			CORS:     CORS{Origins: []string{"http://localhost:3000"}, Credentials: true},
		}
	}

	t.Run("rejects wildcard origin with credentials enabled", func(t *testing.T) {
		cfg := base()
		cfg.CORS.Origins = []string{" * "}
		cfg.CORS.Credentials = true
		err := cfg.validate()
		if err == nil || !strings.Contains(err.Error(), "CORS_ORIGINS cannot contain '*'") {
			t.Fatalf("expected wildcard CORS rejection, got %v", err)
		}
	})

	t.Run("allows wildcard origin when credentials disabled", func(t *testing.T) {
		cfg := base()
		cfg.CORS.Origins = []string{"*"}
		cfg.CORS.Credentials = false
		if err := cfg.validate(); err != nil {
			t.Fatalf("expected wildcard without credentials to pass, got %v", err)
		}
	})

	t.Run("parses and validates TRUSTED_PROXIES entries", func(t *testing.T) {
		nets, err := ParseTrustedProxies([]string{"127.0.0.1", "10.0.0.0/8", "::1", " "})
		if err != nil || len(nets) != 3 {
			t.Fatalf("ParseTrustedProxies valid entries: nets=%v err=%v", nets, err)
		}

		cfg := base()
		cfg.Server.TrustedProxies = []string{"not-an-ip"}
		if err := cfg.validate(); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Fatalf("expected invalid IP error, got %v", err)
		}

		cfg.Server.TrustedProxies = []string{"10.0.0.0/99"}
		if err := cfg.validate(); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Fatalf("expected invalid CIDR error, got %v", err)
		}
	})
}

func TestLocalDevDefaultsMatchCompose(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("AELION_ENV", "development")
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1, 10.0.0.0/8")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() dev defaults failed: %v", err)
	}
	if cfg.Database.URL != "postgresql://aelion:aelion_dev@localhost:5432/aelion_dev" {
		t.Fatalf("unexpected default Database.URL: %q", cfg.Database.URL)
	}
	if cfg.Redis.URL != "redis://:aelion_redis_dev@localhost:6380" {
		t.Fatalf("unexpected default Redis.URL: %q", cfg.Redis.URL)
	}
	if len(cfg.Server.TrustedProxies) != 2 || cfg.Server.TrustedProxies[0] != "127.0.0.1" || cfg.Server.TrustedProxies[1] != "10.0.0.0/8" {
		t.Fatalf("unexpected TrustedProxies: %v", cfg.Server.TrustedProxies)
	}

	if got := defaultDatabaseURL(EnvProduction); got != "" {
		t.Fatalf("expected empty production Database.URL default, got %q", got)
	}
	if got := defaultRedisURL(EnvProduction); got != "" {
		t.Fatalf("expected empty production Redis.URL default, got %q", got)
	}
}

func TestMetricsAndNotificationsConfigEnvVars(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("AELION_ENV", "test")
	t.Setenv("METRICS_PROMETHEUS_ENABLED", "true")
	t.Setenv("METRICS_TOKEN", "prom-scrape-secret")
	t.Setenv("NOTIFICATIONS_ALLOW_PRIVATE_ENDPOINTS", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Metrics.PrometheusEnabled {
		t.Fatal("expected METRICS_PROMETHEUS_ENABLED=true")
	}
	if cfg.Metrics.Token != "prom-scrape-secret" {
		t.Fatalf("METRICS_TOKEN = %q", cfg.Metrics.Token)
	}
	if !cfg.Notifications.AllowPrivateEndpoints {
		t.Fatal("expected NOTIFICATIONS_ALLOW_PRIVATE_ENDPOINTS=true")
	}
}

func TestServerListenAddrAndHostEnv(t *testing.T) {
	cases := []struct {
		name string
		host string
		port int
		want string
	}{
		{name: "ipv4 host", host: "127.0.0.1", port: 8080, want: "127.0.0.1:8080"},
		{name: "empty host default", host: "", port: 80, want: ":80"},
		{name: "whitespace host default", host: "   ", port: 8080, want: ":8080"},
		{name: "ipv6 loopback", host: "::1", port: 8080, want: "[::1]:8080"},
		{name: "bracketed ipv6 loopback", host: "[::1]", port: 8080, want: "[::1]:8080"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := Server{Host: tc.host, Port: tc.port}
			if got := s.ListenAddr(tc.port); got != tc.want {
				t.Fatalf("Server{Host:%q}.ListenAddr(%d) = %q, want %q", tc.host, tc.port, got, tc.want)
			}
		})
	}

	clearConfigEnv(t)
	t.Setenv("AELION_ENV", "test")
	cfgDefault, err := Load()
	if err != nil {
		t.Fatalf("Load default HOST: %v", err)
	}
	if cfgDefault.Server.Host != "" {
		t.Fatalf("default Server.Host = %q, want empty", cfgDefault.Server.Host)
	}
	if got := cfgDefault.Server.ListenAddr(80); got != ":80" {
		t.Fatalf("default ListenAddr(80) = %q, want :80", got)
	}

	t.Setenv("HOST", " 127.0.0.1 ")
	t.Setenv("PORT", "8080")
	cfgBound, err := Load()
	if err != nil {
		t.Fatalf("Load HOST=127.0.0.1: %v", err)
	}
	if cfgBound.Server.Host != "127.0.0.1" {
		t.Fatalf("Server.Host = %q, want 127.0.0.1", cfgBound.Server.Host)
	}
	if got := cfgBound.Server.ListenAddr(cfgBound.Server.Port); got != "127.0.0.1:8080" {
		t.Fatalf("ListenAddr = %q, want 127.0.0.1:8080", got)
	}

	t.Setenv("HOST", "::1")
	t.Setenv("PORT", "8080")
	cfgIPv6, err := Load()
	if err != nil {
		t.Fatalf("Load HOST=::1: %v", err)
	}
	if got := cfgIPv6.Server.ListenAddr(cfgIPv6.Server.Port); got != "[::1]:8080" {
		t.Fatalf("IPv6 ListenAddr = %q, want [::1]:8080", got)
	}
}

func TestAutoHTTPS(t *testing.T) {
	setEnv := func(t *testing.T, extra map[string]string) {
		t.Helper()
		t.Setenv("AELION_ENV", "production")
		t.Setenv("DATABASE_URL", "postgresql://aelion:test@localhost:5432/aelion")
		t.Setenv("REDIS_URL", "redis://localhost:6379")
		t.Setenv("JWT_SECRET", strings.Repeat("a", 40))
		t.Setenv("JWT_REFRESH_SECRET", strings.Repeat("b", 40))
		t.Setenv("AUTO_HTTPS", "true")
		for k, v := range extra {
			t.Setenv(k, v)
		}
	}
	t.Run("is enough to start in production", func(t *testing.T) {
		setEnv(t, map[string]string{"AUTO_HTTPS_HOSTS": "panel.example.com, 203.0.113.7"})
		cfg, err := Load()
		require.NoError(t, err)
		assert.Equal(t, []string{"panel.example.com", "203.0.113.7"}, cfg.Server.AutoHTTPS.Hosts)
	})
	t.Run("conflicts with an own certificate", func(t *testing.T) {
		setEnv(t, map[string]string{"TLS_CERT": "/c.pem", "TLS_KEY": "/k.pem"})
		_, err := Load()
		require.ErrorContains(t, err, "AUTO_HTTPS cannot be combined")
	})
	t.Run("needs two ports", func(t *testing.T) {
		setEnv(t, map[string]string{"PORT": "443"})
		_, err := Load()
		require.ErrorContains(t, err, "HTTPS_PORT that differs")
	})
}
