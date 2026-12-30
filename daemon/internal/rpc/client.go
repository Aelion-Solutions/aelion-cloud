package rpc

//UNTESTED: The Connect/Disconnect/stream lifecycle requires a live backend server.
// Testable with connectrpc test harness or by extracting transport behind an interface.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"golang.org/x/net/http2"
)

type Session interface {
	Disconnect() error
	IsConnected() bool
	// FlushControl waits until buffered control-plane events are drained (or ctx done).
	FlushControl(ctx context.Context) error
}

type StartSessionOptions struct {
	OnConnected    func()
	OnDisconnected func(reason string)
	OnAuthError    func(message string)
	// OnHealthy fires at most once per session when the first valid frame
	// arrives from the panel, proving the stream is actually established.
	OnHealthy func()
}

// RPCBaseURL resolves the daemon RPC endpoint from env and the panel URL.
// HTTPS uses {origin}/rpc. HTTP uses the same host and port as the panel
// unless AELION_RPC_HTTP2_PORT is set as a rare override.
func RPCBaseURL(backendURL string) string {
	if explicit := strings.TrimSpace(os.Getenv("AELION_RPC_URL")); explicit != "" {
		return strings.TrimRight(explicit, "/")
	}
	backendURL = strings.TrimRight(backendURL, "/")
	if backendURL == "" {
		backendURL = "http://localhost:8080"
	}
	u := backendURL
	if strings.HasPrefix(u, "https://") {
		if idx := strings.Index(u[8:], "/"); idx >= 0 {
			u = u[:8+idx]
		}
		return u + "/rpc"
	}
	if port := strings.TrimSpace(os.Getenv("AELION_RPC_HTTP2_PORT")); port != "" && strings.HasPrefix(u, "http://") {
		host := strings.TrimPrefix(u, "http://")
		if slash := strings.Index(host, "/"); slash >= 0 {
			host = host[:slash]
		}
		if colon := strings.LastIndex(host, ":"); colon >= 0 {
			host = host[:colon]
		}
		return fmt.Sprintf("http://%s:%s/rpc", host, port)
	}
	if strings.HasPrefix(u, "http://") {
		if idx := strings.Index(u[7:], "/"); idx >= 0 {
			u = u[:7+idx]
		}
		return u + "/rpc"
	}
	return u + "/rpc"
}

type authInterceptor struct {
	nodeID     string
	privateKey string
}

func (a *authInterceptor) setHeaders(h http.Header) error {
	ch, err := auth.CreateAuthChallenge(a.nodeID, a.privateKey)
	if err != nil {
		return err
	}
	h.Set("x-node-id", a.nodeID)
	h.Set("x-challenge", ch.Challenge)
	h.Set("x-signature", ch.Signature)
	h.Set("x-timestamp", strconv.FormatInt(ch.Timestamp, 10))
	h.Set("x-daemon-version", version.Version)
	return nil
}

func (a *authInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := a.setHeaders(req.Header()); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (a *authInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		_ = a.setHeaders(conn.RequestHeader())
		return conn
	}
}

func (a *authInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

const (
	rpcDialTimeout       = 15 * time.Second
	rpcTCPKeepAlive      = 30 * time.Second
	rpcTLSHandshakeLimit = 15 * time.Second
	rpcH2ReadIdleTimeout = 30 * time.Second
	rpcH2PingTimeout     = 15 * time.Second
)

func rpcDialer() *net.Dialer {
	return &net.Dialer{
		Timeout:   rpcDialTimeout,
		KeepAlive: rpcTCPKeepAlive,
	}
}

func loadRPCCAPool(caPath string) (*x509.CertPool, error) {
	data, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read AELION_RPC_TLS_CA %q: %w", caPath, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("parse AELION_RPC_TLS_CA %q: no valid certificates found", caPath)
	}
	return pool, nil
}

