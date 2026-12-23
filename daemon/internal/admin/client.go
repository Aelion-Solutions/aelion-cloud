package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const defaultClientTimeout = 3 * time.Second

// GetStatus queries GET /status on the admin API.
func GetStatus(ctx context.Context) (*RuntimeStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client, baseURL, err := newHTTPClient()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/status", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("admin /status: HTTP %d: %s", resp.StatusCode, string(body))
	}
	var st RuntimeStatus
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return nil, err
	}
	return &st, nil
}

// GetHealth queries GET /health and returns the response body and HTTP status code.
func GetHealth(ctx context.Context) (*HealthResponse, int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client, baseURL, err := newHTTPClient()
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	var hr HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&hr); err != nil {
		return nil, resp.StatusCode, err
	}
	return &hr, resp.StatusCode, nil
}

// CheckHealth returns nil when GET /health responds 200 with ok=true.
func CheckHealth(ctx context.Context) error {
	hr, code, err := GetHealth(ctx)
	if err != nil {
		return err
	}
	if code != http.StatusOK || hr == nil || !hr.OK {
		rpc := RpcStatusDisconnected
		if hr != nil {
			rpc = hr.RPC
		}
		return fmt.Errorf("daemon unhealthy: rpc=%s (HTTP %d)", rpc, code)
	}
	return nil
}

// RequestShutdown asks the running daemon to begin graceful shutdown via POST /shutdown.
// A short timeout is used because acceptance is enough; the caller polls process exit separately.
func RequestShutdown(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	client, baseURL, err := newHTTPClient()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/shutdown", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("admin /shutdown: HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

func newHTTPClient() (*http.Client, string, error) {
	parsed, err := ParseBind(ResolveBind())
	if err != nil {
		return nil, "", err
	}
	timeout := defaultClientTimeout
	switch parsed.Network {
	case "unix":
		transport := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", parsed.Address)
			},
		}
		return &http.Client{Timeout: timeout, Transport: transport}, "http://localhost", nil
	case "tcp":
		return &http.Client{Timeout: timeout}, "http://" + parsed.Address, nil
	default:
		return nil, "", fmt.Errorf("unsupported admin network %q", parsed.Network)
	}
}
