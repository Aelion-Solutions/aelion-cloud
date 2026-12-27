package sftp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	lastUsedDebounce         = time.Minute
	touchedMapPruneThreshold = 512
	sftpSyncDebounce         = 250 * time.Millisecond
	sftpSyncTimeout          = 60 * time.Second
	sftpControlRPCTimeout    = 30 * time.Second
	sftpHostLookupTimeout    = 5 * time.Second
	maxConcurrentNodeSyncs   = 4
)

type nodeSyncState struct {
	timer   *time.Timer
	running bool
	dirty   bool
}

type nodeJailsEntry struct {
	node  db.Node
	jails []JailInfo
}

// Service manages per-user SFTP credentials synced to daemons.
type Service struct {
	store      *store.Store
	nodes      *nodessvc.Service
	heartbeats *heartbeats.Cache
	access     *serverssvc.AccessService
	log        *slog.Logger

	touchMu sync.Mutex
	touched map[string]time.Time

	syncMu       sync.Mutex
	syncDebounce time.Duration
	syncPending  map[string]*nodeSyncState
	syncSem      chan struct{}
	syncWG       sync.WaitGroup
}

func New(st *store.Store, nodes *nodessvc.Service, hb *heartbeats.Cache) *Service {
	return &Service{
		store:        st,
		nodes:        nodes,
		heartbeats:   hb,
		log:          applog.With("sftp"),
		touched:      map[string]time.Time{},
		syncDebounce: sftpSyncDebounce,
		syncPending:  map[string]*nodeSyncState{},
		syncSem:      make(chan struct{}, maxConcurrentNodeSyncs),
	}
}

func (s *Service) logger() *slog.Logger {
	if s.log != nil {
		return s.log
	}
	return applog.With("sftp")
}

func withBoundedTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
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

