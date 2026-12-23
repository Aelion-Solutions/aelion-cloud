package groups

import (
	"encoding/json"
	"strings"
)

// ParseTemplateDeploy ports parseTemplateDeploy.
func ParseTemplateDeploy(raw []byte) GroupTemplateDeploy {
	if len(raw) == 0 || string(raw) == "{}" {
		return GroupTemplateDeploy{TemplateID: "", Revision: 0}
	}
	var parsed GroupTemplateDeploy
	if json.Unmarshal(raw, &parsed) != nil {
		return GroupTemplateDeploy{TemplateID: "", Revision: 0}
	}
	return parsed
}

// IsServerStale ports isServerStale.
func IsServerStale(server GroupServerRolloutRecord, target GroupTemplateRolloutTarget) bool {
	if server.TemplateID == nil || *server.TemplateID != target.TemplateID {
		return true
	}
	if server.TemplateRevision == nil {
		return true
	}
	return int(*server.TemplateRevision) < target.Revision
}

// ComputeTemplateDrift ports computeTemplateDrift.
func ComputeTemplateDrift(
	templateID string,
	templateRevision int,
	templateFileCount int,
	templateDeploy GroupTemplateDeploy,
	servers []GroupServerRolloutRecord,
) GroupTemplateDrift {
	rolloutActive := templateDeploy.Rollout != nil && templateDeploy.Rollout.Mode != ""
	target := GroupTemplateRolloutTarget{TemplateID: templateID, Revision: templateRevision}
	if rolloutActive && templateDeploy.Rollout != nil {
		target = GroupTemplateRolloutTarget{
			TemplateID: templateDeploy.Rollout.TargetTemplateID,
			Revision:   templateDeploy.Rollout.TargetRevision,
		}
	}
	stale := 0
	for _, s := range servers {
		if IsServerStale(s, target) {
			stale++
		}
	}
	templateSwitch := templateDeploy.TemplateID != "" && templateDeploy.TemplateID != templateID
	revisionDrift := !templateSwitch &&
		templateDeploy.TemplateID == templateID &&
		templateRevision > templateDeploy.Revision
	detected := !rolloutActive && (templateSwitch || revisionDrift)
	reason := ""
	if templateSwitch {
		reason = "template_switch"
	} else if revisionDrift {
		reason = "revision"
	}
	mode := ""
	if rolloutActive && templateDeploy.Rollout != nil {
		mode = templateDeploy.Rollout.Mode
	}
	return GroupTemplateDrift{
		Detected:           detected,
		Reason:             reason,
		CurrentTemplateID:  templateID,
		CurrentRevision:    templateRevision,
		DeployedTemplateID: templateDeploy.TemplateID,
		DeployedRevision:   templateDeploy.Revision,
		StaleServerCount:   stale,
		RolloutActive:      rolloutActive,
		RolloutMode:        mode,
		TemplateFileCount:  templateFileCount,
		TemplateEmpty:      templateFileCount == 0,
	}
}

func buildInitialTemplateDeploy(templateID string, revision int) []byte {
	b, _ := json.Marshal(GroupTemplateDeploy{TemplateID: templateID, Revision: revision})
	return b
}

func marshalTemplateDeploy(d GroupTemplateDeploy) []byte {
	b, _ := json.Marshal(d)
	return b
}

func normalizeScalingMetricWire(raw any) string {
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return "utilization"
		}
		return v
	case float64:
		switch int(v) {
		case 1:
			return "time_based"
		case 2:
			return "player_count"
		default:
			return "utilization"
		}
	default:
		return "utilization"
	}
}
