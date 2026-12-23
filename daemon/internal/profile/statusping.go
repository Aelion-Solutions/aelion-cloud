package profile

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"
)

func queryStatusPing(ctx context.Context, host string, port int) (online, max int, err error) {
	if port <= 0 || port > 65535 {
		return 0, 0, fmt.Errorf("invalid port %d", port)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = conn.Close() }()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	}

	if _, err := conn.Write(buildHandshake(host, uint16(port))); err != nil {
		return 0, 0, fmt.Errorf("handshake: %w", err)
	}
	if _, err := conn.Write(buildStatusRequest()); err != nil {
		return 0, 0, fmt.Errorf("status request: %w", err)
	}

	packetID, payload, err := readPacket(conn)
	if err != nil {
		return 0, 0, fmt.Errorf("status response: %w", err)
	}
	if packetID != 0 {
		return 0, 0, fmt.Errorf("unexpected status packet id %d", packetID)
	}

	online, max, err = parseStatusResponsePayload(payload)
	if err != nil {
		return 0, 0, fmt.Errorf("parse status json: %w", err)
	}

	// Complete the ping/pong exchange so servers can close cleanly.
	pingPayload := time.Now().UnixMilli()
	if _, err := conn.Write(buildPing(pingPayload)); err == nil {
		_, _, _ = readPacket(conn)
	}

	if online < 0 {
		online = 0
	}
	if max < 0 {
		max = 0
	}
	return online, max, nil
}

// formatStatusAddress builds the host:port string used for SLP.
func formatStatusAddress(host string, port int) string {
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}
