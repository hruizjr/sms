package admin

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// The approved permission matrix (G8-12, amended by G8-82): checked cell by cell.
func TestPermissionMatrix(t *testing.T) {
	t.Parallel()
	want := map[Permission][3]bool{ // Super Admin, Operations, Finance
		PermTenantsRead:                  {true, true, true},
		PermTenantsCreate:                {true, true, false},
		PermTenantsChangeStatus:          {true, true, false},
		PermSenderIDsRead:                {true, true, false},
		PermSenderIDsApprove:             {true, true, false},
		PermSenderIDsAuthorizeSharing:    {true, false, false},
		PermRateLimitsRead:               {true, true, false},
		PermRateLimitsManage:             {true, true, false},
		PermQuotasRead:                   {true, true, true},
		PermQuotasManage:                 {true, true, false},
		PermSecurityEventsRead:           {true, true, false},
		PermSecurityEventsRevealSourceIP: {true, true, false},
		PermPlatformAuditRead:            {true, false, false},
		PermPlatformAuditRevealSourceIP:  {true, false, false},
		PermAdminUsersRead:               {true, false, false},
		PermAdminUsersManage:             {true, false, false},
	}
	if len(want) != len(Permissions) {
		t.Fatalf("the matrix has %d permissions, the test %d", len(Permissions), len(want))
	}
	for perm, cells := range want {
		for i, role := range Roles {
			if got := Can(role, perm); got != cells[i] {
				t.Errorf("Can(%s, %s) = %v, want %v", role, perm, got, cells[i])
			}
		}
	}
	for _, role := range Roles {
		if !Can(role, PermSelf) || !Can(role, PermPublic) {
			t.Errorf("%s must hold the self-service and public operations", role)
		}
	}
	if Can("owner", PermTenantsRead) || Can("", PermSelf) || Can(RoleSuperAdmin, "tenants:delete") {
		t.Error("unknown roles or permissions must hold nothing (deny by default)")
	}
}

// RFC 6238 Appendix B, SHA-1, truncated to 6 digits (the last 6 digits of the 8-digit vectors).
func TestTOTPVectors(t *testing.T) {
	t.Parallel()
	secret := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		code string
	}{
		{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"},
		{1234567890, "005924"}, {2000000000, "279037"}, {20000000000, "353130"},
	} {
		if got := hotp(secret, totpStep(time.Unix(v.unix, 0)), 6); got != v.code {
			t.Errorf("TOTP at %d = %s, want %s", v.unix, got, v.code)
		}
		if got := hotp(secret, totpStep(time.Unix(v.unix, 0)), 8); !strings.HasSuffix(got, v.code) || len(got) != 8 {
			t.Errorf("8-digit TOTP at %d = %s", v.unix, got)
		}
	}
}

// ±1 step is accepted, ±2 steps is refused, and malformed codes are refused.
func TestVerifyTOTPWindow(t *testing.T) {
	t.Parallel()
	secret := []byte("12345678901234567890")
	now := time.Unix(1_800_000_015, 0)
	step := totpStep(now)
	for _, d := range []int64{-1, 0, 1} {
		got, ok := verifyTOTP(secret, hotp(secret, step+d, 6), now)
		if !ok || got != step+d {
			t.Errorf("code of step %+d: (%d, %v), want (%d, true)", d, got, ok, step+d)
		}
	}
	for _, d := range []int64{-2, 2} {
		if _, ok := verifyTOTP(secret, hotp(secret, step+d, 6), now); ok {
			t.Errorf("code of step %+d accepted", d)
		}
	}
	for _, bad := range []string{"", "12345", "1234567", "12345a", " 12345"} {
		if _, ok := verifyTOTP(secret, bad, now); ok {
			t.Errorf("malformed code %q accepted", bad)
		}
	}
	uri := otpauthURI("ops@example.invalid", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/SMS%20Platform%20Admin:ops@example.invalid?") ||
		!strings.Contains(uri, "secret="+totpBase32.EncodeToString(secret)) || !strings.Contains(uri, "period=30") {
		t.Errorf("otpauth URI = %q", uri)
	}
}

const (
	testKeyV1 = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	testKeyV2 = "1f1e1d1c1b1a191817161514131211100f0e0d0c0b0a09080706050403020100"
)

func TestMFAKeyRing(t *testing.T) {
	t.Parallel()
	ring, err := ParseMFAKeyRing(testKeyV2, 2, "1:"+testKeyV1)
	if err != nil {
		t.Fatal(err)
	}
	adminA, adminB := [16]byte{1}, [16]byte{2}
	secret := []byte("0123456789abcdefghij")
	ct, version, err := ring.encrypt(adminA, secret)
	if err != nil || version != 2 {
		t.Fatalf("encrypt = %d, %v", version, err)
	}
	if bytes.Contains(ct, secret) {
		t.Error("the ciphertext contains the secret")
	}
	if got, err := ring.decrypt(adminA, ct, 2); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("decrypt = %q, %v", got, err)
	}
	// Bound to the administrator: another ID does not decrypt.
	if _, err := ring.decrypt(adminB, ct, 2); !errors.Is(err, ErrMFASecretUnreadable) {
		t.Errorf("decrypt for another administrator = %v", err)
	}
	// Tampering fails.
	tampered := slices.Clone(ct)
	tampered[len(tampered)-1] ^= 1
	if _, err := ring.decrypt(adminA, tampered, 2); !errors.Is(err, ErrMFASecretUnreadable) {
		t.Errorf("decrypt of tampered data = %v", err)
	}
	// The stored version is used; no trial decryption with other keys.
	if _, err := ring.decrypt(adminA, ct, 1); !errors.Is(err, ErrMFASecretUnreadable) {
		t.Errorf("decrypt with the wrong version = %v", err)
	}
	if _, err := ring.decrypt(adminA, ct, 3); !errors.Is(err, ErrUnknownMFAKeyVersion) {
		t.Errorf("decrypt with an unknown version = %v", err)
	}
	// A secret written with the previous key still decrypts.
	old, _ := ParseMFAKeyRing(testKeyV1, 1, "")
	oldCT, _, _ := old.encrypt(adminA, secret)
	if got, err := ring.decrypt(adminA, oldCT, 1); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("decrypt of a previous-key secret = %q, %v", got, err)
	}
	if v := ring.Versions(); !slices.Equal(v, []int32{1, 2}) {
		t.Errorf("Versions() = %v", v)
	}
}

