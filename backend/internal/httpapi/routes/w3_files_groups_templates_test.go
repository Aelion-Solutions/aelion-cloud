package routes

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func buildMultipartReq(t *testing.T, method, target, token string, fields map[string]string, fileField, fileName string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		require.NoError(t, mw.WriteField(k, v))
	}
	if fileField != "" {
		part, err := mw.CreateFormFile(fileField, fileName)
		require.NoError(t, err)
		if len(content) > 0 {
			_, err = part.Write(content)
			require.NoError(t, err)
		}
	}
	require.NoError(t, mw.Close())
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func TestW3ServerFilesErrorAndAccessBranches(t *testing.T) {
	env := newRouteTestEnv(t)
	// Exercise d.Files == nil fallback during registration.
	depsNilFiles := *env.deps
	depsNilFiles.Files = nil
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { depsNilFiles.RegisterServerFiles(sr) })
	})

	adminTok := env.adminToken()
	// Outsider has route-level permissions but no per-server ACL grant.
	outsiderTok := env.sign("outsider-1", "viewer", "r-viewer", "servers.read", "servers.update")
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		slug := "viewer"
		return []any{&slug, []byte(`[]`)}, nil
	})
	env.db.onRow("GetServerOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetServerMemberLevel", nil, pgx.ErrNoRows)

	srv := db.Server{ID: "s1", Name: "Survival", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE}
	env.db.onRowFn("GetServerByID", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "s1" {
			return srv, nil
		}
		return nil, pgx.ErrNoRows
	})

	t.Run("missing server 404 across all file endpoints", func(t *testing.T) {
		cases := []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/servers/missing/files/content?path=a.txt"},
			{http.MethodPut, "/api/servers/missing/files/content"},
			{http.MethodPost, "/api/servers/missing/files/directories"},
			{http.MethodPost, "/api/servers/missing/files/move"},
			{http.MethodPost, "/api/servers/missing/files/copy"},
			{http.MethodDelete, "/api/servers/missing/files?path=a.txt"},
			{http.MethodPost, "/api/servers/missing/files"},
			{http.MethodGet, "/api/servers/missing/files/download?path=a.txt"},
			{http.MethodPost, "/api/servers/missing/files/download-zip"},
			{http.MethodPost, "/api/servers/missing/files/extract-zip"},
			{http.MethodDelete, "/api/servers/missing/console"},
		}
		for _, tc := range cases {
			assert.Equal(t, http.StatusNotFound, doReq(r, tc.method, tc.path, adminTok, nil).Code, tc.method+" "+tc.path)
		}
	})

	t.Run("server ACL forbidden across all file endpoints", func(t *testing.T) {
		cases := []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/servers/s1/files"},
			{http.MethodGet, "/api/servers/s1/files/content?path=a.txt"},
			{http.MethodPut, "/api/servers/s1/files/content"},
			{http.MethodPost, "/api/servers/s1/files/directories"},
			{http.MethodPost, "/api/servers/s1/files/move"},
			{http.MethodPost, "/api/servers/s1/files/copy"},
			{http.MethodDelete, "/api/servers/s1/files?path=a.txt"},
			{http.MethodPost, "/api/servers/s1/files"},
			{http.MethodGet, "/api/servers/s1/files/download?path=a.txt"},
			{http.MethodPost, "/api/servers/s1/files/download-zip"},
			{http.MethodPost, "/api/servers/s1/files/extract-zip"},
			{http.MethodDelete, "/api/servers/s1/console"},
		}
		for _, tc := range cases {
			assert.Equal(t, http.StatusForbidden, doReq(r, tc.method, tc.path, outsiderTok, nil).Code, tc.method+" "+tc.path)
		}
	})

	t.Run("decode errors and daemon offline/unavailable errors", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/move", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/copy", adminTok, map[string]any{"from": "a"}).Code)

		// Node offline -> service error / nodeUnavailable across read/write/mkdir/move/copy/delete/upload/download/zip/extract.
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodGet, "/api/servers/s1/files/content?path=a.txt", adminTok, nil).Code)
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodPut, "/api/servers/s1/files/content", adminTok, map[string]any{"path": "a.txt", "content": "hi"}).Code)
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodPost, "/api/servers/s1/files/directories", adminTok, map[string]any{"path": "sub"}).Code)
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodPost, "/api/servers/s1/files/move", adminTok, map[string]any{"sourcePath": "a.txt", "destPath": "b.txt"}).Code)
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodPost, "/api/servers/s1/files/copy", adminTok, map[string]any{"sourcePath": "a.txt", "destPath": "b.txt"}).Code)
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodDelete, "/api/servers/s1/files?path=a.txt", adminTok, nil).Code)

		// Multipart upload validations: unsafe targetPath, no files, unsafe dest, offline non-empty, offline empty.
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, map[string]string{"targetPath": "../escape"}, "files", "a.txt", []byte("x")))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, map[string]string{"targetPath": "sub"}, "", "", nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, map[string]string{"relativePaths": `["../evil.txt"]`}, "files", "a.txt", []byte("x")))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, nil, "files", "a.txt", []byte("data")))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, nil, "files", "empty.txt", nil))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		// Download, download-zip, extract-zip while node offline + extract-zip validation errors.
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=a.txt", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{"a.txt"}}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/extract-zip", adminTok, "not-multipart").Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files/extract-zip", adminTok, map[string]string{"targetPath": "../bad"}, "zipFile", "a.zip", []byte("PK")))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files/extract-zip", adminTok, nil, "", "", nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files/extract-zip", adminTok, nil, "zipFile", "a.zip", []byte("PK")))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("daemon error and malformed payload responses for upload, download, zip, extract", func(t *testing.T) {
		var ctrlFn func(ev *services.ControlEvent) (bool, string, []byte)
		env.registerDaemon("n1", func(ev *services.ControlEvent) (bool, string, []byte) {
			return ctrlFn(ev)
		})

		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return false, "disk full", nil }

		// Upload non-empty + empty failure.
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, nil, "files", "a.txt", []byte("abc")))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files", adminTok, nil, "files", "empty.txt", nil))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		// Download failure, invalid JSON, invalid base64.
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=a.txt", adminTok, nil).Code)

		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", []byte("{bad-json") }
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=a.txt", adminTok, nil).Code)

		badChunk, _ := json.Marshal(fileChunkPayload{Path: "a.txt", Content: "%%%not-base64%%%", EOF: true})
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", badChunk }
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=a.txt", adminTok, nil).Code)

		// Download-zip failure, invalid JSON, invalid base64.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return false, "zip err", nil }
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{"a.txt"}}).Code)

		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", []byte("{bad-json") }
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{"a.txt"}}).Code)

		badZip, _ := json.Marshal(compressPayload{Content: "%%%bad%%%", Filename: "x.zip"})
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", badZip }
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{"a.txt"}}).Code)

		// Extract-zip failure.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return false, "extract fail", nil }
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/servers/s1/files/extract-zip", adminTok, nil, "zipFile", "a.zip", []byte("PK")))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestW3GroupsErrorAccessDrainAndRolloutBranches(t *testing.T) {
	dbErr := errors.New("groups db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterGroups(api) })
	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "viewer", "r-viewer",
		"server_groups.read", "server_groups.update", "server_groups.delete", "tags.read", "tags.update")
	viewerRoleID := "r-viewer"
	viewerSlug := "viewer"
	env.db.onRowFn("GetUserWithRoleByID", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "outsider-1" {
			return db.GetUserWithRoleByIDRow{
				ID: "outsider-1", Username: "outsider-1", IsActive: true,
				RoleID: &viewerRoleID, RoleSlug: &viewerSlug,
				Permissions: []byte(`["server_groups.read","server_groups.update","server_groups.delete","tags.read","tags.update"]`),
			}, nil
		}
		return nil, pgx.ErrNoRows
	})
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		slug := "viewer"
		return []any{&slug, []byte(`[]`)}, nil
	})
	env.db.onRow("GetServerGroupOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetGroupMemberLevel", nil, pgx.ErrNoRows)

	t.Run("input helper branches", func(t *testing.T) {
		_, ok := restCreateGroupInput(map[string]any{"name": "g"})
		assert.False(t, ok)
		_, ok = restCreateGroupInput(map[string]any{"name": "g", "type": "game", "templateId": "t1"})
		assert.False(t, ok)
		_, ok = restCreateGroupInput(map[string]any{"name": "g", "type": "game", "templateId": "t1", "scaling": map[string]any{"minInstances": float64(1), "maxInstances": float64(2)}})
		assert.False(t, ok)
		assert.Nil(t, mapNodeSelector(map[string]any{"preferredNodes": 12345}))
	})

	t.Run("access denied 404 across group endpoints", func(t *testing.T) {
		cases := []struct {
			method string
			path   string
		}{
			{http.MethodPut, "/api/groups/g1"},
			{http.MethodGet, "/api/groups/g1/members"},
			{http.MethodPut, "/api/groups/g1/members/u2"},
			{http.MethodDelete, "/api/groups/g1/members/u2"},
			{http.MethodGet, "/api/groups/g1/tags"},
			{http.MethodPut, "/api/groups/g1/tags"},
			{http.MethodPost, "/api/groups/g1/release-servers"},
			{http.MethodPost, "/api/groups/g1/drain-capacity"},
			{http.MethodPost, "/api/groups/g1/drain-capacity/cancel"},
			{http.MethodPost, "/api/groups/g1/template-rollout"},
			{http.MethodDelete, "/api/groups/g1"},
		}
		for _, tc := range cases {
			assert.Equal(t, http.StatusNotFound, doReq(r, tc.method, tc.path, outsiderTok, nil).Code, tc.method+" "+tc.path)
		}
	})

	t.Run("nil tags service returns 500 TAGS_UNAVAILABLE", func(t *testing.T) {
		depsNoTags := *env.deps
		depsNoTags.Tags = nil
		rNoTags := env.router(func(api chi.Router) { depsNoTags.RegisterGroups(api) })
		assert.Equal(t, http.StatusInternalServerError, doReq(rNoTags, http.MethodGet, "/api/groups/g1/tags", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(rNoTags, http.MethodPut, "/api/groups/g1/tags", adminTok, map[string]any{"tagIds": []string{}}).Code)
	})

	t.Run("service errors, bad json, and member/tag/release/delete error branches", func(t *testing.T) {
		env.db.onRows("ListServerGroups", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/groups", adminTok, nil).Code)

		// Create service error (template not found).
		env.db.onRow("FindServerGroupIDByName", nil, pgx.ErrNoRows)
		env.db.onRow("GetTemplateByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/groups", adminTok, map[string]any{
			"name": "g1", "type": "game", "templateId": "missing",
			"scaling":      map[string]any{"minInstances": 1, "maxInstances": 2},
			"serverConfig": map[string]any{"memory": 1024},
		}).Code)

		// Update bad json & service error.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/groups/g1", adminTok, "{bad").Code)
		env.db.onRow("GetServerGroupByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/groups/g1", adminTok, map[string]any{"name": "New"}).Code)

		// Members GET error, PUT bad json / group 404 / user 404 / upsert errors, DELETE group 404 / delete error.
		env.db.onRows("ListGroupMembersWithUser", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/groups/g1/members", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/groups/g1/members/u2", adminTok, "{bad").Code)
		env.db.onRow("GetServerGroupByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/groups/g1/members/u2", adminTok, map[string]any{"level": "viewer"}).Code)

		ownerID := "admin-1"
		groupRow := db.GetServerGroupByIDRow{
			ID: "g1", Name: "G1", Type: db.ServerTypeGAME, TemplateID: "t1", OwnerID: &ownerID,
			TemplateDeploy: []byte(`{}`), Scaling: []byte(`{"minInstances":1,"maxInstances":2}`),
			ServerConfig: []byte(`{}`), NodeSelector: []byte(`{}`), Status: db.GroupStatusACTIVE,
		}
		env.db.onRow("GetServerGroupByID", groupRow, nil)
		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/groups/g1/members/u2", adminTok, map[string]any{"level": "viewer"}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin"}, nil)
		env.db.onExec("UpsertGroupMember", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/groups/g1/members/admin-1", adminTok, map[string]any{"level": "owner"}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/groups/g1/members/admin-1", adminTok, map[string]any{"level": "operator"}).Code)

		env.db.onRow("GetServerGroupByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/groups/g1/members/u2", adminTok, nil).Code)
		env.db.onRow("GetServerGroupByID", groupRow, nil)
		env.db.onExec("DeleteGroupMember", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/groups/g1/members/u2", adminTok, nil).Code)

		// Tags error paths + bad json.
		env.db.onRows("ListTagsForGroup", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/groups/g1/tags", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/groups/g1/tags", adminTok, "{bad").Code)
		env.db.onRow("CountTagsByIDs", int64(0), dbErr)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/groups/g1/tags", adminTok, map[string]any{"tagIds": []string{"t1"}}).Code)

		// Release-servers & delete group errors.
		env.db.onRows("ListServerIDsInGroup", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/groups/g1/release-servers", adminTok, nil).Code)

		env.db.onRow("CountServersInGroup", int64(2), nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/groups/g1", adminTok, nil).Code)
	})

	t.Run("drain capacity start/cancel and template rollout gradual/full happy paths", func(t *testing.T) {
		now := time.Now().UTC()
		ownerID := "admin-1"
		tplRev := int32(2)
		tplCount := int32(3)
		checksum := "abc123"
		pausedScaling := []byte(`{"minInstances":1,"maxInstances":3,"scalingMetric":"utilization"}`)
		drainingScaling := []byte(`{"minInstances":1,"maxInstances":3,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z"}}`)

		groupRow := db.GetServerGroupByIDRow{
			ID: "g1", Name: "Lobbies", Type: db.ServerTypeGAME, TemplateID: "t1", OwnerID: &ownerID,
			TemplateDeploy: []byte(`{"templateId":"t1","revision":1}`),
			Scaling:        pausedScaling, ServerConfig: []byte(`{"memory":1024}`), NodeSelector: []byte(`{}`),
			PlayerDistribution: db.PlayerDistributionStrategyBALANCE, StaticTemplatePolicy: db.StaticTemplatePolicyNONE,
			Status: db.GroupStatusPAUSED, CreatedAt: now, UpdatedAt: now,
			TemplateRevision: &tplRev, TemplateFileCount: &tplCount, TemplateChecksum: &checksum,
		}
		deployedRev := int32(1)
		env.db.onRow("GetServerGroupByID", groupRow, nil)
		env.db.onRows("ListGroupServerSummaries", []db.ListGroupServerSummariesRow{
			{
				ID: "s1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP,
				TemplateID: strPtr("t1"), TemplateRevision: &deployedRev,
			},
		}, nil)
		env.db.onRows("ListServerIDsInGroup", []string{}, nil)
		env.db.onRow("GetTemplateByID", db.Template{ID: "t1", Name: "Lobby", Checksum: &checksum, AllowedNodeIds: []byte(`[]`)}, nil)
		env.db.onRows("ListNodesBasic", []db.ListNodesBasicRow{}, nil)
		env.db.onExec("UpdateServerGroupScaling", 1, nil)
		env.db.onExec("UpdateServerGroupTemplateDeploy", 1, nil)

		// Drain start happy path.
		env.db.onRow("GetServerGroupForDrain", db.GetServerGroupForDrainRow{
			ID: "g1", Status: db.GroupStatusPAUSED, TemplateDeploy: []byte(`{}`), Scaling: pausedScaling,
		}, nil)
		recDrain := doReq(r, http.MethodPost, "/api/groups/g1/drain-capacity", adminTok, map[string]any{"kickMessage": "draining"})
		assert.Equal(t, http.StatusOK, recDrain.Code, recDrain.Body.String())

		// Drain cancel happy path.
		env.db.onRow("GetServerGroupForDrain", db.GetServerGroupForDrainRow{
			ID: "g1", Status: db.GroupStatusPAUSED, TemplateDeploy: []byte(`{}`), Scaling: drainingScaling,
		}, nil)
		recCancel := doReq(r, http.MethodPost, "/api/groups/g1/drain-capacity/cancel", adminTok, nil)
		assert.Equal(t, http.StatusOK, recCancel.Code, recCancel.Body.String())

		// Template rollout gradual & full happy paths (sync needed -> queues job or begins rollout).
		env.db.onRow("CreateJob", db.Job{ID: "j-rollout", Type: db.JobTypeGROUPTEMPLATEROLLOUT, Status: db.JobStatusPENDING}, nil)
		recGradual := doReq(r, http.MethodPost, "/api/groups/g1/template-rollout", adminTok, map[string]any{"mode": "gradual"})
		assert.Equal(t, http.StatusOK, recGradual.Code, recGradual.Body.String())

		recFull := doReq(r, http.MethodPost, "/api/groups/g1/template-rollout", adminTok, map[string]any{"mode": "full"})
		assert.Equal(t, http.StatusInternalServerError, recFull.Code, recFull.Body.String())
	})
}

