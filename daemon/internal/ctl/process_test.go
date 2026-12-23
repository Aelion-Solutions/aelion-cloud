package ctl

import (
	"path/filepath"
	"testing"
)

func TestLogFilePathsUnderLogsDir(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)

	logPath, err := logFilePath()
	if err != nil {
		t.Fatal(err)
	}
	errPath, err := errorLogPath()
	if err != nil {
		t.Fatal(err)
	}

	logsDir := filepath.Clean(filepath.Join(dataRoot, "logs"))
	wantLog := filepath.Join(logsDir, "daemon.log")
	wantErr := filepath.Join(logsDir, "daemon-error.log")
	if logPath != wantLog {
		t.Fatalf("logFilePath() = %q, want %q", logPath, wantLog)
	}
	if errPath != wantErr {
		t.Fatalf("errorLogPath() = %q, want %q", errPath, wantErr)
	}
}