func TestParseMFAKeyRingRejectsBadConfiguration(t *testing.T) {
	t.Parallel()
	many := strings.Repeat("3:"+testKeyV1+",", 8) + "4:" + testKeyV1
	for name, tc := range map[string]struct {
		key      string
		version  int64
		previous string
	}{
		"empty key":          {"", 1, ""},
		"short key":          {testKeyV1[:62], 1, ""},
		"uppercase key":      {strings.ToUpper(testKeyV1), 1, ""},
		"not hex":            {strings.Repeat("zz", 32), 1, ""},
		"version 0":          {testKeyV1, 0, ""},
		"version too large":  {testKeyV1, 1 << 31, ""},
		"duplicate version":  {testKeyV1, 1, "1:" + testKeyV2},
		"previous malformed": {testKeyV1, 1, testKeyV2},
		"previous version 0": {testKeyV1, 1, "0:" + testKeyV2},
		"previous leading 0": {testKeyV1, 1, "02:" + testKeyV2},
		"previous bad key":   {testKeyV1, 1, "2:abc"},
		"too many previous":  {testKeyV1, 1, many},
	} {
		_, err := ParseMFAKeyRing(tc.key, tc.version, tc.previous)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), testKeyV1) || strings.Contains(err.Error(), testKeyV2) {
			t.Errorf("%s: the error contains key material", name)
		}
	}
}

func TestSessionTokens(t *testing.T) {
	t.Parallel()
	id := [16]byte{0x01, 0x93, 0xaa}
	secret, text, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	token := sessionToken(id, text)
	gotID, gotSecret, err := parseSessionToken(token)
	if err != nil || gotID != id || !bytes.Equal(gotSecret, secret) {
		t.Fatalf("parseSessionToken(%q) = %x, %v", token, gotID, err)
	}
	for _, bad := range []string{"", ".", token + "x", strings.ToUpper(token), "abc." + text, token[:30],
		strings.Replace(token, ".", ":", 1)} {
		if _, _, err := parseSessionToken(bad); err == nil {
			t.Errorf("parseSessionToken(%q) accepted", bad)
		}
	}
	// A non-canonical spelling of the same bits is refused (one accepted spelling per secret).
	last := text[len(text)-1]
	alt := strings.IndexByte(recoveryCodeAlphas, last) ^ 1
	if _, err := decodeSecret(text[:len(text)-1] + string(recoveryCodeAlphas[alt])); err == nil {
		t.Error("a non-canonical secret was accepted")
	}
	if csrfToken(secret) == csrfToken(append(secret[:31:31], secret[31]^1)) || len(csrfToken(secret)) != 52 {
		t.Error("the CSRF token is not derived from the secret")
	}
}

func TestRecoveryCodes(t *testing.T) {
	t.Parallel()
	codes, err := newRecoveryCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 {
		t.Fatalf("%d codes, want 10", len(codes))
	}
	seen := map[string]bool{}
	for _, c := range codes {
		// 26 characters of a 32-symbol alphabet: 130 bits (G8-29: at least 128).
		if len(c) != 26 || strings.Trim(c, recoveryCodeAlphas) != "" || seen[c] {
			t.Errorf("code %q is malformed or repeated", c)
		}
		seen[c] = true
		formatted := FormatRecoveryCode(c)
		for _, input := range []string{formatted, strings.ToUpper(formatted), strings.ReplaceAll(formatted, "-", " "), c} {
			if got, ok := normalizeRecoveryCode(input); !ok || got != c {
				t.Errorf("normalizeRecoveryCode(%q) = %q, %v", input, got, ok)
			}
		}
	}
	if got, ok := normalizeRecoveryCode("OIL" + strings.Repeat("a", 23)); !ok || got[:3] != "011" {
		t.Errorf("Crockford substitutions: %q, %v", got, ok)
	}
	for _, bad := range []string{"", "short", strings.Repeat("u", 26), strings.Repeat("a", 27), strings.Repeat("a", 65)} {
		if _, ok := normalizeRecoveryCode(bad); ok {
			t.Errorf("normalizeRecoveryCode(%q) accepted", bad)
		}
	}
}

