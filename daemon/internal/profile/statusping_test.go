package profile

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestFormatStatusAddress(t *testing.T) {
	t.Parallel()
	if got := formatStatusAddress("", 25565); got != "127.0.0.1:25565" {
		t.Fatalf("default host: got %q", got)
	}
	if got := formatStatusAddress("10.0.0.5", 25577); got != "10.0.0.5:25577" {
		t.Fatalf("custom host: got %q", got)
	}
}

func TestQueryStatusPingInvalidPort(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if _, _, err := queryStatusPing(ctx, "127.0.0.1", 0); err == nil {
		t.Fatal("expected error for port 0")
	}
	if _, _, err := queryStatusPing(ctx, "127.0.0.1", 70000); err == nil {
		t.Fatal("expected error for port 70000")
	}
}

func TestQueryPlayerCountRequiresPort(t *testing.T) {
	t.Parallel()
	p := ForSoftware(0) // paper default
	_, _, err := p.QueryPlayerCount(context.Background(), RuntimeContext{Port: 0})
	if err == nil {
		t.Fatal("expected error for missing port")
	}
}

func TestQueryStatusPingMockServer(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		if _, _, err := readPacket(conn); err != nil {
			return
		}
		if _, _, err := readPacket(conn); err != nil {
			return
		}

		jsonStr := `{"players":{"online":4,"max":32}}`
		if _, err := conn.Write(appendPacket(0, appendString(nil, jsonStr))); err != nil {
			return
		}

		if _, _, err := readPacket(conn); err != nil {
			return
		}
		_, _ = conn.Write(buildPing(1))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	online, max, err := queryStatusPing(ctx, "127.0.0.1", port)
	if err != nil {
		t.Fatal(err)
	}
	if online != 4 || max != 32 {
		t.Fatalf("got online=%d max=%d", online, max)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("mock server goroutine did not finish")
	}
}
