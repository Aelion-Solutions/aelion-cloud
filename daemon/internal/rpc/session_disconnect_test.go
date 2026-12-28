package rpc

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestEventQueue_ConcurrentCloseIsIdempotent(t *testing.T) {
	for round := 0; round < 25; round++ {
		q := newEventQueue("control", 8)
		m := newEgressMux()

		const closers = 32
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(closers)
		for i := 0; i < closers; i++ {
			go func() {
				defer wg.Done()
				<-start
				q.close()
				q.close()
				m.close()
				m.close()
			}()
		}
		close(start)
		wg.Wait()

		if !q.isClosed() {
			t.Fatal("expected eventQueue to be closed")
		}
		if q.pushBlocking(&services.DaemonEvent{}) {
			t.Fatal("pushBlocking should return false after close")
		}
		if q.pushDroppable(&services.DaemonEvent{}) {
			t.Fatal("pushDroppable should return false after close")
		}
		if q.buffered() != 0 {
			t.Fatalf("buffered after post-close pushes = %d, want 0", q.buffered())
		}

		// Post-close control push must not leak controlOutstanding.
		m.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: "post-close", Success: true},
			},
		})
		if got := m.controlPending(); got != 0 {
			t.Fatalf("controlPending after post-close push = %d, want 0", got)
		}
	}
}

func TestEgressMux_ConcurrentPushDrainCloseStress(t *testing.T) {
	for round := 0; round < 10; round++ {
		m := &egressMux{
			control:   newEventQueue("control", 4),
			telemetry: newEventQueue("telemetry", 4),
		}
		ctx, cancel := context.WithCancel(context.Background())

		start := make(chan struct{})
		var prodWG sync.WaitGroup
		var consWG sync.WaitGroup
		var closeWG sync.WaitGroup

		// Multiple control producers (pushBlocking) and telemetry producers (pushDroppable).
		const producerCount = 12
		prodWG.Add(producerCount)
		for p := 0; p < producerCount; p++ {
			isCtrl := p%2 == 0
			go func(control bool) {
				defer prodWG.Done()
				<-start
				for i := 0; i < 60; i++ {
					if control {
						m.push(&services.DaemonEvent{
							Event: &services.DaemonEvent_ControlResponse{
								ControlResponse: &services.ControlResponse{CorrelationId: "stress", Success: true},
							},
						})
					} else {
						m.push(&services.DaemonEvent{
							Event: &services.DaemonEvent_Heartbeat{
								Heartbeat: &cloudv2.NodeHeartbeat{NodeId: "stress"},
							},
						})
					}
				}
			}(isCtrl)
		}

		// Consumer draining events until queue closes.
		consWG.Add(1)
		go func() {
			defer consWG.Done()
			<-start
			for {
				ev, err := m.next(ctx)
				if err != nil {
					return
				}
				if isControlPlaneEvent(ev) {
					m.noteControlSent()
				}
			}
		}()

		// Multiple closers racing with producers and consumer.
		const closerCount = 8
		closeWG.Add(closerCount)
		for c := 0; c < closerCount; c++ {
			go func() {
				defer closeWG.Done()
				<-start
				time.Sleep(time.Millisecond)
				m.close()
			}()
		}

		close(start)
		closeWG.Wait()
		prodWG.Wait()
		consWG.Wait()
		cancel()

		if _, err := m.next(context.Background()); !errors.Is(err, context.Canceled) {
			t.Fatalf("next after close = %v, want context.Canceled", err)
		}
	}
}

func TestEgressMux_NextAndFlushControlUnblockOnClose(t *testing.T) {
	// Blocked next(context.Background()) must wake immediately when m.close() runs.
	m := newEgressMux()
	nextErrCh := make(chan error, 1)
	go func() {
		_, err := m.next(context.Background())
		nextErrCh <- err
	}()
	time.Sleep(15 * time.Millisecond)
	m.close()
	select {
	case err := <-nextErrCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("next after close = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("next did not unblock when egressMux closed")
	}

	// FlushControl unblocks promptly when the queue closes with pending control events.
	m2 := newEgressMux()
	sess := &daemonSession{queue: m2}
	m2.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{
			ControlResponse: &services.ControlResponse{CorrelationId: "pending", Success: true},
		},
	})
	flushErrCh := make(chan error, 1)
	go func() {
		flushErrCh <- sess.FlushControl(context.Background())
	}()
	time.Sleep(15 * time.Millisecond)
	m2.close()
	select {
	case err := <-flushErrCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("FlushControl after close = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FlushControl did not unblock when egressMux closed")
	}

	// Blocked pushBlocking unblocks cleanly when queue closes.
	q := newEventQueue("control", 1)
	if !q.pushBlocking(&services.DaemonEvent{}) {
		t.Fatal("expected initial pushBlocking to succeed")
	}
	pushResCh := make(chan bool, 1)
	go func() {
		pushResCh <- q.pushBlocking(&services.DaemonEvent{})
	}()
	time.Sleep(15 * time.Millisecond)
	q.close()
	select {
	case ok := <-pushResCh:
		if ok {
			t.Fatal("blocked pushBlocking should return false when closed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked pushBlocking did not unblock on close")
	}
}

