package templates

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// DriftServer reports revision status for one server inside a group using a template.
type DriftServer struct {
	ServerID   string `json:"serverId"`
	ServerName string `json:"serverName"`
	Revision   int    `json:"revision"`
	IsStale    bool   `json:"isStale"`
	Status     string `json:"status"`
}

// DriftGroup reports revision drift and rollout state for one server group.
type DriftGroup struct {
	GroupID          string        `json:"groupId"`
	GroupName        string        `json:"groupName"`
	CurrentRevision  int           `json:"currentRevision"`
	LatestRevision   int           `json:"latestRevision"`
	IsStale          bool          `json:"isStale"`
	RolloutActive    bool          `json:"rolloutActive"`
	TotalServers     int           `json:"totalServers"`
	StaleServerCount int           `json:"staleServerCount"`
	Servers          []DriftServer `json:"servers"`
}

// FleetDriftReport summarizes fleet-wide template revision drift for one template.
type FleetDriftReport struct {
	TemplateID     string       `json:"templateId"`
	TemplateName   string       `json:"templateName"`
	LatestRevision int          `json:"latestRevision"`
	TotalGroups    int          `json:"totalGroups"`
	StaleGroups    int          `json:"staleGroups"`
	StaleServers   int          `json:"staleServers"`
	Groups         []DriftGroup `json:"groups"`
}

// RolloutStaleGroupResult reports the outcome for one group in a bulk stale rollout.
type RolloutStaleGroupResult struct {
	GroupID   string `json:"groupId"`
	GroupName string `json:"groupName"`
	Mode      string `json:"mode,omitempty"`
	NeedsSync bool   `json:"needsSync,omitempty"`
	SyncJobID string `json:"syncJobId,omitempty"`
	JobID     string `json:"jobId,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// RolloutStaleResult is returned by POST /api/templates/{id}/rollout-stale.
type RolloutStaleResult struct {
	TriggeredGroups []RolloutStaleGroupResult `json:"triggeredGroups"`
	SkippedGroups   []RolloutStaleGroupResult `json:"skippedGroups"`
}

type groupTemplateDeployProbe struct {
	TemplateID string `json:"templateId"`
	Revision   int    `json:"revision"`
	Rollout    *struct {
		Mode string `json:"mode"`
	} `json:"rollout"`
}

func parseGroupDeployProbe(raw []byte) groupTemplateDeployProbe {
	if len(raw) == 0 || string(raw) == "{}" {
		return groupTemplateDeployProbe{}
	}
	var out groupTemplateDeployProbe
	_ = json.Unmarshal(raw, &out)
	return out
}

func isServerRevisionStale(srvTemplateID *string, srvRevision *int32, templateID string, latestRevision int) bool {
	if srvTemplateID == nil || *srvTemplateID != templateID {
		return true
	}
	if srvRevision == nil {
		return true
	}
	return int(*srvRevision) < latestRevision
}

// GetDrift computes fleet-wide drift across every server group referencing templateID.
func (s *Service) GetDrift(ctx context.Context, templateID string) (FleetDriftReport, *common.ServiceError) {
	tpl, err := s.q.GetTemplateByID(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return FleetDriftReport{}, common.Err("Template not found", "NOT_FOUND")
	}
	if err != nil {
		return FleetDriftReport{}, common.Err("Failed to load template", "FETCH_ERROR")
	}

	allGroups, err := s.q.ListServerGroups(ctx, nil)
	if err != nil {
		return FleetDriftReport{}, common.Err("Failed to list server groups", "FETCH_ERROR")
	}

	latestRevision := int(tpl.Revision)
	report := FleetDriftReport{
		TemplateID:     tpl.ID,
		TemplateName:   tpl.Name,
		LatestRevision: latestRevision,
		Groups:         make([]DriftGroup, 0),
	}

	includeStandalone := true
	for _, g := range allGroups {
		if g.TemplateID != tpl.ID {
			continue
		}
		gid := g.ID
		srvRows, srvErr := s.q.ListGroupServersForScaler(ctx, db.ListGroupServersForScalerParams{
			GroupID:           &gid,
			IncludeStandalone: &includeStandalone,
		})
		if srvErr != nil {
			return FleetDriftReport{}, common.Err("Failed to list group servers", "FETCH_ERROR")
		}

		deploy := parseGroupDeployProbe(g.TemplateDeploy)
		rolloutActive := deploy.Rollout != nil && strings.TrimSpace(deploy.Rollout.Mode) != ""
		templateSwitched := deploy.TemplateID != "" && deploy.TemplateID != tpl.ID
		currentRev := deploy.Revision

		servers := make([]DriftServer, 0, len(srvRows))
		staleSrvCount := 0
		for _, srv := range srvRows {
			rev := 0
			if srv.TemplateRevision != nil {
				rev = int(*srv.TemplateRevision)
			}
			stale := isServerRevisionStale(srv.TemplateID, srv.TemplateRevision, tpl.ID, latestRevision)
			if stale {
				staleSrvCount++
			}
			servers = append(servers, DriftServer{
				ServerID:   srv.ID,
				ServerName: srv.Name,
				Revision:   rev,
				IsStale:    stale,
				Status:     mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(srv.Status))),
			})
		}

		groupStale := templateSwitched || currentRev < latestRevision || staleSrvCount > 0
		if groupStale {
			report.StaleGroups++
		}
		report.StaleServers += staleSrvCount
		report.Groups = append(report.Groups, DriftGroup{
			GroupID:          g.ID,
			GroupName:        g.Name,
			CurrentRevision:  currentRev,
			LatestRevision:   latestRevision,
			IsStale:          groupStale,
			RolloutActive:    rolloutActive,
			TotalServers:     len(servers),
			StaleServerCount: staleSrvCount,
			Servers:          servers,
		})
	}

	report.TotalGroups = len(report.Groups)
	return report, nil
}
