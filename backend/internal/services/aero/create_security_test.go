package aero

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestCreateGroupFromAeroEnforcesProxySoftware(t *testing.T) {
	applog.InitTest()
	owner := "usr-owner"
	stub := &w3AeroDB{
		aeroStubDB: aeroStubDB{
			serversByID: map[string]db.Server{
				"proxy-vel":   {ID: "proxy-vel", Name: "vel-1", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, OwnerID: &owner},
				"proxy-bunge": {ID: "proxy-bunge", Name: "bungee-1", NodeID: "n1", Software: db.ServerSoftwareBUNGEECORD, OwnerID: &owner},
				"paper-1":     {ID: "paper-1", Name: "paper-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, OwnerID: &owner},
				"spigot-1":    {ID: "spigot-1", Name: "spigot-1", NodeID: "n1", Software: db.ServerSoftwareSPIGOT, OwnerID: &owner},
				"vanilla-1":   {ID: "vanilla-1", Name: "vanilla-1", NodeID: "n1", Software: db.ServerSoftwareVANILLA, OwnerID: &owner},
				"forge-1":     {ID: "forge-1", Name: "forge-1", NodeID: "n1", Software: db.ServerSoftwareFORGE, OwnerID: &owner},
			},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	grpStub := &stubGroupCreator{res: GroupCreateResult{ID: "grp-1", Name: "Bedwars", Status: "ACTIVE"}}
	creator := NewCreator(q, nil, grpStub, nil, nil, audit.New(st))
	ctx := context.Background()

	payload := map[string]any{
		"name":       "Bedwars",
		"templateId": "tpl-1",
		"type":       "GAME",
	}

	// Non-proxy servers MUST be rejected with INVALID_PROXY (P0-6).
	for _, nonProxyID := range []string{"paper-1", "spigot-1", "vanilla-1", "forge-1"} {
		if _, err := creator.CreateGroupFromAero(ctx, nonProxyID, payload); err == nil || err.Code != "INVALID_PROXY" {
			t.Fatalf("expected INVALID_PROXY for non-proxy %q, got %+v", nonProxyID, err)
		}
	}

	// Proxy servers succeed cleanly.
	for _, proxyID := range []string{"proxy-vel", "proxy-bunge"} {
		res, err := creator.CreateGroupFromAero(ctx, proxyID, payload)
		if err != nil || res == nil || res.ID != "grp-1" {
			t.Fatalf("expected proxy %q to create group, got res=%+v err=%+v", proxyID, res, err)
		}
	}

	// Missing map keys (nil values) fail validation cleanly rather than turning into "<nil>".
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-vel", map[string]any{}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR for empty map, got %+v", err)
	}
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-vel", map[string]any{"name": "g"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR for missing templateId, got %+v", err)
	}
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-vel", map[string]any{"name": "g", "templateId": "tpl-1"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR for missing type, got %+v", err)
	}
}
