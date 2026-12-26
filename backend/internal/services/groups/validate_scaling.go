package groups

import "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"

// ValidateScalingConfig ports validateScalingConfig.
func ValidateScalingConfig(scaling ScalingConfig) *common.ServiceError {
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
