package sftp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const lastUsedDebounce = time.Minute

// Service manages per-user SFTP credentials synced to daemons.
type Service struct {
	store      *store.Store
	nodes      *nodessvc.Service
	heartbeats *heartbeats.Cache
	access     *serverssvc.AccessService

	touchMu sync.Mutex
	touched map[string]time.Time
}

func New(st *store.Store, nodes *nodessvc.Service, hb *heartbeats.Cache) *Service {
	return &Service{store: st, nodes: nodes, heartbeats: hb, touched: map[string]time.Time{}}
}

func (s *Service) SetAccess(access *serverssvc.AccessService) {
	s.access = access
}

func (s *Service) q() *db.Queries { return s.store.Queries }

// JailInfo is one server folder in a node SFTP root.
type JailInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Folder   string `json:"folder"`
	Writable bool   `json:"writable"`
}

// NodeConnection is one login on a node.
type NodeConnection struct {
	NodeID      string     `json:"nodeId"`
	NodeName    string     `json:"nodeName"`
	Host        string     `json:"host"`
	Port        int32      `json:"port"`
	Username    string     `json:"username"`
	Listening   bool       `json:"listening"`
	Fingerprint string     `json:"fingerprint,omitempty"`
	Servers     []JailInfo `json:"servers"`
}

// AccountInfo is GET /users/me/sftp (no password).
type AccountInfo struct {
	Enabled bool             `json:"enabled"`
	Nodes   []NodeConnection `json:"nodes"`
}

// CredentialResult is enable/rotate (password once).
type CredentialResult struct {
	Enabled  bool             `json:"enabled"`
	Password string           `json:"password"`
	Nodes    []NodeConnection `json:"nodes"`
}

