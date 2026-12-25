package redisx

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestConnectSuccessWithMiniredis(t *testing.T) {
	t.Parallel()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)

	ctx := context.Background()
	client, err := Connect(ctx, "redis://"+mr.Addr()+"/0")
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	if err := client.Set(ctx, "k", "v", 0).Err(); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	got, err := client.Get(ctx, "k").Result()
	if err != nil || got != "v" {
		t.Fatalf("Get = (%q, %v), want (\"v\", nil)", got, err)
	}
}

func TestConnectInvalidURL(t *testing.T) {
	t.Parallel()

	client, err := Connect(context.Background(), "://not-a-valid-redis-url")
	if err == nil {
		_ = client.Close()
		t.Fatal("expected parse error for invalid URL")
	}
	if !strings.Contains(err.Error(), "parse REDIS_URL") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConnectPingFailureClosesClient(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral port: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	client, err := Connect(ctx, "redis://"+closedAddr+"/0")
	if err == nil {
		_ = client.Close()
		t.Fatal("expected ping error for unreachable redis")
	}
	if !strings.Contains(err.Error(), "redis ping") {
		t.Fatalf("unexpected error: %v", err)
	}
}
