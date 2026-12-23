package aero

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
)

const notifyTimeout = 3 * time.Second

// BackendPayload matches the Aero control API BackendRegistry body.
type BackendPayload struct {
	Name               string `json:"name"`
	Address            string `json:"address"`
	Role               string `json:"role"`
	GroupID            string `json:"groupId,omitempty"`
	PlayerDistribution string `json:"playerDistribution,omitempty"`
	MaxPlayers         int32  `json:"maxPlayers,omitempty"`
	CurrentPlayers     int32  `json:"currentPlayers,omitempty"`
	Joinable           *bool  `json:"joinable,omitempty"`
}

type backendsBody struct {
	Backends []BackendPayload `json:"backends"`
}

// RoleString converts a proxy relation role to the Aero/REST string form.
func RoleString(role cloudv2.ProxyRelationRole) string {
	switch role {
	case cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY:
		return "lobby"
	case cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_TRY:
		return "try"
	case cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND:
		return "backend"
	default:
		return "backend"
	}
}

// EntriesToPayload converts profile backend entries for the control API.
func EntriesToPayload(entries []profile.BackendEntry) []BackendPayload {
	out := make([]BackendPayload, 0, len(entries))
	for _, e := range entries {
		if e.Name == "" || e.Address == "" {
			continue
		}
		payload := BackendPayload{
			Name:               e.Name,
			Address:            e.Address,
			Role:               RoleString(e.Role),
			GroupID:            e.GroupID,
			PlayerDistribution: e.PlayerDistribution,
			MaxPlayers:         e.MaxPlayers,
			CurrentPlayers:     e.CurrentPlayers,
		}
		if e.HasJoinable {
			j := e.Joinable
			payload.Joinable = &j
		}
		out = append(out, payload)
	}
	return out
}

