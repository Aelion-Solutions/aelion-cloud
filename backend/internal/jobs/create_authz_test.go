package jobs

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestCreateGateFor(t *testing.T) {
	cases := []struct {
		jobType   db.JobType
		exec      bool
		extraPerm string
		scope     ResourceScope
	}{
		{db.JobTypeSERVERSTOP, true, "servers.execute", ResourceServer},
		{db.JobTypeSERVERSTART, true, "servers.execute", ResourceServer},
		{db.JobTypeSERVERRESTART, true, "servers.execute", ResourceServer},
		{db.JobTypeSERVERBACKUP, true, "servers.execute", ResourceServer},
		{db.JobTypeOFFSITEBACKUPUPLOAD, true, "servers.execute", ResourceServer},
		{db.JobTypeTEMPLATEDEPLOY, true, "servers.execute", ResourceServer},
		{db.JobTypeGROUPTEMPLATEROLLOUT, true, "server_groups.update", ResourceGroup},
		{db.JobTypeTEMPLATESYNC, true, "templates.update", ResourceNone},
		{db.JobTypePLUGINPREFETCH, true, "settings.update", ResourceNone},
		{db.JobTypeSYSTEMCLEANUP, true, "settings.update", ResourceNone},
		{db.JobTypeLOGRETENTIONCLEANUP, true, "settings.update", ResourceNone},
		{db.JobTypeEMAILRETRY, true, "settings.update", ResourceNone},
		{db.JobTypeNODESYNC, false, "", ResourceNone},
		{db.JobType("CUSTOM_TRACKING"), false, "", ResourceNone},
	}

	for _, tc := range cases {
		t.Run(string(tc.jobType), func(t *testing.T) {
			got := CreateGateFor(tc.jobType)
			if got.Executable != tc.exec {
				t.Fatalf("Executable: got %v want %v", got.Executable, tc.exec)
			}
			if got.ExtraPerm != tc.extraPerm {
				t.Fatalf("ExtraPerm: got %q want %q", got.ExtraPerm, tc.extraPerm)
			}
			if got.Scope != tc.scope {
				t.Fatalf("Scope: got %q want %q", got.Scope, tc.scope)
			}
		})
	}
}

// TestJobsCreatePrivilegeEscalationGate documents the security contract:
// jobs.create alone must not be enough to enqueue SERVER_* jobs.
func TestJobsCreatePrivilegeEscalationGate(t *testing.T) {
	gate := CreateGateFor(db.JobTypeSERVERSTOP)
	if !gate.Executable || gate.ExtraPerm != "servers.execute" || gate.Scope != ResourceServer {
		t.Fatalf("unexpected gate: %+v", gate)
	}

	onlyJobsCreate := []string{"jobs.create"}
	if auth.HasAllPermissions([]string{gate.ExtraPerm}, onlyJobsCreate) {
		t.Fatal("jobs.create alone must not satisfy servers.execute")
	}

	withExecute := []string{"jobs.create", "servers.execute"}
	if !auth.HasAllPermissions([]string{gate.ExtraPerm}, withExecute) {
		t.Fatal("expected servers.execute holder to pass extra permission check")
	}
}
