package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/auditattest"
	"github.com/hruizjr/sms/backend/internal/config"
)

func noEnv(string) (string, bool) { return "", false }

func envOf(vars map[string]string) config.LookupFunc {
	return func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
}

func TestRunRejectsUnknownCommandsAndArguments(t *testing.T) {
	for _, args := range [][]string{{"nope"}, {"serve", "x"}, {"mfa-rekey", "x"}, {"bootstrap"}, {"bootstrap", "--email", "a@example.invalid", "extra"}} {
		var out, errOut bytes.Buffer
		if err := run(args, noEnv, nil, &out, &errOut); err == nil {
			t.Errorf("run(%q) succeeded", args)
		}
		if out.Len() != 0 {
			t.Errorf("run(%q) wrote to stdout: %q", args, out.String())
		}
	}
}

func TestEveryCommandRefusesProduction(t *testing.T) {
	prod := envOf(map[string]string{
		config.EnvAppEnv: "production", config.EnvTrustedProxies: "none", config.EnvDBPassword: "synthetic",
		config.EnvAdminOrigin: "https://admin.example.com", config.EnvAdminMFAEncryptionKey: strings.Repeat("ab", 32),
		config.EnvAdminMFAEncryptionVersion: "1", config.EnvAdminReviewDBPassword: "synthetic",
	})
	for _, args := range [][]string{{"serve"}, {"mfa-rekey"},
		{"bootstrap", "--email", "first@example.invalid", "--operator", "op", "--reference", "CHG-1"}} {
		var out bytes.Buffer
		err := run(args, prod, nil, &out, &out)
		if !errors.Is(err, errProductionNotEnabled) {
			t.Errorf("run(%q) in production = %v, want errProductionNotEnabled", args, err)
		}
		if out.Len() != 0 {
			t.Errorf("run(%q) wrote %q", args, out.String())
		}
	}
	err := run([]string{"bootstrap", "--email", "first@example.invalid"}, prod, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--operator and --reference are required") {
		t.Errorf("bootstrap without attribution in production = %v", err)
	}
}

// signedAttestation builds a synthetic attestation signed with a test key derived from a fixed label.
func signedAttestation(t *testing.T, env string, now time.Time) []byte {
	t.Helper()
	seed := sha256.Sum256([]byte("cmd/admin synthetic test key"))
	priv := ed25519.NewKeyFromSeed(seed[:])
	notAfter := now.Add(24 * time.Hour)
	done := now.Add(-time.Minute)
	payload, err := json.Marshal(auditattest.Statement{Format: auditattest.FormatV1, StatementType: auditattest.TypeAttestation,
		StatementID: "stmt-1", KeyID: "test-key", Environment: env, ExportDestination: "synthetic", Sequence: 1,
		IssuedAt: now.Add(-time.Hour), Verifier: "synthetic", VerificationStartedAt: now.Add(-2 * time.Hour),
		ComparisonResult: "match", TamperTestResult: "passed", VerificationCompletedAt: &done, NotAfter: &notAfter})
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := auditattest.Encode(payload, ed25519.Sign(priv, payload))
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func TestCheckProduction(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if err := checkProduction(config.EnvironmentDevelopment, []string{"ADMIN_AUDIT_EXPORT_X=1"}, now); err != nil {
		t.Errorf("development refused: %v", err)
	}
	if err := checkProduction(config.EnvironmentProduction, nil, now); !errors.Is(err, errProductionNotEnabled) {
		t.Errorf("production without an attestation = %v", err)
	}
	err := checkProduction(config.EnvironmentProduction, []string{"ADMIN_AUDIT_EXPORT_VERIFIED_REF=x"}, now)
	if err == nil || !strings.Contains(err.Error(), "ADMIN_AUDIT_EXPORT_VERIFIED_REF is not accepted") {
		t.Errorf("attestation variable accepted: %v", err)
	}

	// Even a valid attestation is refused while no key is pinned and the store head check does not exist.
	bundle := signedAttestation(t, "production", now)
	attestationBundle, attestationStatementID = base64.StdEncoding.EncodeToString(bundle), "stmt-1"
	t.Cleanup(func() { attestationBundle, attestationStatementID = "", "" })
	err = checkProduction(config.EnvironmentProduction, nil, now)
	if !errors.Is(err, errProductionNotEnabled) || !errors.Is(err, auditattest.ErrNoPinnedKeys) {
		t.Errorf("production with no pinned key = %v, want ErrNoPinnedKeys", err)
	}
}

func TestSetupURLKeepsTheTokenInTheFragment(t *testing.T) {
	if got := setupURL("https://admin.example.com", "tok"); got != "https://admin.example.com/setup#tok" {
		t.Errorf("setupURL = %q", got)
	}
}
