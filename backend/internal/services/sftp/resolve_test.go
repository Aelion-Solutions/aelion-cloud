package sftp

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
)

func TestResolveHostPortPrefersPublicIP(t *testing.T) {
	hb := heartbeats.NewCache()
	hb.Set(&heartbeats.Snapshot{
		NodeID:          "node-1",
		PublicIP:        "203.0.113.9",
		SFTPPort:        2222,
		SFTPListening:   true,
		SFTPFingerprint: "SHA256:abc",
	})
	s := &Service{heartbeats: hb}
	host, port, listening, fp := s.resolveHostPort(context.Background(), "node-1")
	if host != "203.0.113.9" || port != 2222 || !listening || fp != "SHA256:abc" {
		t.Fatalf("got host=%q port=%d listening=%v fp=%q", host, port, listening, fp)
	}
}

func TestResolveHostPortEmptyNode(t *testing.T) {
	s := &Service{}
	host, port, listening, fp := s.resolveHostPort(context.Background(), "")
	if host != "127.0.0.1" || port != 2222 || listening || fp != "" {
		t.Fatalf("got host=%q port=%d listening=%v fp=%q", host, port, listening, fp)
	}
}
