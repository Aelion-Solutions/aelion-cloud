package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

const (
	credentialsFile      = "daemon-credentials.ae"
	keySize              = 4096
	maxRegisterRespBytes = 1 * 1024 * 1024 // 1 MiB
)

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

// NewPanelHTTPClient builds an HTTP client honoring AELION_RPC_TLS_CA (failing
// closed if a configured CA bundle cannot be loaded) and AELION_RPC_TLS_INSECURE.
func NewPanelHTTPClient(timeout time.Duration) (*http.Client, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	var tlsCfg *tls.Config
	if caPath := strings.TrimSpace(os.Getenv("AELION_RPC_TLS_CA")); caPath != "" {
		pemData, err := os.ReadFile(caPath)
		if err != nil {
			return nil, fmt.Errorf("read AELION_RPC_TLS_CA %q: %w", caPath, err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("no valid CA certificates found in AELION_RPC_TLS_CA %q", caPath)
		}
		tlsCfg = &tls.Config{
			MinVersion: tls.VersionTLS12,
			RootCAs:    pool,
		}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("AELION_RPC_TLS_INSECURE")), "true") {
		if tlsCfg == nil {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		tlsCfg.InsecureSkipVerify = true
		log.Warn("TLS certificate verification disabled via AELION_RPC_TLS_INSECURE - do not use in production")
	}
	if tlsCfg != nil {
		transport.TLSClientConfig = tlsCfg
	}
	return &http.Client{Timeout: timeout, Transport: transport}, nil
}

func validatePanelURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("the panel URL must start with http:// or https://, for example https://panel.example.com")
	}
	return nil
}

func RegisterDaemon(backendURL, token, dataDir string) (*Credentials, error) {
	backendURL = strings.TrimSpace(backendURL)
	if err := validatePanelURL(backendURL); err != nil {
		return nil, err
	}
	shownURL := backendURL
	if u, err := url.Parse(backendURL); err == nil {
		shownURL = u.Redacted()
	}
	client, err := NewPanelHTTPClient(30 * time.Second)
	if err != nil {
		return nil, err
	}

	// A followed redirect would turn the POST into a GET or save the wrong address.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	log.Info("Generating RSA key pair...")
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		return nil, err
	}

	body, _ := json.Marshal(registerRequest{Token: token, PublicKey: pub})
	registerURL := strings.TrimRight(backendURL, "/") + "/api/nodes/register"
	req, err := http.NewRequest(http.MethodPost, registerURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the panel at %s, check the address, the port and the firewall: %w", shownURL, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if target, err := resp.Location(); err == nil && resp.StatusCode >= 300 && resp.StatusCode < 400 &&
		(target.Scheme != req.URL.Scheme || target.Host != req.URL.Host) {
		return nil, fmt.Errorf("%s redirects to %s://%s, use that address", shownURL, target.Scheme, target.Host)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxRegisterRespBytes))
	if err != nil {
		return nil, err
	}
	var envelope apiEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("%s did not answer like an Aelion panel (HTTP %d), use the address of the dashboard without a path", shownURL, resp.StatusCode)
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
		// The old credentials stay until the new registration has worked.
		log.Warn("Re-registering daemon (--force)")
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
