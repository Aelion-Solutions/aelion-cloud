package rpc_test

import (
	"os"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/rpc"
)

func TestRPCBaseURLExplicit(t *testing.T) {
	t.Setenv("AELION_RPC_URL", "https://panel.example.com/custom/rpc/")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")
	got := rpc.RPCBaseURL("http://localhost:3001")
	if got != "https://panel.example.com/custom/rpc" {
		t.Fatalf("got %q", got)
	}
}

func TestRPCBaseURLHTTPS(t *testing.T) {
	_ = os.Unsetenv("AELION_RPC_URL")
	got := rpc.RPCBaseURL("https://panel.example.com/api")
	if got != "https://panel.example.com/rpc" {
		t.Fatalf("got %q", got)
	}
}

func TestRPCBaseURLHTTPSameOrigin(t *testing.T) {
	_ = os.Unsetenv("AELION_RPC_URL")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")
	got := rpc.RPCBaseURL("http://localhost:8080")
	if got != "http://localhost:8080/rpc" {
		t.Fatalf("got %q", got)
	}
}

func TestRPCBaseURLHTTPPortOverride(t *testing.T) {
	_ = os.Unsetenv("AELION_RPC_URL")
	t.Setenv("AELION_RPC_HTTP2_PORT", "3002")
	got := rpc.RPCBaseURL("http://localhost:8080")
	if got != "http://localhost:3002/rpc" {
		t.Fatalf("got %q", got)
	}
}
