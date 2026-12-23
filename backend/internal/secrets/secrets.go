// Package secrets ports backend/utils/secrets.ts and secret-manager.ts:
// master-secret storage (secrets.enc, machine-bound AES-256-GCM), recovery
// keys, and node private-key encryption. The wire/file formats are byte
// compatible with the TypeScript backend.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/denisbrodbeck/machineid"
	"golang.org/x/crypto/pbkdf2"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/cryptoutil"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

const (
	secretsVersion   = 1
	pbkdf2Iterations = 100000
	keyLength        = 32 // 256 bits
)

// Manager holds the master secret in memory (ports utils/secret-manager.ts).
type Manager struct {
	mu           sync.RWMutex
	masterSecret string
}

func NewManager() *Manager { return &Manager{} }

func (m *Manager) SetMasterSecret(secret string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.masterSecret = secret
}

func (m *Manager) HasMasterSecret() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.masterSecret != ""
}

func (m *Manager) MasterSecret() (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.masterSecret == "" {
		return "", errors.New("master secret not available - server not properly initialized")
	}
	return m.masterSecret, nil
}

func (m *Manager) ClearMasterSecret() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.masterSecret = ""
}

// file mirrors the TS SecretsFile JSON layout exactly.
type file struct {
	Version int `json:"version"`
	// Primary encryption (machine key)
	EncryptedSecret string `json:"encrypted_secret"`
	IV              string `json:"iv"`
	AuthTag         string `json:"auth_tag"`
	Salt            string `json:"salt"`
	MachineIDHash   string `json:"machine_id_hash"`
	// Recovery encryption (recovery key)
	RecoveryEncryptedSecret string `json:"recovery_encrypted_secret"`
	RecoveryIV              string `json:"recovery_iv"`
	RecoveryAuthTag         string `json:"recovery_auth_tag"`
	RecoverySalt            string `json:"recovery_salt"`
	RecoveryKeyHash         string `json:"recovery_key_hash"`
	// Password protection (optional)
	PasswordProtected bool    `json:"password_protected"`
	PasswordSalt      *string `json:"password_salt,omitempty"`
	// Metadata
	CreatedAt      string  `json:"created_at"`
	LastMigratedAt *string `json:"last_migrated_at"`
}

// UnlockResult ports the TS UnlockResult union.
type UnlockResult struct {
	Success           bool
	MasterSecret      string
	Error             string
	RequiresMigration bool
	RequiresPassword  bool
}

func secretsFilePath(dataDir string) string { return filepath.Join(dataDir, "secrets.enc") }

// FileExists reports whether secrets.enc exists (ports secretsFileExists).
func FileExists(dataDir string) bool {
	_, err := os.Stat(secretsFilePath(dataDir))
	return err == nil
}

// osMachineID reads the OS machine id (node-machine-id compatible sources),
// falling back to a generated .machine-id file in the data dir.
func osMachineID(dataDir string) string {
	if id, err := machineid.ID(); err == nil && id != "" {
		return id
	}
	applog.With("system").Warn("Could not get OS machine ID, using fallback")
	return fallbackMachineID(dataDir)
}