func (s *Service) isUserActive(ctx context.Context, userID string) (bool, error) {
	if s.store == nil || s.store.Queries == nil || userID == "" {
		return false, nil
	}
	active, err := s.q().GetUserAuthStatus(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return active, nil
}

func (s *Service) GetAccount(ctx context.Context, userID string) (*AccountInfo, *common.ServiceError) {
	active, err := s.isUserActive(ctx, userID)
	if err != nil {
		return nil, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	if !active {
		return &AccountInfo{Enabled: false, Nodes: []NodeConnection{}}, nil
	}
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

func (s *Service) saveAndSyncCredentials(ctx context.Context, userID, saveErrMsg string) (*CredentialResult, *common.ServiceError) {
	password := generatePassword()
	hash := auth.HashAPIKey(password)
	if _, err := s.q().UpsertSftpCredentials(ctx, db.UpsertSftpCredentialsParams{
		UserID: userID, PasswordHash: hash,
	}); err != nil {
		return nil, common.Err(saveErrMsg, "INTERNAL_ERROR")
	}
	nodes, svcErr := s.syncUserAccounts(ctx, userID, hash)
	if svcErr != nil {
		return nil, svcErr
	}
	return &CredentialResult{Enabled: true, Password: password, Nodes: nodes}, nil
}

func (s *Service) Enable(ctx context.Context, userID string) (*CredentialResult, *common.ServiceError) {
	return s.saveAndSyncCredentials(ctx, userID, "Failed to save SFTP credentials")
}

func (s *Service) Rotate(ctx context.Context, userID string) (*CredentialResult, *common.ServiceError) {
	cred, err := s.q().GetSftpCredentials(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !cred.Enabled) {
		return nil, common.Err("SFTP is not enabled", "VALIDATION_ERROR")
	} else if err != nil {
		return nil, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	return s.saveAndSyncCredentials(ctx, userID, "Failed to rotate SFTP password")
}

// RevokeOnDaemons revokes a user's active daemon SFTP accounts and deletes
// their node account rows (used when a user is disabled or deleted).
func (s *Service) RevokeOnDaemons(ctx context.Context, userID string) {
	if s == nil || s.store == nil || s.store.Queries == nil || userID == "" {
		return
	}
	safeUserID := strings.ReplaceAll(strings.ReplaceAll(userID, "\r", ""), "\n", "")
	accounts, err := s.q().ListSftpNodeAccountsByUserID(ctx, userID)
	if err != nil {
		s.logger().Warn("Failed to load SFTP node accounts for user revocation", "userId", safeUserID, "error", err)
		return
	}
	if len(accounts) > 0 {
		if err := s.q().DeleteSftpNodeAccountsByUserID(ctx, userID); err != nil {
			s.logger().Warn("Failed to delete SFTP node accounts for user revocation", "userId", safeUserID, "error", err)
		}
		for _, acct := range accounts {
			s.pushRevoke(ctx, acct.NodeID, acct.Username)
		}
	}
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
	host, port, listening, fingerprint := s.resolveHostPort(ctx, server.NodeID)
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
	active, err := s.isUserActive(ctx, userID)
	if err != nil {
		return nil, common.Err("Failed to load SFTP account", "INTERNAL_ERROR")
	}
	if !active {
		return info, nil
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

// SyncNode schedules a debounced, bounded asynchronous full-replace push of
// enabled SFTP accounts for nodeID so server/ACL CRUD paths never block on
// N*M ACL queries or 60s daemon RPCs.
func (s *Service) SyncNode(_ context.Context, nodeID string) {
	if s == nil || s.nodes == nil || s.nodes.Manager() == nil || nodeID == "" {
		return
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if s.syncPending == nil {
		s.syncPending = map[string]*nodeSyncState{}
	}
	if s.syncSem == nil {
		s.syncSem = make(chan struct{}, maxConcurrentNodeSyncs)
	}
	if state, exists := s.syncPending[nodeID]; exists {
		if state.running {
			state.dirty = true
		}
		return
	}
	delay := s.syncDebounce
	if delay <= 0 {
		delay = sftpSyncDebounce
	}
	state := &nodeSyncState{}
	s.syncPending[nodeID] = state
	s.syncWG.Add(1)
	state.timer = time.AfterFunc(delay, func() {
		s.onNodeSyncTimer(nodeID, state)
	})
}

// waitSync blocks until all scheduled/in-flight SyncNode runs finish.
func (s *Service) waitSync() {
	s.syncWG.Wait()
}

func (s *Service) onNodeSyncTimer(nodeID string, state *nodeSyncState) {
	s.syncMu.Lock()
	if s.syncPending[nodeID] != state {
		s.syncMu.Unlock()
		return
	}
	state.timer = nil
	state.running = true
	sem := s.syncSem
	s.syncMu.Unlock()

	defer s.syncWG.Done()
	sem <- struct{}{}
	defer func() { <-sem }()

	for {
		syncCtx, cancel := context.WithTimeout(context.Background(), sftpSyncTimeout)
		s.syncNodeOnce(syncCtx, nodeID)
		cancel()

		s.syncMu.Lock()
		if !state.dirty {
			if s.syncPending[nodeID] == state {
				delete(s.syncPending, nodeID)
			}
			s.syncMu.Unlock()
			return
		}
		state.dirty = false
		s.syncMu.Unlock()
	}
}

func (s *Service) syncNodeOnce(ctx context.Context, nodeID string) {
	defer func() {
		if r := recover(); r != nil {
			s.logger().Error("SFTP node sync panicked", "nodeId", nodeID, "error", r)
		}
	}()
	if s.nodes == nil || s.nodes.Manager() == nil || nodeID == "" {
		return
	}
	creds, existing, eligibleServers, ok := s.loadNodeSyncInputs(ctx, nodeID)
	if !ok {
		return
	}
	accounts, keep, complete := s.buildNodeSyncAccounts(ctx, nodeID, creds, existing, eligibleServers)
	if !complete {
		return
	}
	s.pruneOrphanNodeAccounts(ctx, nodeID, existing, keep)
	s.pushNodeSyncAccounts(ctx, nodeID, accounts)
}

func (s *Service) loadNodeSyncInputs(
	ctx context.Context,
	nodeID string,
) ([]db.UserSftpCredential, []db.ListEnabledSftpNodeAccountsByNodeIDRow, []db.ListSftpEligibleServersByNodeIDRow, bool) {
	creds, err := s.q().ListEnabledSftpCredentials(ctx)
	if err != nil {
		s.logger().Warn("SFTP node sync failed to list credentials", "nodeId", nodeID, "error", err)
		return nil, nil, nil, false
	}
	existing, err := s.q().ListEnabledSftpNodeAccountsByNodeID(ctx, nodeID)
	if err != nil {
		s.logger().Warn("SFTP node sync failed to list node accounts", "nodeId", nodeID, "error", err)
		return nil, nil, nil, false
	}
	eligibleServers, err := s.q().ListSftpEligibleServersByNodeID(ctx, nodeID)
	if err != nil {
		s.logger().Warn("SFTP node sync failed to list eligible servers", "nodeId", nodeID, "error", err)
		return nil, nil, nil, false
	}
	return creds, existing, eligibleServers, true
}

func (s *Service) buildNodeSyncAccounts(
	ctx context.Context,
	nodeID string,
	creds []db.UserSftpCredential,
	existing []db.ListEnabledSftpNodeAccountsByNodeIDRow,
	eligibleServers []db.ListSftpEligibleServersByNodeIDRow,
) ([]*types.UpsertSftpAccountRequest, map[string]bool, bool) {
	byUser := make(map[string]db.ListEnabledSftpNodeAccountsByNodeIDRow, len(existing))
	for _, row := range existing {
		byUser[row.UserID] = row
	}
	accounts := make([]*types.UpsertSftpAccountRequest, 0, len(creds))
	keep := make(map[string]bool, len(creds))
	for _, cred := range creds {
		if ctx.Err() != nil {
			s.logger().Warn("SFTP node sync cancelled before completion", "nodeId", nodeID, "error", ctx.Err())
			return nil, nil, false
		}
		acct, req, ok, abort := s.resolveSyncedAccountForUser(ctx, nodeID, cred, byUser, eligibleServers)
		if abort {
			return nil, nil, false
		}
		if !ok {
			continue
		}
		keep[acct.ID] = true
		accounts = append(accounts, req)
	}
	return accounts, keep, true
}

func (s *Service) resolveSyncedAccountForUser(
	ctx context.Context,
	nodeID string,
	cred db.UserSftpCredential,
	byUser map[string]db.ListEnabledSftpNodeAccountsByNodeIDRow,
	eligibleServers []db.ListSftpEligibleServersByNodeIDRow,
) (db.UserSftpNodeAccount, *types.UpsertSftpAccountRequest, bool, bool) {
	active, activeErr := s.isUserActive(ctx, cred.UserID)
	if activeErr != nil {
		s.logger().Warn("SFTP node sync aborted on user active status error", "nodeId", nodeID, "userId", cred.UserID, "error", activeErr)
		return db.UserSftpNodeAccount{}, nil, false, true
	}
	if !active {
		if row, ok := byUser[cred.UserID]; ok {
			s.deleteNodeAccountLogged(ctx, nodeID, row.ID, "inactive_user")
		}
		return db.UserSftpNodeAccount{}, nil, false, false
	}
	jails, svcErr := s.jailsForUserWithServers(ctx, cred.UserID, eligibleServers)
	if svcErr != nil {
		s.logger().Warn("SFTP node sync aborted on transient access resolution error", "nodeId", nodeID, "userId", cred.UserID, "error", svcErr.Message)
		return db.UserSftpNodeAccount{}, nil, false, true
	}
	if len(jails) == 0 {
		if row, ok := byUser[cred.UserID]; ok {
			s.deleteNodeAccountLogged(ctx, nodeID, row.ID, "stale")
		}
		return db.UserSftpNodeAccount{}, nil, false, false
	}
	acct, svcErr := s.ensureNodeAccount(ctx, cred.UserID, nodeID)
	if svcErr != nil {
		s.logger().Warn("Failed to ensure SFTP node account during sync", "nodeId", nodeID, "userId", cred.UserID, "error", svcErr.Message)
		return db.UserSftpNodeAccount{}, nil, false, true
	}
	return acct, protoAccount(acct.Username, cred.PasswordHash, jails), true, false
}

func (s *Service) pruneOrphanNodeAccounts(ctx context.Context, nodeID string, existing []db.ListEnabledSftpNodeAccountsByNodeIDRow, keep map[string]bool) {
	for _, row := range existing {
		if !keep[row.ID] {
			s.deleteNodeAccountLogged(ctx, nodeID, row.ID, "orphan")
		}
	}
}

func (s *Service) deleteNodeAccountLogged(ctx context.Context, nodeID, accountID, reason string) {
	if err := s.q().DeleteSftpNodeAccount(ctx, accountID); err != nil {
		s.logger().Warn("Failed to delete SFTP node account", "nodeId", nodeID, "accountId", accountID, "reason", reason, "error", err)
	}
}

func (s *Service) pushNodeSyncAccounts(ctx context.Context, nodeID string, accounts []*types.UpsertSftpAccountRequest) {
	result := s.nodes.Manager().RequestNodeControl(ctx, nodeID,
		controls.SyncSftpAccounts(&types.SyncSftpAccountsRequest{Accounts: accounts}),
		sftpSyncTimeout, true)
	if result == nil {
		s.logger().Debug("SFTP node sync skipped: node unavailable", "nodeId", nodeID)
	} else if !result.Success {
		s.logger().Warn("SFTP node sync rejected by daemon", "nodeId", nodeID, "error", result.Error)
	}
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
	now := time.Now()
	s.touchMu.Lock()
	if s.touched == nil {
		s.touched = map[string]time.Time{}
	}
	if last, ok := s.touched[acct.UserID]; ok && now.Sub(last) < lastUsedDebounce {
		s.touchMu.Unlock()
		return
	}
	if len(s.touched) > touchedMapPruneThreshold {
		for uid, ts := range s.touched {
			if now.Sub(ts) >= lastUsedDebounce {
				delete(s.touched, uid)
			}
		}
	}
	s.touched[acct.UserID] = now
	s.touchMu.Unlock()
	_ = s.q().TouchSftpCredentialsLastUsed(ctx, acct.UserID)
}

func (s *Service) syncUserAccounts(ctx context.Context, userID, passwordHash string) ([]NodeConnection, *common.ServiceError) {
	entries, svcErr := s.nodesWithJails(ctx, userID)
	if svcErr != nil {
		return nil, svcErr
	}
	existing, err := s.q().ListSftpNodeAccountsByUserID(ctx, userID)
	if err != nil {
		return nil, common.Err("Failed to load SFTP accounts", "INTERNAL_ERROR")
	}
	want := make(map[string]bool, len(entries))
	for _, entry := range entries {
		want[entry.node.ID] = true
	}
	out := make([]NodeConnection, 0, len(entries))
	for _, entry := range entries {
		acct, svcErr := s.ensureNodeAccount(ctx, userID, entry.node.ID)
		if svcErr != nil {
			return nil, svcErr
		}
		if svcErr := ignoreUnavailable(s.pushUpsert(ctx, entry.node.ID, passwordHash, acct.Username, entry.jails)); svcErr != nil {
			return nil, svcErr
		}
		out = append(out, s.nodeConnectionWithNode(ctx, entry.node, acct.Username, entry.jails))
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

func (s *Service) nodesWithJails(ctx context.Context, userID string) ([]nodeJailsEntry, *common.ServiceError) {
	nodes, err := s.q().ListNodes(ctx)
	if err != nil {
		return nil, common.Err("Failed to list nodes", "INTERNAL_ERROR")
	}
	entries := make([]nodeJailsEntry, 0, len(nodes))
	seen := map[string]bool{}
	for _, node := range nodes {
		if seen[node.ID] {
			continue
		}
		jails, svcErr := s.jailsForUserOnNode(ctx, userID, node.ID)
		if svcErr != nil {
			return nil, svcErr
		}
		if len(jails) == 0 {
			continue
		}
		seen[node.ID] = true
		entries = append(entries, nodeJailsEntry{node: node, jails: jails})
	}
	return entries, nil
}

func (s *Service) jailsForUserOnNode(ctx context.Context, userID, nodeID string) ([]JailInfo, *common.ServiceError) {
	rows, err := s.q().ListSftpEligibleServersByNodeID(ctx, nodeID)
	if err != nil {
		return nil, common.Err("Failed to list servers", "INTERNAL_ERROR")
	}
	return s.jailsForUserWithServers(ctx, userID, rows)
}

func (s *Service) jailsForUserWithServers(ctx context.Context, userID string, rows []db.ListSftpEligibleServersByNodeIDRow) ([]JailInfo, *common.ServiceError) {
	if len(rows) == 0 {
		return assignFolders(nil), nil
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
		level, has, aerr := s.access.EffectiveLevel(ctx, userID, row.ID)
		if aerr != nil {
			return nil, common.Err("Failed to resolve access", "INTERNAL_ERROR")
		}
		if !has || !serverssvc.MeetsLevel(level, serverssvc.AccessViewer) {
			continue
		}
		writable := serverssvc.MeetsLevel(level, serverssvc.AccessOperator)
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

func (s *Service) nodeConnectionWithNode(ctx context.Context, node db.Node, username string, jails []JailInfo) NodeConnection {
	host, port, listening, fingerprint := s.resolveHostPortWithFallback(ctx, node.ID, node.Hostname)
	name := node.Name
	if name == "" {
		name = node.ID
	}
	if jails == nil {
		jails = []JailInfo{}
	}
	return NodeConnection{
		NodeID:      node.ID,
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
	rpcCtx, cancel := withBoundedTimeout(ctx, sftpControlRPCTimeout)
	defer cancel()
	result := s.nodes.Manager().RequestNodeControl(rpcCtx, nodeID,
		controls.UpsertSftpAccount(protoAccount(username, hash, jails)), sftpControlRPCTimeout, false)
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
	rpcCtx, cancel := withBoundedTimeout(ctx, sftpControlRPCTimeout)
	defer cancel()
	result := s.nodes.Manager().RequestNodeControl(rpcCtx, nodeID,
		controls.RevokeSftpAccount(&types.RevokeSftpAccountRequest{Username: username}),
		sftpControlRPCTimeout, true)
	if result != nil && !result.Success {
		s.logger().Warn("Failed to revoke SFTP account on daemon", "nodeId", nodeID, "username", username, "error", result.Error)
	}
}

func (s *Service) resolveHostPort(ctx context.Context, nodeID string) (host string, port int32, listening bool, fingerprint string) {
	return s.resolveHostPortWithFallback(ctx, nodeID, "")
}

func (s *Service) resolveHostPortWithFallback(ctx context.Context, nodeID, fallbackHostname string) (host string, port int32, listening bool, fingerprint string) {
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
	if host == "" && fallbackHostname != "" {
		host = strings.TrimSpace(fallbackHostname)
	}
	if host == "" && s.store != nil && s.store.Queries != nil {
		lookupCtx, cancel := withBoundedTimeout(ctx, sftpHostLookupTimeout)
		node, err := s.q().GetNodeByID(lookupCtx, nodeID)
		cancel()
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
