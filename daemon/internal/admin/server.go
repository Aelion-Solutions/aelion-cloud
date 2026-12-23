package admin

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
)

// Server exposes a localhost-only admin HTTP API for live daemon status.
type Server struct {
	mu              sync.RWMutex
	status          RuntimeStatus
	startedAt       time.Time
	bind            ParsedBind
	listener        net.Listener
	http            *http.Server
	onShutdown      func()
	shutdown        bool
	callbackInvoked bool
}

// NewServer creates an admin server; call Start to listen.
func NewServer(bind string, initial RuntimeStatus) (*Server, error) {
	parsed, err := ParseBind(bind)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if initial.StartedAt == "" {
		initial.StartedAt = now.Format(time.RFC3339)
	}
	if initial.Version == "" {
		initial.Version = version.Version
	}
	if initial.PID == 0 {
		initial.PID = os.Getpid()
	}
	if initial.RpcStatus == "" {
		initial.RpcStatus = RpcStatusDisconnected
	}
	return &Server{
		bind:      parsed,
		status:    initial,
		startedAt: now,
	}, nil
}

// Start listens and serves admin routes in a background goroutine.
func (s *Server) Start() error {
	if s.listener != nil {
		return nil
	}
	if s.bind.Network == "unix" {
		if err := os.MkdirAll(dirOf(s.bind.SocketPath), fsperm.Dir); err != nil {
			return err
		}
		fsperm.ChmodDir(dirOf(s.bind.SocketPath))
		_ = os.Remove(s.bind.SocketPath)
	}
	ln, err := net.Listen(s.bind.Network, s.bind.Address)
	if err != nil {
		return err
	}
	if s.bind.Network == "unix" {
		_ = os.Chmod(s.bind.SocketPath, fsperm.Socket)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/shutdown", s.handleShutdown)
	s.listener = ln
	s.http = &http.Server{Handler: mux}
	go func() {
		_ = s.http.Serve(ln)
	}()
	return nil
}

// Stop shuts down the admin server and removes a unix socket file if present.
func (s *Server) Stop() {
	if s.http != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.http.Shutdown(ctx)
		cancel()
	}
	if s.listener != nil {
		_ = s.listener.Close()
		s.listener = nil
	}
	if s.bind.SocketPath != "" {
		_ = os.Remove(s.bind.SocketPath)
	}
}

// SocketPath returns the unix socket path when bound via unix, else empty.
func (s *Server) SocketPath() string {
	return s.bind.SocketPath
}

// SetRpcStatus updates the RPC session state.
func (s *Server) SetRpcStatus(st RpcStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.RpcStatus = st
}

// SetOnShutdown registers the callback invoked by POST /shutdown (typically context cancel).
// If a shutdown was already requested before the callback was registered (a race between
// the admin listener accepting requests and the daemon wiring up cancel), the newly
// registered callback is invoked immediately so graceful shutdown still proceeds.
func (s *Server) SetOnShutdown(fn func()) {
	s.mu.Lock()
	s.onShutdown = fn
	pending := s.shutdown && !s.callbackInvoked && fn != nil
	if pending {
		s.callbackInvoked = true
	}
	s.mu.Unlock()
	if pending {
		go fn()
	}
}

// Update applies a partial status update under the write lock.
func (s *Server) Update(fn func(*RuntimeStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.status)
}

func (s *Server) snapshot() RuntimeStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.status
	out.UptimeSec = int64(time.Since(s.startedAt).Seconds())
	return out
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	st := s.snapshot()
	ok := st.RpcStatus == RpcStatusConnected
	resp := HealthResponse{OK: ok, RPC: st.RpcStatus}
	code := http.StatusOK
	if !ok {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.snapshot())
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.mu.Lock()
	already := s.shutdown
	var cb func()
	if !already {
		s.shutdown = true
		s.status.RpcStatus = RpcStatusShutdown
		s.status.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
		s.status.LastError = "shutdown"
		cb = s.onShutdown
		if cb != nil {
			s.callbackInvoked = true
		}
	}
	s.mu.Unlock()

	if already {
		writeJSON(w, http.StatusOK, ShutdownResponse{OK: true, Status: "shutdown"})
		return
	}
	if cb != nil {
		go cb()
	}
	writeJSON(w, http.StatusAccepted, ShutdownResponse{OK: true, Status: "shutdown"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			return path[:i]
		}
	}
	return "."
}
