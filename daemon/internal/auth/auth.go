package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

const credentialsFile = "daemon-credentials.ae"
const keySize = 4096

type Credentials struct {
	NodeID           string `json:"nodeId"`
	NodeName         string `json:"nodeName"`
	PublicKey        string `json:"publicKey"`
	PrivateKey       string `json:"privateKey"`
	BackendPublicKey string `json:"backendPublicKey"`
	BackendURL       string `json:"backendUrl"`
	KeyCreatedAt     string `json:"keyCreatedAt"`
	KeyRotationDue   string `json:"keyRotationDue"`
}

type AuthChallenge struct {
	Challenge string
	Signature string
	Timestamp int64
}

type registerRequest struct {
	Token     string `json:"token"`
	PublicKey string `json:"publicKey"`
}

type apiEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		NodeID           string `json:"nodeId"`
		NodeName         string `json:"nodeName"`
		BackendPublicKey string `json:"backendPublicKey"`
		KeyRotationDue   string `json:"keyRotationDue"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func CredentialsPath(dataDir string) string {
	return filepath.Join(dataDir, credentialsFile)
}

func GenerateKeyPair() (publicKey, privateKey string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, keySize)
	if err != nil {
		return "", "", err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", "", err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", err
	}
	publicKey = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	privateKey = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))
	return publicKey, privateKey, nil
}

func SignChallenge(challenge, privateKeyPEM string) (string, error) {
	key, err := parsePrivateKey(privateKeyPEM)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(challenge))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func CreateAuthChallenge(nodeID, privateKey string) (AuthChallenge, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return AuthChallenge{}, err
	}
	ts := time.Now().UnixMilli()
	challenge := fmt.Sprintf("%s:%d:%x", nodeID, ts, buf)
	sig, err := SignChallenge(challenge, privateKey)
	if err != nil {
		return AuthChallenge{}, err
	}
	return AuthChallenge{Challenge: challenge, Signature: sig, Timestamp: ts}, nil
}

func CredentialsExist(dataDir string) bool {
	_, err := os.Stat(CredentialsPath(dataDir))
	return err == nil
}

func LoadCredentials(dataDir string) (*Credentials, error) {
	data, err := os.ReadFile(CredentialsPath(dataDir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, err
	}
	return &creds, nil
}

func SaveCredentials(dataDir string, creds *Credentials) error {
	if err := fsperm.MkdirPrivate(dataDir); err != nil {
		return err
	}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	return fsperm.WriteFilePrivate(CredentialsPath(dataDir), data)
}

func DeleteCredentials(dataDir string) error {
	err := os.Remove(CredentialsPath(dataDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Unregister removes local registration credentials. Returns false if not registered.
func Unregister(dataDir string) (bool, error) {
	if !CredentialsExist(dataDir) {
		return false, nil
	}
	return true, DeleteCredentials(dataDir)
}

func RegisterDaemon(backendURL, token, dataDir string) (*Credentials, error) {
	log.Info("Generating RSA key pair...")
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		return nil, err
	}

	body, _ := json.Marshal(registerRequest{Token: token, PublicKey: pub})
	url := strings.TrimRight(backendURL, "/") + "/api/nodes/register"
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(resp.Body)
	var envelope apiEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if !envelope.Success {
		msg := "registration failed"
		if envelope.Error != nil {
			msg = envelope.Error.Message
		}
		return nil, errors.New(msg)
	}

	creds := &Credentials{
		NodeID:           envelope.Data.NodeID,
		NodeName:         envelope.Data.NodeName,
		PublicKey:        pub,
		PrivateKey:       priv,
		BackendPublicKey: envelope.Data.BackendPublicKey,
		BackendURL:       backendURL,
		KeyCreatedAt:     time.Now().UTC().Format(time.RFC3339),
		KeyRotationDue:   envelope.Data.KeyRotationDue,
	}
	if err := SaveCredentials(dataDir, creds); err != nil {
		return nil, err
	}
	log.Info("Successfully registered as node", "name", creds.NodeName, "id", creds.NodeID)
	return creds, nil
}

func KeysNeedRotation(creds *Credentials) bool {
	t, err := time.Parse(time.RFC3339, creds.KeyRotationDue)
	if err != nil {
		return false
	}
	return t.Before(time.Now())
}

func HandleRegister(token, backendURL, dataDir string, force bool) error {
	if CredentialsExist(dataDir) {
		if !force {
			return errors.New("daemon already registered; use --force to re-register")
		}
		log.Warn("Re-registering daemon (--force)")
		_ = DeleteCredentials(dataDir)
	}
	_, err := RegisterDaemon(backendURL, token, dataDir)
	if err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("  Daemon registered successfully!")
	fmt.Println()
	fmt.Println("  You can now start the daemon normally.")
	fmt.Println()
	return nil
}

func parsePrivateKey(pemData string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemData))
	if block == nil {
		return nil, errors.New("invalid private key PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA private key")
	}
	return rsaKey, nil
}
