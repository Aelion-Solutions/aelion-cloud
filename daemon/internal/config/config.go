package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

type NodeConfig struct {
	ID       string
	Name     string
	Location string
}

type APIConfig struct {
	URL     string
	Timeout int
}

type PathsConfig struct {
	Servers   string
	Templates string
	Logs      string
	Backups   string
	Cache     string
}

type JavaConfig struct {
	DefaultPath string
	AutoDetect  bool
}

type HeartbeatConfig struct {
	Interval int
	Timeout  int
}

type ResourcesConfig struct {
	CPUCores               int
	Memory                 int
	Disk                   int
	CPUWarningThreshold    int
	MemoryWarningThreshold int
	DiskWarningThreshold   int
}

type ConsoleConfig struct {
	BufferSize    int
	FlushInterval int
}

type ServersConfig struct {
	MaxConcurrentStarts int
	StatsIntervalMs     int
}

type BackupsConfig struct {
	AutoBackup bool
	Interval   int
	MaxBackups int
	Compress   bool
}

// ImageCacheConfig bounds the golden image cache for group servers. Zero disables a limit.
type ImageCacheConfig struct {
	MaxSizeMB   int
	MaxAgeHours int
}

type AppConfig struct {
	Node      NodeConfig
	API       APIConfig
	Paths     PathsConfig
	Java      JavaConfig
	Heartbeat HeartbeatConfig
	Resources ResourcesConfig
	Console   ConsoleConfig
	Servers   ServersConfig
	Backups   BackupsConfig
	// ImageCache limits <cache>/grim (GROUP_IMAGE_CACHE_*).
	ImageCache ImageCacheConfig
	SFTP       SFTPConfig
	// PublicIP is the optional advertise address (AELION_PUBLIC_IP).
	PublicIP string
	// AdminBind overrides the localhost admin API bind (unix:… or tcp:127.0.0.1:port).
	AdminBind string
}

type SFTPConfig struct {
	Enabled bool
	Port    int
}

var C AppConfig

func overrideEnvString(key string, dst *string) {
	if v := os.Getenv(key); v != "" {
		*dst = v
	}
}

func overrideEnvInt(key string, dst *int) {
	if v := os.Getenv(key); v != "" {
		*dst = envInt(v, *dst)
	}
}

func overrideEnvBool(key string, dst *bool) {
	if v := os.Getenv(key); v != "" {
		*dst = envBool(v, *dst)
	}
}

func applyEnvOverrides(cfg *AppConfig) {
	overrideEnvString("NODE_ID", &cfg.Node.ID)
	overrideEnvString("NODE_NAME", &cfg.Node.Name)
	overrideEnvString("NODE_LOCATION", &cfg.Node.Location)
	overrideEnvString("API_URL", &cfg.API.URL)
	overrideEnvString("AELION_PANEL_URL", &cfg.API.URL)
	overrideEnvInt("API_TIMEOUT", &cfg.API.Timeout)
	overrideEnvString("SERVERS_PATH", &cfg.Paths.Servers)
	overrideEnvString("TEMPLATES_PATH", &cfg.Paths.Templates)
	overrideEnvString("LOGS_PATH", &cfg.Paths.Logs)
	overrideEnvString("BACKUPS_PATH", &cfg.Paths.Backups)
	overrideEnvString("DEFAULT_JAVA_PATH", &cfg.Java.DefaultPath)
	overrideEnvString("JAVA_PATH", &cfg.Java.DefaultPath)
	overrideEnvBool("JAVA_AUTO_DETECT", &cfg.Java.AutoDetect)
	overrideEnvInt("HEARTBEAT_INTERVAL", &cfg.Heartbeat.Interval)
	overrideEnvInt("HEARTBEAT_TIMEOUT", &cfg.Heartbeat.Timeout)
	overrideEnvInt("NODE_MEMORY", &cfg.Resources.Memory)
	overrideEnvInt("NODE_DISK", &cfg.Resources.Disk)
	overrideEnvInt("CPU_WARNING_THRESHOLD", &cfg.Resources.CPUWarningThreshold)
	overrideEnvInt("MEMORY_WARNING_THRESHOLD", &cfg.Resources.MemoryWarningThreshold)
	overrideEnvInt("DISK_WARNING_THRESHOLD", &cfg.Resources.DiskWarningThreshold)
	overrideEnvInt("CONSOLE_BUFFER_SIZE", &cfg.Console.BufferSize)
	overrideEnvInt("CONSOLE_FLUSH_INTERVAL", &cfg.Console.FlushInterval)
	overrideEnvInt("MAX_CONCURRENT_STARTS", &cfg.Servers.MaxConcurrentStarts)
	overrideEnvInt("STATS_INTERVAL_MS", &cfg.Servers.StatsIntervalMs)
	overrideEnvBool("AUTO_BACKUP", &cfg.Backups.AutoBackup)
	overrideEnvInt("BACKUP_INTERVAL", &cfg.Backups.Interval)
	overrideEnvInt("MAX_BACKUPS", &cfg.Backups.MaxBackups)
	overrideEnvBool("BACKUP_COMPRESS", &cfg.Backups.Compress)
	overrideEnvInt("GROUP_IMAGE_CACHE_MAX_MB", &cfg.ImageCache.MaxSizeMB)
	overrideEnvInt("GROUP_IMAGE_CACHE_MAX_AGE_HOURS", &cfg.ImageCache.MaxAgeHours)
	overrideEnvString("AELION_ADMIN_BIND", &cfg.AdminBind)
	if v := os.Getenv("AELION_PUBLIC_IP"); v != "" {
		cfg.PublicIP = strings.TrimSpace(v)
	}
	overrideEnvBool("AELION_SFTP_ENABLED", &cfg.SFTP.Enabled)
	overrideEnvInt("AELION_SFTP_PORT", &cfg.SFTP.Port)
}

