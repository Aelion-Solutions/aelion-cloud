package routes

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestPaginationHelpers(t *testing.T) {
	pq, ok := parseOptionalPagination(url.Values{})
	require.True(t, ok)
	assert.False(t, pq.requested)

	items, meta := paginateSlice([]string{"a", "b", "c"}, pq)
	assert.Equal(t, []string{"a", "b", "c"}, items)
	assert.Equal(t, 3, meta.Total)
	assert.Equal(t, 3, meta.Limit)
	assert.Equal(t, 0, meta.Offset)
	assert.False(t, meta.HasMore)

	// Nil slice normalizes to empty non-nil slice.
	emptyItems, emptyMeta := paginateSlice[string](nil, pq)
	assert.NotNil(t, emptyItems)
	assert.Len(t, emptyItems, 0)
	assert.Equal(t, 0, emptyMeta.Total)

	// Explicit limit & offset.
	pq2, ok := parseOptionalPagination(url.Values{"limit": {"2"}, "offset": {"1"}})
	require.True(t, ok)
	assert.True(t, pq2.requested)
	page, meta2 := paginateSlice([]string{"a", "b", "c", "d"}, pq2)
	assert.Equal(t, []string{"b", "c"}, page)
	assert.Equal(t, 4, meta2.Total)
	assert.Equal(t, 2, meta2.Limit)
	assert.Equal(t, 1, meta2.Offset)
	assert.True(t, meta2.HasMore)

	// Offset past end returns empty slice with hasMore=false.
	pqPast, ok := parseOptionalPagination(url.Values{"offset": {"99"}})
	require.True(t, ok)
	assert.Equal(t, defaultPageLimit, pqPast.limit)
	pagePast, metaPast := paginateSlice([]string{"a", "b"}, pqPast)
	assert.Empty(t, pagePast)
	assert.Equal(t, 2, metaPast.Total)
	assert.False(t, metaPast.HasMore)

	// Invalid values fail validation.
	for _, bad := range []url.Values{
		{"limit": {"0"}},
		{"limit": {"501"}},
		{"limit": {"abc"}},
		{"offset": {"-1"}},
		{"offset": {"bad"}},
	} {
		_, ok := parseOptionalPagination(bad)
		assert.False(t, ok, "expected invalid optional pagination for %v", bad)
		_, _, okB := parseBoundedPagination(bad, 50)
		assert.False(t, okB, "expected invalid bounded pagination for %v", bad)
	}

	lim, off, ok := parseBoundedPagination(url.Values{"limit": {"25"}, "offset": {"10"}}, 50)
	require.True(t, ok)
	assert.Equal(t, 25, lim)
	assert.Equal(t, 10, off)
}

