package log

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

var Logger *slog.Logger

var logFile *os.File

func Init() {
	level := parseLevel()
	logsDir := filepath.Clean(paths.LogsDir())
	_ = os.MkdirAll(logsDir, fsperm.Dir)
	fsperm.ChmodDir(logsDir)

	opts := &slog.HandlerOptions{Level: level}
	logPath, pathErr := paths.JoinUnder(logsDir, "daemon.log")
	var err error
	if pathErr != nil {
		logFile = nil
	} else {
		logFile, err = os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, fsperm.File)
		if err == nil {
			fsperm.ChmodFile(logPath)
		}
	}
	if err != nil {
		logFile = nil
	}

	var fileHandler slog.Handler
	if logFile != nil {
		fileHandler = slog.NewTextHandler(logFile, opts)
	} else {
		fileHandler = slog.NewTextHandler(os.Stderr, opts)
	}

	// Always mirror to the process stream unless explicitly disabled. Cursor /
	// yarn pipes are not TTYs, so a TTY-only console left terminals looking
	// "silent" while logs only hit data/logs/daemon.log.
	if os.Getenv("AELION_LOG_CONSOLE") == "0" {
		Logger = slog.New(fileHandler)
	} else {
		out := os.Stdout
		if !stdoutIsTTY() {
			out = os.Stderr
		}
		Logger = slog.New(&fanoutHandler{
			file:    fileHandler,
			console: newConsoleHandler(out, level),
		})
	}
	slog.SetDefault(Logger)
}

// InitCLI configures logging for daemonctl - stderr only, no daemon log files held open.
func InitCLI() {
	level := parseLevel()
	Logger = slog.New(newConsoleHandler(os.Stderr, level))
	slog.SetDefault(Logger)
}

// Close releases log file handles (call before deleting log directories).
func Close() {
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}

// InitTest uses stdout only so temp dirs can be cleaned up on Windows.
func InitTest() {
	Logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel()}))
	slog.SetDefault(Logger)
}

func parseLevel() slog.Level {
	switch os.Getenv("LOG_LEVEL") {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func Error(msg string, args ...any) {
	Logger.Error(msg, args...)
}

func Warn(msg string, args ...any) {
	Logger.Warn(msg, args...)
}

func Info(msg string, args ...any) {
	Logger.Info(msg, args...)
}

func Debug(msg string, args ...any) {
	Logger.Debug(msg, args...)
}
