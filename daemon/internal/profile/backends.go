package profile

import (
	"fmt"
	"strconv"
	"strings"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

const (
	velocityDefaultMotd              = "Aelion Cloud Proxy"
	velocityForwardingSecretFileName = "forwarding.secret"
	velocityMinConfigVersion         = 2.0
	emptyVelocityServersFragment     = "[servers]\ntry = []\n"
)

// BackendEntry is one proxy routing target (name → host:port).
type BackendEntry struct {
	Name               string
	Address            string
	Role               cloudv2.ProxyRelationRole
	GroupID            string
	PlayerDistribution string
	MaxPlayers         int32
	CurrentPlayers     int32
	Joinable           bool
	HasJoinable        bool
}

// RenderBackendRegistry builds a servers-section fragment for tests / helpers.
// Production ApplyBackendRegistry always writes an empty map - Aero owns the live registry.
func (p *Profile) RenderBackendRegistry(entries []BackendEntry) ([]byte, error) {
	if p.Kind != KindProxy {
		return nil, fmt.Errorf("backend registry is only supported for proxy profiles")
	}
	switch p.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		out, err := toml.Marshal(map[string]any{"servers": velocityServersTable(entries)})
		return out, err
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		servers, _ := bungeeServersTable(entries)
		out, err := yaml.Marshal(map[string]any{"servers": servers})
		return out, err
	default:
		return nil, fmt.Errorf("unsupported proxy software: %s", p.Software.String())
	}
}

// ApplyBackendRegistry clears the on-disk proxy servers map (legacy empty section).
//
// Velocity / BungeeCord: keep on-disk server maps empty. Live backends are applied
// in-process by Aelion Aero via PUT /v1/backends - the file is not the live registry.
// entries is ignored for the file write (callers still pass them for Aero hot-apply).
func (p *Profile) ApplyBackendRegistry(serverPath string, _ []BackendEntry) error {
	if p.Kind != KindProxy {
		return fmt.Errorf("backend registry is only supported for proxy profiles")
	}
	existing, err := readServerFileOptional(serverPath, p.PrimaryConfig)
	if err != nil {
		return err
	}
	var next string
	switch p.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		// Surgical hygiene: empty [servers], forced-hosts, secret-file / config-version.
		// Rejects missing/unparseable files (no corrupt rebuild).
		next, err = ensureVelocityConfig(string(existing))
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		next, err = mergeBungeeConfig(string(existing), nil)
	default:
		return fmt.Errorf("unsupported proxy software: %s", p.Software.String())
	}
	if err != nil {
		return err
	}
	return writeServerFileAtomic(serverPath, p.PrimaryConfig, []byte(next))
}

// SyncBackendRegistry performs surgical proxy config hygiene and atomically
// persists the full backend registry to velocity.toml or config.yml in a single
// write so a crash or restart never observes an empty [servers] window.
func (p *Profile) SyncBackendRegistry(serverPath string, entries []BackendEntry) error {
	if p.Kind != KindProxy {
		return fmt.Errorf("backend registry is only supported for proxy profiles")
	}
	existing, err := readServerFileOptional(serverPath, p.PrimaryConfig)
	if err != nil {
		return err
	}
	var next string
	switch p.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		next, err = syncVelocityConfig(string(existing), entries)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		next, err = mergeBungeeConfig(string(existing), entries)
	default:
		return fmt.Errorf("unsupported proxy software: %s", p.Software.String())
	}
	if err != nil {
		return err
	}
	return writeServerFileAtomic(serverPath, p.PrimaryConfig, []byte(next))
}

// EnsureVelocityProxyConfig keeps velocity.toml boot-safe and panel-owned keys
// healthy without writing backend addresses. [servers] stays empty (try = []);
// Aero owns the live registry in memory.
func EnsureVelocityProxyConfig(serverPath string) error {
	return ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY).ApplyBackendRegistry(serverPath, nil)
}

func collectProfileBackends(entries []BackendEntry, onEntry func(name, address string)) []string {
	priorities := make([]string, 0)
	for _, e := range entries {
		name := sanitizeProxyName(e.Name)
		if name == "" || e.Address == "" {
			continue
		}
		onEntry(name, e.Address)
		if isTryRole(e.Role) {
			priorities = append(priorities, name)
		}
	}
	if len(priorities) == 0 && len(entries) > 0 {
		if first := sanitizeProxyName(entries[0].Name); first != "" {
			priorities = []string{first}
		}
	}
	return priorities
}

func velocityServersTable(entries []BackendEntry) map[string]any {
	table := make(map[string]any)
	// Always write try. Omitting it makes Velocity default to "lobby", which
	// fails startup when that server is not registered (empty registry).
	table["try"] = collectProfileBackends(entries, func(name, address string) {
		table[name] = address
	})
	return table
}

func bungeeServersTable(entries []BackendEntry) (map[string]any, []string) {
	servers := make(map[string]any)
	priorities := collectProfileBackends(entries, func(name, address string) {
		servers[name] = map[string]any{
			"motd":       "&1" + name,
			"address":    address,
			"restricted": false,
		}
	})
	return servers, priorities
}

func velocityConfigVersionAtLeast(raw any, min float64) bool {
	switch v := raw.(type) {
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return err == nil && f >= min
	case float64:
		return v >= min
	case float32:
		return float64(v) >= min
	case int:
		return float64(v) >= min
	case int64:
		return float64(v) >= min
	default:
		return false
	}
}

func parseVelocityDoc(existing string) (map[string]any, error) {
	var doc map[string]any
	if err := toml.Unmarshal([]byte(existing), &doc); err != nil {
		return nil, fmt.Errorf("parse velocity.toml: %w", err)
	}
	if doc == nil {
		return map[string]any{}, nil
	}
	return doc, nil
}

func mergeBungeeConfig(existing string, entries []BackendEntry) (string, error) {
	doc := map[string]any{}
	if strings.TrimSpace(existing) != "" {
		if err := yaml.Unmarshal([]byte(existing), &doc); err != nil {
			return "", fmt.Errorf("parse config.yml: %w", err)
		}
		if doc == nil {
			doc = map[string]any{}
		}
	}
	servers, priorities := bungeeServersTable(entries)
	doc["servers"] = servers
	setBungeeListenerPriorities(doc, priorities)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("encode config.yml: %w", err)
	}
	return string(out), nil
}

func setBungeeListenerPriorities(doc map[string]any, priorities []string) {
	listeners, ok := doc["listeners"].([]any)
	if !ok || len(listeners) == 0 {
		return
	}
	first, ok := listeners[0].(map[string]any)
	if !ok {
		return
	}
	list := make([]any, len(priorities))
	for i, p := range priorities {
		list[i] = p
	}
	first["priorities"] = list
	listeners[0] = first
	doc["listeners"] = listeners
}

func isTryRole(role cloudv2.ProxyRelationRole) bool {
	switch role {
	case cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY,
		cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_TRY:
		return true
	default:
		return false
	}
}

func sanitizeProxyName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "server"
	}
	return out
}
