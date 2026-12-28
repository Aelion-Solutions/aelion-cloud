package routes

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestModuleRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(r chi.Router) {
		env.deps.RegisterTemplates(r)
		env.deps.RegisterGroups(r)
		env.deps.RegisterServers(r)
		env.deps.RegisterPlugins(r)
	})
	admin := env.adminToken()

	tpl := db.Template{ID: "t1", Name: "Lobby"}
	env.db.onRowFn("GetTemplateByID", func(...any) (any, error) { return tpl, nil })
	env.db.onRowFn("SetTemplateModules", func(args ...any) (any, error) {
		tpl.Modules, _ = args[0].([]byte)
		return tpl, nil
	})
	group := "g1"
	server := db.GetServerModuleSourcesRow{ID: "s1", Name: "Proxy", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.4"}
	env.db.onRowFn("GetServerModuleSources", func(...any) (any, error) { return server, nil })
	env.db.onRowFn("SetServerModules", func(args ...any) (any, error) {
		server.Modules, _ = args[0].([]byte)
		return db.Server{ID: "s1"}, nil
	})

	t.Run("template list", func(t *testing.T) {
		url := "/api/templates/t1/modules"
		assert.JSONEq(t, `{"modules":null}`, moduleData(t, doReq(r, http.MethodGet, url, admin, nil).Body.Bytes()))

		rec := doReq(r, http.MethodPut, url, admin, `{"modules":[{"id":"signs","required":true}]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `{"modules":[{"id":"signs","required":true}]}`, moduleData(t, rec.Body.Bytes()))

		for name, body := range map[string]string{
			"missing field": `{}`,
			"unknown id":    `{"modules":[{"id":"nope"}]}`,
			"aero itself":   `{"modules":[{"id":"aero"}]}`,
		} {
			assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, url, admin, body).Code, name)
		}
		assert.JSONEq(t, `[{"id":"signs","required":true}]`, string(tpl.Modules), "a refused request must not change the list")
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, url, env.viewerToken(), `{"modules":null}`).Code)

		require.Equal(t, http.StatusOK, doReq(r, http.MethodPut, url, admin, `{"modules":null}`).Code)
		assert.Nil(t, tpl.Modules)
	})

	t.Run("server list and state", func(t *testing.T) {
		url := "/api/servers/s1/modules"
		rec := doReq(r, http.MethodPut, url, admin, `{"modules":[{"id":"signs"}]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var view struct {
			Managed, Pending bool
			Modules          []struct{ ID, Status, Origin string }
		}
		require.NoError(t, json.Unmarshal([]byte(moduleData(t, rec.Body.Bytes())), &view))
		assert.True(t, view.Managed && view.Pending)
		require.Len(t, view.Modules, 1)
		assert.Equal(t, "pending", view.Modules[0].Status)

		server.GroupID = &group
		assert.Equal(t, http.StatusConflict, doReq(r, http.MethodPut, url, admin, `{"modules":[]}`).Code)
	})

	t.Run("options and approval", func(t *testing.T) {
		rec := doReq(r, http.MethodGet, "/api/plugins/modules", env.viewerToken(), nil)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"id":"signs"`)
		assert.NotContains(t, rec.Body.String(), `"id":"aero"`)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/plugins/modules/signs/version", env.viewerToken(), `{"version":"1.0.0"}`).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/plugins/modules/aero/version", admin, `{"version":"1.0.0"}`).Code)
	})
}

func moduleData(t *testing.T, raw []byte) string {
	t.Helper()
	var body struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(raw, &body), string(raw))
	return string(body.Data)
}
