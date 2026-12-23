package aero

import (
	"math/rand"
	"sort"
	"sync"
)

// pickJoinableMember selects a joinable group member using the group's
// player distribution strategy. lowest_ping falls back to balance until
// client RTT is available.
func pickJoinableMember(members []AeroGroupMemberPayload, strategy string, rr *roundRobinState, groupID string) *AeroGroupMemberPayload {
	joinable := make([]AeroGroupMemberPayload, 0, len(members))
	for _, m := range members {
		if m.Joinable {
			joinable = append(joinable, m)
		}
	}
	if len(joinable) == 0 {
		return nil
	}

	switch strategy {
	case "fill_first":
		sort.SliceStable(joinable, func(i, j int) bool {
			if joinable[i].CurrentPlayers != joinable[j].CurrentPlayers {
				return joinable[i].CurrentPlayers > joinable[j].CurrentPlayers
			}
			return joinable[i].Name < joinable[j].Name
		})
		return &joinable[0]
	case "random":
		idx := rand.Intn(len(joinable))
		return &joinable[idx]
	case "round_robin":
		if rr != nil {
			return rr.pick(groupID, joinable)
		}
		fallthrough
	case "balance", "lowest_ping", "":
		fallthrough
	default:
		sort.SliceStable(joinable, func(i, j int) bool {
			if joinable[i].CurrentPlayers != joinable[j].CurrentPlayers {
				return joinable[i].CurrentPlayers < joinable[j].CurrentPlayers
			}
			return joinable[i].Name < joinable[j].Name
		})
		return &joinable[0]
	}
}

type roundRobinState struct {
	mu       sync.Mutex
	counters map[string]int
}

func newRoundRobinState() *roundRobinState {
	return &roundRobinState{counters: map[string]int{}}
}

func (r *roundRobinState) pick(groupID string, joinable []AeroGroupMemberPayload) *AeroGroupMemberPayload {
	if len(joinable) == 0 {
		return nil
	}
	// Stable order so RR is deterministic across calls.
	sort.SliceStable(joinable, func(i, j int) bool {
		return joinable[i].ID < joinable[j].ID
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.counters[groupID] % len(joinable)
	r.counters[groupID] = idx + 1
	return &joinable[idx]
}
