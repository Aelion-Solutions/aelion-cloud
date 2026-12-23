package groups

import (
	"encoding/json"
	"strings"
)

const DefaultCapacityDrainKickMessage = "This lobby is closing. Please rejoin shortly."

func ParseCapacityDrainFromScaling(scaling *ScalingConfig) *CapacityDrainState {
	if scaling == nil || scaling.CapacityDrain == nil {
		return nil
	}
	raw := scaling.CapacityDrain
	if strings.TrimSpace(raw.StartedAt) == "" {
		return nil
	}
	out := &CapacityDrainState{StartedAt: raw.StartedAt}
	if raw.KickMessage != nil && strings.TrimSpace(*raw.KickMessage) != "" {
		msg := strings.TrimSpace(*raw.KickMessage)
		out.KickMessage = &msg
	}
	return out
}

func ParseCapacityDrainFromScalingJSON(scalingJSON []byte) *CapacityDrainState {
	if len(scalingJSON) == 0 {
		return nil
	}
	var partial ScalingConfig
	if json.Unmarshal(scalingJSON, &partial) != nil {
		return nil
	}
	return ParseCapacityDrainFromScaling(&partial)
}

func HasActiveCapacityDrain(scalingJSON []byte) bool {
	return ParseCapacityDrainFromScalingJSON(scalingJSON) != nil
}

func ResolveCapacityDrainKickMessage(drain *CapacityDrainState) string {
	if drain != nil && drain.KickMessage != nil {
		custom := strings.TrimSpace(*drain.KickMessage)
		if custom != "" {
			return custom
		}
	}
	return DefaultCapacityDrainKickMessage
}
