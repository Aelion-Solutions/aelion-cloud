package servers

import (
	"encoding/json"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestBuildStartConfigUsesPersistedFields(t *testing.T) {
	t.Parallel()

	java := "/usr/lib/jvm/java-21/bin/java"
	jvm, _ := json.Marshal([]string{"-Xms1G", "-Xmx2G"})
	args, _ := json.Marshal([]string{"nogui"})
	env, _ := json.Marshal(map[string]string{"FOO": "bar"})

	server := db.Server{
		ID:             "srv-1",
		Name:           "Lobby",
		Port:           25565,
		Memory:         2048,
		JavaPath:       &java,
		JvmArgs:        jvm,
		ServerArgs:     args,
		Environment:    env,
		RestartOnCrash: true,
		MaxRestarts:    3,
	}

	cfg := BuildStartConfig(server)
	if cfg.Id != "srv-1" || cfg.Name != "Lobby" || cfg.Port != 25565 || cfg.Memory != 2048 {
		t.Fatalf("identity fields mismatch: %+v", cfg)
	}
	if cfg.JavaPath != java {
		t.Fatalf("JavaPath = %q, want %q", cfg.JavaPath, java)
	}
	if len(cfg.JvmArgs) != 2 || cfg.JvmArgs[0] != "-Xms1G" {
		t.Fatalf("JvmArgs = %v", cfg.JvmArgs)
	}
	if len(cfg.ServerArgs) != 1 || cfg.ServerArgs[0] != "nogui" {
		t.Fatalf("ServerArgs = %v", cfg.ServerArgs)
	}
	if cfg.Environment["FOO"] != "bar" {
		t.Fatalf("Environment = %v", cfg.Environment)
	}
	if !cfg.RestartOnCrash || cfg.MaxRestarts != 3 {
		t.Fatalf("restart fields: RestartOnCrash=%v MaxRestarts=%d", cfg.RestartOnCrash, cfg.MaxRestarts)
	}
}

func TestBuildStartConfigDefaultsJavaPath(t *testing.T) {
	t.Parallel()
	cfg := BuildStartConfig(db.Server{ID: "s", Name: "n", Port: 1, Memory: 512})
	if cfg.JavaPath != "java" {
		t.Fatalf("JavaPath = %q, want java", cfg.JavaPath)
	}
}
