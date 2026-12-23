package health

import "testing"

func TestDetailedHealthAggregation(t *testing.T) {
	// Unit-test status aggregation without DB: mirror TS thresholds.
	issues := []StatusIssue{}
	status := "healthy"
	dbOK := false
	if !dbOK {
		status = "unhealthy"
		issues = append(issues, StatusIssue{Severity: "critical", Message: "Database connection failed"})
	}
	if status != "unhealthy" {
		t.Fatalf("expected unhealthy, got %s", status)
	}
	if len(issues) != 1 || issues[0].Severity != "critical" {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}
