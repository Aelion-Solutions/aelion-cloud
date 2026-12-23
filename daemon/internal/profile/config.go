package profile

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

var (
	serverPropertiesOnlineModeRe = regexp.MustCompile(`(?m)^online-mode\s*=\s*(true|false)\s*$`)
	serverPropertiesPortRe       = regexp.MustCompile(`(?m)^server-port\s*=.*$`)
	serverPropertiesMaxPlayersRe = regexp.MustCompile(`(?m)^max-players\s*=.*$`)
	velocityShowMaxPlayersRe     = regexp.MustCompile(`(?m)^show-max-players\s*=\s*\d+`)
)

func upsertServerProperty(content, key, value string, re *regexp.Regexp) string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	line := key + "=" + value
	if re.MatchString(normalized) {
		return re.ReplaceAllString(normalized, line)
	}
	if normalized != "" && !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	return normalized + line + "\n"
}

// EnsureInstanceConfig preserves a template-provided primary config file when
// present while enforcing per-instance port, max-players, and online-mode/forwarding.
// Falls back to WriteInitialConfig when no primary config exists yet.
func (p *Profile) EnsureInstanceConfig(req ConfigRequest, serverPath string) error {
	existing, err := readServerFileOptional(serverPath, p.PrimaryConfig)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(existing)) == "" {
		return p.WriteInitialConfig(req, serverPath)
	}
	if p.Kind == KindProxy {
		switch p.Software {
		case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
			next := string(existing)
			if req.Port > 0 {
				next = ensureVelocityBind(next, req.Port)
			}
			if req.MaxPlayers > 0 {
				next = upsertTomlString(next, velocityShowMaxPlayersRe, fmt.Sprintf("show-max-players = %d", req.MaxPlayers))
			}
			if err := writeServerFile(serverPath, p.PrimaryConfig, []byte(next)); err != nil {
				return err
			}
			_, err := EnsureVelocityModernForwarding(serverPath)
			return err
		case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
			if req.Port > 0 {
				return p.EnsureProxyListenPort(serverPath, req.Port)
			}
			return nil
		default:
			return fmt.Errorf("unsupported proxy software: %s", p.Software.String())
		}
	}

	next := string(existing)
	if req.Port > 0 {
		next = upsertServerProperty(next, "server-port", fmt.Sprintf("%d", req.Port), serverPropertiesPortRe)
	}
	if req.MaxPlayers > 0 {
		next = upsertServerProperty(next, "max-players", fmt.Sprintf("%d", req.MaxPlayers), serverPropertiesMaxPlayersRe)
	}
	onlineMode := "true"
	if req.ProxyMode {
		onlineMode = "false"
	}
	next = upsertServerProperty(next, "online-mode", onlineMode, serverPropertiesOnlineModeRe)
	return writeServerFile(serverPath, p.PrimaryConfig, []byte(next))
}

// WriteInitialConfig creates the primary config file for the software profile.
func (p *Profile) WriteInitialConfig(req ConfigRequest, serverPath string) error {
	if p.Kind == KindProxy {
		return p.writeProxyConfig(req, serverPath)
	}
	onlineMode := "true"
	if req.ProxyMode {
		onlineMode = "false"
	}
	props := strings.Join([]string{
		fmt.Sprintf("# Aelion Cloud - %s", req.Name),
		fmt.Sprintf("server-port=%d", req.Port),
		fmt.Sprintf("max-players=%d", req.MaxPlayers),
		fmt.Sprintf("online-mode=%s", onlineMode),
		"gamemode=survival",
		"difficulty=normal",
		"motd=Aelion Cloud Server",
	}, "\n")
	return fsperm.WriteFile(filepath.Join(serverPath, p.PrimaryConfig), []byte(props))
}

// ApplyServerPropertiesOnlineMode patches server.properties online-mode after
// template/cache restores that may have overwritten the initial config.
func ApplyServerPropertiesOnlineMode(serverPath string, onlineMode bool) error {
	value := "false"
	if onlineMode {
		value = "true"
	}
	line := "online-mode=" + value
	existing, err := readServerFileOptional(serverPath, "server.properties")
	if err != nil {
		return err
	}
	if len(existing) == 0 {
		return writeServerFile(serverPath, "server.properties", []byte(line+"\n"))
	}
	normalized := strings.ReplaceAll(string(existing), "\r\n", "\n")
	if serverPropertiesOnlineModeRe.MatchString(normalized) {
		next := serverPropertiesOnlineModeRe.ReplaceAllString(normalized, line)
		return writeServerFile(serverPath, "server.properties", []byte(next))
	}
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	return writeServerFile(serverPath, "server.properties", []byte(normalized+line+"\n"))
}

func (p *Profile) writeProxyConfig(req ConfigRequest, serverPath string) error {
	switch p.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		// Empty [servers]/[forced-hosts] so Velocity does not keep example
		// forced hosts that reference missing lobby/factions/minigames.
		cfg := fmt.Sprintf(
			"config-version = \"2.0\"\nbind = \"0.0.0.0:%d\"\nmotd = \"%s\"\nshow-max-players = %d\nonline-mode = true\nplayer-info-forwarding-mode = \"modern\"\nforwarding-secret-file = \"%s\"\n\n[servers]\ntry = []\n\n[forced-hosts]\n",
			req.Port,
			velocityDefaultMotd,
			req.MaxPlayers,
			velocityForwardingSecretFileName,
		)
		if err := fsperm.WriteFile(filepath.Join(serverPath, "velocity.toml"), []byte(cfg)); err != nil {
			return err
		}
		_, err := EnsureVelocityModernForwarding(serverPath)
		return err
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		// Bungee regenerates config.yml on first start; Keep keys that
		// EnsureBungeeProxySettings will re-assert after that rewrite.
		cfg := fmt.Sprintf(
			"listeners:\n- query_port: %d\n  motd: '&1Aelion Cloud Proxy'\n  priorities: []\n  host: 0.0.0.0:%d\n  max_players: %d\n  force_default_server: false\n\nservers: {}\n\nonline_mode: true\nip_forward: true\n",
			req.Port,
			req.Port,
			req.MaxPlayers,
		)
		return fsperm.WriteFile(filepath.Join(serverPath, "config.yml"), []byte(cfg))
	default:
		return fmt.Errorf("unsupported proxy software: %s", p.Software.String())
	}
}
