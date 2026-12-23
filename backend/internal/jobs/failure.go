package jobs

import "strings"

// failureReasonMapping ports FAILURE_REASON_MAPPINGS from
// backend/services/jobs/failure.ts.
var failureReasonMapping = []struct {
	patterns []string
	reason   string
}{
	{[]string{"137", "oom", "out of memory"}, "OOM_KILLED"},
	{[]string{"timeout", "timed out"}, "TIMEOUT"},
	{[]string{"permission", "access denied"}, "PERMISSION_DENIED"},
	{[]string{"not found", "enoent"}, "NOT_FOUND"},
	{[]string{"network", "econn", "socket"}, "NETWORK_ERROR"},
}

// ClassifyFailureReason ports classifyFailureReason.
func ClassifyFailureReason(errorMessage string) string {
	normalized := strings.ToLower(errorMessage)
	for _, mapping := range failureReasonMapping {
		for _, pattern := range mapping.patterns {
			if strings.Contains(normalized, pattern) {
				return mapping.reason
			}
		}
	}
	return "UNKNOWN_ERROR"
}
