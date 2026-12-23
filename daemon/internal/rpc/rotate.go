package rpc

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
)

// RotateKeys generates new keys and updates credentials via Connect-RPC.
func RotateKeys(dataDir string) error {
	creds, err := auth.LoadCredentials(dataDir)
	if err != nil {
		return err
	}
	if creds == nil {
		return fmt.Errorf("daemon is not registered")
	}

	fmt.Println()
	fmt.Println("  Rotating keys...")
	fmt.Println()

	pub, priv, err := auth.GenerateKeyPair()
	if err != nil {
		return err
	}

	client := NewDaemonClient(creds.NodeID, creds.PrivateKey, creds.BackendURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	resp, err := client.RotateDaemonKeys(ctx, connect.NewRequest(&services.RotateDaemonKeysRequest{
		NewPublicKey: pub,
	}))
	if err != nil {
		return err
	}

	updated := &auth.Credentials{
		NodeID: creds.NodeID, NodeName: creds.NodeName, PublicKey: pub, PrivateKey: priv,
		BackendPublicKey: resp.Msg.GetBackendPublicKey(), BackendURL: creds.BackendURL,
		KeyCreatedAt: time.Now().UTC().Format(time.RFC3339), KeyRotationDue: resp.Msg.GetKeyRotationDueAt(),
	}
	if err := auth.SaveCredentials(dataDir, updated); err != nil {
		return err
	}

	fmt.Println("  Keys rotated successfully!")
	fmt.Printf("  Next rotation due: %s\n\n", updated.KeyRotationDue)
	fmt.Println("  Note: If the daemon is running, restart it to use the new keys.")
	fmt.Println()
	return nil
}
