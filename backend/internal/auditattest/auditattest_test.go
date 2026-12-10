package auditattest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// testKey is a synthetic, test-only key derived from a fixed label; it is not, and must never be, a
// pinned key.
func testKey() (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := sha256.Sum256([]byte("auditattest test-only key, never pinned"))
	priv := ed25519.NewKeyFromSeed(seed[:])
	return priv.Public().(ed25519.PublicKey), priv
}

var (
	issued = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	done   = issued.Add(-time.Hour)
)

func statement(mut func(*Statement)) Statement {
	notAfter := issued.Add(7 * 24 * time.Hour)
	s := Statement{Format: FormatV1, StatementType: TypeAttestation, StatementID: "st-1", KeyID: "test-1",
		Environment: "production", ExportDestination: "store-1", Sequence: 5, IssuedAt: issued, Verifier: "verifier-1",
		VerificationStartedAt: done.Add(-time.Hour), ComparisonResult: "match", TamperTestResult: "passed",
		VerificationCompletedAt: &done, NotAfter: &notAfter}
	if mut != nil {
		mut(&s)
	}
	return s
}

func sign(t *testing.T, s Statement) []byte {
	t.Helper()
	_, priv := testKey()
	payload, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(payload, ed25519.Sign(priv, payload))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func keys() []PinnedKey {
	pub, _ := testKey()
	return []PinnedKey{{ID: "test-1", PublicKey: pub, FirstSequence: 1}}
}

func TestNoKeyIsPinned(t *testing.T) {
	t.Parallel()
	// Until G8-24 is met, production admin functionality cannot be enabled by any statement.
	if len(PinnedKeys) != 0 {
		t.Fatal("a key is pinned: this needs the attestation custodian, the store and an owner decision (G8-24, G8-77)")
	}
	if _, err := VerifyAttestation(sign(t, statement(nil)), PinnedKeys, "production", issued); !errors.Is(err, ErrNoPinnedKeys) {
		t.Fatalf("VerifyAttestation() with no pinned key = %v", err)
	}
}

func TestBundleFormat(t *testing.T) {
	t.Parallel()
	b := sign(t, statement(nil))
	p, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 76+len(p.Payload) || string(b[:8]) != "SMSAES1\n" || p.SHA256 != sha256.Sum256(b) {
		t.Fatalf("bundle layout: %d bytes, payload %d", len(b), len(p.Payload))
	}
	for name, bad := range map[string][]byte{
		"empty":           {},
		"wrong magic":     append([]byte("SMSAES2\n"), b[8:]...),
		"truncated":       b[:len(b)-1],
		"trailing byte":   append(append([]byte{}, b...), 0),
		"length too long": append(append([]byte("SMSAES1\n"), 0, 1, 0, 1), b[12:]...),
	} {
		if _, err := Parse(bad); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: Parse() = %v", name, err)
		}
	}
}

func TestVerifyAttestation(t *testing.T) {
	t.Parallel()
	now := issued.Add(time.Hour)
	if _, err := VerifyAttestation(sign(t, statement(nil)), keys(), "production", now); err != nil {
		t.Fatalf("valid attestation: %v", err)
	}
	tampered := sign(t, statement(nil))
	tampered[len(tampered)-1] ^= 1
	cases := map[string]struct {
		bundle []byte
		env    string
		now    time.Time
		want   error
	}{
		"tampered signature": {tampered, "production", now, ErrBadSignature},
		"unknown key":        {sign(t, statement(func(s *Statement) { s.KeyID = "other" })), "production", now, ErrUnknownKey},
		"sequence before":    {sign(t, statement(func(s *Statement) { s.Sequence = 0 })), "production", now, ErrUnknownKey},
		"failure notice":     {sign(t, statement(func(s *Statement) { s.StatementType = TypeFailureNotice })), "production", now, ErrNotAttestation},
		"comparison failed":  {sign(t, statement(func(s *Statement) { s.ComparisonResult = "mismatch" })), "production", now, ErrNotAttestation},
		"tamper test":        {sign(t, statement(func(s *Statement) { s.TamperTestResult = "failed" })), "production", now, ErrNotAttestation},
		"too long": {sign(t, statement(func(s *Statement) {
			na := issued.Add(MaxValidity + time.Second)
			s.NotAfter = &na
		})), "production", now, ErrNotAttestation},
		"other environment": {sign(t, statement(nil)), "staging", now, ErrWrongEnvironment},
		"expired":           {sign(t, statement(nil)), "production", issued.Add(7 * 24 * time.Hour), ErrExpired},
	}
	for name, tc := range cases {
		if _, err := VerifyAttestation(tc.bundle, keys(), tc.env, tc.now); !errors.Is(err, tc.want) {
			t.Errorf("%s: VerifyAttestation() = %v, want %v", name, err, tc.want)
		}
	}
}