func TestThrottleLayers(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	fresh := func(now time.Time) throttleState {
		return throttleState{Source: sourceThrottle{WindowStart: now, LastFailure: now},
			AccountSource: accountSourceThrottle{LastFailure: now},
			Account:       accountThrottle{WindowStart: now, LastAttempt: time.Time{}}}
	}

	// Per account and source: free until the third failure, then 1, 2, 4 … s capped at 15 minutes.
	s := fresh(start)
	now := start
	var waits []time.Duration
	for range 15 {
		layer, wait, next := decideThrottle(s, now)
		if layer != "" {
			waits = append(waits, wait)
			now = now.Add(wait)
			continue
		}
		s = next
	}
	if len(waits) == 0 || waits[0] != time.Second || waits[1] != 2*time.Second {
		t.Errorf("account-source waits = %v, want 1s, 2s, …", waits)
	}
	// The cap.
	capped := throttleState{Source: sourceThrottle{WindowStart: start, LastFailure: start},
		AccountSource: accountSourceThrottle{Failures: 40, LastFailure: start}, Account: accountThrottle{WindowStart: start}}
	if layer, wait, _ := decideThrottle(capped, start); layer != LayerAccountSource || wait != AccountSourceMaxDelay {
		t.Errorf("capped account-source = %s %v", layer, wait)
	}

	// Per source: after 5 failures, 2^(n−5) s, capped at 5 minutes; forgotten after the window.
	src := throttleState{Source: sourceThrottle{WindowStart: start, Failures: 5, LastFailure: start},
		AccountSource: accountSourceThrottle{LastFailure: start}, Account: accountThrottle{WindowStart: start}}
	if layer, wait, _ := decideThrottle(src, start); layer != LayerSource || wait != time.Second {
		t.Errorf("source after 5 failures = %s %v, want source 1s", layer, wait)
	}
	src.Source.Failures = 30
	if layer, wait, _ := decideThrottle(src, start); layer != LayerSource || wait != SourceMaxDelay {
		t.Errorf("source after 30 failures = %s %v, want the 5-minute cap", layer, wait)
	}
	if layer, _, _ := decideThrottle(src, start.Add(SourceWindow)); layer != "" {
		t.Errorf("source after its window = %s, want allowed", layer)
	}

	// Per account: after 20 failures in an hour, 30 s between attempts, but only from sources with
	// recent failures; a clean source passes at once.
	acct := throttleState{Source: sourceThrottle{WindowStart: start, LastFailure: start},
		AccountSource: accountSourceThrottle{LastFailure: start},
		Account:       accountThrottle{WindowStart: start, Failures: 25, LastAttempt: start}}
	if layer, _, _ := decideThrottle(acct, start.Add(time.Second)); layer != "" {
		t.Errorf("a clean source = %s, want allowed (G8-47 item 4)", layer)
	}
	dirty := acct
	dirty.Source.Failures = 1
	if layer, wait, _ := decideThrottle(dirty, start.Add(time.Second)); layer != LayerAccount || wait != 29*time.Second {
		t.Errorf("a source with failures = %s %v, want account 29s", layer, wait)
	}
	if layer, _, _ := decideThrottle(dirty, start.Add(AccountWideDelay)); layer != "" {
		t.Errorf("after the account-wide delay = %s, want allowed", layer)
	}

	// Reservation and refund: a correct factor leaves the counters as they were.
	before := fresh(start)
	_, _, reserved := decideThrottle(before, start.Add(time.Minute))
	if reserved.Source.Failures != 1 || reserved.AccountSource.Failures != 1 || reserved.Account.Failures != 1 {
		t.Fatalf("reserved = %+v", reserved)
	}
	refunded := refundThrottle(reserved, reserved, before.expire(start.Add(time.Minute)))
	if refunded.Source.Failures != 0 || refunded.AccountSource.Failures != 0 || refunded.Account.Failures != 0 ||
		!refunded.Source.LastFailure.Equal(before.Source.LastFailure) {
		t.Errorf("refunded = %+v", refunded)
	}
	many := throttleState{Source: sourceThrottle{WindowStart: start, Failures: 4, LastFailure: start},
		AccountSource: accountSourceThrottle{Failures: 2, LastFailure: start}, Account: accountThrottle{WindowStart: start, Failures: 3}}
	_, _, r := decideThrottle(many, start)
	reset := resetAfterSignIn(r, r, many)
	if reset.Source.Failures != 0 || reset.AccountSource.Failures != 0 || reset.Account.Failures != 3 {
		t.Errorf("after a completed sign-in = %+v", reset)
	}
}
