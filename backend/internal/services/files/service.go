// Package files owns daemon-backed server file-manager operations used by
// REST routes under /api/servers/{id}/files*.
package files

import (
	"context"
	"encoding/base64"
	"encoding/json"
	stdpath "path"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// IsServerPropertiesPath canonicalizes relativePath (stripping repeated ./,
// redundant slashes, and parent traversals) and checks if it targets root
// server.properties.
func IsServerPropertiesPath(relativePath string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(relativePath), "\\", "/")
	norm = strings.TrimPrefix(stdpath.Clean("/"+norm), "/")
	return strings.EqualFold(norm, "server.properties")
}

// IsProtectedInternalPath mirrors daemon sandbox protection for internal
// credential and metadata files (including Velocity forwarding.secret).
func IsProtectedInternalPath(relativePath string) bool {
	trimmed := strings.TrimSpace(relativePath)
	if trimmed == "" || trimmed == "." || trimmed == "/" {
		return false
	}
	norm := strings.ReplaceAll(trimmed, "\\", "/")
	norm = strings.TrimPrefix(stdpath.Clean("/"+norm), "/")
	if norm == "" || norm == "." {
		return false
	}
	parts := strings.Split(norm, "/")
	for _, part := range parts {
		lower := strings.ToLower(part)
		if strings.HasPrefix(lower, ".aelion-") && strings.HasSuffix(lower, ".ae") {
			return true
		}
	}
	last := strings.ToLower(parts[len(parts)-1])
	return last == "aero.ae" || last == "forwarding.secret"
}

// Service performs file operations via daemon control events.
type Service struct {
	nodes *nodes.Manager
	q     *db.Queries
}

func NewService(nodeManager *nodes.Manager, q *db.Queries) *Service {
	return &Service{nodes: nodeManager, q: q}
}

// ParseMovePaths extracts move/copy path aliases from a JSON body map.
func ParseMovePaths(body map[string]any) (source, dest string) {
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, exists := body[k]; exists {
				if s, isStr := v.(string); isStr && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
		return ""
	}
	return str("sourcePath", "from"), str("destPath", "targetPath", "to")
}

// PathUnsafe reports whether a relative path is rejected by path safety rules.
func PathUnsafe(relativePath string) bool {
	return !servers.IsServerRelativePathSafe(relativePath)
}

// GroupManaged blocks file mutations on GROUP managementType servers.
func GroupManaged(server db.Server) *common.ServiceError {
	if server.ManagementType == db.ServerManagementTypeGROUP {
		return common.Err("File mutations are not available for group-managed servers", "GROUP_MANAGED_SERVER")
	}
	return nil
}

func (s *Service) call(ctx context.Context, nodeID string, builder controls.Builder, failCode, failMsg string) (json.RawMessage, *common.ServiceError) {
	result := s.nodes.RequestNodeControl(ctx, nodeID, builder, 0, false)
	if result == nil {
		return nil, common.Err("Node is unavailable for file operations", "FILE_NODE_UNAVAILABLE")
	}
	if !result.Success {
		msg := result.Error
		if msg == "" {
			msg = failMsg
		}
		return nil, common.Err(msg, failCode)
	}
	return result.Data, nil
}

