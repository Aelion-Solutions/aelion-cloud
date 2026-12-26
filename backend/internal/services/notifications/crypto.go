package notifications

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/cryptoutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
)

const (
	encVersionMaster   = "v1:aegis256:master"
	encVersionFallback = "v1:aegis256:fallback"
	encDomainSalt      = "aelion-notifications-v1:"
)

// Crypto encrypts and decrypts notification webhook URLs and HMAC secrets at
// rest using AEGIS-256 (internal/cryptoutil).
type Crypto struct {
	secretsMgr     *secrets.Manager
	fallbackSecret string
}

// NewCrypto constructs a Crypto helper backed by the panel master secret when
// unlocked, falling back to fallbackSecret (e.g. JWT secret) if the master
// secret has not been initialized yet.
func NewCrypto(secretsMgr *secrets.Manager, fallbackSecret string) *Crypto {
	return &Crypto{
		secretsMgr:     secretsMgr,
		fallbackSecret: fallbackSecret,
	}
}

func deriveKey(secret, domain string) []byte {
	sum := sha256.Sum256([]byte(encDomainSalt + domain + ":" + secret))
	return sum[:]
}

func (c *Crypto) activeKey() (prefix string, key []byte, err error) {
	if c == nil {
		return "", nil, errors.New("notifications crypto not configured")
	}
	if c.secretsMgr != nil {
		if master, err := c.secretsMgr.MasterSecret(); err == nil && master != "" {
			return encVersionMaster, deriveKey(master, "master"), nil
		}
	}
	if c.fallbackSecret != "" {
		return encVersionFallback, deriveKey(c.fallbackSecret, "fallback"), nil
	}
	return "", nil, errors.New("no encryption key available for notifications")
}

func (c *Crypto) keyForPrefix(prefix string) ([]byte, error) {
	if c == nil {
		return nil, errors.New("notifications crypto not configured")
	}
	switch prefix {
	case encVersionMaster:
		if c.secretsMgr == nil {
			return nil, errors.New("master secret unavailable")
		}
		master, err := c.secretsMgr.MasterSecret()
		if err != nil || master == "" {
			return nil, errors.New("master secret unavailable")
		}
		return deriveKey(master, "master"), nil
	case encVersionFallback:
		if c.fallbackSecret == "" {
			return nil, errors.New("fallback secret unavailable")
		}
		return deriveKey(c.fallbackSecret, "fallback"), nil
	default:
		return nil, fmt.Errorf("unsupported encrypted value format %q", prefix)
	}
}

// Encrypt seals plaintext using AEGIS-256 and encodes it as
// "v1:aegis256:<scope>:<b64-nonce>:<b64-sealed>".
func (c *Crypto) Encrypt(plaintext string) (string, error) {
	prefix, key, err := c.activeKey()
	if err != nil {
		return "", err
	}
	nonce, sealed, err := cryptoutil.SealAEGIS256(key, []byte(plaintext), []byte(prefix))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%s:%s",
		prefix,
		base64.StdEncoding.EncodeToString(nonce),
		base64.StdEncoding.EncodeToString(sealed),
	), nil
}

// Decrypt reverses Encrypt.
func (c *Crypto) Decrypt(encoded string) (string, error) {
	parts := strings.Split(encoded, ":")
	if len(parts) != 5 {
		return "", errors.New("invalid encrypted notification credential format")
	}
	prefix := strings.Join(parts[:3], ":")
	key, err := c.keyForPrefix(prefix)
	if err != nil {
		return "", err
	}
	nonce, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil {
		return "", fmt.Errorf("decode nonce: %w", err)
	}
	sealed, err := base64.StdEncoding.DecodeString(parts[4])
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	plain, err := cryptoutil.OpenAEGIS256(key, nonce, sealed, []byte(prefix))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// MaskWebhookURL produces a safe operator-facing preview of a webhook URL that
// never reveals webhook tokens, basic-auth credentials, or query parameters.
func MaskWebhookURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "https://••••"
	}
	host := u.Host
	trimmedPath := strings.Trim(u.Path, "/")
	if trimmedPath == "" {
		if u.RawQuery != "" {
			return fmt.Sprintf("%s://%s/?••••", u.Scheme, host)
		}
		return fmt.Sprintf("%s://%s", u.Scheme, host)
	}
	segments := strings.Split(trimmedPath, "/")
	masked := make([]string, len(segments))
	for i, seg := range segments {
		switch {
		case i == 0 && len(segments) > 1 && len(seg) <= 16:
			// Keep harmless leading prefix like "api" or "services" or "hooks".
			masked[i] = seg
		case i == 1 && len(segments) > 2 && strings.EqualFold(segments[0], "api") && strings.EqualFold(seg, "webhooks"):
			masked[i] = seg
		default:
			masked[i] = maskSegment(seg)
		}
	}
	out := fmt.Sprintf("%s://%s/%s", u.Scheme, host, strings.Join(masked, "/"))
	if u.RawQuery != "" {
		out += "?••••"
	}
	return out
}

func maskSegment(seg string) string {
	if len(seg) <= 4 {
		return "••••"
	}
	return seg[:2] + "••••"
}
