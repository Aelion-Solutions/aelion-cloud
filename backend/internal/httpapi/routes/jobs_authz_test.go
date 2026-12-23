package routes

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestJobCreateExtraPermDenied(t *testing.T) {
	stopGate := jobs.CreateGateFor(db.JobTypeSERVERSTOP)

	t.Run("jobs.create alone is denied for SERVER_STOP", func(t *testing.T) {
		p := &auth.Principal{UserID: "u1", Role: "custom", Permissions: []string{"jobs.create"}}
		if !jobCreateExtraPermDenied(p, stopGate) {
			t.Fatal("expected denial")
		}
	})

	t.Run("jobs.create + servers.execute is allowed", func(t *testing.T) {
		p := &auth.Principal{UserID: "u1", Role: "custom", Permissions: []string{"jobs.create", "servers.execute"}}
		if jobCreateExtraPermDenied(p, stopGate) {
			t.Fatal("expected allow")
		}
	})

	t.Run("admin role bypasses extra perm for JWT", func(t *testing.T) {
		p := &auth.Principal{UserID: "u1", Role: "admin", Method: auth.MethodJWT, Permissions: []string{"jobs.create"}}
		if jobCreateExtraPermDenied(p, stopGate) {
			t.Fatal("expected admin JWT allow")
		}
	})

	t.Run("admin API key scoped to jobs.create is denied", func(t *testing.T) {
		p := &auth.Principal{UserID: "u1", Role: "admin", Method: auth.MethodAPIKey, Permissions: []string{"jobs.create"}}
		if !jobCreateExtraPermDenied(p, stopGate) {
			t.Fatal("expected scoped admin API key denial")
		}
	})

	t.Run("admin API key with servers.execute is allowed", func(t *testing.T) {
		p := &auth.Principal{UserID: "u1", Role: "admin", Method: auth.MethodAPIKey, Permissions: []string{"jobs.create", "servers.execute"}}
		if jobCreateExtraPermDenied(p, stopGate) {
			t.Fatal("expected allow when key has servers.execute")
		}
	})

	t.Run("tracking-only never denied by extra perm", func(t *testing.T) {
		p := &auth.Principal{UserID: "u1", Role: "custom", Permissions: []string{"jobs.create"}}
		gate := jobs.CreateGateFor(db.JobTypeNODESYNC)
		if jobCreateExtraPermDenied(p, gate) {
			t.Fatal("tracking-only must not require extra perm")
		}
	})
}
