package ctl

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

type CleanupOptions struct {
	Servers     bool
	Logs        bool
	Credentials bool
	Templates   bool
	Backups     bool
	Runtime     bool
	All         bool
}

type CleanupResult struct {
	Deleted []string
	Skipped []string
	Errors  []struct {
		Path  string
		Error string
	}
}

func resolveCleanupPaths(opts CleanupOptions) []string {
	var targets []string
	dataDir := paths.DataDir()
	if opts.All || opts.Servers {
		targets = append(targets, paths.ServersDir())
	}
	if opts.All || opts.Logs {
		targets = append(targets, paths.LogsDir())
	}
	if opts.All || opts.Credentials {
		targets = append(targets, auth.CredentialsPath(dataDir))
	}
	if opts.All || opts.Templates {
		targets = append(targets, paths.TemplatesDir())
	}
	if opts.All || opts.Backups {
		targets = append(targets, paths.BackupsDir())
	}
	if opts.All || opts.Runtime {
		targets = append(targets, filepath.Join(dataDir, "daemon.pid"))
		targets = append(targets, filepath.Join(dataDir, "remote-config.ae"))
		targets = append(targets, paths.AdminSocketPath())
	}
	seen := make(map[string]struct{})
	var unique []string
	for _, t := range targets {
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		unique = append(unique, t)
	}
	return unique
}

func PerformCleanup(opts CleanupOptions) CleanupResult {
	result := CleanupResult{}
	for _, target := range resolveCleanupPaths(opts) {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			result.Skipped = append(result.Skipped, target)
			continue
		}
		if err := removePath(target); err != nil {
			result.Errors = append(result.Errors, struct {
				Path  string
				Error string
			}{target, err.Error()})
		} else {
			result.Deleted = append(result.Deleted, target)
		}
	}
	return result
}

func removePath(target string) error {
	st, err := os.Stat(target)
	if err != nil {
		return err
	}
	if st.IsDir() {
		err = os.RemoveAll(target)
		if err != nil && isFileLocked(err) {
			time.Sleep(500 * time.Millisecond)
			err = os.RemoveAll(target)
		}
		return err
	}
	err = os.Remove(target)
	if err != nil && isFileLocked(err) {
		time.Sleep(500 * time.Millisecond)
		err = os.Remove(target)
	}
	return err
}

func isFileLocked(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "being used by another process") ||
		strings.Contains(msg, "device or resource busy")
}

func DescribeCleanup(opts CleanupOptions) []string {
	if opts.All {
		return []string{"All data (servers, logs, credentials, templates, backups, runtime files)"}
	}
	var items []string
	if opts.Servers {
		items = append(items, "All server data directories")
	}
	if opts.Logs {
		items = append(items, "Log files")
	}
	if opts.Credentials {
		items = append(items, "Daemon credentials (unregister)")
	}
	if opts.Templates {
		items = append(items, "Template cache")
	}
	if opts.Backups {
		items = append(items, "Backups and snapshots")
	}
	if opts.Runtime {
		items = append(items, "Runtime files (PID, cached config, admin socket)")
	}
	if len(items) == 0 {
		items = append(items, "(nothing selected)")
	}
	return items
}

func ConfirmDanger(message string) bool {
	return confirm(message)
}

// Confirm prompts for yes/no (non-destructive questions).
func Confirm(message string) bool {
	return confirm(message)
}

func confirm(message string) bool {
	if os.Getenv("AELION_FORCE") == "1" || os.Getenv("AELION_FORCE") == "true" {
		return true
	}
	stat, _ := os.Stdin.Stat()
	if stat != nil && (stat.Mode()&os.ModeCharDevice) == 0 {
		return false
	}
	fmt.Printf("%s [y/N] ", message)
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes"
}
