package groups

import (
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
)

// RolloutOnlyEvaluationPeriodSec mirrors ROLLOUT_ONLY_EVALUATION_PERIOD_SEC.
const RolloutOnlyEvaluationPeriodSec = 30

// ComputeGroupDesiredCount ports computeGroupDesiredCount.
func ComputeGroupDesiredCount(
	scaling ScalingConfig,
	currentCount int,
	totalPlayers int,
	totalCapacity int,
	nonEmptyCount int,
	scheduledTarget *int,
) int {
	utilization := 0.0
	if totalCapacity > 0 {
		utilization = float64(totalPlayers) / float64(totalCapacity) * 100
	}
	_ = utilization

	desired := currentCount
	metric := mappers.ScalingMetricFromJSON(scaling.ScalingMetric)

	if metric == types.ScalingMetric_SCALING_METRIC_TIME_BASED && scheduledTarget != nil {
		desired = *scheduledTarget
	} else if totalCapacity > 0 && float64(totalPlayers)/float64(totalCapacity)*100 >= float64(scaling.ScaleUpThreshold) {
		inc := scaling.ScaleUpIncrement
		if inc < 1 {
			inc = 1
		}
		desired = currentCount + inc
	} else if totalCapacity > 0 && float64(totalPlayers)/float64(totalCapacity)*100 <= float64(scaling.ScaleDownThreshold) {
		dec := scaling.ScaleDownIncrement
		if dec < 1 {
			dec = 1
		}
		desired = currentCount - dec
	}

	if scaling.TargetPlayersPerServer != nil && *scaling.TargetPlayersPerServer > 0 {
		targetByPlayers := (totalPlayers + *scaling.TargetPlayersPerServer - 1) / *scaling.TargetPlayersPerServer
		if targetByPlayers > desired {
			desired = targetByPlayers
		}
	}

	desired = clamp(desired, scaling.MinInstances, scaling.MaxInstances)

	if scaling.MinNonEmpty > 0 && desired < scaling.MinNonEmpty {
		desired = scaling.MinNonEmpty
	}

	if desired < currentCount {
		floor := scaling.MinInstances
		if nonEmptyCount > floor {
			floor = nonEmptyCount
		}
		if desired < floor {
			desired = floor
		}
	}

	return clamp(desired, scaling.MinInstances, scaling.MaxInstances)
}

func clamp(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// scaleDownNeedToStop returns how many healthy running members to stop.
// alreadyStopping must only count STOPPING members (still in healthyCount).
// STOPPED members are excluded from healthyCount and must not reduce this.
func scaleDownNeedToStop(healthyCount, desired, alreadyStopping int) int {
	need := healthyCount - desired - alreadyStopping
	if need < 0 {
		return 0
	}
	return need
}

// GetScheduledTarget ports GroupAutoScaler.getScheduledTarget.
func GetScheduledTarget(schedule []ScalingScheduleEntry, hour, minute int) *int {
	if len(schedule) == 0 {
		return nil
	}
	currentMinutes := hour*60 + minute
	type entry struct {
		at        int
		instances int
	}
	var entries []entry
	for _, e := range schedule {
		var h, m int
		if _, err := parseTimeHM(e.Time, &h, &m); err != nil {
			continue
		}
		inst := e.Instances
		if inst < 0 {
			inst = 0
		}
		entries = append(entries, entry{at: h*60 + m, instances: inst})
	}
	if len(entries) == 0 {
		return nil
	}
	// sort by at ascending
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].at < entries[i].at {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
	matched := entries[len(entries)-1]
	for _, e := range entries {
		if e.at <= currentMinutes {
			matched = e
		}
	}
	v := matched.instances
	return &v
}

func parseTimeHM(s string, h, m *int) (int, error) {
	parts := [2]int{}
	n := 0
	cur := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ':' {
			if n >= 2 {
				return 0, errBadTime
			}
			parts[n] = cur
			n++
			cur = 0
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			return 0, errBadTime
		}
		cur = cur*10 + int(s[i]-'0')
	}
	if n != 2 {
		return 0, errBadTime
	}
	*h, *m = parts[0], parts[1]
	return 0, nil
}

var errBadTime = &parseError{}

type parseError struct{}

func (parseError) Error() string { return "bad time" }
