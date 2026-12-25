package admin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
	"github.com/Aelion-Solutions/aelion-cloud/pkg/updater/sdnotify"
)

const adminTokenHeader = "X-Aelion-Admin-Token"

// Server exposes a localhost-only admin HTTP API for live daemon status.
type Server struct {
	mu              sync.RWMutex
	status          RuntimeStatus
	startedAt       time.Time
	bind            ParsedBind
	listener        net.Listener
	http            *http.Server
	token           string
	tokenPath       string
	onShutdown      func()
	shutdown        bool
	callbackInvoked bool
	serving         atomic.Bool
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
	tok, err := generateAdminToken()
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("generate admin token: %w", err)
	}
	tokPath := tokenPathForBind(s.bind)
	if err := os.MkdirAll(filepath.Dir(tokPath), fsperm.Dir); err != nil {
		_ = ln.Close()
		return fmt.Errorf("create admin token dir: %w", err)
	}
	if err := fsperm.WriteFilePrivate(tokPath, []byte(tok+"\n")); err != nil {
		_ = ln.Close()
		return fmt.Errorf("write admin token: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/shutdown", s.handleShutdown)

	s.mu.Lock()
	s.token = tok
	s.tokenPath = tokPath
	s.listener = ln
	s.http = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.serving.Store(true)
	s.mu.Unlock()

	go func() {
		defer s.serving.Store(false)
		_ = s.http.Serve(ln)
	}()
	return nil
}

// Stop shuts down the admin server and removes the unix socket and token file if present.
func (s *Server) Stop() {
	s.mu.Lock()
	s.serving.Store(false)
	httpSrv := s.http
	ln := s.listener
	tokPath := s.tokenPath
	s.listener = nil
	s.token = ""
	s.tokenPath = ""
	s.mu.Unlock()

	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = httpSrv.Shutdown(ctx)
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
	if s.bind.SocketPath != "" {
		_ = os.Remove(s.bind.SocketPath)
	}
	if tokPath != "" {
		_ = os.Remove(tokPath)
	}
}

// SocketPath returns the unix socket path when bound via unix, else empty.
func (s *Server) SocketPath() string {
	return s.bind.SocketPath
}

// TokenPath returns the on-disk path of the per-boot admin bearer token.
func (s *Server) TokenPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tokenPath
}

// Token returns the current per-boot admin bearer token.
func (s *Server) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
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

// CheckLiveness verifies that the local admin server is actively serving and
// its internal mutex is responsive within ctx. It intentionally does not
// require an active panel RPC connection so panel outages never trigger daemon
// watchdog restarts.
func (s *Server) CheckLiveness(ctx context.Context) error {
	if s == nil {
		return errors.New("admin server is nil")
	}
	if err := sdnotify.CheckRWMutex(ctx, &s.mu); err != nil {
		return fmt.Errorf("admin server lock: %w", err)
	}
	if !s.serving.Load() {
		return errors.New("admin server is not listening")
	}
	return nil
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
	if hasBrowserCSRFHeaders(r) {
		http.Error(w, "browser cross-origin requests are forbidden", http.StatusForbidden)
		return
	}
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		http.Error(w, "content-type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	if !s.authorizeRequest(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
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

func (s *Server) authorizeRequest(r *http.Request) bool {
	s.mu.RLock()
	expected := s.token
	s.mu.RUnlock()
	if expected == "" {
		return false
	}
	provided := extractAdminToken(r)
	if provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func extractAdminToken(r *http.Request) string {
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); authz != "" {
		if len(authz) > len("Bearer ") && strings.EqualFold(authz[:len("Bearer ")], "Bearer ") {
			return strings.TrimSpace(authz[len("Bearer "):])
		}
	}
	return strings.TrimSpace(r.Header.Get(adminTokenHeader))
}

func hasBrowserCSRFHeaders(r *http.Request) bool {
	return strings.TrimSpace(r.Header.Get("Origin")) != "" ||
		strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")) != ""
}

func isJSONContentType(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return false
	}
	mt, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(mt, "application/json")
}

func generateAdminToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func tokenPathForBind(bind ParsedBind) string {
	if bind.Network == "unix" && bind.SocketPath != "" {
		if filepath.Base(bind.SocketPath) == "admin.sock" {
			return filepath.Join(filepath.Dir(bind.SocketPath), "admin.token")
		}
		return bind.SocketPath + ".token"
	}
	return paths.AdminTokenPath()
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
