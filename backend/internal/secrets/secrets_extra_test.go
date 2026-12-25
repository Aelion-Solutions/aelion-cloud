package secrets

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func TestManagerLifecycle(t *testing.T) {
	t.Parallel()

	mgr := NewManager()
	assert.False(t, mgr.HasMasterSecret())
	_, err := mgr.MasterSecret()
	assert.Error(t, err)

	mgr.SetMasterSecret("sample-master-value")
	assert.True(t, mgr.HasMasterSecret())
	got, err := mgr.MasterSecret()
	require.NoError(t, err)
	assert.Equal(t, "sample-master-value", got)

	mgr.ClearMasterSecret()
	assert.False(t, mgr.HasMasterSecret())
	_, err = mgr.MasterSecret()
	assert.Error(t, err)
}

func TestFallbackMachineIDAndRecoveryHelpers(t *testing.T) {
	applog.InitTest()
	dir := t.TempDir()

	id1 := fallbackMachineID(dir)
	assert.Len(t, id1, 64)
	id2 := fallbackMachineID(dir)
	assert.Equal(t, id1, id2, "subsequent call must read persisted .machine-id")

	recKey, err := generateRecoveryKey()
	require.NoError(t, err)
	assert.Regexp(t, `^[A-HJ-NP-Z2-9]{4}(-[A-HJ-NP-Z2-9]{4}){5}$`, recKey)
	assert.Equal(t, strings.ReplaceAll(strings.ToUpper(recKey), "-", ""), normalizeRecoveryKey(strings.ToLower(recKey)))

	salt := []byte("0123456789abcdef0123456789abcdef")
	hashed := hashRecoveryKey(recKey, salt)
	assert.True(t, strings.HasPrefix(hashed, "$pbkdf2$"))
	assert.Len(t, strings.Split(hashed, "$"), 4)

	ms, err := generateMasterSecret()
	require.NoError(t, err)
	assert.Len(t, ms, 64)
}

func TestInitializeAndUnlockWithoutPassword(t *testing.T) {
	applog.InitTest()
	dataDir := t.TempDir()
	installDir := filepath.Join(dataDir, "install")

	assert.False(t, FileExists(dataDir))

	// Missing secrets file reports error cleanly.
	missing := Unlock(dataDir, installDir, "")
	assert.False(t, missing.Success)
	assert.Equal(t, "Secrets file not found", missing.Error)

	masterSecret, recoveryKey, err := Initialize(dataDir, installDir, "")
	require.NoError(t, err)
	assert.Len(t, masterSecret, 64)
	assert.NotEmpty(t, recoveryKey)
	assert.True(t, FileExists(dataDir))

	// Normal unlock succeeds and returns exact master secret.
	unlocked := Unlock(dataDir, installDir, "")
	assert.True(t, unlocked.Success)
	assert.Equal(t, masterSecret, unlocked.MasterSecret)
	assert.False(t, unlocked.RequiresMigration)
	assert.False(t, unlocked.RequiresPassword)

	// Recovery key decrypts the recovery copy stored in secrets.enc.
	f, err := readFile(dataDir)
	require.NoError(t, err)
	recSalt, err := base64.StdEncoding.DecodeString(f.RecoverySalt)
	require.NoError(t, err)
	recKey := deriveRecoveryEncryptionKey(recoveryKey, recSalt)
	recovered, err := decryptSecret(f.RecoveryEncryptedSecret, f.RecoveryIV, f.RecoveryAuthTag, recKey)
	require.NoError(t, err)
	assert.Equal(t, masterSecret, recovered)

	// Changed install path triggers migration requirement.
	migrated := Unlock(dataDir, filepath.Join(dataDir, "other-install"), "")
	assert.False(t, migrated.Success)
	assert.True(t, migrated.RequiresMigration)

	// Tampered ciphertext returns decryption failure.
	fBadCT := *f
	fBadCT.EncryptedSecret = base64.StdEncoding.EncodeToString([]byte("corrupted-ciphertext-bytes"))
	require.NoError(t, writeFile(dataDir, &fBadCT))
	resBadCT := Unlock(dataDir, installDir, "")
	assert.False(t, resBadCT.Success)
	assert.Equal(t, "Failed to decrypt secrets", resBadCT.Error)

	// Invalid base64 salt returns decryption failure.
	fBadSalt := *f
	fBadSalt.Salt = "!!!not-base64!!!"
	require.NoError(t, writeFile(dataDir, &fBadSalt))
	resBadSalt := Unlock(dataDir, installDir, "")
	assert.False(t, resBadSalt.Success)
	assert.Equal(t, "Failed to decrypt secrets", resBadSalt.Error)

	// Invalid JSON returns read error.
	require.NoError(t, os.WriteFile(secretsFilePath(dataDir), []byte("{invalid"), 0o600))
	resBadJSON := Unlock(dataDir, installDir, "")
	assert.False(t, resBadJSON.Success)
	assert.Equal(t, "Secrets file not found", resBadJSON.Error)
}

