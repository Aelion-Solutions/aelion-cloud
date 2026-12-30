// Package config loads the backend configuration from the environment.
//
// Env contract vs the retired TypeScript backend:
//   - DATABASE_URL is the only way to configure Postgres (DB_HOST/DB_PORT/... removed).
//   - REDIS_URL is required (REDIS_ENABLED removed; Redis is part of the stack).
//   - RABBITMQ_URL / RABBITMQ_ENABLED removed (jobs run on River, in Postgres).
//   - AELION_ENV is preferred over NODE_ENV (NODE_ENV still honored as fallback).
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
)

type Environment string

const (
	EnvDevelopment Environment = "development"
	EnvProduction  Environment = "production"
	EnvTest        Environment = "test"
)

type Config struct {
	Server        Server
	Database      Database
	Redis         Redis
	JWT           JWT
	CORS          CORS
	Daemon        Daemon
	Logging       Logging
	Uploads       Uploads
	RateLimit     RateLimit
	Minecraft     Minecraft
	Security      Security
	Email         Email
	Plugins       Plugins
	MCP           MCP
	Metrics       Metrics
	Notifications Notifications
	URLs          URLs
}

type Server struct {
	Host           string
	Port           int
	HTTPSPort      int
	Env            Environment
	TrustProxy     bool
	TrustedProxies []string
	TLS            *TLS
	AutoHTTPS      *AutoHTTPS
	ServeUI        bool
	UIDir          string
}

// AutoHTTPS makes the panel serve HTTPS with certificates it obtains itself.
type AutoHTTPS struct {
	Hosts []string // domains or public IPs that get a Let's Encrypt certificate
	Email string
	CA    string // ACME directory URL; empty means Let's Encrypt
}

