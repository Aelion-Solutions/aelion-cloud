package jobs

import "github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"

// ResourceScope identifies which ACL check CreateFromREST must pass for an
// executable job type (in addition to jobs.create).
type ResourceScope string

const (
	ResourceNone   ResourceScope = ""
	ResourceServer ResourceScope = "server"
	ResourceGroup  ResourceScope = "group"
)

// CreateGate describes authorization beyond jobs.create for POST /api/jobs.
// Tracking-only types leave Executable=false so jobs.create alone is enough.
type CreateGate struct {
	Executable bool
	// ExtraPerm is an RBAC permission required on top of jobs.create.
	ExtraPerm string
	Scope     ResourceScope
}

// CreateGateFor maps executable job types to the permission + ACL they need.
// Mirrors the dedicated REST routes that normally enqueue these jobs
// (servers.execute lifecycle, server_groups.update rollout, etc.).
func CreateGateFor(jobType db.JobType) CreateGate {
	switch jobType {
	case db.JobTypeSERVERSTART,
		db.JobTypeSERVERSTOP,
		db.JobTypeSERVERRESTART,
		db.JobTypeSERVERBACKUP,
		db.JobTypeOFFSITEBACKUPUPLOAD,
		db.JobTypeTEMPLATEDEPLOY:
		return CreateGate{Executable: true, ExtraPerm: "servers.execute", Scope: ResourceServer}
	case db.JobTypeGROUPTEMPLATEROLLOUT:
		return CreateGate{Executable: true, ExtraPerm: "server_groups.update", Scope: ResourceGroup}
	case db.JobTypeTEMPLATESYNC:
		return CreateGate{Executable: true, ExtraPerm: "templates.update"}
	case db.JobTypePLUGINPREFETCH,
		db.JobTypeSYSTEMCLEANUP,
		db.JobTypeLOGRETENTIONCLEANUP,
		db.JobTypeEMAILRETRY:
		return CreateGate{Executable: true, ExtraPerm: "settings.update"}
	default:
		return CreateGate{}
	}
}
