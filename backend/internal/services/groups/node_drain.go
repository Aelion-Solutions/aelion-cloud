package groups

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// CreateDrainReplacement creates a group server on another node for one that a node
// drain is about to remove. It returns an empty ID when the group is being emptied
// and needs no replacement.
func (s *Service) CreateDrainReplacement(ctx context.Context, groupID string) (string, error) {
	row, err := s.q.GetServerGroupScalerRow(ctx, groupID)
	if err != nil {
		return "", errors.New("its group could not be loaded")
	}
	group := db.ListServerGroupsForScalerRow(row)
	if group.Status == db.GroupStatusPAUSED && HasActiveCapacityDrain(group.Scaling) {
		return "", nil
	}
	provision, err := s.ResolveProvisionForGroup(ctx, group)
	if err != nil {
		return "", err
	}
	nodeID, err := s.nodes.SelectNode(ctx, int(provision.Memory), s.nodeSelectorForTemplate(ctx, group.NodeSelector, group.TemplateID), provision.Cores)
	if err != nil || nodeID == "" {
		return "", nodes.NoReplacementNode(err)
	}
	name := fmt.Sprintf("%s-%s", group.Name, strconv.FormatInt(time.Now().UnixMilli(), 36))
	srv, svcErr := s.CreateGroupManagedServer(ctx, group, name, nodeID)
	if svcErr != nil {
		return "", errors.New(svcErr.Message)
	}
	return srv.ID, nil
}

// splitLeavingMembers separates the members on a node that is being drained. They
// still count as capacity, but the drain removes them once their replacement runs.
func splitLeavingMembers(rows []db.ListGroupServersForScalerRow, evacuatingNodes []string) (staying, leaving []db.ListGroupServersForScalerRow) {
	if len(evacuatingNodes) == 0 {
		return rows, nil
	}
	evacuating := make(map[string]bool, len(evacuatingNodes))
	for _, id := range evacuatingNodes {
		evacuating[id] = true
	}
	for _, srv := range rows {
		if evacuating[srv.NodeID] {
			leaving = append(leaving, srv)
		} else {
			staying = append(staying, srv)
		}
	}
	return staying, leaving
}
