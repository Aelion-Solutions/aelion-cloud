package groups

import (
	"fmt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

// maxGroupInstances is the highest number of servers a group may be set to.
const maxGroupInstances = 1000

// validateServerConfigNumbers rejects resource values that no server can start with.
func validateServerConfigNumbers(cfg ServerConfig) *common.ServiceError {
	for _, field := range []struct {
		key     string
		nonZero bool
	}{{"memory", true}, {"maxPlayers", true}, {"disk", false}, {"cores", false}, {"maxRestarts", false}} {
		raw, ok := cfg[field.key]
		if !ok || raw == nil {
			continue
		}
		var value float64
		switch v := raw.(type) {
		case float64:
			value = v
		case int:
			value = float64(v)
		default:
			return common.Err(fmt.Sprintf("serverConfig.%s must be a number", field.key), "VALIDATION_ERROR")
		}
		if field.nonZero && value < 1 {
			return common.Err(fmt.Sprintf("serverConfig.%s must be at least 1", field.key), "VALIDATION_ERROR")
		}
		if value < 0 {
			return common.Err(fmt.Sprintf("serverConfig.%s cannot be negative", field.key), "VALIDATION_ERROR")
		}
	}
	return nil
}

// ValidateScalingConfig ports validateScalingConfig.
func ValidateScalingConfig(scaling ScalingConfig) *common.ServiceError {
	for _, field := range []struct {
		name  string
		value int
	}{
		{"minInstances", scaling.MinInstances},
		{"maxInstances", scaling.MaxInstances},
		{"minNonEmpty", scaling.MinNonEmpty},
		{"scaleUpIncrement", scaling.ScaleUpIncrement},
		{"scaleDownIncrement", scaling.ScaleDownIncrement},
		{"evaluationPeriod", scaling.EvaluationPeriod},
	} {
		if field.value < 0 {
			return common.Err(fmt.Sprintf("scaling.%s cannot be negative", field.name), "VALIDATION_ERROR")
		}
	}
	if scaling.MaxInstances > maxGroupInstances {
		return common.Err(fmt.Sprintf("scaling.maxInstances cannot be greater than %d", maxGroupInstances), "VALIDATION_ERROR")
	}
	if scaling.MinInstances > scaling.MaxInstances {
		return common.Err(
			"scaling.minInstances cannot be greater than scaling.maxInstances",
			"VALIDATION_ERROR",
		)
	}
	if scaling.CooldownPeriod < 30 {
		return common.Err("scaling.cooldownPeriod must be at least 30 seconds", "VALIDATION_ERROR")
	}
	if scaling.ScaleDownThreshold >= scaling.ScaleUpThreshold {
		return common.Err(
			"scaling.scaleDownThreshold must be less than scaling.scaleUpThreshold",
			"VALIDATION_ERROR",
		)
	}
	if scaling.HealCircuitMaxHeals < 0 {
		return common.Err("scaling.healCircuitMaxHeals cannot be negative", "VALIDATION_ERROR")
	}
	if scaling.HealCircuitWindowSec < 0 {
		return common.Err("scaling.healCircuitWindowSec cannot be negative", "VALIDATION_ERROR")
	}
	return nil
}
