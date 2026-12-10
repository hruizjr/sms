package admin

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Encryption of TOTP secrets (owner decisions G8-27 and TD-8): AES-256-GCM with a random 96-bit
// nonce, the administrator's ID (with a fixed label) as additional authenticated data, so a ciphertext
// copied to another administrator's row does not decrypt. Each row stores the version of the key that
// encrypted it; decryption uses the key of that version only (fail closed: no trial decryption with
// other keys). New secrets are always written with the current key.

// MaxPreviousMFAKeys bounds ADMIN_MFA_ENCRYPTION_PREVIOUS_KEYS (TD-8).
const MaxPreviousMFAKeys = 8

const mfaAADLabel = "sms-admin-totp-secret:v1:"

// ErrUnknownMFAKeyVersion: a secret was encrypted with a key version that is not configured.
var ErrUnknownMFAKeyVersion = errors.New("the key version of a stored TOTP secret is not configured")

// ErrMFASecretUnreadable: a stored secret did not decrypt (wrong key, other administrator, or
// tampered data).
var ErrMFASecretUnreadable = errors.New("a stored TOTP secret could not be decrypted")

// MFAKeyRing holds the current key and the previous keys still needed to read older secrets.
type MFAKeyRing struct {
	current int32
	aeads   map[int32]cipher.AEAD
}

// ParseMFAKeyRing validates the TD-8 configuration: currentHex is 64 lowercase hexadecimal characters
// (32 bytes), version is 1 to 2,147,483,647, and previous is empty or a comma-separated list of at most
// MaxPreviousMFAKeys "<version>:<64 lowercase hex>" entries with distinct versions, none equal to the
// current version. Errors never contain key material.
func ParseMFAKeyRing(currentHex string, version int64, previous string) (*MFAKeyRing, error) {
	if version < 1 || version > math.MaxInt32 {
		return nil, fmt.Errorf("the key version must be 1 to %d", math.MaxInt32)
	}
	r := &MFAKeyRing{current: int32(version), aeads: map[int32]cipher.AEAD{}}
	if err := r.add(int32(version), currentHex); err != nil {
		return nil, fmt.Errorf("current key: %w", err)
	}
	if strings.TrimSpace(previous) == "" {
		return r, nil
	}
	entries := strings.Split(previous, ",")
	if len(entries) > MaxPreviousMFAKeys {
		return nil, fmt.Errorf("at most %d previous keys are allowed, got %d", MaxPreviousMFAKeys, len(entries))
	}
	for i, entry := range entries {
		v, key, ok := strings.Cut(strings.TrimSpace(entry), ":")
		n, err := strconv.ParseInt(v, 10, 32)
		if !ok || err != nil || n < 1 || v != strconv.FormatInt(n, 10) {
			return nil, fmt.Errorf("previous key %d: the entry must be <version>:<64 lowercase hex> with a version of 1 to %d", i+1, math.MaxInt32)
		}
		if _, dup := r.aeads[int32(n)]; dup {
			return nil, fmt.Errorf("previous key %d: version %d is configured twice", i+1, n)
		}
		if err := r.add(int32(n), key); err != nil {
			return nil, fmt.Errorf("previous key %d: %w", i+1, err)
		}
	}
	return r, nil
}

func (r *MFAKeyRing) add(version int32, keyHex string) error {
	if len(keyHex) != 64 || strings.ToLower(keyHex) != keyHex {
		return errors.New("the key must be 64 lowercase hexadecimal characters (32 bytes)")
	}
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return errors.New("the key must be 64 lowercase hexadecimal characters (32 bytes)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("create cipher: %w", err)
	}
	r.aeads[version] = aead
	return nil
}

// CurrentVersion is the version new secrets are written with.
func (r *MFAKeyRing) CurrentVersion() int32 { return r.current }

// Versions lists the configured key versions, ascending.
func (r *MFAKeyRing) Versions() []int32 {
	v := make([]int32, 0, len(r.aeads))
	for k := range r.aeads {
		v = append(v, k)
	}
	slices.Sort(v)
	return v
}

func mfaAAD(adminID [16]byte) []byte { return append([]byte(mfaAADLabel), adminID[:]...) }

// encrypt returns nonce || ciphertext of secret for adminID under the current key.
func (r *MFAKeyRing) encrypt(adminID [16]byte, secret []byte) ([]byte, int32, error) {
	aead := r.aeads[r.current]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, 0, fmt.Errorf("generate nonce: %w", err)
	}
	return aead.Seal(nonce, nonce, secret, mfaAAD(adminID)), r.current, nil
}

// decrypt opens a stored secret of adminID encrypted with key version.
func (r *MFAKeyRing) decrypt(adminID [16]byte, data []byte, version int32) ([]byte, error) {
	aead, ok := r.aeads[version]
	if !ok {
		return nil, ErrUnknownMFAKeyVersion
	}
	if len(data) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrMFASecretUnreadable
	}
	nonce, sealed := data[:aead.NonceSize()], data[aead.NonceSize():]
	secret, err := aead.Open(nil, nonce, sealed, mfaAAD(adminID))
	if err != nil {
		return nil, ErrMFASecretUnreadable
	}
	return secret, nil
}
