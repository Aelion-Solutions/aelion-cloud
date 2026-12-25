package redisx

import (
	"bufio"
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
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

func TestResolveConnectRetryBudget(t *testing.T) {
	t.Setenv("REDIS_CONNECT_RETRY_TIMEOUT", "")
	if got := resolveConnectRetryBudget(); got != defaultConnectRetryBudget {
		t.Fatalf("default budget = %v, want %v", got, defaultConnectRetryBudget)
	}
	t.Setenv("REDIS_CONNECT_RETRY_TIMEOUT", "30s")
	if got := resolveConnectRetryBudget(); got != 30*time.Second {
		t.Fatalf("duration budget = %v, want 30s", got)
	}
	t.Setenv("REDIS_CONNECT_RETRY_TIMEOUT", "7")
	if got := resolveConnectRetryBudget(); got != 7*time.Second {
		t.Fatalf("seconds budget = %v, want 7s", got)
	}
}

func readRESPCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return strings.Fields(line), nil
	}
	count, err := strconv.Atoi(line[1:])
	if err != nil || count <= 0 {
		return nil, io.EOF
	}
	args := make([]string, 0, count)
	for i := 0; i < count; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimRight(lenLine, "\r\n"), "$"))
		if err != nil || n < 0 {
			return nil, io.EOF
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:n]))
	}
	return args, nil
}

func TestConnectRetriesUntilRedisReady(t *testing.T) {
	t.Setenv("REDIS_CONNECT_RETRY_TIMEOUT", "5s")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()

	var attempts atomic.Int32
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			if attempts.Add(1) <= 2 {
				_ = conn.Close()
				continue
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				r := bufio.NewReader(c)
				for {
					args, readErr := readRESPCommand(r)
					if readErr != nil || len(args) == 0 {
						return
					}
					switch strings.ToUpper(args[0]) {
					case "HELLO":
						_, _ = c.Write([]byte("-ERR unknown command 'HELLO'\r\n"))
					case "PING":
						_, _ = c.Write([]byte("+PONG\r\n"))
					default:
						_, _ = c.Write([]byte("+OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	client, err := Connect(context.Background(), "redis://"+ln.Addr().String()+"/0")
	if err != nil {
		t.Fatalf("Connect with transient startup failures failed: %v", err)
	}
	_ = client.Close()
	if got := attempts.Load(); got < 3 {
		t.Fatalf("expected at least 3 connection attempts, got %d", got)
	}
}

func TestConnectPreCanceledContextExitsImmediately(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, err := Connect(ctx, "redis://"+closedAddr+"/0")
	if err == nil {
		_ = client.Close()
		t.Fatal("expected ping error on canceled context")
	}
	if !strings.Contains(err.Error(), "redis ping") {
		t.Fatalf("unexpected error: %v", err)
	}
}