// ConnectionInfo is GET /servers/{id}/sftp for the current user.
type ConnectionInfo struct {
	Enabled     bool   `json:"enabled"`
	Host        string `json:"host"`
	Port        int32  `json:"port"`
	Username    string `json:"username,omitempty"`
	Listening   bool   `json:"listening"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Folder      string `json:"folder,omitempty"`
	Writable    bool   `json:"writable,omitempty"`
	NodeName    string `json:"nodeName,omitempty"`
}

func (s *Service) GetAccount(ctx context.Context, userID string) (*AccountInfo, *common.ServiceError) {
	cred, err := s.q().GetSftpCredentials(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return &AccountInfo{Enabled: false, Nodes: []NodeConnection{}}, nil
	}
	if err != nil {
		return nil, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	if !cred.Enabled {
		return &AccountInfo{Enabled: false, Nodes: []NodeConnection{}}, nil
	}
	nodes, svcErr := s.syncUserAccounts(ctx, userID, cred.PasswordHash)
	if svcErr != nil {
		return nil, svcErr
	}
	return &AccountInfo{Enabled: true, Nodes: nodes}, nil
}

func (s *Service) Enable(ctx context.Context, userID string) (*CredentialResult, *common.ServiceError) {
	password := generatePassword()
	hash := auth.HashAPIKey(password)
	if _, err := s.q().UpsertSftpCredentials(ctx, db.UpsertSftpCredentialsParams{
		UserID: userID, PasswordHash: hash,
	}); err != nil {
		return nil, common.Err("Failed to save SFTP credentials", "INTERNAL_ERROR")
	}
	nodes, svcErr := s.syncUserAccounts(ctx, userID, hash)
	if svcErr != nil {
		return nil, svcErr
	}
	return &CredentialResult{Enabled: true, Password: password, Nodes: nodes}, nil
}

func (s *Service) Rotate(ctx context.Context, userID string) (*CredentialResult, *common.ServiceError) {
	if _, err := s.q().GetSftpCredentials(ctx, userID); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("SFTP is not enabled", "VALIDATION_ERROR")
	} else if err != nil {
		return nil, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	password := generatePassword()
	hash := auth.HashAPIKey(password)
	if _, err := s.q().UpsertSftpCredentials(ctx, db.UpsertSftpCredentialsParams{
		UserID: userID, PasswordHash: hash,
	}); err != nil {
		return nil, common.Err("Failed to rotate SFTP password", "INTERNAL_ERROR")
	}
	nodes, svcErr := s.syncUserAccounts(ctx, userID, hash)
	if svcErr != nil {
		return nil, svcErr
	}
	return &CredentialResult{Enabled: true, Password: password, Nodes: nodes}, nil
}

func (s *Service) Revoke(ctx context.Context, userID string) *common.ServiceError {
	accounts, err := s.q().ListSftpNodeAccountsByUserID(ctx, userID)
	if err != nil {
		return common.Err("Failed to load SFTP accounts", "INTERNAL_ERROR")
	}
	if err := s.q().DeleteSftpNodeAccountsByUserID(ctx, userID); err != nil {
		return common.Err("Failed to revoke SFTP accounts", "INTERNAL_ERROR")
	}
	if err := s.q().DeleteSftpCredentials(ctx, userID); err != nil {
		return common.Err("Failed to revoke SFTP credentials", "INTERNAL_ERROR")
	}
	for _, acct := range accounts {
		s.pushRevoke(ctx, acct.NodeID, acct.Username)
	}
	return nil
}

func (s *Service) GetForServer(ctx context.Context, userID, serverID string) (*ConnectionInfo, *common.ServiceError) {
	server, err := s.q().GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err("Failed to load server", "INTERNAL_ERROR")
	}
	host, port, listening, fingerprint := s.resolveHostPort(server.NodeID)
	info := &ConnectionInfo{Enabled: false, Host: host, Port: port, Listening: listening, Fingerprint: fingerprint}
	if node, nerr := s.q().GetNodeByID(ctx, server.NodeID); nerr == nil {
		info.NodeName = node.Name
	}
	cred, err := s.q().GetSftpCredentials(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !cred.Enabled) {
		return info, nil
	}
	if err != nil {
		return nil, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	jails, svcErr := s.jailsForUserOnNode(ctx, userID, server.NodeID)
	if svcErr != nil {
		return nil, svcErr
	}
	var jail *JailInfo
	for i := range jails {
		if jails[i].ID == serverID {
			jail = &jails[i]
			break
		}
	}
	if jail == nil {
		return info, nil
	}
	acct, svcErr := s.ensureNodeAccount(ctx, userID, server.NodeID)
	if svcErr != nil {
		return nil, svcErr
	}
	if svcErr := s.pushUpsert(ctx, server.NodeID, cred.PasswordHash, acct.Username, jails); ignoreUnavailable(svcErr) != nil {
		return nil, svcErr
	}
	info.Enabled = true
	info.Username = acct.Username
	info.Folder = jail.Folder
	info.Writable = jail.Writable
	return info, nil
}

// SyncNode pushes every enabled user with jails on this node (full replace).
func (s *Service) SyncNode(ctx context.Context, nodeID string) {
	if s.nodes == nil || s.nodes.Manager() == nil || nodeID == "" {
		return
	}
	creds, err := s.q().ListEnabledSftpCredentials(ctx)
	if err != nil {
		return
	}
	existing, err := s.q().ListEnabledSftpNodeAccountsByNodeID(ctx, nodeID)
	if err != nil {
		return
	}
	byUser := make(map[string]db.ListEnabledSftpNodeAccountsByNodeIDRow, len(existing))
	for _, row := range existing {
		byUser[row.UserID] = row
	}
	accounts := make([]*types.UpsertSftpAccountRequest, 0, len(creds))
	keep := make(map[string]bool, len(creds))
	for _, cred := range creds {
		jails, svcErr := s.jailsForUserOnNode(ctx, cred.UserID, nodeID)
		if svcErr != nil || len(jails) == 0 {
			if row, ok := byUser[cred.UserID]; ok {
				_ = s.q().DeleteSftpNodeAccount(ctx, row.ID)
			}
			continue
		}
		acct, svcErr := s.ensureNodeAccount(ctx, cred.UserID, nodeID)
		if svcErr != nil {
			continue
		}
		keep[acct.ID] = true
		accounts = append(accounts, protoAccount(acct.Username, cred.PasswordHash, jails))
	}
	for _, row := range existing {
		if !keep[row.ID] {
			_ = s.q().DeleteSftpNodeAccount(ctx, row.ID)
		}
	}
	_ = s.nodes.Manager().RequestNodeControl(ctx, nodeID,
		controls.SyncSftpAccounts(&types.SyncSftpAccountsRequest{Accounts: accounts}),
		60*time.Second, true)
}

func (s *Service) TouchLastUsed(_ context.Context, nodeID, username string) {
	if nodeID == "" || username == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	acct, err := s.q().GetSftpNodeAccountByNodeUsername(ctx, db.GetSftpNodeAccountByNodeUsernameParams{
		NodeID: nodeID, Username: username,
	})
	if err != nil {
		return
	}
	s.touchMu.Lock()
	if last, ok := s.touched[acct.UserID]; ok && time.Since(last) < lastUsedDebounce {
		s.touchMu.Unlock()
		return
	}
	s.touched[acct.UserID] = time.Now()
	s.touchMu.Unlock()
	_ = s.q().TouchSftpCredentialsLastUsed(ctx, acct.UserID)
}

func (s *Service) syncUserAccounts(ctx context.Context, userID, passwordHash string) ([]NodeConnection, *common.ServiceError) {
	nodeIDs, svcErr := s.nodesWithJails(ctx, userID)
	if svcErr != nil {
		return nil, svcErr
	}
	existing, err := s.q().ListSftpNodeAccountsByUserID(ctx, userID)
	if err != nil {
		return nil, common.Err("Failed to load SFTP accounts", "INTERNAL_ERROR")
	}
	want := make(map[string]bool, len(nodeIDs))
	for _, id := range nodeIDs {
		want[id] = true
	}
	out := make([]NodeConnection, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		acct, svcErr := s.ensureNodeAccount(ctx, userID, nodeID)
		if svcErr != nil {
			return nil, svcErr
		}
		jails, svcErr := s.jailsForUserOnNode(ctx, userID, nodeID)
		if svcErr != nil {
			return nil, svcErr
		}
		if svcErr := ignoreUnavailable(s.pushUpsert(ctx, nodeID, passwordHash, acct.Username, jails)); svcErr != nil {
			return nil, svcErr
		}
		out = append(out, s.nodeConnection(ctx, nodeID, acct.Username, jails))
	}
	for _, acct := range existing {
		if want[acct.NodeID] {
			continue
		}
		_ = s.q().DeleteSftpNodeAccount(ctx, acct.ID)
		s.pushRevoke(ctx, acct.NodeID, acct.Username)
	}
	return out, nil
}

func (s *Service) nodesWithJails(ctx context.Context, userID string) ([]string, *common.ServiceError) {
	nodes, err := s.q().ListNodes(ctx)
	if err != nil {
		return nil, common.Err("Failed to list nodes", "INTERNAL_ERROR")
	}
	ids := make([]string, 0)
	seen := map[string]bool{}
	for _, node := range nodes {
		jails, svcErr := s.jailsForUserOnNode(ctx, userID, node.ID)
		if svcErr != nil {
			return nil, svcErr
		}
		if len(jails) == 0 || seen[node.ID] {
			continue
		}
		seen[node.ID] = true
		ids = append(ids, node.ID)
	}
	return ids, nil
}

func (s *Service) jailsForUserOnNode(ctx context.Context, userID, nodeID string) ([]JailInfo, *common.ServiceError) {
	rows, err := s.q().ListSftpEligibleServersByNodeID(ctx, nodeID)
	if err != nil {
		return nil, common.Err("Failed to list servers", "INTERNAL_ERROR")
	}
	isAdmin := false
	if s.access != nil {
		admin, aerr := s.access.IsAdmin(ctx, userID)
		if aerr != nil {
			return nil, common.Err("Failed to resolve access", "INTERNAL_ERROR")
		}
		isAdmin = admin
	}
	named := make([]namedServer, 0, len(rows))
	for _, row := range rows {
		if isAdmin {
			named = append(named, namedServer{ID: row.ID, Name: row.Name, Writable: true})
			continue
		}
		if s.access == nil {
			continue
		}
		ok, aerr := s.access.CanAccessServer(ctx, userID, row.ID, serverssvc.AccessViewer)
		if aerr != nil {
			return nil, common.Err("Failed to resolve access", "INTERNAL_ERROR")
		}
		if !ok {
			continue
		}
		level, has, aerr := s.access.EffectiveLevel(ctx, userID, row.ID)
		if aerr != nil {
			return nil, common.Err("Failed to resolve access", "INTERNAL_ERROR")
		}
		writable := has && serverssvc.MeetsLevel(level, serverssvc.AccessOperator)
		named = append(named, namedServer{ID: row.ID, Name: row.Name, Writable: writable})
	}
	return assignFolders(named), nil
}

func (s *Service) ensureNodeAccount(ctx context.Context, userID, nodeID string) (db.UserSftpNodeAccount, *common.ServiceError) {
	acct, err := s.q().GetSftpNodeAccount(ctx, db.GetSftpNodeAccountParams{UserID: userID, NodeID: nodeID})
	if err == nil {
		return acct, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.UserSftpNodeAccount{}, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	user, err := s.q().GetUserByID(ctx, userID)
	if err != nil {
		return db.UserSftpNodeAccount{}, common.Err("Failed to load user", "INTERNAL_ERROR")
	}
	id := store.NewID()
	acct, err = s.q().CreateSftpNodeAccount(ctx, db.CreateSftpNodeAccountParams{
		ID:       id,
		UserID:   userID,
		NodeID:   nodeID,
		Username: sftpUsername(user.Username, nodeID, id),
	})
	if err != nil {
		return db.UserSftpNodeAccount{}, common.Err("Failed to create SFTP account", "INTERNAL_ERROR")
	}
	return acct, nil
}

func (s *Service) nodeConnection(ctx context.Context, nodeID, username string, jails []JailInfo) NodeConnection {
	host, port, listening, fingerprint := s.resolveHostPort(nodeID)
	name := nodeID
	if node, err := s.q().GetNodeByID(ctx, nodeID); err == nil {
		name = node.Name
	}
	if jails == nil {
		jails = []JailInfo{}
	}
	return NodeConnection{
		NodeID:      nodeID,
		NodeName:    name,
		Host:        host,
		Port:        port,
		Username:    username,
		Listening:   listening,
		Fingerprint: fingerprint,
		Servers:     jails,
	}
}

func protoAccount(username, hash string, jails []JailInfo) *types.UpsertSftpAccountRequest {
	req := &types.UpsertSftpAccountRequest{
		Username:     username,
		PasswordHash: hash,
		Enabled:      true,
		Jails:        make([]*types.SftpJail, 0, len(jails)),
	}
	for _, j := range jails {
		req.Jails = append(req.Jails, &types.SftpJail{
			ServerId: j.ID,
			Folder:   j.Folder,
			Writable: j.Writable,
		})
	}
	return req
}

func (s *Service) pushUpsert(ctx context.Context, nodeID, hash, username string, jails []JailInfo) *common.ServiceError {
	if s.nodes == nil || s.nodes.Manager() == nil {
		return common.Err("Node is unavailable for SFTP operations", "FILE_NODE_UNAVAILABLE")
	}
	result := s.nodes.Manager().RequestNodeControl(ctx, nodeID,
		controls.UpsertSftpAccount(protoAccount(username, hash, jails)), 30*time.Second, false)
	if result == nil {
		return common.Err("Node is unavailable for SFTP operations", "FILE_NODE_UNAVAILABLE")
	}
	if !result.Success {
		return common.Err(firstNonEmpty(result.Error, "Failed to sync SFTP account to daemon"), "INTERNAL_ERROR")
	}
	return nil
}

func (s *Service) pushRevoke(ctx context.Context, nodeID, username string) {
	if s.nodes == nil || s.nodes.Manager() == nil || nodeID == "" || username == "" {
		return
	}
	_ = s.nodes.Manager().RequestNodeControl(ctx, nodeID,
		controls.RevokeSftpAccount(&types.RevokeSftpAccountRequest{Username: username}),
		30*time.Second, true)
}

func (s *Service) resolveHostPort(nodeID string) (host string, port int32, listening bool, fingerprint string) {
	port = 2222
	if nodeID == "" {
		return "127.0.0.1", port, false, ""
	}
	if s.heartbeats != nil {
		if snap := s.heartbeats.Get(nodeID); snap != nil {
			if snap.PublicIP != "" {
				host = snap.PublicIP
			}
			if snap.SFTPPort > 0 {
				port = snap.SFTPPort
			}
			listening = snap.SFTPListening
			fingerprint = snap.SFTPFingerprint
		}
	}
	if host == "" {
		node, err := s.q().GetNodeByID(context.Background(), nodeID)
		if err == nil {
			host = strings.TrimSpace(node.Hostname)
		}
	}
	if host == "" || strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	return host, port, listening, fingerprint
}

func generatePassword() string {
	buf := make([]byte, 24)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func ignoreUnavailable(err *common.ServiceError) *common.ServiceError {
	if err != nil && err.Code == "FILE_NODE_UNAVAILABLE" {
		return nil
	}
	return err
}