func TestListEndpointsSiblingPagination(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterServers(api)
		env.deps.RegisterNodes(api)
		env.deps.RegisterGroups(api)
		env.deps.RegisterTemplates(api)
		env.deps.RegisterUsers(api)
		env.deps.RegisterLogs(api)
		env.deps.RegisterJobs(api)
	})
	adminTok := env.adminToken()

	now := time.Now().UTC()
	adminSlug := "admin"
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		return []any{&adminSlug, []byte(`["*"]`)}, nil
	})

	// Seed 3 servers, 3 nodes, 3 templates, 3 users, 2 audit logs, 2 system logs, 2 jobs.
	env.db.onRows("ListServers", []any{
		db.Server{ID: "s1", Name: "S1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusSTOPPED, JvmArgs: []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
		db.Server{ID: "s2", Name: "S2", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusSTOPPED, JvmArgs: []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
		db.Server{ID: "s3", Name: "S3", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusSTOPPED, JvmArgs: []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
	}, nil)
	env.db.onRows("ListNodes", []any{
		db.Node{ID: "n1", Name: "N1", Hostname: "h1", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now},
		db.Node{ID: "n2", Name: "N2", Hostname: "h2", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now},
		db.Node{ID: "n3", Name: "N3", Hostname: "h3", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now},
	}, nil)
	env.db.onRows("ListServerGroups", []any{}, nil)
	env.db.onRows("ListTemplates", []any{
		db.Template{ID: "t1", Name: "T1", ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4", Files: []byte(`[]`), DefaultConfig: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
		db.Template{ID: "t2", Name: "T2", ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4", Files: []byte(`[]`), DefaultConfig: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
	}, nil)
	env.db.onRows("ListTemplateNodeSyncRows", []any{}, nil)
	env.db.onRow("CountServersUsingTemplate", int64(0), nil)
	env.db.onRow("CountGroupsUsingTemplate", int64(0), nil)
	env.db.onRows("ListUsersWithRole", []any{
		db.ListUsersWithRoleRow{ID: "u1", Username: "alice", Email: "a@example.com", IsActive: true, CreatedAt: now, UpdatedAt: now},
		db.ListUsersWithRoleRow{ID: "u2", Username: "bob", Email: "b@example.com", IsActive: true, CreatedAt: now, UpdatedAt: now},
	}, nil)
	env.db.onRows("ListAuditLogs", []any{}, nil)
	env.db.onRow("CountAuditLogs", int64(7), nil)
	env.db.onRows("ListSystemLogs", []any{}, nil)
	env.db.onRow("CountSystemLogs", int64(9), nil)
	env.db.onRows("ListJobs", []any{
		db.Job{ID: "j1", Type: db.JobTypeSERVERSTART, Status: db.JobStatusCOMPLETED, Payload: []byte(`{}`), CreatedAt: now},
	}, nil)
	env.db.onRow("CountJobs", int32(4), nil)

	decodeBody := func(t *testing.T, recCode int, raw []byte) map[string]any {
		t.Helper()
		require.Equal(t, http.StatusOK, recCode, string(raw))
		var out map[string]any
		require.NoError(t, json.Unmarshal(raw, &out))
		return out
	}

	// Unpaginated default returns all items + pagination metadata.
	recAll := doReq(r, http.MethodGet, "/api/servers", adminTok, nil)
	bodyAll := decodeBody(t, recAll.Code, recAll.Body.Bytes())
	assert.Len(t, bodyAll["data"].([]any), 3)
	assert.Equal(t, map[string]any{"total": float64(3), "limit": float64(3), "offset": float64(0), "hasMore": false}, bodyAll["pagination"])

	// Paginated slice returns exact slice + hasMore=true.
	recPage := doReq(r, http.MethodGet, "/api/servers?limit=2&offset=0", adminTok, nil)
	bodyPage := decodeBody(t, recPage.Code, recPage.Body.Bytes())
	assert.Len(t, bodyPage["data"].([]any), 2)
	assert.Equal(t, map[string]any{"total": float64(3), "limit": float64(2), "offset": float64(0), "hasMore": true}, bodyPage["pagination"])

	// Nodes, Groups, Templates, Users emit sibling pagination.
	for _, tc := range []struct {
		path      string
		wantTotal float64
		wantLen   int
	}{
		{"/api/nodes?limit=2&offset=1", 3, 2},
		{"/api/groups", 0, 0},
		{"/api/templates?limit=1", 2, 1},
		{"/api/users?limit=1&offset=1", 2, 1},
	} {
		rec := doReq(r, http.MethodGet, tc.path, adminTok, nil)
		body := decodeBody(t, rec.Code, rec.Body.Bytes())
		assert.Len(t, body["data"].([]any), tc.wantLen, tc.path)
		pag := body["pagination"].(map[string]any)
		assert.Equal(t, tc.wantTotal, pag["total"], tc.path)
	}

	// Audit logs, System logs, Jobs preserve existing data shape + sibling pagination.
	recAudit := doReq(r, http.MethodGet, "/api/logs/audit?limit=5&offset=0", adminTok, nil)
	bodyAudit := decodeBody(t, recAudit.Code, recAudit.Body.Bytes())
	assert.Equal(t, map[string]any{"total": float64(7), "limit": float64(5), "offset": float64(0), "hasMore": true}, bodyAudit["pagination"])

	recSys := doReq(r, http.MethodGet, "/api/logs/system?limit=5&offset=0", adminTok, nil)
	bodySys := decodeBody(t, recSys.Code, recSys.Body.Bytes())
	assert.Equal(t, map[string]any{"total": float64(9), "limit": float64(5), "offset": float64(0), "hasMore": true}, bodySys["pagination"])

	recJobs := doReq(r, http.MethodGet, "/api/jobs?limit=1&offset=0", adminTok, nil)
	bodyJobs := decodeBody(t, recJobs.Code, recJobs.Body.Bytes())
	assert.Len(t, bodyJobs["data"].([]any), 1)
	assert.Equal(t, map[string]any{"total": float64(4), "limit": float64(1), "offset": float64(0), "hasMore": true}, bodyJobs["pagination"])

	// Invalid pagination rejected with 400 on every paginated route.
	for _, ep := range []string{
		"/api/servers?limit=0",
		"/api/nodes?limit=501",
		"/api/groups?offset=-1",
		"/api/templates?limit=abc",
		"/api/users?offset=-5",
		"/api/logs/audit?limit=999",
		"/api/logs/system?offset=-1",
		"/api/jobs?limit=0",
	} {
		rec := doReq(r, http.MethodGet, ep, adminTok, nil)
		assert.Equal(t, http.StatusBadRequest, rec.Code, ep)
	}
}

func TestCustomPluginCRUDRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterPlugins(api) })
	adminTok := env.adminToken()

	var storedJSON string
	env.db.onRowFn("GetSetting", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "plugins.customSources" && storedJSON != "" {
			return db.SystemSetting{ID: "s1", Key: "plugins.customSources", Value: storedJSON, Type: "json", Category: "aero"}, nil
		}
		return db.SystemSetting{ID: "s1", Key: "plugins.customSources", Value: "[]", Type: "json", Category: "aero"}, nil
	})
	env.db.onRowFn("UpsertSetting", func(args ...any) (any, error) {
		if len(args) >= 3 {
			if val, ok := args[2].(string); ok {
				storedJSON = val
			}
		}
		return db.SystemSetting{ID: "s1", Key: "plugins.customSources", Value: storedJSON, Type: "json", Category: "aero"}, nil
	})

	// Create Forgejo custom source -> 201 with redacted view.
	recCreate := doReq(r, http.MethodPost, "/api/plugins/custom", adminTok, map[string]any{
		"id":            "forge-plug",
		"displayName":   "Forge Plugin",
		"provider":      plugins.ProviderForgejo,
		"baseUrl":       "https://git.example.com",
		"repo":          "team/forge-plug",
		"token":         "fj_secret_tok",
		"softwares":     []string{"PAPER"},
		"assetPrefixes": map[string]string{"PAPER": "forge-"},
		"enabled":       true,
	})
	require.Equal(t, http.StatusCreated, recCreate.Code, recCreate.Body.String())
	assert.Contains(t, recCreate.Body.String(), `"tokenConfigured":true`)
	assert.NotContains(t, recCreate.Body.String(), "fj_secret_tok")

	// Duplicate create -> 409.
	recDup := doReq(r, http.MethodPost, "/api/plugins/custom", adminTok, map[string]any{
		"id":            "forge-plug",
		"displayName":   "Dup",
		"provider":      plugins.ProviderForgejo,
		"baseUrl":       "https://git.example.com",
		"repo":          "team/forge-plug",
		"assetPrefixes": map[string]string{"PAPER": "forge-"},
		"enabled":       true,
	})
	assert.Equal(t, http.StatusConflict, recDup.Code)

	// Invalid provider -> 400.
	recBad := doReq(r, http.MethodPost, "/api/plugins/custom", adminTok, map[string]any{
		"id":       "bad-src",
		"provider": "svn",
	})
	assert.Equal(t, http.StatusBadRequest, recBad.Code)

	// Update omitting token preserves existing inline secret!
	recUpdate := doReq(r, http.MethodPut, "/api/plugins/custom/forge-plug", adminTok, map[string]any{
		"displayName":   "Forge Plugin v2",
		"provider":      plugins.ProviderForgejo,
		"baseUrl":       "https://git.example.com",
		"repo":          "team/forge-plug",
		"assetPrefixes": map[string]string{"PAPER": "forge-"},
		"enabled":       true,
	})
	require.Equal(t, http.StatusOK, recUpdate.Code, recUpdate.Body.String())
	assert.Contains(t, recUpdate.Body.String(), `"tokenConfigured":true`)

	// Update with clearToken:true removes inline token.
	recClear := doReq(r, http.MethodPut, "/api/plugins/custom/forge-plug", adminTok, map[string]any{
		"displayName":   "Forge Plugin v2",
		"provider":      plugins.ProviderForgejo,
		"baseUrl":       "https://git.example.com",
		"repo":          "team/forge-plug",
		"assetPrefixes": map[string]string{"PAPER": "forge-"},
		"enabled":       true,
		"clearToken":    true,
	})
	require.Equal(t, http.StatusOK, recClear.Code, recClear.Body.String())
	assert.Contains(t, recClear.Body.String(), `"tokenConfigured":false`)

	// Update / Delete unknown -> 404.
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/plugins/custom/missing", adminTok, map[string]any{"provider": "github"}).Code)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/plugins/custom/missing", adminTok, nil).Code)

	// Delete existing -> 200.
	recDel := doReq(r, http.MethodDelete, "/api/plugins/custom/forge-plug", adminTok, nil)
	assert.Equal(t, http.StatusOK, recDel.Code, recDel.Body.String())
}
