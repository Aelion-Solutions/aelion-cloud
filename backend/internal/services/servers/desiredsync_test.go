// Ports the reconciliation decision-matrix checks against
// backend/services/servers/desired-sync.ts.
package servers

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestDecideEnsureRunning(t *testing.T) {
	server := func(status db.ServerStatus, autoStartOnBoot bool) DesiredSyncServer {
		return DesiredSyncServer{ID: "srv-1", Status: status, AutoStartOnBoot: autoStartOnBoot}
	}

	cases := []struct {
		name            string
		status          db.ServerStatus
		autoStartOnBoot bool
		daemonHasServer bool
		wantStart       bool
		wantReasonHas   string
	}{
		{"already running on daemon: skip", db.ServerStatusRUNNING, false, true, false, ""},
		{"stopping without autoStartOnBoot: skip", db.ServerStatusSTOPPING, false, false, false, ""},
		{"stopping, process still there: skip", db.ServerStatusSTOPPING, true, true, false, ""},
		{"stopping with autoStartOnBoot, process gone: re-start", db.ServerStatusSTOPPING, true, false, true, "autoStartOnBoot"},
		{"provisioning: skip regardless of daemon state", db.ServerStatusPROVISIONING, false, false, false, ""},
		{"stopped without autoStartOnBoot: skip", db.ServerStatusSTOPPED, false, false, false, ""},
		{"stopped with autoStartOnBoot: re-start", db.ServerStatusSTOPPED, true, false, true, "autoStartOnBoot"},
		// Only STOPPED gets the "autoStartOnBoot" reason text (matches TS:
		// `autoStartOnBootStale && server.status === "STOPPED"`); CRASHED
		// still starts but with the generic clean-start reason.
		{"crashed with autoStartOnBoot: re-start (clean-start reason)", db.ServerStatusCRASHED, true, false, true, "Clean-started"},
		{"crashed without autoStartOnBoot: skip", db.ServerStatusCRASHED, false, false, false, ""},
		{"error with autoStartOnBoot: re-start (not stopped, so clean-start reason)", db.ServerStatusERROR, true, false, true, "Clean-started"},
		{"error without autoStartOnBoot: skip", db.ServerStatusERROR, false, false, false, ""},
		{"desired running but missing from daemon: clean-start", db.ServerStatusRUNNING, false, false, true, "Clean-started"},
		{"desired starting but missing from daemon: clean-start", db.ServerStatusSTARTING, false, false, true, "Clean-started"},
		{"desired restarting but missing from daemon: clean-start", db.ServerStatusRESTARTING, false, false, true, "Clean-started"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := decideEnsureRunning(server(c.status, c.autoStartOnBoot), c.daemonHasServer, false)
			if got.ShouldStart != c.wantStart {
				t.Fatalf("ShouldStart = %v, want %v (reason=%q)", got.ShouldStart, c.wantStart, got.Reason)
			}
			if c.wantReasonHas != "" && !contains(got.Reason, c.wantReasonHas) {
				t.Fatalf("Reason = %q, want to contain %q", got.Reason, c.wantReasonHas)
			}
		})
	}
}

func TestDecideEnsureRunning_DaemonReconnected(t *testing.T) {
	cases := map[db.ServerStatus]bool{
		db.ServerStatusSTOPPED:    false,
		db.ServerStatusSTOPPING:   false,
		db.ServerStatusCRASHED:    false,
		db.ServerStatusERROR:      false,
		db.ServerStatusRUNNING:    true,
		db.ServerStatusSTARTING:   true,
		db.ServerStatusRESTARTING: true,
	}
	for status, want := range cases {
		server := DesiredSyncServer{ID: "srv-1", Status: status, AutoStartOnBoot: true}
		if got := decideEnsureRunning(server, false, true); got.ShouldStart != want {
			t.Errorf("%s: ShouldStart = %v, want %v", status, got.ShouldStart, want)
		}
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func TestRecordOrphanedDaemonServers(t *testing.T) {
	dbServerIDs := map[string]bool{"srv-1": true, "srv-2": true}
	daemonRunning := []string{"srv-1", "srv-3", "srv-4"}

	result := &DesiredSyncResult{}
	recordOrphanedDaemonServers(dbServerIDs, daemonRunning, result)

	if result.Orphaned != 2 {
		t.Fatalf("Orphaned = %d, want 2", result.Orphaned)
	}
	if len(result.Issues) != 2 {
		t.Fatalf("Issues = %d, want 2", len(result.Issues))
	}
	gotIDs := map[string]bool{}
	for _, issue := range result.Issues {
		if issue.Type != "orphaned" {
			t.Fatalf("Issue.Type = %q, want %q", issue.Type, "orphaned")
		}
		gotIDs[issue.ServerID] = true
	}
	if !gotIDs["srv-3"] || !gotIDs["srv-4"] {
		t.Fatalf("Issues = %+v, want srv-3 and srv-4 flagged orphaned", result.Issues)
	}
	if gotIDs["srv-1"] {
		t.Fatalf("srv-1 is known to the DB and should not be flagged orphaned")
	}
}

func TestRecordOrphanedDaemonServers_NoOrphans(t *testing.T) {
	dbServerIDs := map[string]bool{"srv-1": true}
	result := &DesiredSyncResult{}
	recordOrphanedDaemonServers(dbServerIDs, []string{"srv-1"}, result)

	if result.Orphaned != 0 || len(result.Issues) != 0 {
		t.Fatalf("result = %+v, want no orphans recorded", result)
	}
}

func TestParseCleanupOrphanResponse_CamelAndSnakeCase(t *testing.T) {
	camel := []byte(`{"foundServerIds":["a","b"],"removedServerIds":["a"],"failed":[{"serverId":"b","error":"boom"}]}`)
	got := ParseCleanupOrphanResponse(camel)
	if len(got.FoundServerIDs) != 2 || len(got.RemovedServerIDs) != 1 || len(got.Failed) != 1 {
		t.Fatalf("camelCase parse = %+v, unexpected shape", got)
	}
	if got.Failed[0].ServerID != "b" || got.Failed[0].Error != "boom" {
		t.Fatalf("camelCase parse failed entry = %+v", got.Failed[0])
	}

	snake := []byte(`{"found_server_ids":["a"],"removed_server_ids":[],"failed":[{"server_id":"a","error":"nope"}]}`)
	got = ParseCleanupOrphanResponse(snake)
	if len(got.FoundServerIDs) != 1 || len(got.RemovedServerIDs) != 0 || len(got.Failed) != 1 {
		t.Fatalf("snake_case parse = %+v, unexpected shape", got)
	}
}

func TestParseCleanupOrphanResponse_EmptyOrMalformed(t *testing.T) {
	got := ParseCleanupOrphanResponse(nil)
	if len(got.FoundServerIDs) != 0 || len(got.RemovedServerIDs) != 0 || len(got.Failed) != 0 {
		t.Fatalf("nil input parse = %+v, want all empty", got)
	}

	got = ParseCleanupOrphanResponse([]byte(`not json`))
	if len(got.FoundServerIDs) != 0 || len(got.RemovedServerIDs) != 0 {
		t.Fatalf("malformed input parse = %+v, want all empty", got)
	}
}
