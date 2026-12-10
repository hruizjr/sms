package admin

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: TOTP (RFC 6238) uses HMAC-SHA-1 by design (G8-26); not used for hashing data.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP parameters (RFC 6238; owner decision G8-26): HMAC-SHA-1, 6 digits, a 30-second period, and
// codes of the previous, current and next time step accepted. Standard library only.
const (
	TOTPDigits     = 6
	TOTPPeriod     = 30 * time.Second
	TOTPSkewSteps  = 1
	TOTPSecretSize = 20 // 160 bits (G8-27)
	// TOTPIssuer names the account in authenticator applications.
	TOTPIssuer = "SMS Platform Admin"
)

// totpBase32 is the RFC 4648 alphabet without padding, which authenticator applications expect.
var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpStep returns the time step of t.
func totpStep(t time.Time) int64 { return t.Unix() / int64(TOTPPeriod/time.Second) }

// hotp returns the RFC 4226 code of secret at counter, truncated to digits.
func hotp(secret []byte, counter int64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter)) //nolint:gosec // G115: time steps are never negative
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, value%mod)
}

// verifyTOTP returns the newest time step within ±TOTPSkewSteps of now whose code equals code, and
// whether there is one. The comparison takes the same time whichever step matches. Replay protection
// (G8-28) is applied by the caller: a step is accepted only if it is later than the last one.
func verifyTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	if len(code) != TOTPDigits || strings.Trim(code, "0123456789") != "" {
		return 0, false
	}
	current := totpStep(now)
	var match int64
	found := 0
	for step := current - TOTPSkewSteps; step <= current+TOTPSkewSteps; step++ {
		if subtle.ConstantTimeCompare([]byte(hotp(secret, step, TOTPDigits)), []byte(code)) == 1 {
			match, found = step, 1
		}
	}
	return match, found == 1
}

// otpauthURI is the key URI authenticator applications import (shown once for manual entry or as a QR
// code rendered in the browser, G8-30). It holds the secret: it is returned only with no-store and is
// never logged or sent to a third party.
func otpauthURI(email string, secret []byte) string {
	label := url.PathEscape(TOTPIssuer) + ":" + url.PathEscape(email)
	q := url.Values{}
	q.Set("secret", totpBase32.EncodeToString(secret))
	q.Set("issuer", TOTPIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(TOTPDigits))
	q.Set("period", fmt.Sprint(int(TOTPPeriod/time.Second)))
	return "otpauth://totp/" + label + "?" + q.Encode()
}
