package webhook

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// KeySize is the size of the key that encrypts signing secrets at rest (AES-256, G12-7).
const KeySize = 32

// secretSize is the number of random bytes of a signing secret (G12-5).
const secretSize = 32

// secretPrefix marks a signing secret, as in the Standard Webhooks convention.
const secretPrefix = "whsec_"

// sealVersion is the first byte of a sealed secret: the format and the key version. Rotating the encryption key
// is not supported yet (G12-7); a new key would get a new version.
const sealVersion byte = 1

// ErrSealedSecret reports a sealed secret that cannot be opened: corrupted, or sealed under another key.
var ErrSealedSecret = errors.New("signing secret cannot be decrypted")

// Cipher encrypts and decrypts signing secrets with AES-256-GCM (G12-7). The tenant ID is authenticated with each
// secret, so a sealed secret copied to another organization's row does not open. It is safe for concurrent use.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher returns a Cipher for a key of KeySize bytes.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("webhook secret key: %d bytes, want %d", len(key), KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("webhook secret key: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webhook secret key: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Seal encrypts secret for tenantID: the version byte, a random nonce and the sealed secret.
func (c *Cipher) Seal(tenantID [16]byte, secret []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	out := make([]byte, 0, 1+len(nonce)+len(secret)+c.aead.Overhead())
	out = append(append(out, sealVersion), nonce...)
	return c.aead.Seal(out, nonce, secret, additionalData(tenantID)), nil
}

// Open decrypts a secret sealed for tenantID (the dispatcher, to sign callbacks).
func (c *Cipher) Open(tenantID [16]byte, sealed []byte) ([]byte, error) {
	n := c.aead.NonceSize()
	if len(sealed) < 1+n+c.aead.Overhead() || sealed[0] != sealVersion {
		return nil, ErrSealedSecret
	}
	secret, err := c.aead.Open(nil, sealed[1:1+n], sealed[1+n:], additionalData(tenantID))
	if err != nil {
		return nil, ErrSealedSecret
	}
	return secret, nil
}

func additionalData(tenantID [16]byte) []byte {
	return append([]byte("webhook-secret:"), tenantID[:]...)
}

// newSecret returns a new random signing secret.
func newSecret() ([]byte, error) {
	b := make([]byte, secretSize)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("generate signing secret: %w", err)
	}
	return b, nil
}

// FormatSecret returns the form of a signing secret shown to the owner: whsec_ followed by its Base64.
func FormatSecret(secret []byte) string {
	return secretPrefix + base64.StdEncoding.EncodeToString(secret)
}

// ParseSecret is the inverse of FormatSecret (receivers and tests).
func ParseSecret(s string) ([]byte, error) {
	encoded, ok := strings.CutPrefix(s, secretPrefix)
	if !ok {
		return nil, errors.New("signing secret: missing whsec_ prefix")
	}
	return base64.StdEncoding.DecodeString(encoded)
}

// Sign returns the webhook-signature header value of a callback (Standard Webhooks, G12-5): "v1," followed by the
// Base64 HMAC-SHA256 of "{id}.{timestamp}.{body}" under the endpoint's secret.
func Sign(secret []byte, id string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(id))
	mac.Write([]byte{'.'})
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