func TestW3TemplatesAndDaemonTemplatesUncoveredBranches(t *testing.T) {
	dbErr := errors.New("templates db boom")
	env := newRouteTestEnv(t)
	storageRoot := t.TempDir()
	origStorage := templatessvc.StorageDir
	t.Cleanup(func() { templatessvc.StorageDir = origStorage })
	env.deps.Templates = templatessvc.NewService(env.store.Queries, env.deps.Nodes.Manager(), storageRoot)
	templatessvc.StorageDir = storageRoot

	dAuth := daemonauth.New(env.store, env.rdb, env.deps.Settings, nil)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterTemplates(api)
		env.deps.RegisterDaemonTemplates(api, dAuth)
	})
	adminTok := env.adminToken()

	t.Run("templates error branches, empty paths, sync happy path, and upload/zip errors", func(t *testing.T) {
		_, ok := restCreateTemplateInput(map[string]any{"name": "no-cfg"})
		assert.False(t, ok)

		env.db.onRows("ListTemplates", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/templates", adminTok, nil).Code)

		env.db.onRow("GetTemplateByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/templates/t1", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates", adminTok, "{bad").Code)
		env.db.onRow("GetTemplateByName", nil, pgx.ErrNoRows)
		env.db.onRow("CreateTemplate", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/templates", adminTok, map[string]any{
			"name": "T1", "defaultConfig": map[string]any{"memory": 1024},
		}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/templates/t1", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/templates/t1/entrypoint", adminTok, "{bad").Code)
		env.db.onRow("GetTemplateByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/templates/t1/entrypoint", adminTok, map[string]any{"entryPointJar": "a.jar"}).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/templates/t1", adminTok, nil).Code)

		// File endpoints errors + empty paths.
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/templates/t1/files", adminTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/templates/t1/files/a.txt/content", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodGet, "/api/templates/t1/files/", adminTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/templates/t1/files/a.txt", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/templates/t1/files/a.txt/content", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/templates/t1/files/a.txt/content", adminTok, map[string]any{"content": "hi"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/templates/t1/files/", adminTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/templates/t1/files/a.txt", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/t1/files/move", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/templates/t1/files/move", adminTok, map[string]any{"from": "a.txt", "to": "b.txt"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/t1/files/copy", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/templates/t1/files/copy", adminTok, map[string]any{"from": "a.txt", "to": "b.txt"}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/templates/t1/files/download-zip", adminTok, map[string]any{"paths": []string{"a.txt"}}).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/templates/t1/files/folder", adminTok, map[string]any{"path": "sub"}).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/templates/t1/manifest", adminTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/templates/t1/sync-status", adminTok, nil).Code)

		// Sync bad json, nil jobs, and enqueue error when River client is not started.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/t1/sync", adminTok, "{bad").Code)
		depsNoJobs := *env.deps
		depsNoJobs.Jobs = nil
		rNoJobs := env.router(func(api chi.Router) { depsNoJobs.RegisterTemplates(api) })
		assert.Equal(t, http.StatusInternalServerError, doReq(rNoJobs, http.MethodPost, "/api/templates/t1/sync", adminTok, map[string]any{"syncAll": true}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/templates/t1/sync", adminTok, map[string]any{"syncAll": true}).Code)

		// Upload files: no files provided -> 400; with relativePaths + template missing -> 404.
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/templates/t1/files", adminTok, nil, "", "", nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/templates/t1/files", adminTok, map[string]string{"relativePaths": `["sub/a.txt"]`}, "files", "a.txt", []byte("hi")))
		assert.Equal(t, http.StatusNotFound, rec.Code)

		// Extract zip: missing zipFile -> 400; valid zip + template missing -> 404.
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/templates/t1/files/extract-zip", adminTok, nil, "", "", nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, buildMultipartReq(t, http.MethodPost, "/api/templates/t1/files/extract-zip", adminTok, nil, "zipFile", "pack.zip", makeZipBytes(t, map[string]string{"a.txt": "ok"})))
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("daemon templates files error and archive build error/success", func(t *testing.T) {
		priv, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
		require.NoError(t, err)
		pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))

		env.db.onRow("GetNodeByID", db.Node{ID: "n1", Name: "Node1"}, nil)
		env.db.onRow("GetNodeSecurityByNodeID", db.NodeSecurity{NodeID: "n1", IsRegistered: true, PublicKey: &pubPEM}, nil)

		seq := 0
		signedDaemonGet := func(target string) *httptest.ResponseRecorder {
			seq++
			ts := time.Now().UnixMilli()
			nonce := fmt.Sprintf("%032x", seq)
			challenge := fmt.Sprintf("n1:%d:%s", ts, nonce)
			h := sha256.Sum256([]byte(challenge))
			sig, sErr := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h[:])
			require.NoError(t, sErr)
			return doReq(r, http.MethodGet, target, "", nil,
				[2]string{"x-node-id", "n1"},
				[2]string{"x-challenge", challenge},
				[2]string{"x-signature", base64.StdEncoding.EncodeToString(sig)},
				[2]string{"x-timestamp", fmt.Sprintf("%d", ts)},
				[2]string{"x-daemon-version", daemonauth.SupportedDaemonVersions.Min},
			)
		}

		checksum := "chk123456"
		tplRow := db.Template{
			ID: "tpl-arch", Name: "Lobby", Checksum: &checksum, AllowedNodeIds: []byte(`[]`),
		}
		env.db.onRow("GetTemplateAllowedNodeIDs", []byte(`[]`), nil)
		env.db.onRow("GetTemplateNodeSync", db.TemplateNodeSync{ID: "sync-1", TemplateID: "tpl-arch", NodeID: "n1"}, nil)
		env.db.onRow("GetTemplateByID", tplRow, nil)
		env.db.onRows("ListTemplateNodeSyncRows", []db.ListTemplateNodeSyncRowsRow{}, nil)
		env.db.onRow("CountServersUsingTemplate", int64(0), nil)
		env.db.onRow("CountGroupsUsingTemplate", int64(0), nil)

		// GET /{id}/files with unsafe path -> handleTemplateServiceErr (400 INVALID_PATH).
		assert.Equal(t, http.StatusBadRequest, signedDaemonGet("/api/daemon/templates/tpl-arch/files?path=../escape").Code)

		// GET /{id}/archive when template directory does not exist -> 400 ARCHIVE_ERROR.
		assert.Equal(t, http.StatusBadRequest, signedDaemonGet("/api/daemon/templates/tpl-arch/archive").Code)

		// Create template directory with a real file -> BuildTemplateArchive succeeds and streams 200 application/gzip!
		tplDir := filepath.Join(storageRoot, "tpl-arch")
		require.NoError(t, os.MkdirAll(tplDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(tplDir, "server.properties"), []byte("motd=test\n"), 0o644))

		recArch := signedDaemonGet("/api/daemon/templates/tpl-arch/archive")
		assert.Equal(t, http.StatusOK, recArch.Code, recArch.Body.String())
		assert.Equal(t, "application/gzip", recArch.Header().Get("Content-Type"))
		assert.NotEmpty(t, recArch.Body.Bytes())

		// FindByID fails after AssertTemplateAccessibleOnNode passes.
		env.db.onRow("GetTemplateByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, signedDaemonGet("/api/daemon/templates/tpl-arch/archive").Code)

		env.db.onRow("GetTemplateByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, signedDaemonGet("/api/daemon/templates/tpl-arch/archive").Code)
	})
}
