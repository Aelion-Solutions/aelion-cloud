package routes

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
)

func TestTemplateFileDownloadEnforcesSafeAttachmentHeaders(t *testing.T) {
	env := newRouteTestEnv(t)
	origStorage := templatessvc.StorageDir
	storageRoot := t.TempDir()
	templatessvc.StorageDir = storageRoot
	t.Cleanup(func() { templatessvc.StorageDir = origStorage })

	tplDir := filepath.Join(storageRoot, "tpl-xss")
	require.NoError(t, os.MkdirAll(tplDir, 0o755))
	xmlPayload := `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><script>alert(1)</script></html>`
	require.NoError(t, os.WriteFile(filepath.Join(tplDir, "config.xml"), []byte(xmlPayload), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tplDir, ".manifest.json"), []byte(`{"internal":true}`), 0o644))

	r := env.router(func(api chi.Router) { env.deps.RegisterTemplates(api) })
	adminTok := env.adminToken()

	rec := doReq(r, http.MethodGet, "/api/templates/tpl-xss/files/config.xml", adminTok, nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/octet-stream", rec.Header().Get("Content-Type"))
	assert.Contains(t, rec.Header().Get("Content-Disposition"), "attachment;")
	assert.Contains(t, rec.Header().Get("Content-Disposition"), "config.xml")
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "default-src 'none'")

	// Hidden internal template entries must not be downloadable.
	recHidden := doReq(r, http.MethodGet, "/api/templates/tpl-xss/files/.manifest.json", adminTok, nil)
	assert.Equal(t, http.StatusBadRequest, recHidden.Code)
}
