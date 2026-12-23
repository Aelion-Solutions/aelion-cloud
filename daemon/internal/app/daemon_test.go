package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestScheduleAfterRespectsContextCancel(t *testing.T) {
	d := &Daemon{}
	ctx, cancel := context.WithCancel(context.Background())
	var called int32
	d.scheduleAfter(ctx, 10*time.Millisecond, func() {
		atomic.StoreInt32(&called, 1)
	})
	cancel()
	d.stopReconnectTimer()
	time.Sleep(50 * time.Millisecond)
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("reconnect callback ran after context cancel")
	}
}

func TestStopReconnectTimerPreventsCallback(t *testing.T) {
	d := &Daemon{}
	ctx := context.Background()
	var called int32
	d.scheduleAfter(ctx, 10*time.Millisecond, func() {
		atomic.StoreInt32(&called, 1)
	})
	d.stopReconnectTimer()
	time.Sleep(50 * time.Millisecond)
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("reconnect callback ran after timer stop")
	}
}

func TestScheduleAfterReplacesPendingTimer(t *testing.T) {
	d := &Daemon{}
	ctx := context.Background()
	var first, second int32
	d.scheduleAfter(ctx, 50*time.Millisecond, func() {
		atomic.StoreInt32(&first, 1)
	})
	d.scheduleAfter(ctx, 10*time.Millisecond, func() {
		atomic.StoreInt32(&second, 1)
	})
	time.Sleep(80 * time.Millisecond)
	if atomic.LoadInt32(&first) != 0 {
		t.Fatal("superseded reconnect timer still fired")
	}
	if atomic.LoadInt32(&second) != 1 {
		t.Fatal("latest reconnect timer did not fire")
	}
}
