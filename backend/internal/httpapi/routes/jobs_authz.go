package routes

import (
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
)

// jobCreateExtraPermDenied reports whether an executable job create should be
// rejected because the principal lacks the gate's ExtraPerm.
// Matches Authorize: JWT admin/'*' bypass applies; API keys are scoped to
// their explicit permission list only.
func jobCreateExtraPermDenied(p *auth.Principal, gate jobs.CreateGate) bool {
	if !gate.Executable {
		return false
	}
	if p == nil {
		return true
	}
	if p.Method != auth.MethodAPIKey {
		if p.Role == "admin" || auth.HasAllPermissions([]string{"*"}, p.Permissions) {
			return false
		}
	}
	return !auth.HasAllPermissions([]string{gate.ExtraPerm}, p.Permissions)
}
