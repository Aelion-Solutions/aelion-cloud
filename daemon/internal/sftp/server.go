package sftp

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const maxConcurrentSessions = 32

// Tunable connection hardening defaults (overridable in unit tests).
var (
	sshHandshakeTimeout  = 15 * time.Second
	sftpIdleTimeout      = 5 * time.Minute
	acceptBackoffMin     = 5 * time.Millisecond
	acceptBackoffMax     = 1 * time.Second
	maxPerIPConns        = 16
	maxChannelsPerConn   = 4
	maxAuthFailuresPerIP = 10
	authFailureWindow    = 1 * time.Minute
	maxTrackedAuthIPs    = 4096
)

// Jail is one server folder in a user's virtual SFTP root.
type Jail struct {
	ServerID string
	Folder   string
	Writable bool
}

// Account is a virtual SFTP login with one or more server jails.
type Account struct {
	Username     string
	PasswordHash string
	Enabled      bool
	Jails        []Jail
}

// Status is reported on node heartbeats.
type Status struct {
	Enabled     bool
	Listening   bool
	Port        int32
	PublicIP    string
	Fingerprint string
}

type authFailureRecord struct {
	count       int
	windowStart time.Time
}

// Server is the one-per-daemon SFTP listener.
type Server struct {
	mu             sync.RWMutex
	accounts       map[string]Account
	listener       net.Listener
	stopCh         chan struct{}
	sshConfig      *ssh.ServerConfig
	hostKey        ssh.Signer
	fingerprint    string
	bindHost       string // empty in production (all interfaces); loopback in tests
	running        atomic.Bool
	sessions       atomic.Int32
	activeChannels atomic.Int32
	loginFn        func(username string)
	pendingConns   map[net.Conn]struct{}
	activeConns    map[*ssh.ServerConn]string
	perIPConns     map[string]int
	authFailures   map[string]authFailureRecord
}

// Default is the process-wide SFTP server.
var Default = &Server{
	accounts: make(map[string]Account),
}

// HashPassword hashes a plaintext password for storage/comparison (sha256 hex).
func HashPassword(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Server) SetLoginReporter(fn func(username string)) {
	s.mu.Lock()
	s.loginFn = fn
	s.mu.Unlock()
}

func (s *Server) reportLogin(username string) {
	s.mu.RLock()
	fn := s.loginFn
	s.mu.RUnlock()
	if fn != nil {
		fn(username)
	}
}

// Start begins listening when AELION_SFTP_ENABLED is true.
func (s *Server) Start() error {
	if !config.C.SFTP.Enabled {
		log.Info("SFTP listener disabled")
		return nil
	}
	hostKey, err := loadOrCreateHostKey(filepath.Join(paths.DataDir(), "sftp_host_key"))
	if err != nil {
		return fmt.Errorf("sftp host key: %w", err)
	}
	s.hostKey = hostKey
	s.fingerprint = ssh.FingerprintSHA256(hostKey.PublicKey())

	cfg := &ssh.ServerConfig{
		PasswordCallback: s.passwordCallback,
		NoClientAuth:     false,
		MaxAuthTries:     3,
	}
	cfg.AddHostKey(hostKey)
	s.sshConfig = cfg

	addr := fmt.Sprintf("%s:%d", s.bindHost, config.C.SFTP.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("sftp listen %s: %w", addr, err)
	}
	stopCh := make(chan struct{})
	s.mu.Lock()
	s.listener = ln
	s.stopCh = stopCh
	if s.accounts == nil {
		s.accounts = make(map[string]Account)
	}
	if s.pendingConns == nil {
		s.pendingConns = make(map[net.Conn]struct{})
	}
	if s.activeConns == nil {
		s.activeConns = make(map[*ssh.ServerConn]string)
	}
	if s.perIPConns == nil {
		s.perIPConns = make(map[string]int)
	}
	if s.authFailures == nil {
		s.authFailures = make(map[string]authFailureRecord)
	}
	s.mu.Unlock()
	s.running.Store(true)
	log.Info("SFTP listener started", "port", config.C.SFTP.Port, "publicIp", config.C.PublicIP, "fingerprint", s.fingerprint)

	go s.acceptLoop(ln, stopCh)
	return nil
}

