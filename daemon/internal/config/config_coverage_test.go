package config

import (
	"path/filepath"
	"testing"
)

func TestLoad_AllEnvironmentOverrides(t *testing.T) {
	orig := C
	t.Cleanup(func() { C = orig })

	root := t.TempDir()
	t.Setenv("AELION_DATA_DIR", root)
	t.Setenv("NODE_ID", "node-custom-1")
	t.Setenv("NODE_NAME", "eu-west-1")
	t.Setenv("NODE_LOCATION", "Frankfurt")
	t.Setenv("API_URL", "http://127.0.0.1:8081")
	t.Setenv("AELION_PANEL_URL", "https://panel.example.com")
	t.Setenv("API_TIMEOUT", "45000")
	t.Setenv("SERVERS_PATH", filepath.Join(root, "srv"))
	t.Setenv("TEMPLATES_PATH", filepath.Join(root, "tpl"))
	t.Setenv("LOGS_PATH", filepath.Join(root, "log"))
	t.Setenv("BACKUPS_PATH", filepath.Join(root, "bak"))
	t.Setenv("DEFAULT_JAVA_PATH", "/opt/jdk17/bin/java")
	t.Setenv("JAVA_PATH", "/opt/jdk21/bin/java")
	t.Setenv("JAVA_AUTO_DETECT", "false")
	t.Setenv("HEARTBEAT_INTERVAL", "15000")
	t.Setenv("HEARTBEAT_TIMEOUT", "45000")
	t.Setenv("NODE_MEMORY", "16384")
	t.Setenv("NODE_DISK", "204800")
	t.Setenv("CPU_WARNING_THRESHOLD", "75")
	t.Setenv("MEMORY_WARNING_THRESHOLD", "80")
	t.Setenv("DISK_WARNING_THRESHOLD", "85")
	t.Setenv("CONSOLE_BUFFER_SIZE", "500")
	t.Setenv("CONSOLE_FLUSH_INTERVAL", "250")
	t.Setenv("MAX_CONCURRENT_STARTS", "4")
	t.Setenv("STATS_INTERVAL_MS", "2000")
	t.Setenv("AUTO_BACKUP", "true")
	t.Setenv("BACKUP_INTERVAL", "3600000")
	t.Setenv("MAX_BACKUPS", "10")
	t.Setenv("BACKUP_COMPRESS", "false")
	t.Setenv("GROUP_IMAGE_CACHE_MAX_MB", "2048")
	t.Setenv("GROUP_IMAGE_CACHE_MAX_AGE_HOURS", "12")
	t.Setenv("AELION_ADMIN_BIND", "tcp:127.0.0.1:9199")
	t.Setenv("AELION_PUBLIC_IP", "  203.0.113.42  ")
	t.Setenv("AELION_SFTP_ENABLED", "true")
	t.Setenv("AELION_SFTP_PORT", "2225")

	cfg := Load()

	if cfg.Node.ID != "node-custom-1" || cfg.Node.Name != "eu-west-1" || cfg.Node.Location != "Frankfurt" {
		t.Fatalf("Node = %+v", cfg.Node)
	}
	if cfg.API.URL != "https://panel.example.com" || cfg.API.Timeout != 45000 {
		t.Fatalf("API = %+v", cfg.API)
	}
	if cfg.Paths.Servers != filepath.Join(root, "srv") || cfg.Paths.Templates != filepath.Join(root, "tpl") ||
		cfg.Paths.Logs != filepath.Join(root, "log") || cfg.Paths.Backups != filepath.Join(root, "bak") {
		t.Fatalf("Paths = %+v", cfg.Paths)
	}
	if cfg.Java.DefaultPath != "/opt/jdk21/bin/java" || cfg.Java.AutoDetect {
		t.Fatalf("Java = %+v", cfg.Java)
	}
	if cfg.Heartbeat.Interval != 15000 || cfg.Heartbeat.Timeout != 45000 {
		t.Fatalf("Heartbeat = %+v", cfg.Heartbeat)
	}
	if cfg.Resources.Memory != 16384 || cfg.Resources.Disk != 204800 ||
		cfg.Resources.CPUWarningThreshold != 75 || cfg.Resources.MemoryWarningThreshold != 80 || cfg.Resources.DiskWarningThreshold != 85 {
		t.Fatalf("Resources = %+v", cfg.Resources)
	}
	if cfg.Console.BufferSize != 500 || cfg.Console.FlushInterval != 250 {
		t.Fatalf("Console = %+v", cfg.Console)
	}
	if cfg.Servers.MaxConcurrentStarts != 4 || cfg.Servers.StatsIntervalMs != 2000 {
		t.Fatalf("Servers = %+v", cfg.Servers)
	}
	if !cfg.Backups.AutoBackup || cfg.Backups.Interval != 3600000 || cfg.Backups.MaxBackups != 10 || cfg.Backups.Compress {
		t.Fatalf("Backups = %+v", cfg.Backups)
	}
	if cfg.ImageCache.MaxSizeMB != 2048 || cfg.ImageCache.MaxAgeHours != 12 {
		t.Fatalf("ImageCache = %+v", cfg.ImageCache)
	}
	if cfg.AdminBind != "tcp:127.0.0.1:9199" || cfg.PublicIP != "203.0.113.42" {
		t.Fatalf("AdminBind=%q PublicIP=%q", cfg.AdminBind, cfg.PublicIP)
	}
	if !cfg.SFTP.Enabled || cfg.SFTP.Port != 2225 {
		t.Fatalf("SFTP = %+v", cfg.SFTP)
	}
}

func TestLoad_GeneratesUUIDWhenNodeIDEmpty(t *testing.T) {
	orig := C
	t.Cleanup(func() { C = orig })

	t.Setenv("AELION_DATA_DIR", t.TempDir())
	t.Setenv("NODE_ID", "")
	cfg := Load()
	if len(cfg.Node.ID) < 32 {
		t.Fatalf("expected generated UUID, got %q", cfg.Node.ID)
	}
}
