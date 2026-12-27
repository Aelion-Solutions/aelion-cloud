package provision

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"github.com/google/uuid"
)

const maxInterpolateFileBytes = 5 * 1024 * 1024

var templatePlaceholderRe = regexp.MustCompile(`\{\{([A-Z][A-Z0-9_]*)\}\}`)

var interpolatableExts = map[string]struct{}{
	".yml":        {},
	".yaml":       {},
	".properties": {},
	".json":       {},
	".toml":       {},
	".txt":        {},
	".conf":       {},
	".cfg":        {},
	".xml":        {},
	".md":         {},
	".sh":         {},
}

func softwareTypeLabel(software cloudv2.ServerSoftware) string {
	raw := strings.TrimPrefix(software.String(), "SERVER_SOFTWARE_")
	return strings.ToLower(raw)
}

func memoryMinFromJvmArgs(jvmArgs []string, fallback int) string {
	for _, arg := range jvmArgs {
		trimmed := strings.TrimSpace(arg)
		if !strings.HasPrefix(strings.ToLower(trimmed), "-xms") {
			continue
		}
		raw := trimmed[4:]
		if mb, ok := parseJavaMemoryMB(raw); ok {
			return strconv.Itoa(mb)
		}
	}
	return strconv.Itoa(fallback)
}

func parseJavaMemoryMB(raw string) (int, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, false
	}
	mult := 1
	switch {
	case strings.HasSuffix(s, "g"):
		mult = 1024
		s = strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "m"):
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "k"):
		s = strings.TrimSuffix(s, "k")
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, false
		}
		return n / 1024, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n * mult, true
}

func varsFromSetup(req SetupRequest) map[string]string {
	mem := strconv.Itoa(req.Memory)
	vars := map[string]string{
		"SERVER_NAME":    req.Name,
		"SERVER_ID":      req.ServerID,
		"SERVER_PORT":    strconv.Itoa(req.Port),
		"SERVER_VERSION": req.Version,
		"MAX_PLAYERS":    strconv.Itoa(req.MaxPlayers),
		"SERVER_TYPE":    softwareTypeLabel(req.Software),
		"MEMORY_MAX":     mem,
		"MEMORY_MIN":     memoryMinFromJvmArgs(req.JvmArgs, req.Memory),
		"MOTD":           req.Name,
		"GROUP_NAME":     req.GroupName,
		"DATE":           time.Now().UTC().Format("2006-01-02"),
		"TIMESTAMP":      strconv.FormatInt(time.Now().UTC().Unix(), 10),
		"UUID":           uuid.NewString(),
		"NODE_ID":        config.C.Node.ID,
		"NODE_NAME":      config.C.Node.Name,
		"SERVER_IP":      config.C.PublicIP,
	}
	_, safeEnv := aero.ExtractFromEnv(req.Environment)
	for k, v := range safeEnv {
		if strings.HasPrefix(strings.ToUpper(k), "AELION_") {
			continue
		}
		if !templatePlaceholderRe.MatchString("{{" + k + "}}") {
			continue
		}
		if _, exists := vars[k]; exists {
			continue
		}
		vars[k] = v
	}
	return vars
}

func interpolateContent(content string, vars map[string]string) (string, []string) {
	seen := map[string]struct{}{}
	var unknown []string
	out := templatePlaceholderRe.ReplaceAllStringFunc(content, func(match string) string {
		name := match[2 : len(match)-2]
		if val, ok := vars[name]; ok {
			return val
		}
		if _, dup := seen[name]; !dup {
			seen[name] = struct{}{}
			unknown = append(unknown, name)
		}
		return match
	})
	return out, unknown
}

func isInterpolatableFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	_, ok := interpolatableExts[ext]
	return ok
}

func InterpolateServerFiles(root string, req SetupRequest) {
	interpolateTextFiles(root, varsFromSetup(req))
}

func interpolateTextFiles(root string, vars map[string]string) {
	if len(vars) == 0 {
		return
	}
	rootDir, err := os.OpenRoot(root)
	if err != nil {
		log.Warn("template interpolate: cannot open root", "path", root, "error", err)
		return
	}
	defer func() { _ = rootDir.Close() }()

	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".manifest.ae" {
				return filepath.SkipDir
			}
			return nil
		}
		if file.IsProtectedInternalPath(relSlash) || !isInterpolatableFile(path) {
			return nil
		}
		linfo, lerr := rootDir.Lstat(rel)
		if lerr != nil || !linfo.Mode().IsRegular() {
			return nil
		}
		if linfo.Size() > maxInterpolateFileBytes {
			log.Warn("template interpolate: skip oversized file", "path", path, "size", linfo.Size())
			return nil
		}
		in, openErr := rootDir.Open(rel)
		if openErr != nil {
			log.Warn("template interpolate: skip unreadable file", "path", path, "error", openErr)
			return nil
		}
		raw, readErr := io.ReadAll(io.LimitReader(in, maxInterpolateFileBytes+1))
		_ = in.Close()
		if readErr != nil {
			log.Warn("template interpolate: skip unreadable file", "path", path, "error", readErr)
			return nil
		}
		if int64(len(raw)) > maxInterpolateFileBytes {
			log.Warn("template interpolate: skip oversized file", "path", path, "size", len(raw))
			return nil
		}
		updated, unknown := interpolateContent(string(raw), vars)
		if updated == string(raw) {
			return nil
		}
		out, writeOpenErr := rootDir.OpenFile(rel, os.O_WRONLY|os.O_TRUNC, fsperm.File)
		if writeOpenErr != nil {
			log.Warn("template interpolate: write failed", "path", path, "error", writeOpenErr)
			return nil
		}
		_, writeErr := out.Write([]byte(updated))
		closeErr := out.Close()
		if writeErr != nil || closeErr != nil {
			log.Warn("template interpolate: write failed", "path", path, "error", writeErr)
			return nil
		}
		if len(unknown) > 0 {
			log.Warn("template interpolate: unknown placeholders left in place",
				"path", path, "vars", fmt.Sprintf("%v", unknown))
		}
		return nil
	})
}
