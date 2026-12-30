package auth_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestCredentialsLifecycleAndEdgeCases(t *testing.T) {
	log.InitTest()
	dir := t.TempDir()

	if auth.CredentialsExist(dir) {
		t.Fatal("expected CredentialsExist false on empty dir")
	}
	loaded, err := auth.LoadCredentials(dir)
	if err != nil || loaded != nil {
		t.Fatalf("LoadCredentials missing: loaded=%v err=%v", loaded, err)
	}
	// DeleteCredentials is idempotent on missing file.
	if err := auth.DeleteCredentials(dir); err != nil {
		t.Fatalf("DeleteCredentials missing: %v", err)
	}
	// Unregister returns false when not registered.
	if ok, err := auth.Unregister(dir); err != nil || ok {
		t.Fatalf("Unregister missing: ok=%v err=%v", ok, err)
	}

	// Corrupt JSON returns error.
	if err := os.WriteFile(auth.CredentialsPath(dir), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.LoadCredentials(dir); err == nil {
		t.Fatal("expected error for corrupt credentials JSON")
	}

	// Unregister removes existing credentials.
	if ok, err := auth.Unregister(dir); err != nil || !ok {
		t.Fatalf("Unregister existing: ok=%v err=%v", ok, err)
	}
	if auth.CredentialsExist(dir) {
		t.Fatal("expected CredentialsExist false after Unregister")
	}
}

func TestKeysNeedRotation(t *testing.T) {
	cases := []struct {
		name string
		due  string
		want bool
	}{
		{"invalid timestamp", "not-a-date", false},
		{"empty timestamp", "", false},
		{"past due", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), true},
		{"future due", time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := auth.KeysNeedRotation(&auth.Credentials{KeyRotationDue: tc.due})
			if got != tc.want {
				t.Fatalf("KeysNeedRotation(%q) = %v, want %v", tc.due, got, tc.want)
			}
		})
	}
}

func TestSignChallengeErrorsAndVerify(t *testing.T) {
	// Invalid PEM.
	if _, err := auth.SignChallenge("c", "not-pem"); err == nil {
		t.Fatal("expected invalid PEM error")
	}
	if _, err := auth.CreateAuthChallenge("n1", "not-pem"); err == nil {
		t.Fatal("expected CreateAuthChallenge error on invalid key")
	}

	// Corrupt PKCS8 DER.
	badDER := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("garbage")})
	if _, err := auth.SignChallenge("c", string(badDER)); err == nil {
		t.Fatal("expected PKCS8 parse error")
	}

	// Non-RSA PKCS8 key (ECDSA).
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecDER, err := x509.MarshalPKCS8PrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}
	ecPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecDER})
	if _, err := auth.SignChallenge("c", string(ecPEM)); err == nil || !strings.Contains(err.Error(), "not an RSA") {
		t.Fatalf("expected non-RSA error, got %v", err)
	}

	// Valid RSA signature verification.
	pubPEM, privPEM, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	ch, err := auth.CreateAuthChallenge("node-verify", privPEM)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode([]byte(pubPEM))
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(ch.Signature)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(ch.Challenge))
	if err := rsa.VerifyPKCS1v15(pubAny.(*rsa.PublicKey), crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("RSA signature verification failed: %v", err)
	}
}

func TestRegisterDaemonAndHandleRegister(t *testing.T) {
	log.InitTest()

	t.Run("success and HandleRegister guard", func(t *testing.T) {
		var gotToken, gotPubKey string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/nodes/register" || r.Method != http.MethodPost {
				http.NotFound(w, r)
				return
			}
			var body struct {
				Token     string `json:"token"`
				PublicKey string `json:"publicKey"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotToken = body.Token
			gotPubKey = body.PublicKey
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"data":{"nodeId":"node-42","nodeName":"eu-1","backendPublicKey":"bpub","keyRotationDue":"2028-01-01T00:00:00Z"}}`))
		}))
		defer srv.Close()

		dir := t.TempDir()
		if err := auth.HandleRegister("tok-abc", srv.URL+"/", dir, false); err != nil {
			t.Fatalf("HandleRegister: %v", err)
		}
		if gotToken != "tok-abc" || !strings.Contains(gotPubKey, "BEGIN PUBLIC KEY") {
			t.Fatalf("unexpected request token=%q pubKeyLen=%d", gotToken, len(gotPubKey))
		}
		loaded, err := auth.LoadCredentials(dir)
		if err != nil || loaded == nil || loaded.NodeID != "node-42" || loaded.NodeName != "eu-1" {
			t.Fatalf("loaded = %+v err=%v", loaded, err)
		}

		// Calling HandleRegister again without --force fails immediately without hitting backend.
		if err := auth.HandleRegister("tok-2", srv.URL, dir, false); err == nil || !strings.Contains(err.Error(), "already registered") {
			t.Fatalf("expected already registered error, got %v", err)
		}
		// Calling with --force replaces credentials.
		if err := auth.HandleRegister("tok-force", srv.URL, dir, true); err != nil {
			t.Fatalf("HandleRegister --force: %v", err)
		}
		if gotToken != "tok-force" {
			t.Fatalf("gotToken = %q, want tok-force", gotToken)
		}
		// A failed --force keeps the working registration.
		if err := auth.HandleRegister("tok-typo", srv.URL+"/wrong", dir, true); err == nil {
			t.Fatal("expected an error for a wrong address")
		}
		if !auth.CredentialsExist(dir) {
			t.Fatal("failed --force removed the credentials")
		}
	})

	t.Run("backend error responses", func(t *testing.T) {
		mode := "error-msg"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			switch mode {
			case "error-msg":
				_, _ = w.Write([]byte(`{"success":false,"error":{"message":"invalid token"}}`))
			case "error-default":
				_, _ = w.Write([]byte(`{"success":false}`))
			case "bad-json":
				_, _ = w.Write([]byte(`not-json`))
			}
		}))
		defer srv.Close()

		dir := filepath.Join(t.TempDir(), "sub")
		if _, err := auth.RegisterDaemon(srv.URL, "t", dir); err == nil || err.Error() != "invalid token" {
			t.Fatalf("error-msg: got %v", err)
		}
		mode = "error-default"
		if _, err := auth.RegisterDaemon(srv.URL, "t", dir); err == nil || err.Error() != "registration failed" {
			t.Fatalf("error-default: got %v", err)
		}
		mode = "bad-json"
		if _, err := auth.RegisterDaemon(srv.URL, "t", dir); err == nil || !strings.Contains(err.Error(), "did not answer like an Aelion panel") {
			t.Fatalf("bad-json: got %v", err)
		}
	})

	t.Run("wrong address", func(t *testing.T) {
		for _, address := range []string{"", "panel.example.com", "203.0.113.10:8080", "ftp://panel.example.com", "http://"} {
			if _, err := auth.RegisterDaemon(address, "t", t.TempDir()); err == nil || !strings.Contains(err.Error(), "must start with http:// or https://") {
				t.Fatalf("%q: got %v", address, err)
			}
		}
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()
		if _, err := auth.RegisterDaemon(srv.URL, "t", t.TempDir()); err == nil || !strings.Contains(err.Error(), "could not reach the panel") {
			t.Fatalf("closed port: got %v", err)
		}
	})
}