// ListenAddr formats the TCP bind address for the given port, honoring Host
// when configured (IPv4, hostname, or IPv6) and defaulting to ":<port>".
func (s Server) ListenAddr(port int) string {
	host := strings.TrimSpace(s.Host)
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if host == "" {
		return fmt.Sprintf(":%d", port)
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

type Database struct {
	URL     string
	Logging bool
}

type Redis struct {
	URL string
}

type JWT struct {
	Secret           string
	RefreshSecret    string
	ExpiresIn        string // duration like "15m"
	RefreshExpiresIn string // duration like "7d"
}

type CORS struct {
	Origins     []string
	Credentials bool
}

type TLS struct {
	CertPath string
	KeyPath  string
	CAPath   string
}

type Daemon struct {
	TimeoutMs      int
	AllowCleartext bool
	// Deprecated fields kept so existing env files still parse. The panel no
	// longer binds a separate DAEMON_RPC_PORT listener.
	RPCPort     int
	RPCBindHost string
	TLS         *TLS
}

type Logging struct {
	Level         string // debug, info, warn, error
	File          bool
	FilePath      string
	MaxFileSizeMB int
	MaxFiles      int
}

type Uploads struct {
	Path               string
	MaxFileSize        int64
	AvatarTypes        []string
	AvatarMaxDimension int
}

type RateLimit struct {
	Enabled     bool
	WindowMs    int
	MaxRequests int
}

type Minecraft struct {
	DefaultJavaPath   string
	DefaultMemoryMB   int
	MaxMemoryMB       int
	StartupTimeoutMs  int
	ShutdownTimeoutMs int
}

type Security struct {
	BcryptRounds              int
	MinPasswordLength         int
	RequirePasswordComplexity bool
	SessionTimeoutMs          int
}

type Email struct {
	SMTPHost   string
	SMTPPort   int
	SMTPSecure bool
	SMTPUser   string
	SMTPPass   string
	SMTPFrom   string
}

type Plugins struct {
	AeroGithubToken       string
	AllowPrivateEndpoints bool
}

type MCP struct {
	Enabled        bool
	AllowMutations bool
}

type Metrics struct {
	PrometheusEnabled bool
	Token             string
}

type Notifications struct {
	AllowPrivateEndpoints bool
}

// URLs holds public-facing URL hints used for Aero config injection.
type URLs struct {
	PublicBackendURL string // API_URL / BACKEND_URL / AELION_PUBLIC_URL
	FrontendURL      string
}

// Load reads .env files (repo root first, package-local overrides) and builds
// the configuration. It validates production invariants and fails fast.
func Load() (*Config, error) {
	loadDotenv()

	env := parseEnvironment(firstNonEmpty(os.Getenv("AELION_ENV"), os.Getenv("NODE_ENV")))
	publicURL := firstNonEmpty(os.Getenv("API_URL"), os.Getenv("BACKEND_URL"), os.Getenv("AELION_PUBLIC_URL"))
	panelTLS := loadPanelTLS()

	cfg := &Config{
		Server: Server{
			Host:           strings.TrimSpace(envStr("HOST", "")),
			Port:           envInt("PORT", defaultPort(env)),
			HTTPSPort:      envInt("HTTPS_PORT", defaultHTTPSPort(env)),
			Env:            env,
			TrustProxy:     envBool("TRUST_PROXY", false),
			TrustedProxies: envCSV("TRUSTED_PROXIES"),
			TLS:            panelTLS,
			AutoHTTPS:      loadAutoHTTPS(),
			ServeUI:        envBool("SERVE_UI", true),
			UIDir:          envStr("UI_DIR", ""),
		},
		Database: Database{
			URL:     envStr("DATABASE_URL", defaultDatabaseURL(env)),
			Logging: envBool("DATABASE_LOGGING", false),
		},
		Redis: Redis{
			URL: envStr("REDIS_URL", defaultRedisURL(env)),
		},
		JWT: JWT{
			Secret:           envStr("JWT_SECRET", ""),
			RefreshSecret:    envStr("JWT_REFRESH_SECRET", ""),
			ExpiresIn:        envStr("JWT_EXPIRES_IN", "15m"),
			RefreshExpiresIn: envStr("JWT_REFRESH_EXPIRES_IN", "7d"),
		},
		CORS: CORS{
			Origins:     corsOrigins(env),
			Credentials: envBool("CORS_CREDENTIALS", true),
		},
		Daemon: Daemon{
			RPCPort:        envInt("DAEMON_RPC_PORT", 0),
			TimeoutMs:      envInt("DAEMON_TIMEOUT", 30000),
			RPCBindHost:    envStr("DAEMON_RPC_BIND", defaultDaemonBind(env)),
			AllowCleartext: envBool("DAEMON_RPC_ALLOW_CLEARTEXT", false),
			TLS:            daemonTLS(),
		},
		Logging: Logging{
			Level:         envStr("LOG_LEVEL", defaultLogLevel(env)),
			File:          envBool("LOG_FILE", true),
			FilePath:      envStr("LOG_FILE_PATH", appdir.LogFile()),
			MaxFileSizeMB: envInt("LOG_MAX_FILE_SIZE", 10),
			MaxFiles:      envInt("LOG_MAX_FILES", 5),
		},
		Uploads: Uploads{
			Path:               envStr("UPLOADS_PATH", filepath.Join(appdir.DataDir(), "uploads")),
			MaxFileSize:        int64(envInt("UPLOADS_MAX_FILE_SIZE", 5*1024*1024)),
			AvatarTypes:        []string{"image/jpeg", "image/png", "image/gif", "image/webp"},
			AvatarMaxDimension: envInt("AVATAR_MAX_DIMENSION", 512),
		},
		RateLimit: RateLimit{
			Enabled:     envBool("RATE_LIMIT_ENABLED", env == EnvProduction),
			WindowMs:    envInt("RATE_LIMIT_WINDOW_MS", 60000),
			MaxRequests: envInt("RATE_LIMIT_MAX_REQUESTS", 100),
		},
		Minecraft: Minecraft{
			DefaultJavaPath:   envStr("DEFAULT_JAVA_PATH", "java"),
			DefaultMemoryMB:   envInt("DEFAULT_SERVER_MEMORY", 2048),
			MaxMemoryMB:       envInt("MAX_SERVER_MEMORY", 8192),
			StartupTimeoutMs:  envInt("SERVER_STARTUP_TIMEOUT", 120000),
			ShutdownTimeoutMs: envInt("SERVER_SHUTDOWN_TIMEOUT", 30000),
		},
		Security: Security{
			BcryptRounds:              envInt("BCRYPT_ROUNDS", 12),
			MinPasswordLength:         envInt("MIN_PASSWORD_LENGTH", 8),
			RequirePasswordComplexity: envBool("REQUIRE_PASSWORD_COMPLEXITY", true),
			SessionTimeoutMs:          envInt("SESSION_TIMEOUT", 86400000),
		},
		Email: Email{
			SMTPHost:   envStr("SMTP_HOST", ""),
			SMTPPort:   envInt("SMTP_PORT", 587),
			SMTPSecure: envBool("SMTP_SECURE", false),
			SMTPUser:   envStr("SMTP_USER", ""),
			SMTPPass:   envStr("SMTP_PASS", ""),
			SMTPFrom:   envStr("SMTP_FROM", "noreply@example.com"),
		},
		Plugins: Plugins{
			AeroGithubToken:       envStr("AERO_GITHUB_TOKEN", ""),
			AllowPrivateEndpoints: envBool("PLUGINS_ALLOW_PRIVATE_ENDPOINTS", false),
		},
		MCP: MCP{
			Enabled:        envBool("MCP_ENABLED", false),
			AllowMutations: envBool("MCP_ALLOW_MUTATIONS", false),
		},
		Metrics: Metrics{
			PrometheusEnabled: envBool("METRICS_PROMETHEUS_ENABLED", false),
			Token:             envStr("METRICS_TOKEN", ""),
		},
		Notifications: Notifications{
			AllowPrivateEndpoints: envBool("NOTIFICATIONS_ALLOW_PRIVATE_ENDPOINTS", false),
		},
		URLs: URLs{
			PublicBackendURL: publicURL,
			FrontendURL:      defaultFrontendURL(env, publicURL),
		},
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// minProductionJWTSecretLen rejects trivially guessable short secrets.
const minProductionJWTSecretLen = 32

// knownInsecureJWTSecrets are documented / image / compose placeholder values
// that must never be accepted when AELION_ENV=production.
var knownInsecureJWTSecrets = map[string]struct{}{
	"change-me-in-production":                          {},
	"change-me-in-production-refresh":                  {},
	"change-this-secret-in-production":                 {},
	"change-this-refresh-secret-in-production":         {},
	"change-this-jwt-secret-minimum-32-characters":     {},
	"change-this-refresh-secret-minimum-32-characters": {},
	"dev-jwt-secret-change-in-production":              {},
	"dev-secret-change-in-production":                  {},
	"dev-refresh-secret-change-in-production":          {},
	"replace-with-a-unique-random-jwt-secret-value":    {},
	"replace-with-a-unique-random-refresh-secret":      {},
}

func jwtSecretIssue(name, value string) string {
	if value == "" {
		return name + " must be set in production"
	}
	if _, bad := knownInsecureJWTSecrets[value]; bad {
		return name + " must not use a documented default/placeholder value in production"
	}
	if len(value) < minProductionJWTSecretLen {
		return fmt.Sprintf("%s must be at least %d characters in production", name, minProductionJWTSecretLen)
	}
	return ""
}

func (c *Config) validate() error {
	var errs []string

	if c.Server.Env == EnvProduction {
		if msg := jwtSecretIssue("JWT_SECRET", c.JWT.Secret); msg != "" {
			errs = append(errs, msg)
		}
		if msg := jwtSecretIssue("JWT_REFRESH_SECRET", c.JWT.RefreshSecret); msg != "" {
			errs = append(errs, msg)
		}
		if c.JWT.Secret != "" && c.JWT.Secret == c.JWT.RefreshSecret {
			errs = append(errs, "JWT_SECRET and JWT_REFRESH_SECRET must be distinct in production")
		}
		if c.Server.TLS == nil && c.Server.AutoHTTPS == nil && !c.Daemon.AllowCleartext && !c.Server.TrustProxy {
			errs = append(errs, "panel cleartext (h2c) in production requires AUTO_HTTPS=true, TLS_CERT/TLS_KEY, TRUST_PROXY=true behind a TLS reverse proxy, or DAEMON_RPC_ALLOW_CLEARTEXT=true only on isolated internal networks")
		}
	}
	if c.Server.AutoHTTPS != nil {
		if c.Server.TLS != nil {
			errs = append(errs, "AUTO_HTTPS cannot be combined with TLS_CERT/TLS_KEY")
		}
		if c.Server.HTTPSPort <= 0 || c.Server.HTTPSPort == c.Server.Port {
			errs = append(errs, "AUTO_HTTPS needs an HTTPS_PORT that differs from PORT")
		}
	}
	if c.CORS.Credentials {
		for _, origin := range c.CORS.Origins {
			if strings.TrimSpace(origin) == "*" {
				errs = append(errs, "CORS_ORIGINS cannot contain '*' when CORS_CREDENTIALS=true")
				break
			}
		}
	}
	if _, err := ParseTrustedProxies(c.Server.TrustedProxies); err != nil {
		errs = append(errs, err.Error())
	}
	if c.Redis.URL == "" {
		errs = append(errs, "REDIS_URL is required (Redis is part of the required stack)")
	}
	if c.Database.URL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}

	if len(errs) > 0 {
		return fmt.Errorf("configuration errors:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return nil
}

// ParseTrustedProxies converts IP literals and CIDR strings into net.IPNet masks.
func ParseTrustedProxies(entries []string) ([]*net.IPNet, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	nets := make([]*net.IPNet, 0, len(entries))
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			_, network, err := net.ParseCIDR(entry)
			if err != nil {
				return nil, fmt.Errorf("TRUSTED_PROXIES contains invalid CIDR %q", entry)
			}
			nets = append(nets, network)
			continue
		}
		ip := net.ParseIP(entry)
		if ip == nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES contains invalid IP %q", entry)
		}
		bits := 128
		if ip4 := ip.To4(); ip4 != nil {
			ip = ip4
			bits = 32
		}
		nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return nets, nil
}

// DevSecrets fills ephemeral JWT secrets for non-production runs so a dev
// setup works without any .env. Call after Load; no-op when secrets are set.
func (c *Config) ApplyDevSecrets(random func() string) {
	if c.Server.Env == EnvProduction {
		return
	}
	if c.JWT.Secret == "" {
		c.JWT.Secret = "dev-secret-" + random()
	}
	if c.JWT.RefreshSecret == "" {
		c.JWT.RefreshSecret = "dev-refresh-secret-" + random()
	}
}

func loadDotenv() {
	preserve := map[string]string{
		"DATABASE_URL":    firstNonEmpty(os.Getenv("PARITY_DATABASE_URL"), os.Getenv("DATABASE_URL")),
		"REDIS_URL":       firstNonEmpty(os.Getenv("PARITY_REDIS_URL"), os.Getenv("REDIS_URL")),
		"PORT":            firstNonEmpty(os.Getenv("PARITY_PORT"), os.Getenv("PORT")),
		"DAEMON_RPC_PORT": firstNonEmpty(os.Getenv("PARITY_DAEMON_RPC_PORT"), os.Getenv("DAEMON_RPC_PORT")),
	}

	_ = godotenv.Load(appdir.EnvFile())
	if exe, err := os.Executable(); err == nil {
		_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}
	if repoRoot, ok := appdir.DetectRepoRoot(); ok {
		_ = godotenv.Load(filepath.Join(repoRoot, ".env"))
		_ = godotenv.Load(filepath.Join(repoRoot, "backend", ".env"))
	}

	if appdir.LaunchedFromGoTool() {
		cwd, err := os.Getwd()
		if err == nil {
			// Root .env first, package-local overrides (mirrors the TS loader).
			_ = godotenv.Load(filepath.Join(cwd, "..", ".env"))
			_ = godotenv.Overload(filepath.Join(cwd, ".env"))
		}
	}

	for k, v := range preserve {
		if v != "" {
			_ = os.Setenv(k, v)
		}
	}
}

func parseEnvironment(v string) Environment {
	switch v {
	case "production":
		return EnvProduction
	case "test":
		return EnvTest
	default:
		return EnvDevelopment
	}
}

func defaultPort(env Environment) int {
	if env == EnvProduction {
		return 80
	}
	return 8080
}

func defaultHTTPSPort(env Environment) int {
	if env == EnvProduction {
		return 443
	}
	return 0
}

func defaultFrontendURL(env Environment, public string) string {
	if v := firstNonEmpty(os.Getenv("PANEL_UI_URL"), os.Getenv("FRONTEND_URL")); v != "" {
		return v
	}
	if env == EnvProduction {
		return public
	}
	return "http://localhost:3000"
}

func defaultDaemonBind(env Environment) string {
	if env == EnvProduction {
		return "127.0.0.1"
	}
	return "0.0.0.0"
}

func defaultLogLevel(env Environment) string {
	if env == EnvProduction {
		return "info"
	}
	return "debug"
}

func loadPanelTLS() *TLS {
	cert := firstNonEmpty(os.Getenv("TLS_CERT"), os.Getenv("HTTPS_CERT"), os.Getenv("DAEMON_RPC_TLS_CERT"))
	key := firstNonEmpty(os.Getenv("TLS_KEY"), os.Getenv("HTTPS_KEY"), os.Getenv("DAEMON_RPC_TLS_KEY"))
	if cert == "" || key == "" {
		return nil
	}
	ca := firstNonEmpty(os.Getenv("TLS_CA"), os.Getenv("DAEMON_RPC_TLS_CA"))
	return &TLS{CertPath: cert, KeyPath: key, CAPath: ca}
}

func loadAutoHTTPS() *AutoHTTPS {
	if !envBool("AUTO_HTTPS", false) {
		return nil
	}
	return &AutoHTTPS{
		Hosts: envCSV("AUTO_HTTPS_HOSTS"),
		Email: envStr("ACME_EMAIL", ""),
		CA:    envStr("ACME_CA", ""),
	}
}

func daemonTLS() *TLS {
	cert := os.Getenv("DAEMON_RPC_TLS_CERT")
	key := os.Getenv("DAEMON_RPC_TLS_KEY")
	if cert == "" || key == "" {
		return nil
	}
	return &TLS{CertPath: cert, KeyPath: key, CAPath: os.Getenv("DAEMON_RPC_TLS_CA")}
}

func corsOrigins(env Environment) []string {
	if v := os.Getenv("CORS_ORIGINS"); v != "" {
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	if v := firstNonEmpty(os.Getenv("PANEL_UI_URL"), os.Getenv("FRONTEND_URL")); v != "" {
		return []string{v}
	}
	if env == EnvProduction {
		return nil
	}
	return []string{"http://localhost:3000"}
}

const (
	localComposeDBUser  = "aelion"
	localComposeDBName  = "aelion_dev"
	localComposeDBHost  = "localhost:5432"
	localComposeRedis   = "aelion_redis_dev"
	localComposeRedisAt = "localhost:6380"
)

func defaultDatabaseURL(env Environment) string {
	if env == EnvProduction {
		return ""
	}
	return (&url.URL{
		Scheme: "postgresql",
		User:   url.UserPassword(localComposeDBUser, localComposeDBName),
		Host:   localComposeDBHost,
		Path:   "/" + localComposeDBName,
	}).String()
}

func defaultRedisURL(env Environment) string {
	if env == EnvProduction {
		return ""
	}
	return (&url.URL{
		Scheme: "redis",
		User:   url.UserPassword("", localComposeRedis),
		Host:   localComposeRedisAt,
	}).String()
}

func envCSV(key string) []string {
	v := os.Getenv(key)
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	return v == "true" || v == "1"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