// isLoopbackHost allows only localhost control targets (IPv4/IPv6 loopback or "localhost").
func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// NotifyBackends PUTs the backend registry to the local Aero control API.
// Returns nil on HTTP 2xx. Only loopback bind addresses are allowed.
func NotifyBackends(cfg Config, backends []BackendPayload) error {
	if !cfg.Control.Enabled || cfg.Control.Token == "" {
		return fmt.Errorf("aero control disabled or token missing")
	}
	port := cfg.Control.Port
	if port <= 0 {
		port = 25580
	}
	bind := cfg.Control.Bind
	if bind == "" {
		bind = "127.0.0.1"
	}
	if !isLoopbackHost(bind) {
		return fmt.Errorf("aero control bind must be loopback, got %q", bind)
	}
	if port <= 0 || port > 65535 {
		return fmt.Errorf("aero control port out of range: %d", port)
	}

	body, err := json.Marshal(backendsBody{Backends: backends})
	if err != nil {
		return err
	}

	// Constant request URL for static analysis; DialContext targets the validated loopback bind.
	const controlURL = "http://127.0.0.1/v1/backends"
	dialAddr := net.JoinHostPort(bind, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, controlURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Aero-Control-Token", cfg.Control.Token)
	req.Host = dialAddr

	client := &http.Client{
		Timeout: notifyTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _network, _addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", dialAddr)
			},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("aero control returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// NotifyShutdown POSTs /v1/shutdown to ask Aero to drain players and stop the process.
// Returns nil on HTTP 2xx. Only loopback bind addresses are allowed. Non-fatal for callers.
func NotifyShutdown(cfg Config) error {
	if !cfg.Control.Enabled || cfg.Control.Token == "" {
		return fmt.Errorf("aero control disabled or token missing")
	}
	port := cfg.Control.Port
	if port <= 0 {
		port = 25580
	}
	bind := cfg.Control.Bind
	if bind == "" {
		bind = "127.0.0.1"
	}
	if !isLoopbackHost(bind) {
		return fmt.Errorf("aero control bind must be loopback, got %q", bind)
	}
	if port <= 0 || port > 65535 {
		return fmt.Errorf("aero control port out of range: %d", port)
	}

	const controlURL = "http://127.0.0.1/v1/shutdown"
	dialAddr := net.JoinHostPort(bind, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlURL, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("X-Aero-Control-Token", cfg.Control.Token)
	req.Host = dialAddr

	client := &http.Client{
		Timeout: notifyTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _network, _addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", dialAddr)
			},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("aero control returned HTTP %d", resp.StatusCode)
	}
	return nil
}

type kickBody struct {
	UUID    string `json:"uuid"`
	Message string `json:"message,omitempty"`
}

type transferBody struct {
	UUID            string `json:"uuid"`
	ProxyServerName string `json:"proxyServerName,omitempty"`
	ServerID        string `json:"serverId,omitempty"`
	ServerName      string `json:"serverName,omitempty"`
	GroupID         string `json:"groupId,omitempty"`
	GroupName       string `json:"groupName,omitempty"`
}

// NotifyKickPlayer POSTs /v1/players/kick on the local Aero control API.
func NotifyKickPlayer(cfg Config, playerUUID, message string) error {
	body, err := json.Marshal(kickBody{UUID: strings.TrimSpace(playerUUID), Message: message})
	if err != nil {
		return err
	}
	return postControlJSON(cfg, "/v1/players/kick", body)
}

type fleetNotifyBody struct {
	Events []FleetNotifyEvent `json:"events"`
}

// FleetNotifyEvent is one fleet lifecycle row for POST /v1/fleet-notify.
type FleetNotifyEvent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	GroupID   string `json:"groupId,omitempty"`
	GroupName string `json:"groupName,omitempty"`
}

// NotifyFleetNotify POSTs /v1/fleet-notify on the local Aero control API (proxies).
func NotifyFleetNotify(cfg Config, events []FleetNotifyEvent) error {
	if len(events) == 0 {
		return nil
	}
	body, err := json.Marshal(fleetNotifyBody{Events: events})
	if err != nil {
		return err
	}
	return postControlJSON(cfg, "/v1/fleet-notify", body)
}

// NotifyTransferPlayer POSTs /v1/players/transfer on the local Aero control API.
func NotifyTransferPlayer(cfg Config, playerUUID, proxyServerName, serverID, serverName, groupID, groupName string) error {
	body, err := json.Marshal(transferBody{
		UUID:            strings.TrimSpace(playerUUID),
		ProxyServerName: strings.TrimSpace(proxyServerName),
		ServerID:        strings.TrimSpace(serverID),
		ServerName:      strings.TrimSpace(serverName),
		GroupID:         strings.TrimSpace(groupID),
		GroupName:       strings.TrimSpace(groupName),
	})
	if err != nil {
		return err
	}
	return postControlJSON(cfg, "/v1/players/transfer", body)
}

// PlayerEntry is one online player from Aero GET /v1/players.
type PlayerEntry struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

type listPlayersBody struct {
	Players []PlayerEntry `json:"players"`
}

// NotifyListPlayers GETs /v1/players on the local Aero control API.
func NotifyListPlayers(cfg Config) ([]PlayerEntry, error) {
	raw, err := getControlJSON(cfg, "/v1/players")
	if err != nil {
		return nil, err
	}
	var body listPlayersBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("aero list players decode: %w", err)
	}
	if body.Players == nil {
		return []PlayerEntry{}, nil
	}
	return body.Players, nil
}

func controlDialConfig(cfg Config) (bind string, port int, token string, err error) {
	if !cfg.Control.Enabled || cfg.Control.Token == "" {
		return "", 0, "", fmt.Errorf("aero control disabled or token missing")
	}
	port = cfg.Control.Port
	if port <= 0 {
		port = 25580
	}
	bind = cfg.Control.Bind
	if bind == "" {
		bind = "127.0.0.1"
	}
	if !isLoopbackHost(bind) {
		return "", 0, "", fmt.Errorf("aero control bind must be loopback, got %q", bind)
	}
	if port <= 0 || port > 65535 {
		return "", 0, "", fmt.Errorf("aero control port out of range: %d", port)
	}
	return bind, port, cfg.Control.Token, nil
}

func getControlJSON(cfg Config, path string) ([]byte, error) {
	bind, port, token, err := controlDialConfig(cfg)
	if err != nil {
		return nil, err
	}

	controlURL := "http://127.0.0.1" + path
	dialAddr := net.JoinHostPort(bind, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, controlURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Aero-Control-Token", token)
	req.Host = dialAddr

	client := &http.Client{
		Timeout: notifyTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _network, _addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", dialAddr)
			},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("aero control returned HTTP %d", resp.StatusCode)
	}
	return raw, nil
}

func postControlJSON(cfg Config, path string, body []byte) error {
	bind, port, token, err := controlDialConfig(cfg)
	if err != nil {
		return err
	}

	controlURL := "http://127.0.0.1" + path
	dialAddr := net.JoinHostPort(bind, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Aero-Control-Token", token)
	req.Host = dialAddr

	client := &http.Client{
		Timeout: notifyTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _network, _addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", dialAddr)
			},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("aero control returned HTTP %d", resp.StatusCode)
	}
	return nil
}
