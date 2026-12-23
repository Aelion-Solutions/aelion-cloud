package nodes

import (
	"context"
	"encoding/json"
	"math"
	"sort"
)

// NodeSelectorOptions mirrors groups NodeSelector for node placement.
type NodeSelectorOptions struct {
	Tags           []string
	ExcludeNodes   []string
	PreferredNodes []string
}

type rankedNode struct {
	nodeID       string
	bookedMemory float64
	bookedCores  float64
}

// SelectNode ports nodeManager.selectNode. Returns the selected node ID or "".
func (m *Manager) SelectNode(ctx context.Context, memoryMb int, selector *NodeSelectorOptions, cores float64) (string, error) {
	connected := m.ConnectedNodeIDs()
	if len(connected) == 0 {
		return "", nil
	}
	requestedCores := cores
	if requestedCores < 0 {
		requestedCores = 0
	}

	rows, err := m.q.ListNodesWithResourcesByIDs(ctx, connected)
	if err != nil {
		return "", err
	}

	tagByNode := map[string][]string{}
	if selector != nil && len(selector.Tags) > 0 {
		for _, id := range connected {
			node, err := m.q.GetNodeByID(ctx, id)
			if err == nil {
				tagByNode[id] = parseNodeTags(node.Tags)
			}
		}
	}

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

	if selector != nil && len(selector.ExcludeNodes) > 0 {
		excluded := make(map[string]struct{}, len(selector.ExcludeNodes))
		for _, id := range selector.ExcludeNodes {
			excluded[id] = struct{}{}
		}
		filtered := ranked[:0]
		for _, r := range ranked {
			if _, ok := excluded[r.nodeID]; !ok {
				filtered = append(filtered, r)
			}
		}
		ranked = filtered
	}

	if selector != nil && len(selector.Tags) > 0 {
		required := make(map[string]struct{}, len(selector.Tags))
		for _, tag := range selector.Tags {
			required[tag] = struct{}{}
		}
		filtered := ranked[:0]
		for _, r := range ranked {
			tags := tagByNode[r.nodeID]
			ok := true
			for tag := range required {
				if !containsStr(tags, tag) {
					ok = false
					break
				}
			}
			if ok {
				filtered = append(filtered, r)
			}
		}
		ranked = filtered
	}

	if selector != nil && len(selector.PreferredNodes) > 0 {
		for _, pref := range selector.PreferredNodes {
			for _, r := range ranked {
				if r.nodeID == pref {
					return pref, nil
				}
			}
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
