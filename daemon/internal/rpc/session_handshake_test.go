package rpc

import (
	"sync/atomic"
	"testing"
)

func TestDaemonSession_NotConnectedBeforeHandshakeOrAfterAbort(t *testing.T) {
	sess := &daemonSession{
		connected: false,
		recvDone:  make(chan struct{}),
		sendDone:  make(chan struct{}),
	}
	if sess.IsConnected() {
		t.Fatal("new daemonSession must not report IsConnected before handshake")
	}

	var connectCalls atomic.Int32
	sess.markConnected(func() { connectCalls.Add(1) })
	sess.markConnected(func() { connectCalls.Add(1) })
	if !sess.IsConnected() {
		t.Fatal("expected IsConnected true after markConnected")
	}
	if got := connectCalls.Load(); got != 1 {
		t.Fatalf("OnConnected called %d times, want 1", got)
	}

	// Aborted session must never transition to connected or fire OnConnected.
	aborted := &daemonSession{
		connected: false,
		recvDone:  make(chan struct{}),
		sendDone:  make(chan struct{}),
	}
	aborted.markAborted()
	var abortedCalls atomic.Int32
	aborted.markConnected(func() { abortedCalls.Add(1) })
	if aborted.IsConnected() || abortedCalls.Load() != 0 {
		t.Fatalf("aborted session must stay disconnected: connected=%v calls=%d", aborted.IsConnected(), abortedCalls.Load())
	}
}