func TestDaemonSession_ConcurrentDisconnectAndHelpers(t *testing.T) {
	var cancelCalls atomic.Int32
	var unbindCalls atomic.Int32
	var discCalls atomic.Int32

	sess := &daemonSession{
		connected: true,
		cancel:    func() { cancelCalls.Add(1) },
		unbind:    func() { unbindCalls.Add(1) },
		queue:     newEgressMux(),
		recvDone:  make(chan struct{}),
		sendDone:  make(chan struct{}),
	}

	// Concurrent Disconnect() and handleTransportError() must be idempotent and never panic.
	const workers = 32
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			<-start
			if idx%4 == 0 {
				sess.handleTransportError(errors.New("reset"), StartSessionOptions{
					OnDisconnected: func(_ string) { discCalls.Add(1) },
				})
			} else {
				_ = sess.Disconnect()
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if sess.IsConnected() {
		t.Fatal("expected IsConnected false after Disconnect")
	}
	if got := cancelCalls.Load(); got != 1 {
		t.Fatalf("cancel calls = %d, want 1", got)
	}
	if got := unbindCalls.Load(); got != 1 {
		t.Fatalf("unbind calls = %d, want 1", got)
	}
	if got := discCalls.Load(); got > 1 {
		t.Fatalf("OnDisconnected calls = %d, want <= 1", got)
	}

	// waitReceiveExit covers both timeout (false) and closed recvDone (true).
	if sess.waitReceiveExit(10 * time.Millisecond) {
		t.Fatal("expected waitReceiveExit false while recvDone open")
	}
	close(sess.recvDone)
	if !sess.waitReceiveExit(time.Second) {
		t.Fatal("expected waitReceiveExit true after recvDone closed")
	}

	// isMarshalSendError covers both positive and negative cases.
	if !isMarshalSendError(errors.New("proto: invalid UTF-8")) {
		t.Fatal("expected invalid UTF-8 to match marshal send error")
	}
	if !isMarshalSendError(errors.New("marshal message: bad field")) {
		t.Fatal("expected marshal message to match marshal send error")
	}
	if isMarshalSendError(errors.New("connection reset by peer")) {
		t.Fatal("transport error should not match marshal send error")
	}
}

func startRestartableConnectRPCServer(t *testing.T, svc cloudv2connect.DaemonServiceHandler) *httptest.Server {
	t.Helper()
	_, handler := cloudv2connect.NewDaemonServiceHandler(svc)
	mux := http.NewServeMux()
	mux.Handle("/rpc/", http.StripPrefix("/rpc", handler))
	ts := httptest.NewUnstartedServer(mux)
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	ts.Config.Protocols = protocols
	ts.Start()
	return ts
}

func TestStartSession_PanelRestartDisconnectAndReconnectRecovery(t *testing.T) {
	setupRPCPaths(t)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")

	// Fast heartbeat interval ensures the send goroutine actively races stream teardown
	// just like a live daemon during a panel restart.
	origInterval := config.C.Heartbeat.Interval
	config.C.Heartbeat.Interval = 20
	t.Cleanup(func() { config.C.Heartbeat.Interval = origInterval })

	privKey := testPrivateKeyPEM(t)

	// Phase 1: Panel server accepts session, exchanges a Ping, then terminates abruptly
	// while the daemon is actively pushing heartbeats/telemetry.
	firstReady := make(chan struct{})
	dropStream := make(chan struct{})
	svc1 := &w3CustomDaemonSvc{
		sessionFn: func(_ context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			cid := "ping-before-restart"
			if err := stream.Send(&services.ControlEvent{
				CorrelationId: &cid,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			}); err != nil {
				return err
			}
			for {
				ev, err := stream.Receive()
				if err != nil {
					return err
				}
				if cr := ev.GetControlResponse(); cr != nil && cr.GetCorrelationId() == cid {
					close(firstReady)
					break
				}
			}
			<-dropStream
			return connect.NewError(connect.CodeUnavailable, errors.New("panel restarting"))
		},
	}
	ts1 := startRestartableConnectRPCServer(t, svc1)
	defer ts1.Close()

	var discCount atomic.Int32
	discCh := make(chan string, 4)
	sess1, err := StartSession("node-restart", privKey, ts1.URL, StartSessionOptions{
		OnDisconnected: func(reason string) {
			discCount.Add(1)
			discCh <- reason
		},
	})
	if err != nil {
		t.Fatalf("StartSession #1: %v", err)
	}
	ds1 := sess1.(*daemonSession)

	select {
	case <-firstReady:
	case <-time.After(5 * time.Second):
		_ = sess1.Disconnect()
		t.Fatal("timed out waiting for initial ping round-trip")
	}

	// Simulate active server console/stats emissions racing with panel restart teardown.
	emitStop := make(chan struct{})
	var emitWG sync.WaitGroup
	emitWG.Add(1)
	go func() {
		defer emitWG.Done()
		for {
			select {
			case <-emitStop:
				return
			default:
				server.Default.OnConsole(server.ConsoleMessage{
					ServerID:  "srv-live",
					Timestamp: time.Now(),
					Type:      cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT,
					Content:   "tick",
				})
				time.Sleep(2 * time.Millisecond)
			}
		}
	}()
	// Wait briefly, stop direct field access before teardown, and exercise concurrent pushes on the queue.
	time.Sleep(10 * time.Millisecond)
	close(emitStop)
	emitWG.Wait()

	// Continuously push events through the session queue while dropping the stream.
	pushStop := make(chan struct{})
	var pushWG sync.WaitGroup
	pushWG.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer pushWG.Done()
			for {
				select {
				case <-pushStop:
					return
				default:
					ds1.queue.push(&services.DaemonEvent{
						Event: &services.DaemonEvent_Heartbeat{
							Heartbeat: &cloudv2.NodeHeartbeat{NodeId: "node-restart"},
						},
					})
					time.Sleep(time.Millisecond)
				}
			}
		}()
	}

	// Trigger abrupt panel disconnect.
	close(dropStream)

	select {
	case reason := <-discCh:
		if reason == "" {
			t.Fatal("expected non-empty disconnect reason")
		}
	case <-time.After(5 * time.Second):
		close(pushStop)
		pushWG.Wait()
		_ = sess1.Disconnect()
		t.Fatal("timed out waiting for OnDisconnected during panel restart")
	}

	// Hammer Disconnect() concurrently from many goroutines (simulating reconnect + send-loop race).
	const disconnectCallers = 16
	var discWG sync.WaitGroup
	discWG.Add(disconnectCallers)
	for i := 0; i < disconnectCallers; i++ {
		go func() {
			defer discWG.Done()
			if err := sess1.Disconnect(); err != nil {
				t.Errorf("Disconnect returned error: %v", err)
			}
		}()
	}
	discWG.Wait()
	close(pushStop)
	pushWG.Wait()

	// Both receive and send goroutines must exit cleanly without leaking.
	select {
	case <-ds1.recvDone:
	case <-time.After(3 * time.Second):
		t.Fatal("receive goroutine leaked after disconnect")
	}
	select {
	case <-ds1.sendDone:
	case <-time.After(3 * time.Second):
		t.Fatal("send goroutine leaked after disconnect")
	}

	if got := discCount.Load(); got != 1 {
		t.Fatalf("OnDisconnected fired %d times, want 1", got)
	}
	if sess1.IsConnected() {
		t.Fatal("expected session #1 disconnected")
	}

	// Phase 2: Reconnect to a freshly started panel server and verify full recovery.
	pingRespCh := make(chan *services.ControlResponse, 1)
	svc2 := &fakeDaemonServiceHandler{pingRespCh: pingRespCh}
	ts2 := startRestartableConnectRPCServer(t, svc2)
	defer ts2.Close()

	reconnectedCh := make(chan struct{}, 1)
	sess2, err := StartSession("node-restart", privKey, ts2.URL, StartSessionOptions{
		OnConnected: func() {
			select {
			case reconnectedCh <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("StartSession #2 (reconnect): %v", err)
	}
	ds2 := sess2.(*daemonSession)
	select {
	case <-reconnectedCh:
	case <-time.After(5 * time.Second):
		_ = sess2.Disconnect()
		t.Fatal("timed out waiting for reconnected session #2 handshake")
	}
	if !sess2.IsConnected() {
		_ = sess2.Disconnect()
		t.Fatal("expected reconnected session #2 to be active")
	}

	select {
	case cr := <-pingRespCh:
		if !cr.GetSuccess() {
			t.Fatalf("reconnect ping failed: %+v", cr)
		}
	case <-time.After(5 * time.Second):
		_ = sess2.Disconnect()
		t.Fatal("timed out waiting for Ping ControlResponse after reconnect")
	}

	// Repeated Disconnect() on healthy session must also be idempotent and leak-free.
	var closeWG sync.WaitGroup
	closeWG.Add(8)
	for i := 0; i < 8; i++ {
		go func() {
			defer closeWG.Done()
			_ = sess2.Disconnect()
		}()
	}
	closeWG.Wait()

	select {
	case <-ds2.recvDone:
	case <-time.After(3 * time.Second):
		t.Fatal("session #2 receive goroutine leaked")
	}
	select {
	case <-ds2.sendDone:
	case <-time.After(3 * time.Second):
		t.Fatal("session #2 send goroutine leaked")
	}
}

func TestStartSession_AuthErrorPreservedDuringActiveSends(t *testing.T) {
	setupRPCPaths(t)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")

	origInterval := config.C.Heartbeat.Interval
	config.C.Heartbeat.Interval = 15
	t.Cleanup(func() { config.C.Heartbeat.Interval = origInterval })

	privKey := testPrivateKeyPEM(t)
	svc := &w3CustomDaemonSvc{
		sessionFn: func(_ context.Context, _ *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			return connect.NewError(connect.CodeUnauthenticated, errors.New("token revoked"))
		},
	}
	ts := startRestartableConnectRPCServer(t, svc)
	defer ts.Close()

	authErrCh := make(chan string, 2)
	var discCount atomic.Int32
	sess, err := StartSession("node-auth-err", privKey, ts.URL, StartSessionOptions{
		OnAuthError:    func(msg string) { authErrCh <- msg },
		OnDisconnected: func(_ string) { discCount.Add(1) },
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	ds := sess.(*daemonSession)

	select {
	case msg := <-authErrCh:
		if msg == "" {
			t.Fatal("expected non-empty auth error message")
		}
	case <-time.After(5 * time.Second):
		_ = sess.Disconnect()
		t.Fatal("timed out waiting for OnAuthError")
	}

	_ = sess.Disconnect()
	select {
	case <-ds.recvDone:
	case <-time.After(3 * time.Second):
		t.Fatal("receive goroutine leaked")
	}
	select {
	case <-ds.sendDone:
	case <-time.After(3 * time.Second):
		t.Fatal("send goroutine leaked")
	}
	if got := discCount.Load(); got != 0 {
		t.Fatalf("OnDisconnected fired %d times on auth error, want 0", got)
	}
}

type fakeSessionSender struct {
	sendFn       func(*services.DaemonEvent) error
	closeReqCnt  atomic.Int32
	sentControls atomic.Int32
}

func (f *fakeSessionSender) Send(ev *services.DaemonEvent) error {
	if f.sendFn != nil {
		return f.sendFn(ev)
	}
	if isControlPlaneEvent(ev) {
		f.sentControls.Add(1)
	}
	return nil
}

func (f *fakeSessionSender) CloseRequest() error {
	f.closeReqCnt.Add(1)
	return nil
}

func TestRunSendLoop_ErrorHandlingAndTeardown(t *testing.T) {
	// 1. Marshal send error skips the bad control event, decrements controlPending, and continues.
	t.Run("marshal error skips bad event and continues", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		q := newEgressMux()
		sess := &daemonSession{
			connected: true,
			cancel:    cancel,
			queue:     q,
			recvDone:  make(chan struct{}),
			sendDone:  make(chan struct{}),
		}
		var calls atomic.Int32
		secondSent := make(chan struct{}, 1)
		sender := &fakeSessionSender{
			sendFn: func(_ *services.DaemonEvent) error {
				if calls.Add(1) == 1 {
					return errors.New("proto: invalid UTF-8")
				}
				select {
				case secondSent <- struct{}{}:
				default:
				}
				return nil
			},
		}
		go sess.runSendLoop(ctx, sender, StartSessionOptions{})

		q.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: "bad-utf8", Success: true},
			},
		})
		q.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: "good-next", Success: true},
			},
		})

		select {
		case <-secondSent:
		case <-time.After(2 * time.Second):
			_ = sess.Disconnect()
			t.Fatal("send loop did not continue after marshal error")
		}
		_ = sess.Disconnect()
		<-sess.sendDone
		if got := q.controlPending(); got != 0 {
			t.Fatalf("controlPending = %d, want 0", got)
		}
	})

	// 2. Non-EOF transport error tears down session and fires OnDisconnected once.
	t.Run("transport error notifies disconnect and tears down", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		q := newEgressMux()
		var unbindCalls atomic.Int32
		sess := &daemonSession{
			connected: true,
			cancel:    cancel,
			unbind:    func() { unbindCalls.Add(1) },
			queue:     q,
			recvDone:  make(chan struct{}),
			sendDone:  make(chan struct{}),
		}
		sender := &fakeSessionSender{
			sendFn: func(_ *services.DaemonEvent) error {
				return errors.New("connection reset by peer")
			},
		}
		discCh := make(chan string, 2)
		go sess.runSendLoop(ctx, sender, StartSessionOptions{
			OnDisconnected: func(reason string) { discCh <- reason },
		})

		q.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: "c-reset", Success: true},
			},
		})

		select {
		case reason := <-discCh:
			if reason != "connection reset by peer" {
				t.Fatalf("disconnect reason = %q", reason)
			}
		case <-time.After(2 * time.Second):
			_ = sess.Disconnect()
			t.Fatal("timed out waiting for OnDisconnected on send transport error")
		}
		<-sess.sendDone
		// Subsequent Disconnect() must be idempotent and never panic.
		_ = sess.Disconnect()
		if unbindCalls.Load() != 1 || sender.closeReqCnt.Load() != 1 {
			t.Fatalf("unbind=%d closeReq=%d, want 1/1", unbindCalls.Load(), sender.closeReqCnt.Load())
		}
	})

	// 3. Send error after explicit Disconnect/abort exits silently without firing OnDisconnected.
	t.Run("send error when aborted does not notify disconnect", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		q := newEgressMux()
		sess := &daemonSession{
			connected: true,
			cancel:    cancel,
			queue:     q,
			recvDone:  make(chan struct{}),
			sendDone:  make(chan struct{}),
		}
		var discCalls atomic.Int32
		sender := &fakeSessionSender{
			sendFn: func(_ *services.DaemonEvent) error {
				sess.markAborted()
				return errors.New("stream canceled")
			},
		}
		go sess.runSendLoop(ctx, sender, StartSessionOptions{
			OnDisconnected: func(_ string) { discCalls.Add(1) },
		})
		q.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_Heartbeat{Heartbeat: &cloudv2.NodeHeartbeat{NodeId: "n"}},
		})
		<-sess.sendDone
		_ = sess.Disconnect()
		if discCalls.Load() != 0 {
			t.Fatalf("OnDisconnected fired %d times after abort, want 0", discCalls.Load())
		}
	})

	// 4. Send io.EOF defers to recvDone when receive loop exits cleanly within grace window.
	t.Run("send io.EOF defers to receive loop exit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		q := newEgressMux()
		recvDone := make(chan struct{})
		sess := &daemonSession{
			connected: true,
			cancel:    cancel,
			queue:     q,
			recvDone:  recvDone,
			sendDone:  make(chan struct{}),
		}
		var discCalls atomic.Int32
		sender := &fakeSessionSender{
			sendFn: func(_ *services.DaemonEvent) error {
				close(recvDone)
				return io.EOF
			},
		}
		go sess.runSendLoop(ctx, sender, StartSessionOptions{
			OnDisconnected: func(_ string) { discCalls.Add(1) },
		})
		q.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_Heartbeat{Heartbeat: &cloudv2.NodeHeartbeat{NodeId: "n"}},
		})
		<-sess.sendDone
		_ = sess.Disconnect()
		if discCalls.Load() != 0 {
			t.Fatalf("OnDisconnected fired %d times when recvDone closed, want 0", discCalls.Load())
		}
	})
}
