package aero

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

func TestPickJoinableMember_Balance(t *testing.T) {
	members := []AeroGroupMemberPayload{
		{ID: "2", Name: "lobby-2", Joinable: true, CurrentPlayers: 10, MaxPlayers: 20},
		{ID: "1", Name: "lobby-1", Joinable: true, CurrentPlayers: 3, MaxPlayers: 20},
		{ID: "f", Name: "lobby-full", Joinable: false, CurrentPlayers: 20, MaxPlayers: 20},
		{ID: "3", Name: "lobby-3", Joinable: true, CurrentPlayers: 3, MaxPlayers: 20},
	}

	got := pickJoinableMember(members, "balance", nil, "g1")
	if got == nil {
		t.Fatalf("expected a joinable member")
		return
	}
	if got.Name != "lobby-1" {
		t.Fatalf("balance = %q, want lobby-1", got.Name)
	}
}

func TestPickJoinableMember_FillFirst(t *testing.T) {
	members := []AeroGroupMemberPayload{
		{ID: "1", Name: "lobby-1", Joinable: true, CurrentPlayers: 3, MaxPlayers: 20},
		{ID: "2", Name: "lobby-2", Joinable: true, CurrentPlayers: 10, MaxPlayers: 20},
	}
	got := pickJoinableMember(members, "fill_first", nil, "g1")
	if got == nil || got.Name != "lobby-2" {
		t.Fatalf("fill_first = %+v, want lobby-2", got)
	}
}

func TestPickJoinableMember_RoundRobin(t *testing.T) {
	rr := newRoundRobinState()
	members := []AeroGroupMemberPayload{
		{ID: "a", Name: "a", Joinable: true, CurrentPlayers: 1, MaxPlayers: 20},
		{ID: "b", Name: "b", Joinable: true, CurrentPlayers: 1, MaxPlayers: 20},
	}
	first := pickJoinableMember(members, "round_robin", rr, "g1")
	second := pickJoinableMember(members, "round_robin", rr, "g1")
	if first == nil || second == nil {
		t.Fatal("expected joinable members")
		return
	}
	if first.ID == second.ID {
		t.Fatalf("round_robin should advance; got %q then %q", first.ID, second.ID)
	}
}

func TestPickJoinableMember_NoneJoinable(t *testing.T) {
	members := []AeroGroupMemberPayload{
		{Name: "lobby-full", Joinable: false, CurrentPlayers: 20, MaxPlayers: 20},
	}
	if got := pickJoinableMember(members, "balance", nil, "g1"); got != nil {
		t.Fatalf("expected nil when no member is joinable, got %+v", got)
	}
}

func TestPickJoinableMember_Empty(t *testing.T) {
	if got := pickJoinableMember(nil, "balance", nil, "g1"); got != nil {
		t.Fatalf("expected nil for empty member list, got %+v", got)
	}
}

// TestFindServerByIDOrName ports the findServer helper: case-insensitive
// match against id or name.
func TestFindServerByIDOrName(t *testing.T) {
	list := []AeroServerInfoPayload{
		{ID: "srv-1", Name: "Lobby One"},
		{ID: "srv-2", Name: "Survival"},
	}

	if got := FindServerByIDOrName(list, "srv-2"); got == nil || got.ID != "srv-2" {
		t.Fatalf("expected match by id, got %+v", got)
	}
	if got := FindServerByIDOrName(list, "lobby one"); got == nil || got.ID != "srv-1" {
		t.Fatalf("expected case-insensitive match by name, got %+v", got)
	}
	if got := FindServerByIDOrName(list, "missing"); got != nil {
		t.Fatalf("expected no match, got %+v", got)
	}
}

type playerListerFunc func() ([]AeroPlayerEntry, *common.ServiceError)

func (f playerListerFunc) ListAeroPlayers(context.Context, string) ([]AeroPlayerEntry, *common.ServiceError) {
	return f()
}

func TestWaitForPlayersToLeave(t *testing.T) {
	steve := []AeroPlayerEntry{{UUID: "u1"}}
	failed := common.Err("List players failed", "AERO_LIST_PLAYERS_ERROR")
	calls := 0
	lister := playerListerFunc(func() ([]AeroPlayerEntry, *common.ServiceError) {
		calls++
		switch calls {
		case 1:
			return nil, failed
		case 2:
			return steve, nil
		}
		return nil, nil
	})
	if left := WaitForPlayersToLeave(context.Background(), lister, "srv", 1, 0); left != 0 || calls != 3 {
		t.Fatalf("left=%d after %d looks, want it to go on after a failed look", left, calls)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	unreadable := playerListerFunc(func() ([]AeroPlayerEntry, *common.ServiceError) { return nil, failed })
	if left := WaitForPlayersToLeave(ctx, unreadable, "srv", 2, 1); left != 3 {
		t.Fatalf("left=%d, want 3 when the list can't be read", left)
	}
}
