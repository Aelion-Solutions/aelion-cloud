package routes

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestW2DecodeJSONAndServiceErrorMappings(t *testing.T) {
	t.Run("decodeJSON surfaces clean actionable errors and 413 on MaxBytesError", func(t *testing.T) {
		type sample struct {
			Count int `json:"count"`
		}

		// Empty body.
		recEmpty := httptest.NewRecorder()
		var out sample
		assert.False(t, decodeJSON(recEmpty, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("")), &out))
		assert.Equal(t, http.StatusBadRequest, recEmpty.Code)
		assert.Contains(t, recEmpty.Body.String(), "Request body is empty")

		// Truncated JSON -> unexpected EOF syntax error.
		recTrunc := httptest.NewRecorder()
		assert.False(t, decodeJSON(recTrunc, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"count":`)), &out))
		assert.Equal(t, http.StatusBadRequest, recTrunc.Code)
		assert.Contains(t, recTrunc.Body.String(), "Invalid JSON syntax")

		// Syntax error with byte offset.
		recSyntax := httptest.NewRecorder()
		assert.False(t, decodeJSON(recSyntax, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"count":!}`)), &out))
		assert.Equal(t, http.StatusBadRequest, recSyntax.Code)
		assert.Contains(t, recSyntax.Body.String(), "byte offset")

		// Type mismatch with field name.
		recType := httptest.NewRecorder()
		assert.False(t, decodeJSON(recType, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"count":"nope"}`)), &out))
		assert.Equal(t, http.StatusBadRequest, recType.Code)
		assert.Contains(t, recType.Body.String(), `Invalid value type for field`)
		assert.Contains(t, recType.Body.String(), `count`)

		// MaxBytesReader limit -> 413 PAYLOAD_TOO_LARGE.
		recLarge := httptest.NewRecorder()
		reqLarge := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"count":1234567890}`))
		reqLarge.Body = http.MaxBytesReader(recLarge, reqLarge.Body, 4)
		assert.False(t, decodeJSON(recLarge, reqLarge, &out))
		assert.Equal(t, http.StatusRequestEntityTooLarge, recLarge.Code)
		assert.Contains(t, recLarge.Body.String(), "PAYLOAD_TOO_LARGE")
	})

	t.Run("handleServiceErr maps 429, 409, and 503 accurately", func(t *testing.T) {
		cases := []struct {
			code       string
			wantStatus int
		}{
			{"ACTION_THROTTLED", http.StatusTooManyRequests},
			{"SERVER_RUNNING", http.StatusConflict},
			{"GROUP_AUTOSCALE_CONFLICT", http.StatusConflict},
			{"NODE_OFFLINE", http.StatusServiceUnavailable},
			{"NODE_DRAINING", http.StatusServiceUnavailable},
			{"FILE_NODE_UNAVAILABLE", http.StatusServiceUnavailable},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			handleServiceErr(rec, common.Err("err", tc.code))
			assert.Equal(t, tc.wantStatus, rec.Code, "code=%s", tc.code)
		}
	})

	t.Run("contentDispositionAttachment sanitizes header injection characters", func(t *testing.T) {
		got := contentDispositionAttachment(`../../evil"name` + "\r\nX-Injected: 1.zip")
		assert.True(t, strings.HasPrefix(got, "attachment;"))
		assert.NotContains(t, got, "\r")
		assert.NotContains(t, got, "\n")
		assert.NotContains(t, got, "..")

		assert.Equal(t, `attachment; filename=download`, contentDispositionAttachment(".."))
		assert.Equal(t, `attachment; filename=server.properties`, contentDispositionAttachment("dir/server.properties"))
	})
}

func TestW2ServerFileDownloadMidStreamDoesNotCorruptBinaryWithJSON(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerFiles(sr) })
	})
	adminTok := env.adminToken()

	srv := db.Server{ID: "s1", Name: "Survival", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE}
	env.db.onRow("GetServerByID", srv, nil)

	chunkCall := 0
	env.registerDaemon("n1", func(_ *services.ControlEvent) (bool, string, []byte) {
		chunkCall++
		if chunkCall == 1 {
			payload, _ := json.Marshal(fileChunkPayload{
				Path:      `dir/my "file".dat`,
				Content:   base64.StdEncoding.EncodeToString([]byte("BINHEADER")),
				Offset:    0,
				Length:    9,
				TotalSize: 18,
				EOF:       false,
			})
			return true, "", payload
		}
		// Second chunk fails mid-stream!
		return false, "disk I/O error", nil
	})

	rec := doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=dir/file.dat", adminTok, nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/octet-stream", rec.Header().Get("Content-Type"))
	assert.Equal(t, "18", rec.Header().Get("Content-Length"))
	assert.True(t, strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;"))
	// Crucially, body must contain ONLY the first binary chunk and NO appended JSON error envelope!
	assert.Equal(t, "BINHEADER", rec.Body.String())
	assert.NotContains(t, rec.Body.String(), `"success":false`)
}

func TestW2UploadReaderChunksEnforcesMaxBytes(t *testing.T) {
	env := newRouteTestEnv(t)
	srv := db.Server{ID: "s1", Name: "Survival", NodeID: "n1"}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/servers/s1/files", nil)

	ok := env.deps.uploadReaderChunks(rec, req, srv, bytes.NewReader([]byte("0123456789")), "test.bin", 5)
	assert.False(t, ok)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Contains(t, rec.Body.String(), "FILE_TOO_LARGE")
}