// Stop closes the listener and terminates all pending and active SFTP sessions.
func (s *Server) Stop() {
	s.running.Store(false)
	s.mu.Lock()
	ln := s.listener
	s.listener = nil
	stopCh := s.stopCh
	s.stopCh = nil

	pending := make([]net.Conn, 0, len(s.pendingConns))
	for c := range s.pendingConns {
		pending = append(pending, c)
	}
	clear(s.pendingConns)

	active := make([]*ssh.ServerConn, 0, len(s.activeConns))
	for c := range s.activeConns {
		active = append(active, c)
	}
	clear(s.activeConns)
	s.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range pending {
		_ = c.Close()
	}
	for _, c := range active {
		_ = c.Close()
	}
}

// Status returns current listener state for heartbeats.
func (s *Server) Status() Status {
	s.mu.RLock()
	fp := s.fingerprint
	s.mu.RUnlock()
	return Status{
		Enabled:     config.C.SFTP.Enabled,
		Listening:   s.running.Load(),
		Port:        int32(config.C.SFTP.Port),
		PublicIP:    config.C.PublicIP,
		Fingerprint: fp,
	}
}

func (s *Server) UpsertAccount(a Account) {
	s.mu.Lock()
	if s.accounts == nil {
		s.accounts = make(map[string]Account)
	}
	prev, existed := s.accounts[a.Username]
	s.accounts[a.Username] = a
	var toClose []*ssh.ServerConn
	if shouldTerminateSessions(existed, prev, a) {
		toClose = s.detachUserConnsLocked(a.Username)
	}
	s.mu.Unlock()

	closeSSHConns(toClose)
}

func (s *Server) RevokeAccount(username string) {
	s.mu.Lock()
	delete(s.accounts, username)
	toClose := s.detachUserConnsLocked(username)
	s.mu.Unlock()

	closeSSHConns(toClose)
}

func (s *Server) SyncAccounts(accounts []Account) {
	next := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		next[a.Username] = a
	}

	s.mu.Lock()
	prevAccounts := s.accounts
	s.accounts = next
	var toClose []*ssh.ServerConn
	for conn, username := range s.activeConns {
		nextAcct, ok := next[username]
		prevAcct, hadPrev := prevAccounts[username]
		if !ok || !nextAcct.Enabled || len(nextAcct.Jails) == 0 ||
			(hadPrev && prevAcct.PasswordHash != nextAcct.PasswordHash) {
			toClose = append(toClose, conn)
			delete(s.activeConns, conn)
		}
	}
	s.mu.Unlock()

	closeSSHConns(toClose)
}

func shouldTerminateSessions(existed bool, prev, next Account) bool {
	if !next.Enabled || len(next.Jails) == 0 {
		return true
	}
	return existed && prev.PasswordHash != next.PasswordHash
}

func (s *Server) detachUserConnsLocked(username string) []*ssh.ServerConn {
	var toClose []*ssh.ServerConn
	for conn, u := range s.activeConns {
		if u == username {
			toClose = append(toClose, conn)
			delete(s.activeConns, conn)
		}
	}
	return toClose
}

func closeSSHConns(conns []*ssh.ServerConn) {
	for _, c := range conns {
		_ = c.Close()
	}
}

func sanitizeLogField(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

func (s *Server) passwordCallback(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	remoteIP := remoteHost(conn.RemoteAddr())
	safeUser := sanitizeLogField(conn.User())
	if s.isAuthThrottled(remoteIP) {
		log.Warn("SFTP auth throttled", "username", safeUser, "remote", remoteIP)
		return nil, fmt.Errorf("too many failed authentication attempts")
	}

	acct, ok := s.Lookup(conn.User(), string(password))
	if !ok {
		s.recordAuthFailure(remoteIP)
		log.Warn("SFTP auth failed", "username", safeUser, "remote", sanitizeLogField(conn.RemoteAddr().String()))
		return nil, fmt.Errorf("invalid credentials")
	}
	s.clearAuthFailures(remoteIP)
	s.reportLogin(acct.Username)
	return &ssh.Permissions{
		Extensions: map[string]string{
			"username": conn.User(),
		},
	}, nil
}

// Lookup validates a virtual username/password.
func (s *Server) Lookup(username, password string) (Account, bool) {
	s.mu.RLock()
	acct, found := s.accounts[username]
	s.mu.RUnlock()
	if !found || !acct.Enabled || len(acct.Jails) == 0 {
		return Account{}, false
	}
	if subtle.ConstantTimeCompare([]byte(HashPassword(password)), []byte(acct.PasswordHash)) != 1 {
		return Account{}, false
	}
	return acct, true
}

func (s *Server) accountByUsername(username string) (Account, bool) {
	s.mu.RLock()
	acct, found := s.accounts[username]
	s.mu.RUnlock()
	if !found || !acct.Enabled {
		return Account{}, false
	}
	return acct, true
}

func (s *Server) acceptLoop(ln net.Listener, stopCh <-chan struct{}) {
	var tempDelay time.Duration
	for {
		conn, err := ln.Accept()
		if err != nil {
			if !s.running.Load() {
				return
			}
			if tempDelay == 0 {
				tempDelay = acceptBackoffMin
			} else {
				tempDelay *= 2
				if tempDelay > acceptBackoffMax {
					tempDelay = acceptBackoffMax
				}
			}
			log.Warn("SFTP accept error", "error", err.Error(), "backoff", tempDelay.String())
			if !sleepOrStop(tempDelay, stopCh) {
				return
			}
			continue
		}
		tempDelay = 0

		if s.sessions.Add(1) > maxConcurrentSessions {
			s.sessions.Add(-1)
			log.Warn("SFTP connection rejected: session limit", "max", maxConcurrentSessions)
			_ = conn.Close()
			continue
		}
		remoteIP := remoteHost(conn.RemoteAddr())
		if !s.tryAcquireIP(remoteIP) {
			s.sessions.Add(-1)
			log.Warn("SFTP connection rejected: per-IP limit", "remote", remoteIP, "max", maxPerIPConns)
			_ = conn.Close()
			continue
		}
		go func(c net.Conn, ip string) {
			defer s.releaseIP(ip)
			defer s.sessions.Add(-1)
			s.handleConn(c)
		}(conn, remoteIP)
	}
}

func sleepOrStop(d time.Duration, stopCh <-chan struct{}) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-stopCh:
		return false
	}
}