func buildRPCTLSConfig() (*tls.Config, error) {
	caPath := strings.TrimSpace(os.Getenv("AELION_RPC_TLS_CA"))
	insecure := os.Getenv("AELION_RPC_TLS_INSECURE") == "true"
	if caPath == "" && !insecure {
		return nil, nil
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	var caErr error
	if caPath != "" {
		pool, err := loadRPCCAPool(caPath)
		if err != nil {
			caErr = err
		} else {
			tlsCfg.RootCAs = pool
		}
	}
	if insecure {
		tlsCfg.InsecureSkipVerify = true
		log.Warn("TLS certificate verification disabled via AELION_RPC_TLS_INSECURE - do not use in production")
		return tlsCfg, nil
	}
	if caErr != nil {
		// Fail closed with an empty root pool so callers cannot silently fall back to system CAs.
		tlsCfg.RootCAs = x509.NewCertPool()
		return tlsCfg, caErr
	}
	return tlsCfg, nil
}

func newTemplateHTTPClient(timeout time.Duration) (*http.Client, error) {
	dialer := rpcDialer()
	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: rpcTLSHandshakeLimit,
	}
	tlsCfg, err := buildRPCTLSConfig()
	if err != nil {
		return nil, err
	}
	if tlsCfg != nil {
		transport.TLSClientConfig = tlsCfg
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func newHTTPClient(baseURL string) *http.Client {
	dialer := rpcDialer()
	if strings.HasPrefix(baseURL, "https://") {
		transport := &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: rpcTLSHandshakeLimit,
		}
		tlsCfg, err := buildRPCTLSConfig()
		if err != nil {
			log.Error("failed to load configured RPC TLS CA; failing closed", "error", err)
		}
		if tlsCfg != nil {
			transport.TLSClientConfig = tlsCfg
		}
		if h2t, err := http2.ConfigureTransports(transport); err == nil && h2t != nil {
			h2t.ReadIdleTimeout = rpcH2ReadIdleTimeout
			h2t.PingTimeout = rpcH2PingTimeout
		}
		return &http.Client{Transport: transport}
	}
	return &http.Client{
		Transport: &http2.Transport{
			AllowHTTP:       true,
			ReadIdleTimeout: rpcH2ReadIdleTimeout,
			PingTimeout:     rpcH2PingTimeout,
			DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			},
		},
	}
}

func NewDaemonClient(nodeID, privateKey, backendURL string) cloudv2connect.DaemonServiceClient {
	baseURL := RPCBaseURL(backendURL)
	client := newHTTPClient(baseURL)
	interceptor := &authInterceptor{nodeID: nodeID, privateKey: privateKey}
	return cloudv2connect.NewDaemonServiceClient(client, baseURL, connect.WithInterceptors(interceptor))
}

type eventQueue struct {
	ch           chan *services.DaemonEvent
	done         chan struct{}
	closeOnce    sync.Once
	name         string
	droppedTotal atomic.Uint64
}

func newEventQueue(name string, capacity int) *eventQueue {
	if capacity < 1 {
		capacity = 1
	}
	return &eventQueue{ch: make(chan *services.DaemonEvent, capacity), done: make(chan struct{}), name: name}
}

func (q *eventQueue) isClosed() bool {
	select {
	case <-q.done:
		return true
	default:
		return false
	}
}

// pushDroppable drops the oldest event when full (telemetry only).
// Returns true if enqueued, false if the queue is closed.
func (q *eventQueue) pushDroppable(ev *services.DaemonEvent) bool {
	for {
		if q.isClosed() {
			return false
		}
		select {
		case q.ch <- ev:
			return true
		default:
			select {
			case dropped := <-q.ch:
				total := q.droppedTotal.Add(1)
				log.Warn("event queue full, dropping event",
					"kind", q.name,
					"droppedTotal", total,
					"droppedEvent", eventKind(dropped),
				)
			default:
			}
		}
	}
}

// pushBlocking never drops (control plane). Blocks until the drain loop frees
// space or the queue is shut down, so a dead send loop cannot stall handlers.
// Returns true if enqueued, false if the queue is closed.
func (q *eventQueue) pushBlocking(ev *services.DaemonEvent) bool {
	if q.isClosed() {
		return false
	}
	select {
	case q.ch <- ev:
		return true
	case <-q.done:
		return false
	}
}

func (q *eventQueue) close() {
	q.closeOnce.Do(func() {
		close(q.done)
	})
}

func (q *eventQueue) buffered() int {
	return len(q.ch)
}

// egressMux prefers control events over telemetry when draining to the stream.
type egressMux struct {
	control   *eventQueue
	telemetry *eventQueue
	// controlOutstanding counts control-plane events accepted for send but not
	// yet finished stream.Send (queued + in-flight). FlushControl waits on this
	// so Disconnect cannot cancel a Send after the channel looks empty.
	controlOutstanding atomic.Int32
}