func (s *Service) List(ctx context.Context, server db.Server, relativePath string) (json.RawMessage, *common.ServiceError) {
	if PathUnsafe(relativePath) {
		return nil, common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	return s.call(ctx, server.NodeID,
		controls.ListFiles(&types.ListFilesRequest{ServerId: server.ID, Path: relativePath}),
		"FILE_LIST_FAILED", "Failed to list files")
}

func (s *Service) Read(ctx context.Context, server db.Server, relativePath string) (json.RawMessage, *common.ServiceError) {
	if relativePath == "" {
		return nil, common.Err("path is required", "VALIDATION_ERROR")
	}
	if PathUnsafe(relativePath) {
		return nil, common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	if IsProtectedInternalPath(relativePath) {
		return nil, common.Err("Access denied: protected internal file", "VALIDATION_ERROR")
	}
	return s.call(ctx, server.NodeID,
		controls.ReadFile(&types.ReadFileRequest{ServerId: server.ID, Path: relativePath}),
		"FILE_READ_FAILED", "Failed to read file")
}

func (s *Service) checkOnlineModeBlocked(ctx context.Context, server db.Server, relativePath, content, encoding string) *common.ServiceError {
	if !IsServerPropertiesPath(relativePath) {
		return nil
	}
	decoded := content
	if encoding == "base64" {
		raw, err := base64.StdEncoding.DecodeString(content)
		if err != nil {
			return common.Err("Invalid base64 content", "VALIDATION_ERROR")
		}
		decoded = string(raw)
	}
	if !servers.PropertiesRequestsOnlineModeTrue(decoded) {
		return nil
	}
	behindProxy, err := servers.ServerHasProxyInFront(ctx, s.q, server.ID, server.ProxyMode)
	if err != nil {
		return common.Err("Failed to write server file", "FILE_WRITE_ERROR")
	}
	if behindProxy {
		return common.Err(
			"Cannot set online-mode=true while this server is behind a proxy. Detach it from the proxy first (or disable proxy mode).",
			"ONLINE_MODE_BLOCKED",
		)
	}
	return nil
}

func (s *Service) checkMoveOrCopyIntoServerProperties(ctx context.Context, server db.Server, source, dest string) *common.ServiceError {
	if !IsServerPropertiesPath(dest) {
		return nil
	}
	behindProxy, err := servers.ServerHasProxyInFront(ctx, s.q, server.ID, server.ProxyMode)
	if err != nil {
		return common.Err("Failed to verify proxy mode", "FILE_WRITE_ERROR")
	}
	if !behindProxy {
		return nil
	}
	rawData, svcErr := s.call(ctx, server.NodeID,
		controls.ReadFile(&types.ReadFileRequest{ServerId: server.ID, Path: source}),
		"ONLINE_MODE_BLOCKED",
		"Cannot overwrite server.properties while server is behind a proxy without verifying online-mode")
	if svcErr != nil {
		return svcErr
	}
	var payload struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := json.Unmarshal(rawData, &payload); err != nil {
		return common.Err(
			"Cannot overwrite server.properties while this server is behind a proxy without verifying online-mode.",
			"ONLINE_MODE_BLOCKED",
		)
	}
	enc := payload.Encoding
	if enc == "" {
		enc = "utf-8"
	}
	return s.checkOnlineModeBlocked(ctx, server, dest, payload.Content, enc)
}

func (s *Service) Write(ctx context.Context, server db.Server, path, content, encoding string) *common.ServiceError {
	if err := GroupManaged(server); err != nil {
		return err
	}
	if path == "" {
		return common.Err("path is required", "VALIDATION_ERROR")
	}
	if PathUnsafe(path) {
		return common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	if IsProtectedInternalPath(path) {
		return common.Err("Access denied: protected internal file", "VALIDATION_ERROR")
	}
	if encoding != "utf-8" && encoding != "base64" {
		return common.Err("invalid encoding", "VALIDATION_ERROR")
	}
	if svcErr := s.checkOnlineModeBlocked(ctx, server, path, content, encoding); svcErr != nil {
		return svcErr
	}
	_, svcErr := s.call(ctx, server.NodeID,
		controls.WriteFile(&types.WriteFileRequest{ServerId: server.ID, Path: path, Content: content, Encoding: &encoding}),
		"FILE_WRITE_FAILED", "Failed to write file")
	return svcErr
}

func (s *Service) Mkdir(ctx context.Context, server db.Server, path string) *common.ServiceError {
	if err := GroupManaged(server); err != nil {
		return err
	}
	if path == "" {
		return common.Err("path is required", "VALIDATION_ERROR")
	}
	if PathUnsafe(path) {
		return common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	_, svcErr := s.call(ctx, server.NodeID,
		controls.CreateDirectory(&types.CreateDirectoryRequest{ServerId: server.ID, Path: path}),
		"FILE_CREATE_DIR_FAILED", "Failed to create directory")
	return svcErr
}

func (s *Service) Move(ctx context.Context, server db.Server, source, dest string) *common.ServiceError {
	if err := GroupManaged(server); err != nil {
		return err
	}
	if source == "" || dest == "" {
		return common.Err("source and dest are required", "VALIDATION_ERROR")
	}
	if PathUnsafe(source) || PathUnsafe(dest) {
		return common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	if IsProtectedInternalPath(source) || IsProtectedInternalPath(dest) {
		return common.Err("Access denied: protected internal file", "VALIDATION_ERROR")
	}
	if svcErr := s.checkMoveOrCopyIntoServerProperties(ctx, server, source, dest); svcErr != nil {
		return svcErr
	}
	_, svcErr := s.call(ctx, server.NodeID,
		controls.MoveFile(&types.MoveFileRequest{ServerId: server.ID, Source: source, Destination: dest}),
		"FILE_MOVE_FAILED", "Failed to move file or directory")
	return svcErr
}

func (s *Service) Copy(ctx context.Context, server db.Server, source, dest string) *common.ServiceError {
	if err := GroupManaged(server); err != nil {
		return err
	}
	if source == "" || dest == "" {
		return common.Err("source and dest are required", "VALIDATION_ERROR")
	}
	if PathUnsafe(source) || PathUnsafe(dest) {
		return common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	if IsProtectedInternalPath(source) || IsProtectedInternalPath(dest) {
		return common.Err("Access denied: protected internal file", "VALIDATION_ERROR")
	}
	if svcErr := s.checkMoveOrCopyIntoServerProperties(ctx, server, source, dest); svcErr != nil {
		return svcErr
	}
	_, svcErr := s.call(ctx, server.NodeID,
		controls.CopyFile(&types.CopyFileRequest{ServerId: server.ID, Source: source, Destination: dest}),
		"FILE_COPY_FAILED", "Failed to copy file")
	return svcErr
}

func (s *Service) Delete(ctx context.Context, server db.Server, relativePath string) *common.ServiceError {
	if err := GroupManaged(server); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(relativePath)
	if trimmed == "" || trimmed == "." || trimmed == "/" {
		return common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	if PathUnsafe(relativePath) {
		return common.Err("Invalid or unsafe file path", "VALIDATION_ERROR")
	}
	if IsProtectedInternalPath(relativePath) {
		return common.Err("Access denied: protected internal file", "VALIDATION_ERROR")
	}
	_, svcErr := s.call(ctx, server.NodeID,
		controls.DeleteFile(&types.DeleteFileRequest{ServerId: server.ID, Path: relativePath}),
		"FILE_DELETE_FAILED", "Failed to delete file or directory")
	return svcErr
}