func (s *Server) handleConn(conn net.Conn) {
	wrapped := &idleTimeoutConn{Conn: conn}
	s.trackPending(wrapped)
	defer func() {
		s.untrackPending(wrapped)
		_ = wrapped.Close()
	}()

	if sshHandshakeTimeout > 0 {
		_ = wrapped.SetDeadline(time.Now().Add(sshHandshakeTimeout))
	}
	sshConn, chans, reqs, err := ssh.NewServerConn(wrapped, s.sshConfig)
	s.untrackPending(wrapped)
	if err != nil {
		return
	}
	defer func() {
		s.untrackActive(sshConn)
		_ = sshConn.Close()
	}()

	username := ""
	if sshConn.Permissions != nil {
		username = sshConn.Permissions.Extensions["username"]
	}
	if _, ok := s.accountByUsername(username); !ok {
		return
	}
	if !s.trackActive(sshConn, username) {
		return
	}

	// Handshake succeeded: replace handshake deadline with sliding idle timeout.
	wrapped.enableIdle(sftpIdleTimeout)
	go ssh.DiscardRequests(reqs)

	chanLimit := maxChannelsPerConn
	if chanLimit <= 0 {
		chanLimit = 1
	}
	chanSem := make(chan struct{}, chanLimit)

	for newChannel := range chans {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		select {
		case chanSem <- struct{}{}:
		default:
			log.Warn("SFTP channel rejected: per-connection channel limit", "username", sanitizeLogField(username), "max", chanLimit)
			_ = newChannel.Reject(ssh.ResourceShortage, "too many concurrent channels")
			continue
		}
		if s.activeChannels.Add(1) > maxConcurrentSessions {
			s.activeChannels.Add(-1)
			<-chanSem
			log.Warn("SFTP channel rejected: global session limit", "username", sanitizeLogField(username), "max", maxConcurrentSessions)
			_ = newChannel.Reject(ssh.ResourceShortage, "too many concurrent sessions")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			s.activeChannels.Add(-1)
			<-chanSem
			return
		}
		go func(ch ssh.Channel, chReqs <-chan *ssh.Request) {
			defer func() {
				s.activeChannels.Add(-1)
				<-chanSem
			}()
			s.serveSessionChannel(ch, chReqs, username)
		}(channel, requests)
	}
}

func (s *Server) serveSessionChannel(ch ssh.Channel, reqs <-chan *ssh.Request, username string) {
	defer func() { _ = ch.Close() }()
	for req := range reqs {
		if req.Type == "subsystem" && subsystemName(req.Payload) == "sftp" {
			_ = req.Reply(true, nil)
			handler := &sftpHandler{username: username, server: s}
			handlers := pkgsftp.Handlers{
				FileGet:  handler,
				FilePut:  handler,
				FileCmd:  handler,
				FileList: handler,
			}
			srv := pkgsftp.NewRequestServer(ch, handlers)
			_ = srv.Serve()
			_ = srv.Close()
			return
		}
		if req.WantReply {
			_ = req.Reply(false, nil)
		}
	}
}