func Load() AppConfig {
	if paths.LaunchedFromGoTool() {
		repoRoot := paths.RepoRoot()
		_ = godotenv.Load(filepath.Join(repoRoot, ".env"))
		_ = godotenv.Load(filepath.Join(repoRoot, "daemon", ".env"))
	}
	_ = godotenv.Load(paths.EnvFile())
	_ = godotenv.Load(filepath.Join(paths.ConfigDir(), ".env"))
	_ = godotenv.Load(filepath.Join(paths.DataRootDir(), ".env"))
	if exe, err := os.Executable(); err == nil {
		_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}

	dataRoot := paths.DataRootDir()
	cfg := AppConfig{
		Node: NodeConfig{
			Name:     "default-node",
			Location: "Local",
		},
		API: APIConfig{
			URL:     "http://localhost:8080",
			Timeout: 30000,
		},
		Paths: PathsConfig{
			Servers:   filepath.Join(dataRoot, "servers"),
			Templates: filepath.Join(dataRoot, "templates"),
			Logs:      paths.LogsDir(),
			Backups:   filepath.Join(dataRoot, "backups"),
			Cache:     paths.CacheDir(),
		},
		Java: JavaConfig{
			DefaultPath: "java",
			AutoDetect:  true,
		},
		Heartbeat: HeartbeatConfig{
			Interval: 30000,
			Timeout:  90000,
		},
		Resources: ResourcesConfig{
			CPUCores: 4,
			// Memory stays 0 unless set, then the detected size is reported.
			Disk:                   102400,
			CPUWarningThreshold:    80,
			MemoryWarningThreshold: 85,
			DiskWarningThreshold:   90,
		},
		Console: ConsoleConfig{
			BufferSize:    1000,
			FlushInterval: 100,
		},
		Servers: ServersConfig{
			MaxConcurrentStarts: 2,
			StatsIntervalMs:     1000,
		},
		Backups: BackupsConfig{
			AutoBackup: false,
			Interval:   86400000,
			MaxBackups: 5,
			Compress:   true,
		},
		ImageCache: ImageCacheConfig{
			MaxSizeMB:   10240,
			MaxAgeHours: 72,
		},
		SFTP: SFTPConfig{
			Enabled: false,
			Port:    2222,
		},
	}

	applyEnvOverrides(&cfg)
	if cfg.Node.ID == "" {
		cfg.Node.ID = uuid.NewString()
	}

	applyDetectedResourceDefaults(&cfg)

	C = cfg
	return cfg
}

// applyDetectedResourceDefaults sets CPU from host hardware detection (never from env).
func applyDetectedResourceDefaults(cfg *AppConfig) {
	if detected := runtime.NumCPU(); detected > 0 {
		cfg.Resources.CPUCores = detected
	}
}

func envInt(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(s string, fallback bool) bool {
	switch strings.ToLower(s) {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		return fallback
	}
}