func TestW2ResolvePublicPanelURLIgnoresSpoofedHost(t *testing.T) {
	env := newRouteTestEnv(t)
	env.deps.Cfg.Server.Port = 8080
	env.deps.Cfg.Server.TrustProxy = false
	env.deps.Cfg.CORS.Origins = []string{"https://panel.allowed.example"}

	// Spoofed Host header and untrusted X-Forwarded-Proto are ignored; falls back to localhost:<port>.
	reqSpoof := httptest.NewRequest(http.MethodPost, "/api/nodes/n1/migrate", nil)
	reqSpoof.Host = "evil.attacker.example"
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	assert.Equal(t, "http://localhost:8080", env.deps.resolvePublicPanelURL(reqSpoof))

	// Allowed CORS origin host or loopback is permitted when no explicit public URL is configured.
	reqAllowed := httptest.NewRequest(http.MethodPost, "/api/nodes/n1/migrate", nil)
	reqAllowed.Host = "panel.allowed.example"
	reqAllowed.TLS = &tls.ConnectionState{}
	assert.Equal(t, "https://panel.allowed.example", env.deps.resolvePublicPanelURL(reqAllowed))

	// Configured env PublicBackendURL takes precedence over r.Host.
	env.deps.Cfg.URLs.PublicBackendURL = "https://canonical.example.com/api"
	assert.Equal(t, "https://canonical.example.com", env.deps.resolvePublicPanelURL(reqSpoof))

	// Configured DB setting urls.backendUrl takes highest precedence.
	env.db.onRow("GetSetting", db.SystemSetting{Key: "urls.backendUrl", Value: "https://db-configured.example.com", Type: "string", Category: "urls"}, nil)
	assert.Equal(t, "https://db-configured.example.com", env.deps.resolvePublicPanelURL(reqSpoof))

	// Production FrontendURL fallback works when PublicBackendURL and DB setting are absent.
	env2 := newRouteTestEnv(t)
	env2.deps.Cfg.Server.Env = config.EnvProduction
	env2.deps.Cfg.URLs.FrontendURL = "https://prod-ui.example.com"
	assert.Equal(t, "https://prod-ui.example.com", env2.deps.resolvePublicPanelURL(reqSpoof))
}

func TestW2SettingsRouteRedactsMailPasswordAndPreservesPlaceholder(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterSettings(api) })
	adminTok := env.adminToken()

	env.db.onRows("ListSettingsByCategory", []db.SystemSetting{
		{ID: "s1", Key: "mail.host", Value: "smtp.example.com", Type: "string", Category: "mail"},
		{ID: "s2", Key: "mail.password", Value: "top-secret-pass", Type: "string", Category: "mail"},
	}, nil)

	rec := doReq(r, http.MethodGet, "/api/settings/category/mail", adminTok, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "top-secret-pass")
	assert.Contains(t, rec.Body.String(), settings.RedactedSecretPlaceholder)

	// PUT /api/settings/mail.password succeeds and never fails on redaction.
	env.db.onRow("GetSetting", db.SystemSetting{ID: "s2", Key: "mail.password", Value: "top-secret-pass", Type: "string", Category: "mail"}, nil)
	env.db.onRow("UpsertSetting", db.SystemSetting{ID: "s2", Key: "mail.password", Value: "new-secret", Type: "string", Category: "mail"}, nil)
	recPut := doReq(r, http.MethodPut, "/api/settings/mail.password", adminTok, map[string]any{"value": "new-secret"})
	assert.Equal(t, http.StatusOK, recPut.Code)
}

func TestW2TemplateUploadCleansStagingOnError(t *testing.T) {
	env := newRouteTestEnv(t)
	storageRoot := t.TempDir()
	origStorage := templatessvc.StorageDir
	t.Cleanup(func() { templatessvc.StorageDir = origStorage })
	env.deps.Templates = templatessvc.NewService(env.store.Queries, env.deps.Nodes.Manager(), storageRoot)
	templatessvc.StorageDir = storageRoot

	r := env.router(func(api chi.Router) { env.deps.RegisterTemplates(api) })
	adminTok := env.adminToken()

	// Template missing in DB triggers service error; staging directory must be cleaned up by defer.
	req := buildMultipartReq(t, http.MethodPost, "/api/templates/tpl-clean/files", adminTok, nil, "files", "notes.txt", []byte("hi"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	tmpDir := filepath.Join(storageRoot, "tpl-clean", ".upload-tmp")
	entries, err := os.ReadDir(tmpDir)
	if err == nil {
		assert.Empty(t, entries, "staging directory must be removed after failed upload")
	}
}

func TestW2AuthRateLimitAppliedToSetupAndNodeRegister(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterSetup(api)
		env.deps.RegisterNodes(api)
	})

	// RateLimit.Auth allows 30 requests / 15m per IP; 31st request must be rate-limited with Retry-After.
	env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
	for i := 0; i < 30; i++ {
		rec := doReq(r, http.MethodGet, "/api/setup/verify-token", "", nil)
		require.Equal(t, http.StatusOK, rec.Code, "attempt %d", i+1)
	}
	rec31 := doReq(r, http.MethodGet, "/api/setup/verify-token", "", nil)
	assert.Equal(t, http.StatusTooManyRequests, rec31.Code)
	assert.NotEmpty(t, rec31.Header().Get("Retry-After"))

	// Register shares Auth IP bucket so brute-force across register is also blocked.
	recReg := doReq(r, http.MethodPost, "/api/nodes/register", "", map[string]any{"token": "t", "publicKey": "k"})
	assert.Equal(t, http.StatusTooManyRequests, recReg.Code)
}