func newEgressMux() *egressMux {
	return &egressMux{
		control:   newEventQueue("control", 256),
		telemetry: newEventQueue("telemetry", 256),
	}
}

func isControlPlaneEvent(ev *services.DaemonEvent) bool {
	if ev == nil {
		return false
	}
	switch ev.Event.(type) {
	case *services.DaemonEvent_ControlResponse,
		*services.DaemonEvent_ServerStatusChanged,
		*services.DaemonEvent_ProvisionProgress,
		*services.DaemonEvent_TemplateSyncProgress,
		*services.DaemonEvent_TemplateApplyProgress:
		return true
	default:
		return false
	}
}

var daemonEventKinds = map[reflect.Type]string{
	reflect.TypeOf((*services.DaemonEvent_ControlResponse)(nil)).Elem():       "control_response",
	reflect.TypeOf((*services.DaemonEvent_ServerStatusChanged)(nil)).Elem():   "server_status_changed",
	reflect.TypeOf((*services.DaemonEvent_ServerStats)(nil)).Elem():           "server_stats",
	reflect.TypeOf((*services.DaemonEvent_ConsoleOutput)(nil)).Elem():         "console",
	reflect.TypeOf((*services.DaemonEvent_ConsoleOutputBatch)(nil)).Elem():    "console",
	reflect.TypeOf((*services.DaemonEvent_Heartbeat)(nil)).Elem():             "heartbeat",
	reflect.TypeOf((*services.DaemonEvent_HardwareUpdate)(nil)).Elem():        "hardware_update",
	reflect.TypeOf((*services.DaemonEvent_ProvisionProgress)(nil)).Elem():     "provision_progress",
	reflect.TypeOf((*services.DaemonEvent_TemplateSyncProgress)(nil)).Elem():  "template_sync_progress",
	reflect.TypeOf((*services.DaemonEvent_TemplateApplyProgress)(nil)).Elem(): "template_apply_progress",
}

func eventKind(ev *services.DaemonEvent) string {
	if ev == nil || ev.Event == nil {
		return "nil"
	}
	if kind, ok := daemonEventKinds[reflect.TypeOf(ev.Event)]; ok {
		return kind
	}
	return "other"
}

func (m *egressMux) push(ev *services.DaemonEvent) {
	if isControlPlaneEvent(ev) {
		m.controlOutstanding.Add(1)
		if !m.control.pushBlocking(ev) {
			m.controlOutstanding.Add(-1)
		}
		return
	}
	m.telemetry.pushDroppable(ev)
}

func (m *egressMux) noteControlSent() {
	m.controlOutstanding.Add(-1)
}

func (m *egressMux) controlPending() int {
	return int(m.controlOutstanding.Load())
}

func (m *egressMux) close() {
	m.control.close()
	m.telemetry.close()
}

func recvOrCanceled(ev *services.DaemonEvent, ok bool) (*services.DaemonEvent, error) {
	if !ok {
		return nil, context.Canceled
	}
	return ev, nil
}

func (m *egressMux) next(ctx context.Context) (*services.DaemonEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.control.isClosed() || m.telemetry.isClosed() {
		return nil, context.Canceled
	}
	select {
	case ev, ok := <-m.control.ch:
		return recvOrCanceled(ev, ok)
	default:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-m.control.done:
		return nil, context.Canceled
	case <-m.telemetry.done:
		return nil, context.Canceled
	case ev, ok := <-m.control.ch:
		return recvOrCanceled(ev, ok)
	case ev, ok := <-m.telemetry.ch:
		return recvOrCanceled(ev, ok)
	}
}

var sendEOFGrace = 2 * time.Second

type daemonSession struct {
	mu                 sync.Mutex
	connected          bool
	aborted            bool
	disconnectNotified bool
	cancel             context.CancelFunc
	queue              *egressMux
	unbind             func()
	teardownOnce       sync.Once
	connectOnce        sync.Once
	healthyOnce        sync.Once
	settleOnce         sync.Once
	recvDone           chan struct{}
	sendDone           chan struct{}
}