func TestInitializeAndUnlockWithPassword(t *testing.T) {
	applog.InitTest()
	dataDir := t.TempDir()
	installDir := filepath.Join(dataDir, "install-pw")

	masterSecret, _, err := Initialize(dataDir, installDir, "test-unlock-pass")
	require.NoError(t, err)

	// Empty password requests unlock password.
	needPW := Unlock(dataDir, installDir, "")
	assert.False(t, needPW.Success)
	assert.True(t, needPW.RequiresPassword)

	// Wrong password fails with clear error.
	wrongPW := Unlock(dataDir, installDir, "wrong-pass")
	assert.False(t, wrongPW.Success)
	assert.Equal(t, "Invalid unlock password", wrongPW.Error)

	// Correct password unlocks.
	ok := Unlock(dataDir, installDir, "test-unlock-pass")
	assert.True(t, ok.Success)
	assert.Equal(t, masterSecret, ok.MasterSecret)

	// Corrupt password salt fails with invalid password error.
	f, err := readFile(dataDir)
	require.NoError(t, err)
	badSalt := "%%%invalid-base64%%%"
	f.PasswordSalt = &badSalt
	raw, err := json.Marshal(f)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(secretsFilePath(dataDir), raw, 0o600))

	resBadPWSalt := Unlock(dataDir, installDir, "test-unlock-pass")
	assert.False(t, resBadPWSalt.Success)
	assert.Equal(t, "Invalid unlock password", resBadPWSalt.Error)
}

func TestGenerateNodeKeyPairAndFingerprint(t *testing.T) {
	t.Parallel()

	pubPEM, privPEM, err := GenerateNodeKeyPair()
	require.NoError(t, err)

	pubBlock, _ := pem.Decode([]byte(pubPEM))
	require.NotNil(t, pubBlock)
	assert.Equal(t, "PUBLIC KEY", pubBlock.Type)
	_, err = x509.ParsePKIXPublicKey(pubBlock.Bytes)
	require.NoError(t, err)

	privBlock, _ := pem.Decode([]byte(privPEM))
	require.NotNil(t, privBlock)
	assert.Equal(t, "PRIVATE KEY", privBlock.Type)
	_, err = x509.ParsePKCS8PrivateKey(privBlock.Bytes)
	require.NoError(t, err)

	fp := KeyFingerprint(pubPEM)
	assert.Regexp(t, regexp.MustCompile(`^[0-9A-F]{2}(:[0-9A-F]{2}){15}$`), fp)
	assert.Equal(t, fp, KeyFingerprint(pubPEM))
}

func TestDecryptErrorBranches(t *testing.T) {
	t.Parallel()

	key := testEncryptionKey(t)

	_, _, _, err := encryptSecret("data", []byte("short"))
	assert.Error(t, err)

	_, err = decryptSecret("abc", "!!!", "", key)
	assert.Error(t, err)
	_, err = decryptSecret("!!!", base64.StdEncoding.EncodeToString(make([]byte, 32)), "", key)
	assert.Error(t, err)
	_, err = decryptSecret(
		base64.StdEncoding.EncodeToString([]byte("short-ct")),
		base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"",
		key,
	)
	assert.Error(t, err)
	_, err = decryptSecret(
		base64.StdEncoding.EncodeToString([]byte("ct")),
		base64.StdEncoding.EncodeToString(make([]byte, 16)),
		"!!!",
		key,
	)
	assert.Error(t, err)
	_, err = decryptSecret(
		base64.StdEncoding.EncodeToString([]byte("ct")),
		base64.StdEncoding.EncodeToString(make([]byte, 16)),
		base64.StdEncoding.EncodeToString(make([]byte, 16)),
		[]byte("bad-aes-key"),
	)
	assert.Error(t, err)
	_, err = decryptSecret(
		base64.StdEncoding.EncodeToString([]byte("ct")),
		base64.StdEncoding.EncodeToString([]byte{}), // zero nonce invalid for GCM
		base64.StdEncoding.EncodeToString(make([]byte, 16)),
		key,
	)
	assert.Error(t, err)
	_, err = decryptSecret(
		base64.StdEncoding.EncodeToString([]byte("tampered")),
		base64.StdEncoding.EncodeToString(make([]byte, 16)),
		base64.StdEncoding.EncodeToString(make([]byte, 16)),
		key,
	)
	assert.Error(t, err)

	// DecryptNodePrivateKey error branches.
	for _, tc := range []string{
		"v1:wrong:a:b",
		"v2:aegis256:!!!:AAAA",
		"v2:aegis256:" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + ":!!!",
		"v2:aegis256:" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + ":" + base64.StdEncoding.EncodeToString([]byte("short")),
		"!!!:AAAA:AAAA",
		base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":!!!:AAAA",
		base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":" + base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":!!!",
		base64.StdEncoding.EncodeToString([]byte{}) + ":" + base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":" + base64.StdEncoding.EncodeToString([]byte("ct")),
		base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":" + base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":" + base64.StdEncoding.EncodeToString([]byte("tampered")),
	} {
		_, err := DecryptNodePrivateKey(tc, "master-val", "node-1")
		assert.Error(t, err, "expected error for %q", tc)
	}

	// DecryptRecoverableSecret error branches.
	for _, tc := range []string{
		"enc:v2::AAAA",
		"enc:v2:!!!:AAAA",
		"enc:v2:" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + ":!!!",
		"enc:v2:" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + ":" + base64.StdEncoding.EncodeToString([]byte("short")),
		"enc:v1::AAAA:AAAA",
		"enc:v1:!!!:AAAA:AAAA",
		"enc:v1:" + base64.StdEncoding.EncodeToString(make([]byte, 12)) + ":!!!:AAAA",
		"enc:v1:" + base64.StdEncoding.EncodeToString(make([]byte, 12)) + ":" + base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":!!!",
		"enc:v1:" + base64.StdEncoding.EncodeToString(make([]byte, 12)) + ":" + base64.StdEncoding.EncodeToString(make([]byte, 16)) + ":" + base64.StdEncoding.EncodeToString([]byte("bad")),
	} {
		_, err := DecryptRecoverableSecret(tc, "master-val", "ctx-1")
		assert.Error(t, err, "expected error for %q", tc)
	}
}
