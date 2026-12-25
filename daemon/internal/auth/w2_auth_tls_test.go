package auth_test

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestW2RegisterDaemonHonorsCustomTLSCABundle(t *testing.T) {
	log.InitTest()

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/nodes/register" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"nodeId":"node-tls","nodeName":"tls-1","backendPublicKey":"bpub","keyRotationDue":"2029-01-01T00:00:00Z"}}`))
	}))
	defer ts.Close()

	// 1. Without AELION_RPC_TLS_CA, self-signed TLS server is rejected.
	t.Setenv("AELION_RPC_TLS_CA", "")
	t.Setenv("AELION_RPC_TLS_INSECURE", "")
	if _, err := auth.RegisterDaemon(ts.URL, "tok", t.TempDir()); err == nil {
		t.Fatal("expected TLS verification failure without custom CA")
	}

	// 2. Missing CA file fails closed.
	t.Setenv("AELION_RPC_TLS_CA", filepath.Join(t.TempDir(), "missing-ca.pem"))
	if _, err := auth.NewPanelHTTPClient(5 * time.Second); err == nil {
		t.Fatal("expected fail-closed error for missing AELION_RPC_TLS_CA")
	}

	// 3. Invalid CA PEM fails closed.
	badCA := filepath.Join(t.TempDir(), "bad-ca.pem")
	if err := os.WriteFile(badCA, []byte("not-a-cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_RPC_TLS_CA", badCA)
	if _, err := auth.NewPanelHTTPClient(5 * time.Second); err == nil {
		t.Fatal("expected fail-closed error for invalid CA PEM")
	}

	// 4. Valid CA bundle succeeds.
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ts.Certificate().Raw})
	goodCA := filepath.Join(t.TempDir(), "good-ca.pem")
	if err := os.WriteFile(goodCA, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_RPC_TLS_CA", goodCA)
	creds, err := auth.RegisterDaemon(ts.URL, "tok", t.TempDir())
	if err != nil || creds == nil || creds.NodeID != "node-tls" {
		t.Fatalf("RegisterDaemon with custom CA failed: creds=%+v err=%v", creds, err)
	}

	// 5. Explicit AELION_RPC_TLS_INSECURE=true permits self-signed TLS.
	t.Setenv("AELION_RPC_TLS_CA", "")
	t.Setenv("AELION_RPC_TLS_INSECURE", "true")
	creds2, err := auth.RegisterDaemon(ts.URL, "tok", t.TempDir())
	if err != nil || creds2 == nil || creds2.NodeID != "node-tls" {
		t.Fatalf("RegisterDaemon with AELION_RPC_TLS_INSECURE failed: creds=%+v err=%v", creds2, err)
	}
}
