//go:build integration

package daemonservice_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestDaemonSession_HeartbeatAndDisconnect(t *testing.T) {
	h := testutil.NewHarness(t)
	ctx, cancel := context.WithTimeout(h.Ctx, 20*time.Second)
	defer cancel()

	pub, priv, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		t.Fatalf("keypair: %v", err)
	}
	nodeID := store.NewID()
	q := h.Store.Queries
	if _, err := q.CreateNode(ctx, db.CreateNodeParams{
		ID: nodeID, Name: "daemon-node", Hostname: "daemon-node", Tags: []byte("[]"),
	}); err != nil {
		t.Fatalf("create node: %v", err)
	}
	if err := q.CreateNodeResources(ctx, db.CreateNodeResourcesParams{
		ID: store.NewID(), NodeID: nodeID,
		TotalCpuCores: 4, TotalMemoryMb: 8192, TotalDiskMb: 102400,
		CpuWarningThreshold: 80, MemoryWarningThreshold: 80, DiskWarningThreshold: 80,
	}); err != nil {
		t.Fatalf("node resources: %v", err)
	}
	if err := q.CreateNodeSecurity(ctx, db.CreateNodeSecurityParams{ID: store.NewID(), NodeID: nodeID}); err != nil {
		t.Fatalf("node security: %v", err)
	}
	if err := q.CreateNodeConfig(ctx, db.CreateNodeConfigParams{ID: store.NewID(), NodeID: nodeID}); err != nil {
		t.Fatalf("node config: %v", err)
	}
	now := time.Now()
	fp := secrets.KeyFingerprint(pub)
	rotation := now.Add(90 * 24 * time.Hour)
	if err := q.RegisterNodeSecurity(ctx, db.RegisterNodeSecurityParams{
		NodeID: nodeID, PublicKey: &pub, KeyFingerprint: &fp,
		KeyCreatedAt: &now, KeyRotationDue: &rotation, LastAuthAt: &now,
	}); err != nil {
		t.Fatalf("register security: %v", err)
	}

	challenge, signature, ts, err := testutil.FormatDaemonChallenge(nodeID, priv)
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}

	client := cloudv2connect.NewDaemonServiceClient(testutil.H2CClient(), h.DaemonSrv.URL+"/rpc", connect.WithGRPC())
	stream := client.Session(ctx)
	stream.RequestHeader().Set("x-node-id", nodeID)
	stream.RequestHeader().Set("x-challenge", challenge)
	stream.RequestHeader().Set("x-signature", signature)
	stream.RequestHeader().Set("x-timestamp", strconv.FormatInt(ts, 10))
	stream.RequestHeader().Set("x-daemon-version", "0.6.0")

	if err := stream.Send(&services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{
		NodeId: nodeID, RunningServers: []string{},
	}}}); err != nil {
		t.Fatalf("send heartbeat: %v", err)
	}

	testutil.WaitFor(t, 5*time.Second, func() bool {
		return h.Modules.NodeManager.GetConnection(nodeID) != nil
	})

	node, err := q.GetNodeByID(ctx, nodeID)
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if node.LastHeartbeat == nil {
		t.Fatalf("expected heartbeat timestamp in database")
	}

	cancel()
	_ = stream.CloseRequest()
	testutil.WaitFor(t, 10*time.Second, func() bool {
		return h.Modules.NodeManager.GetConnection(nodeID) == nil
	})
}