func (s *Server) trackPending(c net.Conn) {
	s.mu.Lock()
	if s.pendingConns == nil {
		s.pendingConns = make(map[net.Conn]struct{})
	}
	s.pendingConns[c] = struct{}{}
	s.mu.Unlock()
}

func (s *Server) untrackPending(c net.Conn) {
	s.mu.Lock()
	delete(s.pendingConns, c)
	s.mu.Unlock()
}

func (s *Server) trackActive(c *ssh.ServerConn, username string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running.Load() {
		return false
	}
	if acct, ok := s.accounts[username]; !ok || !acct.Enabled || len(acct.Jails) == 0 {
		return false
	}
	if s.activeConns == nil {
		s.activeConns = make(map[*ssh.ServerConn]string)
	}
	s.activeConns[c] = username
	return true
}

func (s *Server) untrackActive(c *ssh.ServerConn) {
	s.mu.Lock()
	delete(s.activeConns, c)
	s.mu.Unlock()
}

func (s *Server) tryAcquireIP(ip string) bool {
	if ip == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.perIPConns == nil {
		s.perIPConns = make(map[string]int)
	}
	if s.perIPConns[ip] >= maxPerIPConns {
		return false
	}
	s.perIPConns[ip]++
	return true
}

func (s *Server) releaseIP(ip string) {
	if ip == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := s.perIPConns[ip]; n <= 1 {
		delete(s.perIPConns, ip)
	} else {
		s.perIPConns[ip] = n - 1
	}
}

func (s *Server) isAuthThrottled(ip string) bool {
	if ip == "" {
		return false
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.authFailures[ip]
	if !ok {
		return false
	}
	if now.Sub(rec.windowStart) > authFailureWindow {
		delete(s.authFailures, ip)
		return false
	}
	return rec.count >= maxAuthFailuresPerIP
}

func (s *Server) recordAuthFailure(ip string) {
	if ip == "" {
		return
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.authFailures == nil {
		s.authFailures = make(map[string]authFailureRecord)
	}
	if len(s.authFailures) >= maxTrackedAuthIPs {
		for k, v := range s.authFailures {
			if now.Sub(v.windowStart) > authFailureWindow {
				delete(s.authFailures, k)
			}
		}
		if len(s.authFailures) >= maxTrackedAuthIPs {
			clear(s.authFailures)
		}
	}
	rec, ok := s.authFailures[ip]
	if !ok || now.Sub(rec.windowStart) > authFailureWindow {
		s.authFailures[ip] = authFailureRecord{count: 1, windowStart: now}
		return
	}
	rec.count++
	s.authFailures[ip] = rec
}

func (s *Server) clearAuthFailures(ip string) {
	if ip == "" {
		return
	}
	s.mu.Lock()
	delete(s.authFailures, ip)
	s.mu.Unlock()
}

func remoteHost(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

// idleTimeoutConn enforces a sliding read/write idle deadline once enabled.
type idleTimeoutConn struct {
	net.Conn
	idleNanos atomic.Int64
}

func (c *idleTimeoutConn) enableIdle(d time.Duration) {
	c.idleNanos.Store(int64(d))
	if d > 0 {
		_ = c.SetDeadline(time.Now().Add(d))
	} else {
		_ = c.SetDeadline(time.Time{})
	}
}

func (c *idleTimeoutConn) refreshDeadline() {
	if d := time.Duration(c.idleNanos.Load()); d > 0 {
		_ = c.SetDeadline(time.Now().Add(d))
	}
}

func (c *idleTimeoutConn) Read(p []byte) (int, error) {
	c.refreshDeadline()
	return c.Conn.Read(p)
}

func (c *idleTimeoutConn) Write(p []byte) (int, error) {
	c.refreshDeadline()
	return c.Conn.Write(p)
}

func loadOrCreateHostKey(path string) (ssh.Signer, error) {
	if data, err := os.ReadFile(path); err == nil {
		return ssh.ParsePrivateKey(data)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	priv, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return nil, err
	}
	if err := fsperm.MkdirPrivate(filepath.Dir(path)); err != nil {
		return nil, err
	}
	if err := fsperm.WriteFilePrivate(path, pem.EncodeToMemory(priv)); err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(key)
}

func subsystemName(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}
	n := int(payload[0])<<24 | int(payload[1])<<16 | int(payload[2])<<8 | int(payload[3])
	if n <= 0 || 4+n > len(payload) {
		return string(payload)
	}
	return string(payload[4 : 4+n])
}