func (s *daemonSession) markConnected(fn func()) {
	s.mu.Lock()
	if s.aborted {
		s.mu.Unlock()
		return
	}
	s.connected = true
	s.mu.Unlock()
	if fn != nil {
		s.connectOnce.Do(fn)
	}
}

func (s *daemonSession) markHealthy(fn func()) {
	if fn == nil {
		return
	}
	s.healthyOnce.Do(fn)
}

// sessionSettleDelay leaves the panel time to start the servers of a freshly
// started daemon. A session lost before that does not count as a connection.
var sessionSettleDelay = 2 * time.Minute

// wasConnected is true once a session of this process outlived sessionSettleDelay.
var wasConnected atomic.Bool

func (s *daemonSession) markSettled() {
	s.settleOnce.Do(func() {
		time.AfterFunc(sessionSettleDelay, func() {
			if s.IsConnected() {
				wasConnected.Store(true)
			}
		})
	})
}

func (s *daemonSession) IsConnected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connected && !s.aborted
}

func (s *daemonSession) isAborted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aborted
}

func (s *daemonSession) markAborted() {
	s.mu.Lock()
	s.aborted = true
	s.connected = false
	s.mu.Unlock()
}

func (s *daemonSession) teardown() {
	s.teardownOnce.Do(func() {
		s.mu.Lock()
		cancel := s.cancel
		unbind := s.unbind
		s.cancel = nil
		s.unbind = nil
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		if s.queue != nil {
			s.queue.close()
		}
		if unbind != nil {
			unbind()
		}
	})
}

func (s *daemonSession) handleTransportError(err error, opts StartSessionOptions) {
	s.mu.Lock()
	alreadyHandled := s.aborted || s.disconnectNotified
	s.connected = false
	if !alreadyHandled {
		s.disconnectNotified = true
	}
	s.mu.Unlock()

	s.teardown()
	if !alreadyHandled {
		handleDisconnect(err, opts)
	}
}

func (s *daemonSession) Disconnect() error {
	s.markAborted()
	s.teardown()
	return nil
}

func (s *daemonSession) FlushControl(ctx context.Context) error {
	if s.queue == nil {
		return nil
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if s.queue.controlPending() == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.queue.control.done:
			return context.Canceled
		case <-ticker.C:
		}
	}
}

func isMarshalSendError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "invalid utf-8") || strings.Contains(msg, "marshal message")
}

func (s *daemonSession) waitReceiveExit(grace time.Duration) bool {
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-s.recvDone:
		return true
	case <-timer.C:
		return false
	}
}

func (s *daemonSession) runReceiveLoop(
	ctx context.Context,
	stream *connect.BidiStreamForClient[services.DaemonEvent, services.ControlEvent],
	nodeID, privateKey, backendURL string,
	controlSem chan struct{},
	opts StartSessionOptions,
) {
	defer close(s.recvDone)
	for {
		ev, err := stream.Receive()
		if err != nil {
			s.handleTransportError(err, opts)
			return
		}
		s.markConnected(opts.OnConnected)
		s.markSettled()
		s.markHealthy(opts.OnHealthy)
		dispatchCtx := &DispatchContext{
			NodeID: nodeID, PrivateKey: privateKey, BackendURL: backendURL,
			Push: s.queue.push,
			OnAuthRevoked: func(reason string) {
				s.markAborted()
				if opts.OnAuthError != nil {
					opts.OnAuthError(reason)
				}
				go func() {
					_ = s.Disconnect()
				}()
			},
		}
		select {
		case controlSem <- struct{}{}:
		case <-ctx.Done():
			return
		}
		go func(e *services.ControlEvent) {
			defer func() { <-controlSem }()
			if err := HandleControlEvent(ctx, e, dispatchCtx); err != nil {
				log.Error("control event handler failed", "error", err)
			}
		}(ev)
	}
}

type sessionSender interface {
	Send(*services.DaemonEvent) error
	CloseRequest() error
}

