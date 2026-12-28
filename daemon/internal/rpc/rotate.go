package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"connectrpc.com/connect"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

// RotateKeys generates new keys, stages them atomically on disk before
// committing on the panel, and atomically activates the updated credentials
// once the panel acknowledges rotation.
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

	pendingPath := auth.CredentialsPath(dataDir) + ".pending"
	prevPath := auth.CredentialsPath(dataDir) + ".prev"
	staged := &auth.Credentials{
		NodeID:           creds.NodeID,
		NodeName:         creds.NodeName,
		PublicKey:        pub,
		PrivateKey:       priv,
		BackendPublicKey: creds.BackendPublicKey,
		BackendURL:       creds.BackendURL,
		KeyCreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if err := writeCredentialsSnapshot(pendingPath, staged); err != nil {
		return fmt.Errorf("stage rotated credentials before RPC: %w", err)
	}

	client := NewDaemonClient(creds.NodeID, creds.PrivateKey, creds.BackendURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	resp, err := client.RotateDaemonKeys(ctx, connect.NewRequest(&services.RotateDaemonKeysRequest{
		NewPublicKey: pub,
	}))
	if err != nil {
		_ = os.Remove(pendingPath)
		return err
	}

	staged.BackendPublicKey = resp.Msg.GetBackendPublicKey()
	staged.KeyRotationDue = resp.Msg.GetKeyRotationDueAt()

	// Retain a best-effort backup of previous credentials while committing.
	_ = writeCredentialsSnapshot(prevPath, creds)

	if err := auth.SaveCredentials(dataDir, staged); err != nil {
		// Keep pendingPath intact so the committed new private key is never lost.
		return fmt.Errorf("save rotated credentials (staged key preserved at %s): %w", pendingPath, err)
	}
	_ = os.Remove(pendingPath)
	_ = os.Remove(prevPath)

	fmt.Println("  Keys rotated successfully!")
	fmt.Printf("  Next rotation due: %s\n\n", staged.KeyRotationDue)
	fmt.Println("  Note: If the daemon is running, it will reload the new keys on reconnect (or restart it now).")
	fmt.Println()
	return nil
}

func writeCredentialsSnapshot(path string, creds *auth.Credentials) error {
	raw, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	return fsperm.WriteFilePrivate(path, raw)
}
