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
	SFTP      SFTPConfig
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
			CPUCores:               4,
			Memory:                 8192,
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
		SFTP: SFTPConfig{
			Enabled: false,
			Port:    2222,
		},
	}

	if v := os.Getenv("NODE_ID"); v != "" {
		cfg.Node.ID = v
	}
	if v := os.Getenv("NODE_NAME"); v != "" {
		cfg.Node.Name = v
	}
	if v := os.Getenv("NODE_LOCATION"); v != "" {
		cfg.Node.Location = v
	}
	if v := os.Getenv("API_URL"); v != "" {
		cfg.API.URL = v
	}
	if v := os.Getenv("AELION_PANEL_URL"); v != "" {
		cfg.API.URL = v
	}
	if v := os.Getenv("API_TIMEOUT"); v != "" {
		cfg.API.Timeout = envInt(v, cfg.API.Timeout)
	}
	if v := os.Getenv("SERVERS_PATH"); v != "" {
		cfg.Paths.Servers = v
	}
	if v := os.Getenv("TEMPLATES_PATH"); v != "" {
		cfg.Paths.Templates = v
	}
	if v := os.Getenv("LOGS_PATH"); v != "" {
		cfg.Paths.Logs = v
	}
	if v := os.Getenv("BACKUPS_PATH"); v != "" {
		cfg.Paths.Backups = v
	}
	if v := os.Getenv("DEFAULT_JAVA_PATH"); v != "" {
		cfg.Java.DefaultPath = v
	}
	if v := os.Getenv("JAVA_PATH"); v != "" {
		cfg.Java.DefaultPath = v
	}
	if v := os.Getenv("JAVA_AUTO_DETECT"); v != "" {
		cfg.Java.AutoDetect = envBool(v, cfg.Java.AutoDetect)
	}
	if v := os.Getenv("HEARTBEAT_INTERVAL"); v != "" {
		cfg.Heartbeat.Interval = envInt(v, cfg.Heartbeat.Interval)
	}
	if v := os.Getenv("HEARTBEAT_TIMEOUT"); v != "" {
		cfg.Heartbeat.Timeout = envInt(v, cfg.Heartbeat.Timeout)
	}
	if v := os.Getenv("NODE_MEMORY"); v != "" {
		cfg.Resources.Memory = envInt(v, cfg.Resources.Memory)
	}
	if v := os.Getenv("NODE_DISK"); v != "" {
		cfg.Resources.Disk = envInt(v, cfg.Resources.Disk)
	}
	if v := os.Getenv("CPU_WARNING_THRESHOLD"); v != "" {
		cfg.Resources.CPUWarningThreshold = envInt(v, cfg.Resources.CPUWarningThreshold)
	}
	if v := os.Getenv("MEMORY_WARNING_THRESHOLD"); v != "" {
		cfg.Resources.MemoryWarningThreshold = envInt(v, cfg.Resources.MemoryWarningThreshold)
	}
	if v := os.Getenv("DISK_WARNING_THRESHOLD"); v != "" {
		cfg.Resources.DiskWarningThreshold = envInt(v, cfg.Resources.DiskWarningThreshold)
	}
	if v := os.Getenv("CONSOLE_BUFFER_SIZE"); v != "" {
		cfg.Console.BufferSize = envInt(v, cfg.Console.BufferSize)
	}
	if v := os.Getenv("CONSOLE_FLUSH_INTERVAL"); v != "" {
		cfg.Console.FlushInterval = envInt(v, cfg.Console.FlushInterval)
	}
	if v := os.Getenv("MAX_CONCURRENT_STARTS"); v != "" {
		cfg.Servers.MaxConcurrentStarts = envInt(v, cfg.Servers.MaxConcurrentStarts)
	}
	if v := os.Getenv("STATS_INTERVAL_MS"); v != "" {
		cfg.Servers.StatsIntervalMs = envInt(v, cfg.Servers.StatsIntervalMs)
	}
	if v := os.Getenv("AUTO_BACKUP"); v != "" {
		cfg.Backups.AutoBackup = envBool(v, cfg.Backups.AutoBackup)
	}
	if v := os.Getenv("BACKUP_INTERVAL"); v != "" {
		cfg.Backups.Interval = envInt(v, cfg.Backups.Interval)
	}
	if v := os.Getenv("MAX_BACKUPS"); v != "" {
		cfg.Backups.MaxBackups = envInt(v, cfg.Backups.MaxBackups)
	}
	if v := os.Getenv("BACKUP_COMPRESS"); v != "" {
		cfg.Backups.Compress = envBool(v, cfg.Backups.Compress)
	}
	if v := os.Getenv("AELION_ADMIN_BIND"); v != "" {
		cfg.AdminBind = v
	}
	if v := os.Getenv("AELION_PUBLIC_IP"); v != "" {
		cfg.PublicIP = strings.TrimSpace(v)
	}
	if v := os.Getenv("AELION_SFTP_ENABLED"); v != "" {
		cfg.SFTP.Enabled = envBool(v, cfg.SFTP.Enabled)
	}
	if v := os.Getenv("AELION_SFTP_PORT"); v != "" {
		cfg.SFTP.Port = envInt(v, cfg.SFTP.Port)
	}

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