func (s *daemonSession) runSendLoop(
	ctx context.Context,
	stream sessionSender,
	opts StartSessionOptions,
) {
	defer close(s.sendDone)
	for {
		ev, err := s.queue.next(ctx)
		if err != nil {
			_ = stream.CloseRequest()
			return
		}
		control := isControlPlaneEvent(ev)
		if err := stream.Send(ev); err != nil {
			if control {
				s.queue.noteControlSent()
			}
			// Marshal failures (e.g. invalid UTF-8 in a console line) must not
			// tear down the whole RPC session - skip the bad event and continue.
			if isMarshalSendError(err) {
				log.Error("skipping unmarshallable daemon event", "error", err)
				continue
			}
			_ = stream.CloseRequest()
			if s.isAborted() || ctx.Err() != nil {
				return
			}
			log.Error("failed to send daemon event", "error", err)
			// Connect-RPC Send returns io.EOF when the server closes the stream;
			// the typed connect.Error arrives via stream.Receive(). Give the
			// receive loop a brief window to report the exact error before tearing down.
			if errors.Is(err, io.EOF) && s.waitReceiveExit(sendEOFGrace) {
				return
			}
			s.handleTransportError(err, opts)
			return
		}
		if control {
			s.queue.noteControlSent()
		}
	}
}

// StartSession opens the bidirectional Connect-RPC session.
func StartSession(nodeID, privateKey, backendURL string, opts StartSessionOptions) (Session, error) {
	rpcURL := RPCBaseURL(backendURL)
	label := "HTTP/2 h2c"
	if strings.HasPrefix(rpcURL, "https://") {
		label = "HTTP/2 TLS"
	}
	log.Info("opening daemon RPC session", "rpcUrl", rpcURL, "transport", label)

	client := NewDaemonClient(nodeID, privateKey, backendURL)
	queue := newEgressMux()
	ctx, cancel := context.WithCancel(context.Background())

	const maxConcurrentControlHandlers = 16
	controlSem := make(chan struct{}, maxConcurrentControlHandlers)

	sess := &daemonSession{
		cancel:    cancel,
		queue:     queue,
		connected: false,
		recvDone:  make(chan struct{}),
		sendDone:  make(chan struct{}),
	}
	baseUnbind := bindServiceEvents(nodeID, queue.push)
	sftpsvc.Default.SetLoginReporter(func(username string) {
		queue.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_SftpLogin{
				SftpLogin: &cloudv2.SftpLoginEvent{Username: username},
			},
		})
	})
	sess.unbind = func() {
		baseUnbind()
		sftpsvc.Default.SetLoginReporter(nil)
	}

	stream := client.Session(ctx)
	go sess.runReceiveLoop(ctx, stream, nodeID, privateKey, backendURL, controlSem, opts)
	go sess.runSendLoop(ctx, stream, opts)

	// Fixed for the whole session, so a sync the panel repeats sees the same value.
	reconnected := wasConnected.Load()
	sendHeartbeat(nodeID, reconnected, queue.push)
	startHeartbeat(ctx, nodeID, reconnected, queue.push)
	startHardwareUpdates(ctx, queue.push)

	return sess, nil
}

func handleDisconnect(err error, opts StartSessionOptions) {
	if cerr, ok := err.(*connect.Error); ok {
		code := cerr.Code()
		msg := strings.ToLower(cerr.Message())
		if code == connect.CodeUnauthenticated || code == connect.CodePermissionDenied ||
			strings.Contains(msg, "authentication") || strings.Contains(msg, "unauthorized") ||
			strings.Contains(msg, "invalid signature") || strings.Contains(msg, "node not registered") {
			if opts.OnAuthError != nil {
				opts.OnAuthError(cerr.Message())
			}
			return
		}
		if strings.Contains(msg, "locked") {
			if opts.OnDisconnected != nil {
				opts.OnDisconnected("locked")
			}
			return
		}
	}
	reason := err.Error()
	log.Error("RPC session error", "error", err)
	if opts.OnDisconnected != nil {
		opts.OnDisconnected(reason)
	}
}

func startHeartbeat(ctx context.Context, nodeID string, reconnected bool, push func(*services.DaemonEvent)) {
	interval := time.Duration(config.C.Heartbeat.Interval) * time.Millisecond
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sendHeartbeat(nodeID, reconnected, push)
			}
		}
	}()
}

func startHardwareUpdates(ctx context.Context, push func(*services.DaemonEvent)) {
	go func() {
		if hw, err := collectHardwareInfo(); err == nil {
			pushHardwareUpdate(push, hw)
		}
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if hw, err := collectHardwareInfo(); err == nil {
					pushHardwareUpdate(push, hw)
				}
			}
		}
	}()
}
