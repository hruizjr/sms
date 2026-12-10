package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
)

// Secret values of the admin application. Each is random (crypto/rand) and only its SHA-256 hash is
// stored; the value itself is shown once and never logged or recorded.
//
//   - Session tokens: "<session id>.<secret>", the 256-bit secret in lowercase Crockford base32
//     (G8-35, G8-36). The CSRF token is derived from the secret with an admin-specific label.
//   - Setup links: a 256-bit token in lowercase Crockford base32 (G8-41).
//   - Recovery codes: 26 Crockford base32 characters (130 bits), shown in groups; input is
//     case-insensitive and ignores separators (G8-29).

// tokenEncoding is lowercase Crockford base32 without padding (no i, l, o or u).
var tokenEncoding = base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)

const (
	secretBytes        = 32
	recoveryCodeChars  = 26
	recoveryCodeCount  = 10
	recoveryCodeAlphas = "0123456789abcdefghjkmnpqrstvwxyz"
	csrfLabel          = "sms-admin-csrf:v1:"
	accountKeyLabel    = "sms-admin-sign-in-account:v1:"
)

var errMalformedToken = errors.New("malformed token")

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("generate random bytes: %w", err)
	}
	return b, nil
}

func hashBytes(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}

// decodeSecret decodes a canonical 256-bit secret (52 characters; re-encoding must give the same text,
// so a secret has exactly one accepted spelling).
func decodeSecret(s string) ([]byte, error) {
	if len(s) != 52 {
		return nil, errMalformedToken
	}
	b, err := tokenEncoding.DecodeString(s)
	if err != nil || len(b) != secretBytes || tokenEncoding.EncodeToString(b) != s {
		return nil, errMalformedToken
	}
	return b, nil
}

// newSecret returns a new 256-bit secret and its text form.
func newSecret() ([]byte, string, error) {
	b, err := randomBytes(secretBytes)
	if err != nil {
		return nil, "", err
	}
	return b, tokenEncoding.EncodeToString(b), nil
}

// sessionToken returns the cookie value of a session.
func sessionToken(sessionID [16]byte, secret string) string {
	return tokenEncoding.EncodeToString(sessionID[:]) + "." + secret
}

// parseSessionToken splits a cookie value into the session ID and the secret.
func parseSessionToken(token string) ([16]byte, []byte, error) {
	var id [16]byte
	idText, secretText, ok := strings.Cut(token, ".")
	if !ok || len(idText) != 26 {
		return id, nil, errMalformedToken
	}
	raw, err := tokenEncoding.DecodeString(idText)
	if err != nil || len(raw) != 16 || tokenEncoding.EncodeToString(raw) != idText {
		return id, nil, errMalformedToken
	}
	copy(id[:], raw)
	secret, err := decodeSecret(secretText)
	if err != nil {
		return id, nil, err
	}
	return id, secret, nil
}

// csrfToken derives the CSRF token of a session from its secret (G8-35).
func csrfToken(secret []byte) string {
	return tokenEncoding.EncodeToString(hashBytes(append([]byte(csrfLabel), secret...)))
}

// accountKey identifies an account for sign-in throttling: the SHA-256 of the normalized email (or of
// the input as given, when it is not a valid email), for known and unknown accounts alike (G8-47 item 6).
func accountKey(normalizedEmail string) []byte {
	return hashBytes([]byte(accountKeyLabel + normalizedEmail))
}

// newRecoveryCodes returns recoveryCodeCount new codes (normalized form).
func newRecoveryCodes() ([]string, error) {
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		b, err := randomBytes(recoveryCodeChars)
		if err != nil {
			return nil, err
		}
		var sb strings.Builder
		for _, c := range b {
			sb.WriteByte(recoveryCodeAlphas[c&31]) // 5 uniform bits per character
		}
		codes[i] = sb.String()
	}
	return codes, nil
}

// FormatRecoveryCode groups a normalized code for display: 5-5-5-5-6 characters.
func FormatRecoveryCode(code string) string {
	if len(code) != recoveryCodeChars {
		return code
	}
	return code[0:5] + "-" + code[5:10] + "-" + code[10:15] + "-" + code[15:20] + "-" + code[20:]
}

// normalizeRecoveryCode returns the normalized form of an entered code: case-insensitive, separators
// (spaces and hyphens) ignored, and the Crockford substitutions (i and l read as 1, o as 0). ok is
// false when the result is not a well-formed code.
func normalizeRecoveryCode(input string) (string, bool) {
	if len(input) > 64 {
		return "", false
	}
	var sb strings.Builder
	for _, r := range strings.ToLower(input) {
		switch {
		case r == ' ' || r == '-':
			continue
		case r == 'i' || r == 'l':
			r = '1'
		case r == 'o':
			r = '0'
		}
		if !strings.ContainsRune(recoveryCodeAlphas, r) {
			return "", false
		}
		sb.WriteRune(r)
	}
	code := sb.String()
	return code, len(code) == recoveryCodeChars
}

// recoveryCodeHash is the stored form of a normalized recovery code.
func recoveryCodeHash(code string) []byte { return hashBytes([]byte(code)) }
