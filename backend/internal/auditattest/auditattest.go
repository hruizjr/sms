// Package auditattest reads and verifies audit-export statements (Phase 4 Group 8: G8-24, G8-75, G8-77,
// and §7 of the Batch 3 closure specification, TD-15 and TD-16). It is the one shared Go package for the
// statement bundle format.
//
// A statement bundle is 8 bytes "SMSAES1\n", a 4-byte big-endian payload length L (1 to 65,536), the
// exact UTF-8 JSON payload, and a 64-byte Ed25519 signature over the payload only: 76 + L bytes. The
// statement hash is the SHA-256 of all bundle bytes as stored.
//
// Production admin functionality is enabled only with a valid attestation signed by a key pinned in
// this package (PinnedKeys). No key is pinned yet: the attestation custodian, the external write-once
// store and the signing environment do not exist (G8-24 is open). So VerifyAttestation refuses every
// statement and `cmd/admin` refuses to start in production. Pinning a key is a reviewed change to this
// file.
package auditattest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Bundle format constants.
const (
	Magic = "SMSAES1\n"
	// FormatV1 is the payload's "format" value for this bundle version.
	FormatV1      = "SMSAES1"
	MaxPayload    = 65536
	headerSize    = len(Magic) + 4
	signatureSize = ed25519.SignatureSize
	// MaxValidity is the longest an attestation may be valid (not_after - issued_at).
	MaxValidity = 30 * 24 * time.Hour
)

// Statement types.
const (
	TypeAttestation   = "attestation"
	TypeFailureNotice = "failure_notice"
)

// PinnedKey is a trusted signing key and the sequence range it may sign (key rotation, TD-16 17c).
type PinnedKey struct {
	ID        string
	PublicKey ed25519.PublicKey
	// FirstSequence and LastSequence bound the statement sequences the key may sign (LastSequence 0:
	// no upper bound).
	FirstSequence, LastSequence uint64
}

// PinnedKeys are the trusted attestation keys. Empty until the owner names the custodian and the
// signing environment exists (G8-24, G8-77).
var PinnedKeys = []PinnedKey{}

// Errors.
var (
	ErrMalformed        = errors.New("audit-export statement: malformed bundle")
	ErrBadSignature     = errors.New("audit-export statement: signature not valid")
	ErrUnknownKey       = errors.New("audit-export statement: key not pinned or not valid for this sequence")
	ErrNotAttestation   = errors.New("audit-export statement: not a valid attestation")
	ErrExpired          = errors.New("audit-export statement: attestation expired")
	ErrWrongEnvironment = errors.New("audit-export statement: attestation for another environment")
	ErrNoPinnedKeys     = errors.New("audit-export statement: no attestation key is pinned (G8-24 not met)")
)

// Statement is the signed envelope (closure §7). Attestation-only fields are empty in a failure notice.
type Statement struct {
	Format                  string    `json:"format"`
	StatementType           string    `json:"statement_type"`
	StatementID             string    `json:"statement_id"`
	KeyID                   string    `json:"key_id"`
	Environment             string    `json:"environment"`
	ExportDestination       string    `json:"export_destination"`
	Sequence                uint64    `json:"sequence"`
	PreviousStatementSHA256 string    `json:"previous_statement_sha256"`
	IssuedAt                time.Time `json:"issued_at"`
	Verifier                string    `json:"verifier"`
	VerificationStartedAt   time.Time `json:"verification_started_at"`

	Coverage                json.RawMessage `json:"coverage,omitempty"`
	Checkpoint              json.RawMessage `json:"checkpoint,omitempty"`
	ChainHead               string          `json:"chain_head,omitempty"`
	ComparisonResult        string          `json:"comparison_result,omitempty"`
	TamperTestResult        string          `json:"tamper_test_result,omitempty"`
	VerificationCompletedAt *time.Time      `json:"verification_completed_at,omitempty"`
	NotAfter                *time.Time      `json:"not_after,omitempty"`

	FailedChecks []string `json:"failed_checks,omitempty"`
}

// Parsed is a bundle split into its parts.
type Parsed struct {
	Payload   []byte
	Signature []byte
	// SHA256 is the statement hash: the SHA-256 of the whole bundle as stored.
	SHA256    [32]byte
	Statement Statement
}

// Parse splits a bundle and decodes its payload without checking the signature.
func Parse(bundle []byte) (Parsed, error) {
	if len(bundle) < headerSize+1+signatureSize || !bytes.Equal(bundle[:len(Magic)], []byte(Magic)) {
		return Parsed{}, ErrMalformed
	}
	n := binary.BigEndian.Uint32(bundle[len(Magic):headerSize])
	if n < 1 || n > MaxPayload || len(bundle) != headerSize+int(n)+signatureSize {
		return Parsed{}, ErrMalformed
	}
	p := Parsed{Payload: bundle[headerSize : headerSize+int(n)], Signature: bundle[headerSize+int(n):], SHA256: sha256.Sum256(bundle)}
	dec := json.NewDecoder(bytes.NewReader(p.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p.Statement); err != nil || dec.More() {
		return Parsed{}, fmt.Errorf("%w: payload", ErrMalformed)
	}
	return p, nil
}

// Encode builds a bundle from a payload and its signature (used by tests and the signing tool).
func Encode(payload, signature []byte) ([]byte, error) {
	if len(payload) < 1 || len(payload) > MaxPayload || len(signature) != signatureSize {
		return nil, ErrMalformed
	}
	out := make([]byte, 0, headerSize+len(payload)+signatureSize)
	out = append(out, Magic...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(payload))) //nolint:gosec // bounded by MaxPayload
	out = append(out, payload...)
	return append(out, signature...), nil
}

// Verify checks a bundle's signature against keys (the key named by key_id, valid for its sequence).
func Verify(bundle []byte, keys []PinnedKey) (Parsed, error) {
	p, err := Parse(bundle)
	if err != nil {
		return Parsed{}, err
	}
	for _, k := range keys {
		if k.ID != p.Statement.KeyID || p.Statement.Sequence < k.FirstSequence ||
			(k.LastSequence != 0 && p.Statement.Sequence > k.LastSequence) {
			continue
		}
		if !ed25519.Verify(k.PublicKey, p.Payload, p.Signature) {
			return Parsed{}, ErrBadSignature
		}
		return p, nil
	}
	return Parsed{}, ErrUnknownKey
}

// VerifyAttestation checks that bundle is a valid, unexpired attestation for environment, signed by
// a key of keys: a matching comparison, a passed tamper test, and not_after after issued_at, at most
// MaxValidity later, and after now.
func VerifyAttestation(bundle []byte, keys []PinnedKey, environment string, now time.Time) (Parsed, error) {
	if len(keys) == 0 {
		return Parsed{}, ErrNoPinnedKeys
	}
	p, err := Verify(bundle, keys)
	if err != nil {
		return Parsed{}, err
	}
	s := p.Statement
	switch {
	case s.Format != FormatV1 || s.StatementType != TypeAttestation || s.StatementID == "" ||
		s.ComparisonResult != "match" || s.TamperTestResult != "passed" || s.VerificationCompletedAt == nil ||
		s.NotAfter == nil || !s.NotAfter.After(s.IssuedAt) || s.NotAfter.Sub(s.IssuedAt) > MaxValidity:
		return Parsed{}, ErrNotAttestation
	case s.Environment != environment:
		return Parsed{}, ErrWrongEnvironment
	case !now.Before(*s.NotAfter):
		return Parsed{}, ErrExpired
	}
	return p, nil
}
