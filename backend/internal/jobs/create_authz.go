package jobs

import (
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ResourceScope identifies which ACL check CreateFromREST must pass for an
// executable job type (in addition to jobs.create).
type ResourceScope string

const (
	ResourceNone   ResourceScope = ""
	ResourceServer ResourceScope = "server"
	ResourceGroup  ResourceScope = "group"
)

// CreateGate describes authorization beyond jobs.create for POST /api/jobs.
// Tracking-only types leave Executable=false and are rejected on REST creation.
type CreateGate struct {
	Executable bool
	// ExtraPerm is the primary RBAC permission required on top of jobs.create.
	ExtraPerm string
	// AdditionalPerms lists any secondary RBAC permissions required on top of
	// ExtraPerm (for example, TEMPLATE_DEPLOY requires both servers.execute and
	// templates.read so server operators cannot exfiltrate private templates).
	AdditionalPerms []string
	Scope           ResourceScope
}

// CreateGateFor maps executable job types to the permissions + ACL they need.
// Mirrors the dedicated REST routes that normally enqueue these jobs
// (servers.execute lifecycle, server_groups.update rollout, etc.).
func CreateGateFor(jobType db.JobType) CreateGate {
	switch jobType {
	case db.JobTypeSERVERSTART,
		db.JobTypeSERVERSTOP,
		db.JobTypeSERVERRESTART,
		db.JobTypeSERVERBACKUP,
		db.JobTypeOFFSITEBACKUPUPLOAD:
		return CreateGate{Executable: true, ExtraPerm: "servers.execute", Scope: ResourceServer}
	case db.JobTypeTEMPLATEDEPLOY:
		return CreateGate{
			Executable:      true,
			ExtraPerm:       "servers.execute",
			AdditionalPerms: []string{"templates.read"},
			Scope:           ResourceServer,
		}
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

// HasAllRequiredPerms reports whether principal p satisfies gate.ExtraPerm and
// every entry in gate.AdditionalPerms. Mirrors HTTP Authorize semantics: JWT
// admin or '*' bypass applies; API keys are strictly scoped to their explicit
// permission list.
func HasAllRequiredPerms(p *auth.Principal, gate CreateGate) bool {
	if !gate.Executable {
		return false
	}
	if p == nil {
		return false
	}
	if p.Method != auth.MethodAPIKey {
		if p.Role == "admin" || auth.HasAllPermissions([]string{"*"}, p.Permissions) {
			return true
		}
	}
	required := make([]string, 0, 1+len(gate.AdditionalPerms))
	if gate.ExtraPerm != "" {
		required = append(required, gate.ExtraPerm)
	}
	required = append(required, gate.AdditionalPerms...)
	if len(required) == 0 {
		return true
	}
	return auth.HasAllPermissions(required, p.Permissions)
}
