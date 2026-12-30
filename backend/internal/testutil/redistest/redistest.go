// Package redistest provides helpers for tests that need Redis to fail.
package redistest

import (
	"net"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

// TakeDown stops mr and keeps its port occupied until the test ends, dropping
// every connection. A plain mr.Close() frees the port, and a miniredis started
// by another test package running in parallel can then answer in its place.
func TakeDown(t testing.TB, mr *miniredis.Miniredis) {
	t.Helper()
	addr := mr.Addr()
	mr.Close()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("hold redis port %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
}
