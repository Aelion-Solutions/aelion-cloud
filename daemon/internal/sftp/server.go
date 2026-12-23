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
	"sync"
	"sync/atomic"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const maxConcurrentSessions = 32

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

// Server is the one-per-daemon SFTP listener.
type Server struct {
	mu          sync.RWMutex
	accounts    map[string]Account
	listener    net.Listener
	sshConfig   *ssh.ServerConfig
	hostKey     ssh.Signer
	fingerprint string
	running     atomic.Bool
	sessions    atomic.Int32
	loginFn     func(username string)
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

	addr := fmt.Sprintf(":%d", config.C.SFTP.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("sftp listen %s: %w", addr, err)
	}
	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()
	s.running.Store(true)
	log.Info("SFTP listener started", "port", config.C.SFTP.Port, "publicIp", config.C.PublicIP, "fingerprint", s.fingerprint)

	go s.acceptLoop(ln)
	return nil
}

// Stop closes the listener.
func (s *Server) Stop() {
	s.running.Store(false)
	s.mu.Lock()
	ln := s.listener
	s.listener = nil
	s.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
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
	defer s.mu.Unlock()
	if s.accounts == nil {
		s.accounts = make(map[string]Account)
	}
	s.accounts[a.Username] = a
}

func (s *Server) RevokeAccount(username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.accounts, username)
}

func (s *Server) SyncAccounts(accounts []Account) {
	next := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		next[a.Username] = a
	}
	s.mu.Lock()
	s.accounts = next
	s.mu.Unlock()
}

func (s *Server) passwordCallback(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	acct, ok := s.Lookup(conn.User(), string(password))
	if !ok {
		log.Warn("SFTP auth failed", "username", conn.User(), "remote", conn.RemoteAddr().String())
		return nil, fmt.Errorf("invalid credentials")
	}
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

func (s *Server) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if !s.running.Load() {
				return
			}
			log.Warn("SFTP accept error", "error", err.Error())
			continue
		}
		if s.sessions.Load() >= maxConcurrentSessions {
			log.Warn("SFTP connection rejected: session limit", "max", maxConcurrentSessions)
			_ = conn.Close()
			continue
		}
		s.sessions.Add(1)
		go func() {
			defer s.sessions.Add(-1)
			s.handleConn(conn)
		}()
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, s.sshConfig)
	if err != nil {
		return
	}
	defer func() { _ = sshConn.Close() }()
	go ssh.DiscardRequests(reqs)

	username := ""
	if sshConn.Permissions != nil {
		username = sshConn.Permissions.Extensions["username"]
	}
	if _, ok := s.accountByUsername(username); !ok {
		return
	}

	for newChannel := range chans {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			return
		}
		go func(ch ssh.Channel, reqs <-chan *ssh.Request) {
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
					server := pkgsftp.NewRequestServer(ch, handlers)
					_ = server.Serve()
					_ = server.Close()
					return
				}
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
			}
		}(channel, requests)
	}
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
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(priv), 0o600); err != nil {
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
