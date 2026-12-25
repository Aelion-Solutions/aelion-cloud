package routes

import (
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestSecW1ServersRouteJvmArgsJavaPathAndEnvHardening(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterServers(api) })
	adminTok := env.adminToken()
	opTok := env.opToken()
	now := time.Now().UTC()

	srvRow := db.Server{
		ID: "s1", Name: "Survival", NodeID: "n1",
		Software: db.ServerSoftwarePAPER, Version: "1.21.4", Port: 25565,
		Memory: 2048, MaxPlayers: 20, Status: db.ServerStatusSTOPPED,
		ManagementType: db.ServerManagementTypeSTANDALONE,
		JvmArgs:        []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
		CreatedAt: now, UpdatedAt: now,
	}

	t.Run("POST /api/servers rejects dangerous jvmArgs, javaPath, and env", func(t *testing.T) {
		badPayloads := []map[string]any{
			{"name": "s1", "jvmArgs": []string{"-Xmx16G"}},
			{"name": "s1", "jvmArgs": []string{"-Xms512M"}},
			{"name": "s1", "jvmArgs": []string{"-XX:OnOutOfMemoryError=/bin/sh"}},
			{"name": "s1", "jvmArgs": []string{"-javaagent:/tmp/evil.jar"}},
			{"name": "s1", "jvmArgs": []string{"@/etc/passwd"}},
			{"name": "s1", "jvmArgs": []string{"-Djava.security.policy=/tmp/p"}},
			{"name": "s1", "jvmArgs": []string{"-Dhttp.proxyHost=127.0.0.1"}},
			{"name": "s1", "javaPath": "/bin/sh"},
			{"name": "s1", "javaPath": "/tmp/java"},
			{"name": "s1", "javaPath": "./java"},
			{"name": "s1", "environment": map[string]string{"LD_PRELOAD": "/tmp/evil.so"}},
			{"name": "s1", "environment": map[string]string{"JAVA_TOOL_OPTIONS": "-javaagent:/tmp/x.jar"}},
			{"name": "s1", "environment": map[string]string{"IBM_JAVA_OPTIONS": "-Xmx32G"}},
		}
		for _, body := range badPayloads {
			rec := doReq(r, http.MethodPost, "/api/servers", adminTok, body)
			assert.Equal(t, http.StatusBadRequest, rec.Code, "expected 400 for body %+v, got body=%s", body, rec.Body.String())
		}
	})

	t.Run("POST /api/servers forbids non-admin custom javaPath", func(t *testing.T) {
		opWithCreate := env.sign("op-create", "operator", "r-op", "servers.create", "servers.read")
		rec := doReq(r, http.MethodPost, "/api/servers", opWithCreate, map[string]any{
			"name":     "s-custom-java",
			"javaPath": "/usr/bin/java",
		})
		assert.Equal(t, http.StatusForbidden, rec.Code)

		// Operator without servers.create is still rejected.
		rec2 := doReq(r, http.MethodPost, "/api/servers", opTok, map[string]any{
			"name":     "s-custom-java-2",
			"javaPath": "/usr/bin/java",
		})
		assert.Equal(t, http.StatusForbidden, rec2.Code)
	})

	t.Run("PUT /api/servers/{id} rejects dangerous jvmArgs, javaPath, and env, and accepts Aikar+ZGC flags", func(t *testing.T) {
		env.db.onRow("GetServerByID", srvRow, nil)
		env.db.onRow("UpdateServerRow", srvRow, nil)

		badUpdates := []map[string]any{
			{"jvmArgs": []string{"-Xmx32G"}},
			{"jvmArgs": []string{"-Xms4G"}},
			{"jvmArgs": []string{"-Xms512M"}},
			{"jvmArgs": []string{"-XX:OnError=/tmp/pwn.sh"}},
			{"jvmArgs": []string{"-agentpath:/tmp/pwn.so"}},
			{"jvmArgs": []string{"@argfile"}},
			{"javaPath": "/usr/bin/java"},
			{"environment": map[string]string{"BASH_ENV": "/tmp/pwn.sh"}},
		}
		for _, body := range badUpdates {
			rec := doReq(r, http.MethodPut, "/api/servers/s1", adminTok, body)
			assert.Equal(t, http.StatusBadRequest, rec.Code, "expected 400 for PUT body %+v", body)
		}

		// Legacy pre-hardening server whose DB row still holds ["-Xms512M"] can save
		// unchanged ["-Xms512M"] (or migrate while adding safe flags), while still
		// rejecting arbitrary -Xms4G/-Xmx32G/RCE flags.
		legacyRow := srvRow
		legacyRow.JvmArgs = []byte(`["-Xms512M"]`)
		env.db.onRow("GetServerByID", legacyRow, nil)
		env.db.onRow("UpdateServerRow", srvRow, nil)
		recLegacyOK := doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{
			"jvmArgs": []string{"-Xms512M", "-XX:+UseG1GC"},
		})
		assert.Equal(t, http.StatusOK, recLegacyOK.Code, "legacy server save should succeed: %s", recLegacyOK.Body.String())
		recLegacyBad := doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{
			"jvmArgs": []string{"-Xms512M", "-Xmx32G"},
		})
		assert.Equal(t, http.StatusBadRequest, recLegacyBad.Code)
		env.db.onRow("GetServerByID", srvRow, nil)

		// Valid Aikar's G1GC + Paper/Velocity flags succeed cleanly.
		recOK := doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{
			"jvmArgs": []string{
				"-XX:+UseG1GC",
				"-XX:+ParallelRefProcEnabled",
				"-XX:MaxGCPauseMillis=200",
				"-XX:+UnlockExperimentalVMOptions",
				"-XX:+DisableExplicitGC",
				"-XX:+AlwaysPreTouch",
				"-XX:G1NewSizePercent=30",
				"-XX:G1HeapRegionSize=8M",
				"-XX:InitiatingHeapOccupancyPercent=15",
				"-XX:SurvivorRatio=32",
				"-XX:+PerfDisableSharedMem",
				"-XX:MaxTenuringThreshold=1",
				"-Dusing.aikars.flags=https://mcflags.emc.gs",
				"-Daikars.new.flags=true",
				"-Dfile.encoding=UTF-8",
				"--add-modules=jdk.incubator.vector",
				"--add-opens=java.base/java.lang=ALL-UNNAMED",
			},
			"environment": map[string]string{"MINECRAFT_EULA": "true"},
		})
		assert.Equal(t, http.StatusOK, recOK.Code, "valid Minecraft JVM flags rejected: %s", recOK.Body.String())
	})
}
