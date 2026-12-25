// orphans.go ports backend/services/servers/routes/orphans.ts: cleanup
// orphan server directories (present on a daemon but missing from the DB
// for that node) across one or all connected nodes.
package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

type orphanCleanupSummary struct {
	NodesProcessed int `json:"nodesProcessed"`
	TotalFound     int `json:"totalFound"`
	TotalRemoved   int `json:"totalRemoved"`
	TotalFailed    int `json:"totalFailed"`
}

// RegisterOrphans mounts POST /api/servers/orphans/cleanup (ports orphans.ts,
// mounted before the generic /:id/:action route in TS; chi resolves static
// segments ahead of {id}/{action} regardless of registration order).
// Restricted to node management (nodes.delete / admin '*') rather than bare
// servers.delete because cleanup operates cluster-wide across daemon nodes.
func (d *Deps) RegisterOrphans(r chi.Router) {
	r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.delete")).Post("/orphans/cleanup", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			NodeID *string `json:"nodeId"`
			DryRun *bool   `json:"dryRun"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		dryRun := body.DryRun == nil || *body.DryRun

		var targetNodeIDs []string
		if body.NodeID != nil && *body.NodeID != "" {
			targetNodeIDs = []string{*body.NodeID}
		} else {
			targetNodeIDs = d.Nodes.Manager().ConnectedNodeIDs()
		}

		if len(targetNodeIDs) == 0 {
			respond.Success(w, map[string]any{
				"dryRun": dryRun, "nodeId": body.NodeID,
				"summary": orphanCleanupSummary{},
				"results": []serverssvc.OrphanCleanupResult{},
			})
			return
		}

		results := make([]serverssvc.OrphanCleanupResult, 0, len(targetNodeIDs))
		summary := orphanCleanupSummary{NodesProcessed: len(targetNodeIDs)}
		for _, nodeID := range targetNodeIDs {
			result := d.DesiredSync.CleanupNodeOrphans(r.Context(), nodeID, dryRun)
			results = append(results, result)
			summary.TotalFound += len(result.Found)
			summary.TotalRemoved += len(result.Removed)
			summary.TotalFailed += len(result.Failed)
			if !result.Success {
				summary.TotalFailed++
			}
		}

		p := principal(r)
		if p != nil {
			nodeIDForAudit := "all"
			if body.NodeID != nil && *body.NodeID != "" {
				nodeIDForAudit = *body.NodeID
			}
			action := "cleanup_orphans_execute"
			if dryRun {
				action = "cleanup_orphans_preview"
			}
			var auditResourceID string
			if body.NodeID != nil {
				auditResourceID = *body.NodeID
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", auditResourceID, map[string]any{
				"dryRun": dryRun, "nodeId": nodeIDForAudit, "summary": summary,
			})
		}

		respond.Success(w, map[string]any{
			"dryRun": dryRun, "nodeId": body.NodeID,
			"summary": summary, "results": results,
		})
	})
}