func fallbackMachineID(dataDir string) string {
	fallbackPath := filepath.Join(dataDir, ".machine-id")
	if raw, err := os.ReadFile(fallbackPath); err == nil {
		return strings.TrimSpace(string(raw))
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	newID := hex.EncodeToString(buf)
	_ = os.MkdirAll(filepath.Dir(fallbackPath), 0o755)
	_ = os.WriteFile(fallbackPath, []byte(newID), 0o600)
	applog.With("system").Info("Generated fallback machine ID")
	return newID
}

// generateHWID combines the OS machine id with the install path hash.
func generateHWID(installPath, dataDir string) string {
	machineID := osMachineID(dataDir)
	normalized, err := filepath.Abs(installPath)
	if err != nil {
		normalized = installPath
	}
	pathHash := sha256.Sum256([]byte(normalized))
	combined := machineID + ":" + hex.EncodeToString(pathHash[:])[:16]
	sum := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(sum[:])
}

func deriveMachineKey(hwid string, salt []byte) []byte {
	return pbkdf2.Key([]byte(hwid), salt, pbkdf2Iterations, keyLength, sha512.New)
}

func hashHWID(hwid string) string {
	sum := sha256.Sum256([]byte(hwid))
	return hex.EncodeToString(sum[:])
}

// generateRecoveryKey produces the XXXX-XXXX-... human-readable key.
func generateRecoveryKey() (string, error) {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	const base32Chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // No I, O, 0, 1
	var b strings.Builder
	for i := 0; i < 24; i++ {
		b.WriteByte(base32Chars[bytes[i]%32])
		if (i+1)%4 == 0 && i < 23 {
			b.WriteByte('-')
		}
	}
	return b.String(), nil
}

func normalizeRecoveryKey(recoveryKey string) string {
	return strings.ToUpper(strings.ReplaceAll(recoveryKey, "-", ""))
}

func hashRecoveryKey(recoveryKey string, salt []byte) string {
	hash := pbkdf2.Key([]byte(normalizeRecoveryKey(recoveryKey)), salt, pbkdf2Iterations, 32, sha512.New)
	return "$pbkdf2$" + base64.StdEncoding.EncodeToString(salt) + "$" + base64.StdEncoding.EncodeToString(hash)
}

func deriveRecoveryEncryptionKey(recoveryKey string, salt []byte) []byte {
	return pbkdf2.Key([]byte(normalizeRecoveryKey(recoveryKey)), salt, pbkdf2Iterations, keyLength, sha512.New)
}

func generateMasterSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// encryptSecret encrypts with AEGIS-256 (see cryptoutil), storing the nonce
// in iv and the sealed (ciphertext+tag) blob in encrypted. authTag is left
// empty: it only exists for the legacy AES-256-GCM format decryptSecret
// still reads (16-byte IV, tag split from ciphertext), and an empty authTag
// is what tells decryptSecret a record is the new format.
func encryptSecret(secret string, key []byte) (encrypted, iv, authTag string, err error) {
	nonce, sealed, err := cryptoutil.SealAEGIS256(key, []byte(secret), nil)
	if err != nil {
		return "", "", "", err
	}
	return base64.StdEncoding.EncodeToString(sealed),
		base64.StdEncoding.EncodeToString(nonce),
		"",
		nil
}

// decryptSecret reverses encryptSecret. An empty authTag means the record
// was written by the current AEGIS-256 encryptSecret; a non-empty authTag
// means it predates this change and is AES-256-GCM (16-byte IV, tag stored
// apart from the ciphertext) - kept so existing secrets.enc files and node
// private keys created before this change keep decrypting.
func decryptSecret(encrypted, iv, authTag string, key []byte) (string, error) {
	ivBytes, err := base64.StdEncoding.DecodeString(iv)
	if err != nil {
		return "", err
	}
	ct, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}

	if authTag == "" {
		plain, err := cryptoutil.OpenAEGIS256(key, ivBytes, ct, nil)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	}

	tag, err := base64.StdEncoding.DecodeString(authTag)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(ivBytes))
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, ivBytes, append(ct, tag...), nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func readFile(dataDir string) (*file, error) {
	raw, err := os.ReadFile(secretsFilePath(dataDir))
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func writeFile(dataDir string, f *file) error {
	path := secretsFilePath(dataDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// Initialize creates secrets.enc for first-time setup and returns the master
// secret and the recovery key (show to the user ONCE). Ports initializeSecrets.
func Initialize(dataDir, installPath, unlockPassword string) (masterSecret, recoveryKey string, err error) {
	masterSecret, err = generateMasterSecret()
	if err != nil {
		return "", "", err
	}
	recoveryKey, err = generateRecoveryKey()
	if err != nil {
		return "", "", err
	}
	salt := make([]byte, 32)
	recoverySalt := make([]byte, 32)
	recoveryKeySalt := make([]byte, 32)
	for _, buf := range [][]byte{salt, recoverySalt, recoveryKeySalt} {
		if _, err = rand.Read(buf); err != nil {
			return "", "", err
		}
	}

	hwid := generateHWID(installPath, dataDir)
	encryptionKey := deriveMachineKey(hwid, salt)

	var passwordSalt *string
	if unlockPassword != "" {
		pwSalt := make([]byte, 32)
		if _, err = rand.Read(pwSalt); err != nil {
			return "", "", err
		}
		s := base64.StdEncoding.EncodeToString(pwSalt)
		passwordSalt = &s
		passwordKey := pbkdf2.Key([]byte(unlockPassword), pwSalt, pbkdf2Iterations, keyLength, sha512.New)
		sum := sha256.Sum256(append(append([]byte{}, encryptionKey...), passwordKey...))
		encryptionKey = sum[:]
	}

	encrypted, iv, authTag, err := encryptSecret(masterSecret, encryptionKey)
	if err != nil {
		return "", "", err
	}

	recoveryEncryptionKey := deriveRecoveryEncryptionKey(recoveryKey, recoverySalt)
	recoveryEncrypted, recoveryIV, recoveryAuthTag, err := encryptSecret(masterSecret, recoveryEncryptionKey)
	if err != nil {
		return "", "", err
	}

	f := &file{
		Version:                 secretsVersion,
		EncryptedSecret:         encrypted,
		IV:                      iv,
		AuthTag:                 authTag,
		Salt:                    base64.StdEncoding.EncodeToString(salt),
		MachineIDHash:           hashHWID(hwid),
		RecoveryEncryptedSecret: recoveryEncrypted,
		RecoveryIV:              recoveryIV,
		RecoveryAuthTag:         recoveryAuthTag,
		RecoverySalt:            base64.StdEncoding.EncodeToString(recoverySalt),
		RecoveryKeyHash:         hashRecoveryKey(recoveryKey, recoveryKeySalt),
		PasswordProtected:       unlockPassword != "",
		PasswordSalt:            passwordSalt,
		CreatedAt:               time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		LastMigratedAt:          nil,
	}
	if err = writeFile(dataDir, f); err != nil {
		return "", "", err
	}
	applog.With("system").Info("Initialized secrets file")
	return masterSecret, recoveryKey, nil
}

// Unlock decrypts the master secret at startup (ports unlockSecrets).
func Unlock(dataDir, installPath, unlockPassword string) UnlockResult {
	f, err := readFile(dataDir)
	if err != nil {
		return UnlockResult{Success: false, Error: "Secrets file not found"}
	}

	if f.PasswordProtected && unlockPassword == "" {
		return UnlockResult{Success: false, RequiresPassword: true}
	}

	hwid := generateHWID(installPath, dataDir)
	if hashHWID(hwid) != f.MachineIDHash {
		return UnlockResult{Success: false, RequiresMigration: true}
	}

	salt, err := base64.StdEncoding.DecodeString(f.Salt)
	if err != nil {
		return UnlockResult{Success: false, Error: "Failed to decrypt secrets"}
	}
	encryptionKey := deriveMachineKey(hwid, salt)

	if f.PasswordProtected && unlockPassword != "" && f.PasswordSalt != nil {
		pwSalt, err := base64.StdEncoding.DecodeString(*f.PasswordSalt)
		if err != nil {
			return UnlockResult{Success: false, Error: "Invalid unlock password"}
		}
		passwordKey := pbkdf2.Key([]byte(unlockPassword), pwSalt, pbkdf2Iterations, keyLength, sha512.New)
		sum := sha256.Sum256(append(append([]byte{}, encryptionKey...), passwordKey...))
		encryptionKey = sum[:]
	}

	masterSecret, err := decryptSecret(f.EncryptedSecret, f.IV, f.AuthTag, encryptionKey)
	if err != nil {
		if f.PasswordProtected {
			return UnlockResult{Success: false, Error: "Invalid unlock password"}
		}
		return UnlockResult{Success: false, Error: "Failed to decrypt secrets"}
	}
	return UnlockResult{Success: true, MasterSecret: masterSecret}
}

// EncryptNodePrivateKey encrypts a node's backend private key with a key
// derived from the master secret (ports encryptNodePrivateKey), using
// AEGIS-256. Format: "v2:aegis256:nonce:sealed", all base64 - the "v2:aegis256"
// prefix (making this 4 colon-separated parts, vs. the legacy format's 3)
// is what lets DecryptNodePrivateKey tell it apart from private keys
// encrypted before this change.
func EncryptNodePrivateKey(privateKey, masterSecret, nodeID string) (string, error) {
	salt := []byte("aelion-node-" + nodeID)
	key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)

	nonce, sealed, err := cryptoutil.SealAEGIS256(key, []byte(privateKey), nil)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("v2:aegis256:%s:%s",
		base64.StdEncoding.EncodeToString(nonce),
		base64.StdEncoding.EncodeToString(sealed)), nil
}

// GenerateNodeKeyPair creates an RSA-4096 key pair with SPKI/PKCS8 PEM
// encoding (ports generateNodeKeyPair).
func GenerateNodeKeyPair() (publicKeyPEM, privateKeyPEM string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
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
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	return string(pubPEM), string(privPEM), nil
}

// KeyFingerprint formats the SHA-256 of a public key PEM as
// XX:XX:...:XX (first 32 hex chars, uppercase). Ports getKeyFingerprint.
func KeyFingerprint(publicKey string) string {
	sum := sha256.Sum256([]byte(publicKey))
	hexStr := hex.EncodeToString(sum[:])[:32]
	pairs := make([]string, 0, 16)
	for i := 0; i < len(hexStr); i += 2 {
		pairs = append(pairs, hexStr[i:i+2])
	}
	return strings.ToUpper(strings.Join(pairs, ":"))
}

// DecryptNodePrivateKey reverses EncryptNodePrivateKey. Accepts both the
// current "v2:aegis256:nonce:sealed" format and the legacy 3-part
// "iv:authTag:ciphertext" AES-256-GCM format (TS-compatible), so node keys
// encrypted before this change keep decrypting.
func DecryptNodePrivateKey(encrypted, masterSecret, nodeID string) (string, error) {
	parts := strings.Split(encrypted, ":")
	salt := []byte("aelion-node-" + nodeID)
	key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)

	switch len(parts) {
	case 4:
		if parts[0] != "v2" || parts[1] != "aegis256" {
			return "", errors.New("invalid encrypted private key format")
		}
		nonce, err := base64.StdEncoding.DecodeString(parts[2])
		if err != nil {
			return "", err
		}
		sealed, err := base64.StdEncoding.DecodeString(parts[3])
		if err != nil {
			return "", err
		}
		plain, err := cryptoutil.OpenAEGIS256(key, nonce, sealed, nil)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	case 3:
		iv, err := base64.StdEncoding.DecodeString(parts[0])
		if err != nil {
			return "", err
		}
		tag, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return "", err
		}
		ct, err := base64.StdEncoding.DecodeString(parts[2])
		if err != nil {
			return "", err
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return "", err
		}
		gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
		if err != nil {
			return "", err
		}
		plain, err := gcm.Open(nil, iv, append(ct, tag...), nil)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	default:
		return "", errors.New("invalid encrypted private key format")
	}
}
