package nodes

import (
	"context"
	"encoding/json"
	"math"
	"sort"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// NodeSelectorOptions mirrors groups NodeSelector for node placement.
type NodeSelectorOptions struct {
	Tags           []string
	ExcludeNodes   []string
	PreferredNodes []string
	// AllowedNodes, when non-empty, restricts placement to these node IDs
	// (a hard allowlist, e.g. a template's allowed nodes). Nodes outside it are
	// never selected, even when preferred or otherwise eligible.
	AllowedNodes []string
}

type rankedNode struct {
	nodeID       string
	bookedMemory float64
	bookedCores  float64
}

func rankEligibleNodes(rows []db.NodeResource, memoryMb int, requestedCores float64) []rankedNode {
	var ranked []rankedNode
	for _, res := range rows {
		effectiveMaxMemory := res.TotalMemoryMb - res.ReservedMemoryMb
		if res.MaxAllocatableMemoryMb != nil {
			effectiveMaxMemory = *res.MaxAllocatableMemoryMb
		}
		bookedMemory := math.Max(0, float64(effectiveMaxMemory-res.AllocatedMemoryMb))
		availableMemory := bookedMemory
		if res.AllowMemoryOverallocation {
			availableMemory = math.Inf(1)
		}

		maxCores := res.TotalCpuCores - res.ReservedCpuCores
		if res.MaxAllocatableCpuCores != nil {
			maxCores = *res.MaxAllocatableCpuCores
		}
		bookedCores := math.Max(0, maxCores-res.AllocatedCpuCores)
		availableCores := bookedCores
		if res.AllowCpuOverallocation {
			availableCores = math.Inf(1)
		}

		if availableMemory < float64(memoryMb) {
			continue
		}
		if requestedCores > 0 && availableCores < requestedCores {
			continue
		}
		ranked = append(ranked, rankedNode{
			nodeID:       res.NodeID,
			bookedMemory: bookedMemory,
			bookedCores:  bookedCores,
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].bookedMemory != ranked[j].bookedMemory {
			return ranked[i].bookedMemory > ranked[j].bookedMemory
		}
		return ranked[i].bookedCores > ranked[j].bookedCores
	})
	return ranked
}

func filterExcludedNodes(ranked []rankedNode, excludeIDs []string) []rankedNode {
	if len(excludeIDs) == 0 {
		return ranked
	}
	excluded := make(map[string]struct{}, len(excludeIDs))
	for _, id := range excludeIDs {
		excluded[id] = struct{}{}
	}
	filtered := ranked[:0]
	for _, r := range ranked {
		if _, ok := excluded[r.nodeID]; !ok {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func filterAllowedNodes(ranked []rankedNode, allowedIDs []string) []rankedNode {
	if len(allowedIDs) == 0 {
		return ranked
	}
	allowed := make(map[string]struct{}, len(allowedIDs))
	for _, id := range allowedIDs {
		allowed[id] = struct{}{}
	}
	filtered := ranked[:0]
	for _, r := range ranked {
		if _, ok := allowed[r.nodeID]; ok {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func filterNodesByTags(ranked []rankedNode, requiredTags []string, tagByNode map[string][]string) []rankedNode {
	if len(requiredTags) == 0 {
		return ranked
	}
	filtered := ranked[:0]
	for _, r := range ranked {
		if hasAllTags(tagByNode[r.nodeID], requiredTags) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func hasAllTags(nodeTags, required []string) bool {
	for _, tag := range required {
		if !containsStr(nodeTags, tag) {
			return false
		}
	}
	return true
}

func pickPreferredNode(ranked []rankedNode, preferred []string) string {
	for _, pref := range preferred {
		for _, r := range ranked {
			if r.nodeID == pref {
				return pref
			}
		}
	}
	return ""
}

// SelectNode ports nodeManager.selectNode. Returns the selected node ID or "".
func (m *Manager) SelectNode(ctx context.Context, memoryMb int, selector *NodeSelectorOptions, cores float64) (string, error) {
	connected := m.ConnectedNodeIDs()
	if len(connected) == 0 {
		return "", nil
	}
	rows, err := m.q.ListNodesWithResourcesByIDs(ctx, connected)
	if err != nil {
		return "", err
	}

	ranked := rankEligibleNodes(rows, memoryMb, math.Max(cores, 0))
	if selector != nil {
		ranked = filterAllowedNodes(ranked, selector.AllowedNodes)
		ranked = filterExcludedNodes(ranked, selector.ExcludeNodes)
		if len(selector.Tags) > 0 {
			tagByNode := make(map[string][]string, len(connected))
			for _, id := range connected {
				if node, err := m.q.GetNodeByID(ctx, id); err == nil {
					tagByNode[id] = parseNodeTags(node.Tags)
				}
			}
			ranked = filterNodesByTags(ranked, selector.Tags, tagByNode)
		}
		if pref := pickPreferredNode(ranked, selector.PreferredNodes); pref != "" {
			return pref, nil
		}
	}

	if len(ranked) == 0 {
		return "", nil
	}
	return ranked[0].nodeID, nil
}

func parseNodeTags(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var tags []string
	if json.Unmarshal(raw, &tags) != nil {
		return nil
	}
	return tags
}

func containsStr(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}
