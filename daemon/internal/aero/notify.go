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
	body, err := json.Marshal(backendsBody{Backends: backends})
	if err != nil {
		return err
	}
	_, err = doControlRequest(cfg, http.MethodPut, "/v1/backends", body, false)
	return err
}

// NotifyShutdown POSTs /v1/shutdown to ask Aero to drain players and stop the process.
// Returns nil on HTTP 2xx. Only loopback bind addresses are allowed. Non-fatal for callers.
func NotifyShutdown(cfg Config) error {
	_, err := doControlRequest(cfg, http.MethodPost, "/v1/shutdown", nil, false)
	return err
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
	UUID               string `json:"uuid"`
	Name               string `json:"name"`
	PingMs             *int64 `json:"pingMs,omitempty"`
	ProtocolVersion    *int32 `json:"protocolVersion,omitempty"`
	ConnectedAtEpochMs *int64 `json:"connectedAtEpochMs,omitempty"`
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

// BroadcastPayload matches the Aero control API POST /v1/broadcast body.
type BroadcastPayload struct {
	Type          string   `json:"type"`
	Message       string   `json:"message"`
	Subtitle      string   `json:"subtitle,omitempty"`
	FadeInMs      *int32   `json:"fadeInMs,omitempty"`
	StayMs        *int32   `json:"stayMs,omitempty"`
	FadeOutMs     *int32   `json:"fadeOutMs,omitempty"`
	TargetPlayers []string `json:"targetPlayers,omitempty"`
}

// NotifyBroadcast POSTs /v1/broadcast on the local Aero control API.
func NotifyBroadcast(cfg Config, payload BroadcastPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return postControlJSON(cfg, "/v1/broadcast", body)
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

func doControlRequest(cfg Config, method, path string, body []byte, readBody bool) ([]byte, error) {
	bind, port, token, err := controlDialConfig(cfg)
	if err != nil {
		return nil, err
	}

	controlURL := "http://127.0.0.1" + path
	dialAddr := net.JoinHostPort(bind, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()

	var bodyReader io.Reader = http.NoBody
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, controlURL, bodyReader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Aero-Control-Token", token)
	req.Host = dialAddr

	client := &http.Client{
		Timeout: notifyTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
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

	var raw []byte
	if readBody {
		const maxControlRespBytes = 4 * 1024 * 1024
		raw, err = io.ReadAll(io.LimitReader(resp.Body, maxControlRespBytes))
		if err != nil {
			return nil, err
		}
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("aero control returned HTTP %d", resp.StatusCode)
	}
	return raw, nil
}

func getControlJSON(cfg Config, path string) ([]byte, error) {
	return doControlRequest(cfg, http.MethodGet, path, nil, true)
}

func postControlJSON(cfg Config, path string, body []byte) error {
	_, err := doControlRequest(cfg, http.MethodPost, path, body, false)
	return err
}
