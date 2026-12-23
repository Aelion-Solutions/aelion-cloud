package profile

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	velocityForwardingSecretFile = "forwarding.secret"
	paperGlobalConfigRel         = "config/paper-global.yml"
	spigotConfigRel              = "spigot.yml"
)

var (
	// Accept double- or single-quoted values - go-toml marshals with single quotes.
	velocityForwardingModeRe = regexp.MustCompile(`(?m)^player-info-forwarding-mode\s*=\s*(?:"[^"]*"|'[^']*')`)
	velocityOnlineModeRe     = regexp.MustCompile(`(?m)^online-mode\s*=\s*(true|false)`)
	spigotBungeeRe           = regexp.MustCompile(`(?m)^(\s*)bungeecord:\s*(true|false)`)
)

// EnsureVelocityModernForwarding sets player-info-forwarding-mode=modern and
// ensures forwarding.secret exists. Returns the secret string.
func EnsureVelocityModernForwarding(serverPath string) (string, error) {
	secret, err := ensureForwardingSecret(serverPath)
	if err != nil {
		return "", err
	}

	existing, err := readServerFileOptional(serverPath, "velocity.toml")
	if err != nil {
		return "", err
	}
	next := string(existing)
	if strings.TrimSpace(next) == "" {
		// Empty [servers] try = [] so Velocity does not default to a missing lobby.
		next = fmt.Sprintf(
			"config-version = \"2.0\"\nbind = \"0.0.0.0:25577\"\nmotd = %q\nforwarding-secret-file = %q\n\n[servers]\ntry = []\n\n[forced-hosts]\n",
			velocityDefaultMotd,
			velocityForwardingSecretFileName,
		)
	}
	next = upsertTomlString(next, velocityForwardingModeRe, `player-info-forwarding-mode = "modern"`)
	next = upsertTomlBool(next, velocityOnlineModeRe, `online-mode = true`)
	if err := writeServerFile(serverPath, "velocity.toml", []byte(next)); err != nil {
		return "", err
	}
	return secret, nil
}

func ensureForwardingSecret(serverPath string) (string, error) {
	if data, err := readServerFileOptional(serverPath, velocityForwardingSecretFile); err != nil {
		return "", err
	} else if len(data) > 0 {
		secret := strings.TrimSpace(string(data))
		if secret != "" {
			return secret, nil
		}
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	if err := writeServerFile(serverPath, velocityForwardingSecretFile, []byte(secret+"\n")); err != nil {
		return "", err
	}
	return secret, nil
}

func upsertTomlString(config string, re *regexp.Regexp, line string) string {
	normalized := strings.ReplaceAll(config, "\r\n", "\n")
	if re.MatchString(normalized) {
		return re.ReplaceAllString(normalized, line)
	}
	// Insert before the first [table] so new root keys are not nested under it.
	return upsertVelocityRootLine(normalized, line)
}

func upsertTomlBool(config string, re *regexp.Regexp, line string) string {
	return upsertTomlString(config, re, line)
}

// ApplyPaperVelocitySupport toggles Paper modern Velocity forwarding in paper-global.yml
// and disables legacy BungeeCord forwarding in spigot.yml when present.
func ApplyPaperVelocitySupport(serverPath, secret string, enabled, velocityOnlineMode bool) error {
	if err := mkdirServer(serverPath, "config"); err != nil {
		return err
	}
	existing, err := readServerFileOptional(serverPath, paperGlobalConfigRel)
	if err != nil {
		return err
	}
	next := upsertPaperVelocityBlock(string(existing), secret, enabled, velocityOnlineMode)
	if err := writeServerFile(serverPath, paperGlobalConfigRel, []byte(next)); err != nil {
		return err
	}
	return ensureSpigotBungeeDisabled(serverPath)
}

func upsertPaperVelocityBlock(existing, secret string, enabled, velocityOnlineMode bool) string {
	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	block := fmt.Sprintf(
		"proxies:\n  velocity:\n    enabled: %t\n    online-mode: %t\n    secret: %q\n",
		enabled,
		velocityOnlineMode,
		secret,
	)
	if strings.TrimSpace(normalized) == "" {
		return block
	}

	// Replace an existing proxies.velocity subtree when present.
	velocitySectionRe := regexp.MustCompile(`(?ms)^([ \t]*)velocity:\n(?:[ \t]+.+\n)*`)
	if velocitySectionRe.MatchString(normalized) {
		indent := "  "
		repl := fmt.Sprintf(
			"%svelocity:\n%s  enabled: %t\n%s  online-mode: %t\n%s  secret: %q\n",
			indent, indent, enabled, indent, velocityOnlineMode, indent, secret,
		)
		return velocitySectionRe.ReplaceAllString(normalized, repl)
	}

	proxiesHeaderRe := regexp.MustCompile(`(?m)^proxies:\s*$`)
	velocityBody := fmt.Sprintf(
		"  velocity:\n    enabled: %t\n    online-mode: %t\n    secret: %q\n",
		enabled, velocityOnlineMode, secret,
	)
	if proxiesHeaderRe.MatchString(normalized) {
		return proxiesHeaderRe.ReplaceAllString(normalized, "proxies:\n"+velocityBody)
	}

	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	return normalized + "\n" + block
}

func ensureSpigotBungeeDisabled(serverPath string) error {
	return ApplySpigotBungeeCord(serverPath, false)
}

// ApplySpigotBungeeCord sets spigot.yml bungeecord for legacy BungeeCord forwarding.
func ApplySpigotBungeeCord(serverPath string, enabled bool) error {
	data, err := readServerFile(serverPath, spigotConfigRel)
	if err != nil {
		if os.IsNotExist(err) {
			if !enabled {
				return nil
			}
			body := fmt.Sprintf("settings:\n  bungeecord: %t\n", enabled)
			return writeServerFile(serverPath, spigotConfigRel, []byte(body))
		}
		return err
	}
	normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
	value := "false"
	if enabled {
		value = "true"
	}
	if spigotBungeeRe.MatchString(normalized) {
		updated := spigotBungeeRe.ReplaceAllString(normalized, "${1}bungeecord: "+value)
		return writeServerFile(serverPath, spigotConfigRel, []byte(updated))
	}
	if !enabled {
		return nil
	}
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	return writeServerFile(serverPath, spigotConfigRel, []byte(normalized+"settings:\n  bungeecord: true\n"))
}
