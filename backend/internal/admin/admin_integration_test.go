//go:build integration

package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
)

const (
	testPassword = "correct horse battery staple"
	testReason   = "ticket OPS-1234: synthetic test change"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Advance(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }

type fixture struct {
	ctx       context.Context
	svc       *Service
	keys      *MFAKeyRing
	keyHex    string
	clock     *clock
	db        *database.DB // sms_admin
	bootstrap *database.DB // sms_admin_bootstrap
	super     *database.DB // bootstrap superuser, for inspection only
	roles     dbtest.Roles
}

func randomKeyHex(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func newFixture(t *testing.T, opts ...Option) fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	ctx = audit.WithSource(ctx, audit.Source{RequestID: "req-test", IP: netip.MustParseAddr("198.51.100.23"),
		UserAgent: "integration-test"})
	roles := dbtest.NewMigratedDatabase(t)
	open := func(role, name string, check ...database.Option) *database.DB {
		cfg := roles.Admin
		if role != "" {
			cfg = dbtest.RoleConfig(t, roles.Admin, role)
		}
		db, err := database.Open(ctx, cfg, name, check...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		return db
	}
	f := fixture{ctx: ctx, roles: roles, clock: &clock{now: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}}
	f.db = open(dbroles.Admin, "sms-admin-test", database.RequireAdministrationRole())
	f.bootstrap = open(dbroles.AdminBootstrap, "sms-admin-test-bootstrap", database.RequireBootstrapRole())
	f.super = open("", "sms-admin-test-superuser")
	f.keyHex = randomKeyHex(t)
	keys, err := ParseMFAKeyRing(f.keyHex, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	f.keys = keys
	f.svc = f.newService(t, keys, opts...)
	return f
}

func (f fixture) newService(t *testing.T, keys *MFAKeyRing, opts ...Option) *Service {
	t.Helper()
	svc, err := NewService(f.db, keys, append([]Option{WithClock(f.clock.Now)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// account is an administrator created by the tests, with what only the administrator knows.
type account struct {
	id     [16]byte
	email  string
	secret []byte
	codes  []string
}

// code returns a TOTP code for a new time step: the clock moves on 30 seconds first, so every code is
// accepted once (replay protection, G8-28).
func (f fixture) code(a account) string {
	f.clock.Advance(TOTPPeriod)
	return hotp(a.secret, totpStep(f.clock.Now()), TOTPDigits)
}

// setUp completes a setup link and returns the account.
func (f fixture) setUp(t *testing.T, link SetupLink) account {
	t.Helper()
	start, err := f.svc.StartSetup(f.ctx, link.Token)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := totpBase32.DecodeString(start.Enrolment.Secret)
	if err != nil {
		t.Fatal(err)
	}
	a := account{email: start.Email, secret: secret}
	a.codes, err = f.svc.CompleteSetup(f.ctx, link.Token, testPassword, f.code(a))
	if err != nil {
		t.Fatalf("CompleteSetup() = %v", err)
	}
	a.id = f.adminID(t, a.email)
	return a
}

// adminID returns the id of the administrator with email.
func (f fixture) adminID(t *testing.T, email string) [16]byte {
	t.Helper()
	a, err := sqlcgen.New(f.db.Pool()).GetAdminByEmail(f.ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	return a.ID.Bytes
}

// firstSuperAdmin bootstraps and sets up the first Super Admin.
func (f fixture) firstSuperAdmin(t *testing.T) account {
	t.Helper()
	link, err := Bootstrap(f.ctx, f.bootstrap, BootstrapInput{Email: "root@admin.example.invalid",
		DeclaredOperator: "operator one", DeclaredReference: "CHG-1"}, f.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	return f.setUp(t, link)
}

// signIn signs a in with password and TOTP and returns the full session.
func (f fixture) signIn(t *testing.T, a account) SessionGrant {
	t.Helper()
	pre, err := f.svc.SignIn(f.ctx, a.email, testPassword)
	if err != nil {
		t.Fatalf("SignIn(%s) = %v", a.email, err)
	}
	g, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{TOTPCode: f.code(a)})
	if err != nil {
		t.Fatalf("CompleteSignIn(%s) = %v", a.email, err)
	}
	return g
}

// stepUp opens the fresh-MFA window of g and returns the refreshed principal.
func (f fixture) stepUp(t *testing.T, a account, g SessionGrant) Principal {
	t.Helper()
	if _, err := f.svc.StepUp(f.ctx, g.Principal, f.code(a)); err != nil {
		t.Fatalf("StepUp() = %v", err)
	}
	p, err := f.svc.Authenticate(f.ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// invite creates and sets up another administrator, invited by the Super Admin sa.
func (f fixture) invite(t *testing.T, sa account, email string, role Role) account {
	t.Helper()
	p := f.stepUp(t, sa, f.signIn(t, sa))
	_, link, err := f.svc.Invite(f.ctx, p, email, role, testReason)
	if err != nil {
		t.Fatalf("Invite(%s) = %v", email, err)
	}
	return f.setUp(t, link)
}

// events returns "action outcome actor" for every platform audit record, oldest first.
func (f fixture) events(t *testing.T) []string {
	t.Helper()
	rows, err := f.super.Pool().Query(f.ctx, `SELECT action || ' ' || outcome || ' ' || actor_type
		FROM platform_admin_audit_events ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.super.Pool().QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIntegrationBootstrapRunsOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Concurrent runs: exactly one succeeds (G8-48).
	const runs = 6
	var wg sync.WaitGroup
	results := make([]error, runs)
	for i := range runs {
		wg.Go(func() {
			_, results[i] = Bootstrap(f.ctx, f.bootstrap, BootstrapInput{Email: fmt.Sprintf("root%d@admin.example.invalid", i)},
				f.clock.Now())
		})
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrAlreadyBootstrapped):
			t.Fatalf("Bootstrap() = %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d bootstraps succeeded, want 1", ok)
	}
	if _, err := Bootstrap(f.ctx, f.bootstrap, BootstrapInput{Email: "late@admin.example.invalid"}, f.clock.Now()); !errors.Is(err, ErrAlreadyBootstrapped) {
		t.Fatalf("Bootstrap() after the first = %v", err)
	}
	if got := f.count(t, `SELECT count(*) FROM admin_users`); got != 1 {
		t.Fatalf("%d administrators, want 1", got)
	}
	// The bootstrap role cannot do anything else: read emails, write other actions, activate.
	for _, stmt := range []string{
		`SELECT email FROM admin_users`,
		`UPDATE admin_users SET status = 'active'`,
		`INSERT INTO platform_admin_audit_events (actor_type, action, outcome, details) VALUES ('bootstrap', 'admin.invite', 'success', '{}')`,
		`INSERT INTO platform_admin_audit_events (actor_type, action, outcome, details) VALUES ('anonymous', 'admin.bootstrap', 'success', '{}')`,
		`DELETE FROM admin_bootstrap`,
	} {
		if _, err := f.bootstrap.Pool().Exec(f.ctx, stmt); err == nil {
			t.Errorf("sms_admin_bootstrap ran %q", stmt)
		}
	}
	var details string
	if err := f.super.Pool().QueryRow(f.ctx, `SELECT details::text FROM platform_admin_audit_events
		WHERE action = 'admin.bootstrap'`).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(details, `"declared_values_unverified": true`) {
		t.Errorf("bootstrap details = %s", details)
	}
}

func TestIntegrationSetupLink(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	link, err := Bootstrap(f.ctx, f.bootstrap, BootstrapInput{Email: "Root@Admin.example.invalid"}, f.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.StartSetup(f.ctx, "not-a-token"); !errors.Is(err, ErrSetupLinkInvalid) {
		t.Fatalf("StartSetup(malformed) = %v", err)
	}
	start, err := f.svc.StartSetup(f.ctx, link.Token)
	if err != nil {
		t.Fatal(err)
	}
	if start.Email != "root@admin.example.invalid" || start.Role != RoleSuperAdmin {
		t.Fatalf("StartSetup() = %+v", start)
	}
	if !strings.HasPrefix(start.Enrolment.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("otpauth URI = %q", start.Enrolment.OTPAuthURI)
	}
	secret, _ := totpBase32.DecodeString(start.Enrolment.Secret)
	a := account{email: start.Email, secret: secret}
	if _, err := f.svc.CompleteSetup(f.ctx, link.Token, "short", f.code(a)); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("CompleteSetup(weak password) = %v", err)
	}
	if _, err := f.svc.CompleteSetup(f.ctx, link.Token, testPassword, "000000"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("CompleteSetup(wrong code) = %v", err)
	}
	// The invited account holds nothing: it cannot sign in before setup.
	if _, err := f.svc.SignIn(f.ctx, a.email, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("SignIn(invited) = %v", err)
	}
	codes, err := f.svc.CompleteSetup(f.ctx, link.Token, testPassword, f.code(a))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || len(codes[0]) != 30 {
		t.Fatalf("recovery codes = %d, %q", len(codes), codes[0])
	}
	// Single use.
	if _, err := f.svc.StartSetup(f.ctx, link.Token); !errors.Is(err, ErrSetupLinkInvalid) {
		t.Fatalf("StartSetup(used) = %v", err)
	}
	if got := f.count(t, `SELECT count(*) FROM admin_users WHERE status = 'active' AND mfa_confirmed_at IS NOT NULL`); got != 1 {
		t.Fatalf("%d active enrolled administrators", got)
	}
	// Recovery codes and setup tokens are stored only as hashes.
	if got := f.count(t, `SELECT count(*) FROM admin_recovery_codes WHERE octet_length(code_hash) = 32`); got != 10 {
		t.Fatalf("%d recovery code hashes", got)
	}
}

func TestIntegrationSetupLinkExpires(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	link, err := Bootstrap(f.ctx, f.bootstrap, BootstrapInput{Email: "root@admin.example.invalid"}, f.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(SetupLinkLifetime)
	if _, err := f.svc.StartSetup(f.ctx, link.Token); !errors.Is(err, ErrSetupLinkInvalid) {
		t.Fatalf("StartSetup(expired) = %v", err)
	}
}

func TestIntegrationSignInAndSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)

	if _, err := f.svc.SignIn(f.ctx, sa.email, "wrong password here"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("SignIn(wrong password) = %v", err)
	}
	if _, err := f.svc.SignIn(f.ctx, "nobody@admin.example.invalid", testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("SignIn(unknown) = %v", err)
	}
	pre, err := f.svc.SignIn(f.ctx, sa.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	// The pre-MFA session reaches nothing but the second factor.
	if err := f.svc.Authorize(f.ctx, pre.Principal, PermSelf); !errors.Is(err, ErrMFARequired) {
		t.Fatalf("Authorize(pre-MFA) = %v", err)
	}
	if _, err := f.svc.StepUp(f.ctx, pre.Principal, f.code(sa)); !errors.Is(err, ErrMFARequired) {
		t.Fatalf("StepUp(pre-MFA) = %v", err)
	}
	if _, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{TOTPCode: "123456"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("CompleteSignIn(wrong code) = %v", err)
	}
	code := f.code(sa)
	full, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{TOTPCode: code})
	if err != nil {
		t.Fatal(err)
	}
	// Rotation: the pre-MFA session is gone; a new full session exists.
	if _, err := f.svc.Authenticate(f.ctx, pre.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate(pre-MFA after completion) = %v", err)
	}
	if full.Token == pre.Token || full.Principal.PreMFA || full.Principal.FreshMFA(f.clock.Now()) {
		t.Fatalf("full session = %+v", full.Principal)
	}
	// Replay: the code used at sign-in does not open the fresh-MFA window.
	if _, err := f.svc.StepUp(f.ctx, full.Principal, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("StepUp(replayed code) = %v", err)
	}
	p := f.stepUp(t, sa, full)
	if !p.FreshMFA(f.clock.Now()) {
		t.Fatal("no fresh MFA after step-up")
	}
	f.clock.Advance(FreshMFAWindow)
	if p, _ = f.svc.Authenticate(f.ctx, full.Token); p.FreshMFA(f.clock.Now()) {
		t.Fatal("fresh MFA after the window")
	}

	// A tampered token is refused.
	tampered := []byte(full.Token)
	i := len(tampered) - 5
	if tampered[i] == 'A' {
		tampered[i] = 'B'
	} else {
		tampered[i] = 'A'
	}
	if _, err := f.svc.Authenticate(f.ctx, string(tampered)); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate(tampered) = %v", err)
	}
	// Idle timeout: activity within 15 minutes keeps the session; 15 idle minutes end it.
	for range 3 {
		f.clock.Advance(10 * time.Minute)
		if _, err := f.svc.Authenticate(f.ctx, full.Token); err != nil {
			t.Fatalf("Authenticate(active) = %v", err)
		}
	}
	f.clock.Advance(SessionIdle)
	if _, err := f.svc.Authenticate(f.ctx, full.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate(idle) = %v", err)
	}

	// Absolute lifetime: 8 hours even with constant activity.
	g := f.signIn(t, sa)
	for elapsed := time.Duration(0); elapsed < SessionLifetime-10*time.Minute; elapsed += 10 * time.Minute {
		f.clock.Advance(10 * time.Minute)
		if _, err := f.svc.Authenticate(f.ctx, g.Token); err != nil {
			t.Fatalf("Authenticate() after %s = %v", elapsed, err)
		}
	}
	f.clock.Advance(15 * time.Minute)
	if _, err := f.svc.Authenticate(f.ctx, g.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate() after 8 hours = %v", err)
	}

	// A pre-MFA session lasts 5 minutes.
	pre, err = f.svc.SignIn(f.ctx, sa.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(PreMFALifetime)
	if _, err := f.svc.Authenticate(f.ctx, pre.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate(pre-MFA after 5 minutes) = %v", err)
	}

	// Sign-out ends the session.
	g = f.signIn(t, sa)
	if err := f.svc.SignOut(f.ctx, g.Principal); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(f.ctx, g.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate(signed out) = %v", err)
	}
}

func TestIntegrationRecoveryCodes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	pre, err := f.svc.SignIn(f.ctx, sa.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	// Recovery codes are accepted in any case and with or without separators.
	g, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{RecoveryCode: strings.ToLower(sa.codes[0])})
	if err != nil {
		t.Fatalf("CompleteSignIn(recovery code) = %v", err)
	}
	if g.Principal.MFAMethod != methodRecoveryCode || g.Principal.FreshMFA(f.clock.Now()) {
		t.Fatalf("principal = %+v", g.Principal)
	}
	// A recovery code never opens the fresh-MFA window (G8-31): only TOTP does; and it is single use.
	pre, err = f.svc.SignIn(f.ctx, sa.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{RecoveryCode: sa.codes[0]}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("CompleteSignIn(used recovery code) = %v", err)
	}
	if n, err := f.svc.RecoveryCodesRemaining(f.ctx, g.Principal); err != nil || n != 9 {
		t.Fatalf("RecoveryCodesRemaining() = %d, %v", n, err)
	}
	// Regeneration needs fresh MFA and a reason, and replaces every earlier code.
	if _, err := f.svc.RegenerateRecoveryCodes(f.ctx, g.Principal, testReason); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("RegenerateRecoveryCodes(no fresh MFA) = %v", err)
	}
	p := f.stepUp(t, sa, g)
	if _, err := f.svc.RegenerateRecoveryCodes(f.ctx, p, "short"); !errors.Is(err, ErrInvalidReason) {
		t.Fatalf("RegenerateRecoveryCodes(short reason) = %v", err)
	}
	codes, err := f.svc.RegenerateRecoveryCodes(f.ctx, p, testReason)
	if err != nil {
		t.Fatal(err)
	}
	pre, err = f.svc.SignIn(f.ctx, sa.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{RecoveryCode: sa.codes[1]}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("CompleteSignIn(replaced recovery code) = %v", err)
	}
	if _, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{RecoveryCode: codes[1]}); err != nil {
		t.Fatalf("CompleteSignIn(new recovery code) = %v", err)
	}
}

// Two concurrent requests with one TOTP code or one recovery code: exactly one succeeds (G8-28, G8-29).
func TestIntegrationConcurrentCodeUse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	for _, factor := range []func() SecondFactor{
		func() SecondFactor { return SecondFactor{TOTPCode: f.code(sa)} },
		func() SecondFactor { return SecondFactor{RecoveryCode: sa.codes[3]} },
	} {
		f.clock.Advance(time.Minute) // past the short delay the previous round's refused codes caused
		const n = 5
		pres := make([]SessionGrant, n)
		for i := range n {
			var err error
			if pres[i], err = f.svc.SignIn(f.ctx, sa.email, testPassword); err != nil {
				t.Fatal(err)
			}
		}
		fac := factor()
		var wg sync.WaitGroup
		errs := make([]error, n)
		for i := range n {
			wg.Go(func() { _, errs[i] = f.svc.CompleteSignIn(f.ctx, pres[i].Principal, fac) })
		}
		wg.Wait()
		ok := 0
		var th *ThrottledError
		for _, err := range errs {
			if err == nil {
				ok++
			} else if !errors.Is(err, ErrInvalidCredentials) && !errors.As(err, &th) {
				t.Fatalf("CompleteSignIn() = %v", err)
			}
		}
		if ok != 1 {
			t.Fatalf("%d concurrent uses of one code succeeded, want 1", ok)
		}
	}
}

func TestIntegrationSignInThrottling(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	// Account-and-source layer: from the third failure, a delay of 2^(n-3) seconds.
	for i := range 3 {
		if _, err := f.svc.SignIn(f.ctx, sa.email, "wrong password here"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d = %v", i+1, err)
		}
	}
	_, err := f.svc.SignIn(f.ctx, sa.email, testPassword)
	var th *ThrottledError
	if !errors.As(err, &th) || th.Layer != LayerAccountSource {
		t.Fatalf("SignIn() after 3 failures = %v", err)
	}
	// Another source is not delayed by this one's failures (no global lockout, G8-38).
	other := audit.WithSource(f.ctx, audit.Source{RequestID: "req-other", IP: netip.MustParseAddr("192.0.2.77")})
	if _, err := f.svc.SignIn(other, sa.email, testPassword); err != nil {
		t.Fatalf("SignIn() from another source = %v", err)
	}
	// After the delay, the right password works and resets this source's count.
	f.clock.Advance(th.RetryAfter)
	if _, err := f.svc.SignIn(f.ctx, sa.email, testPassword); err != nil {
		t.Fatalf("SignIn() after the delay = %v", err)
	}
	// The source layer: unknown accounts from one source are throttled after five failures, and
	// recorded as platform security events once per interval.
	third := audit.WithSource(f.ctx, audit.Source{RequestID: "req-third", IP: netip.MustParseAddr("2001:db8:1:2::9")})
	for i := range 5 {
		if _, err := f.svc.SignIn(third, fmt.Sprintf("x%d@admin.example.invalid", i), "wrong password here"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("unknown failure %d = %v", i+1, err)
		}
	}
	for range 5 {
		_, err = f.svc.SignIn(third, "y@admin.example.invalid", "wrong password here")
		if !errors.As(err, &th) || th.Layer != LayerSource {
			t.Fatalf("SignIn() after 5 source failures = %v", err)
		}
	}
	if got := f.count(t, `SELECT count(*) FROM platform_security_events WHERE action = 'admin.sign_in_throttled'`); got != 1 {
		t.Errorf("%d throttled security events, want 1", got)
	}
	if got := f.count(t, `SELECT count(*) FROM platform_security_events WHERE action = 'admin.sign_in' AND outcome = 'failure'`); got != 5 {
		t.Errorf("%d unknown-account sign-in events, want 5", got)
	}
	if res, err := f.svc.CleanupThrottles(f.ctx); err != nil || res.Sources != 0 {
		t.Fatalf("CleanupThrottles() = %+v, %v", res, err)
	}
	f.clock.Advance(ThrottleRetention + time.Hour)
	if res, err := f.svc.CleanupThrottles(f.ctx); err != nil || res.Sources == 0 || res.Accounts == 0 {
		t.Fatalf("CleanupThrottles() later = %+v, %v", res, err)
	}
}

func TestIntegrationAdministratorManagement(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", RoleOperations)
	fin := f.invite(t, sa, "finance@admin.example.invalid", RoleFinance)

	// Deny by default: Operations and Finance cannot list or manage administrators, and the refusal
	// is recorded once per five minutes.
	og := f.signIn(t, ops)
	for range 3 {
		if _, err := f.svc.ListAdmins(f.ctx, og.Principal); !errors.Is(err, ErrForbidden) {
			t.Fatalf("ListAdmins(operations) = %v", err)
		}
	}
	if _, _, err := f.svc.Invite(f.ctx, f.stepUp(t, ops, og), "x@admin.example.invalid", RoleFinance, testReason); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Invite(operations) = %v", err)
	}
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE outcome = 'denied'
		AND actor_admin_id = $1 AND details->>'required_permission' = 'admin_users:read'`, uuid(ops.id)); got != 1 {
		t.Errorf("%d recorded refusals of admin_users:read, want 1", got)
	}

	sg := f.signIn(t, sa)
	list, err := f.svc.ListAdmins(f.ctx, sg.Principal)
	if err != nil || len(list) != 3 {
		t.Fatalf("ListAdmins() = %d, %v", len(list), err)
	}
	// Fresh MFA and a reason are required (G8-37, G8-15).
	if err := f.svc.ChangeRole(f.ctx, sg.Principal, fin.id, RoleOperations, testReason); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("ChangeRole(no fresh MFA) = %v", err)
	}
	p := f.stepUp(t, sa, sg)
	if err := f.svc.ChangeRole(f.ctx, p, fin.id, RoleOperations, "too short"); !errors.Is(err, ErrInvalidReason) {
		t.Fatalf("ChangeRole(short reason) = %v", err)
	}
	// No action on one's own account; the last active Super Admin is protected (G8-17).
	for name, err := range map[string]error{
		"ChangeRole(self)": f.svc.ChangeRole(f.ctx, p, sa.id, RoleOperations, testReason),
		"Disable(self)":    f.svc.Disable(f.ctx, p, sa.id, testReason),
		"MFAReset(self)":   f.svc.MFAReset(f.ctx, p, sa.id, testReason),
	} {
		if !errors.Is(err, ErrSelfAction) {
			t.Errorf("%s = %v", name, err)
		}
	}
	// Emails are never reused (TD-7).
	if _, _, err := f.svc.Invite(f.ctx, p, "OPS@admin.example.invalid", RoleFinance, testReason); !errors.Is(err, ErrEmailInUse) {
		t.Fatalf("Invite(existing email) = %v", err)
	}

	// A role change revokes the target's sessions (G8-16).
	fg := f.signIn(t, fin)
	if err := f.svc.ChangeRole(f.ctx, p, fin.id, RoleOperations, testReason); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(f.ctx, fg.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate() after a role change = %v", err)
	}
	// Disable, then enable: sessions revoked, account active again.
	fg = f.signIn(t, fin)
	if err := f.svc.Disable(f.ctx, p, fin.id, testReason); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(f.ctx, fg.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate() after disable = %v", err)
	}
	if _, err := f.svc.SignIn(f.ctx, fin.email, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("SignIn(disabled) = %v", err)
	}
	if status, err := f.svc.Enable(f.ctx, p, fin.id, testReason); err != nil || status != statusActive {
		t.Fatalf("Enable() = %q, %v", status, err)
	}
	// An MFA reset: the target must enrol again at the next sign-in, inside the pre-MFA session.
	if err := f.svc.MFAReset(f.ctx, p, fin.id, testReason); err != nil {
		t.Fatal(err)
	}
	pre, err := f.svc.SignIn(f.ctx, fin.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{TOTPCode: f.code(fin)}); !errors.Is(err, ErrMFAEnrolmentRequired) {
		t.Fatalf("CompleteSignIn() after an MFA reset = %v", err)
	}
	if err := f.svc.Authorize(f.ctx, pre.Principal, PermSelf); !errors.Is(err, ErrMFAEnrolmentRequired) {
		t.Fatalf("Authorize() before enrolment = %v", err)
	}
	e, err := f.svc.StartEnrolment(f.ctx, pre.Principal)
	if err != nil {
		t.Fatal(err)
	}
	fin.secret, _ = totpBase32.DecodeString(e.Secret)
	g, codes, err := f.svc.ConfirmEnrolment(f.ctx, pre.Principal, f.code(fin))
	if err != nil || len(codes) != 10 || g.Principal.PreMFA {
		t.Fatalf("ConfirmEnrolment() = %+v, %d codes, %v", g.Principal, len(codes), err)
	}
	// A credential reset: invited again with a new setup link; the old password no longer works.
	link, err := f.svc.CredentialReset(f.ctx, p, fin.id, testReason)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SignIn(f.ctx, fin.email, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("SignIn() after a credential reset = %v", err)
	}
	f.setUp(t, link)
	// Revoking an invitation disables the account and its link.
	_, inv, err := f.svc.Invite(f.ctx, p, "pending@admin.example.invalid", RoleFinance, testReason)
	if err != nil {
		t.Fatal(err)
	}
	pending := f.adminID(t, "pending@admin.example.invalid")
	if err := f.svc.RevokeInvitation(f.ctx, p, pending, testReason); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.StartSetup(f.ctx, inv.Token); !errors.Is(err, ErrSetupLinkInvalid) {
		t.Fatalf("StartSetup(revoked invitation) = %v", err)
	}
	// Every successful G8-37 action is recorded with fresh MFA and its reason.
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE outcome = 'success'
		AND action IN ('admin.invite', 'admin.role_change', 'admin.disable', 'admin.enable', 'admin.mfa_reset',
		'admin.credential_reset', 'admin.invite_revoke') AND (NOT fresh_mfa OR reason <> $1)`, testReason); got != 0 {
		t.Errorf("%d management records without fresh MFA or reason", got)
	}
}

// Two Super Admins disabling each other at the same time: exactly one succeeds, and one active
// Super Admin remains (G8-17).
func TestIntegrationLastSuperAdminIsSafeUnderConcurrency(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.firstSuperAdmin(t)
	b := f.invite(t, a, "second@admin.example.invalid", RoleSuperAdmin)
	pa := f.stepUp(t, a, f.signIn(t, a))
	pb := f.stepUp(t, b, f.signIn(t, b))
	for range 3 {
		var wg sync.WaitGroup
		var errA, errB error
		wg.Go(func() { errA = f.svc.Disable(f.ctx, pa, b.id, testReason) })
		wg.Go(func() { errB = f.svc.Disable(f.ctx, pb, a.id, testReason) })
		wg.Wait()
		// The loser was disabled by the winner (its session is no longer valid), or hit the guard.
		if (errA == nil) == (errB == nil) {
			t.Fatalf("Disable() = %v, %v; want exactly one success", errA, errB)
		}
		if got := f.count(t, `SELECT count(*) FROM admin_users WHERE role = 'super_admin' AND status = 'active'`); got != 1 {
			t.Fatalf("%d active super admins, want 1", got)
		}
		// Re-enable the loser for the next round.
		winner, loser := pa, b.id
		if errB == nil {
			winner, loser = pb, a.id
		}
		if _, err := f.svc.Enable(f.ctx, winner, loser, testReason); err != nil {
			t.Fatal(err)
		}
		pa = f.stepUp(t, a, f.signIn(t, a))
		pb = f.stepUp(t, b, f.signIn(t, b))
	}
	if err := f.svc.Disable(f.ctx, pa, b.id, testReason); err != nil {
		t.Fatal(err)
	}
	if got := f.count(t, `SELECT count(*) FROM admin_users WHERE role = 'super_admin' AND status = 'active'`); got != 1 {
		t.Fatalf("%d active super admins", got)
	}
}

func TestIntegrationRestrictedMode(t *testing.T) {
	t.Parallel()
	f := newFixture(t, WithRestrictedMode(true))
	sa := f.firstSuperAdmin(t)
	g := f.signIn(t, sa)
	// Administrator management works; everything else is refused until two Super Admins are enrolled.
	if _, err := f.svc.ListAdmins(f.ctx, g.Principal); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.ListAudit(f.ctx, g.Principal, AuditFilter{}); !errors.Is(err, ErrRestrictedMode) {
		t.Fatalf("ListAudit() in restricted mode = %v", err)
	}
	f.invite(t, sa, "second@admin.example.invalid", RoleSuperAdmin)
	if _, _, err := f.svc.ListAudit(f.ctx, g.Principal, AuditFilter{}); err != nil {
		t.Fatalf("ListAudit() with two super admins = %v", err)
	}
}

func TestIntegrationPlatformAudit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	g := f.signIn(t, sa)
	if _, err := f.svc.SignIn(f.ctx, sa.email, "wrong password here"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal(err)
	}
	recs, next, err := f.svc.ListAudit(f.ctx, g.Principal, AuditFilter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || next == "" {
		t.Fatalf("ListAudit() = %d records, next %q", len(recs), next)
	}
	// Newest first: the read itself was recorded before the list was returned.
	if recs[0].Action != string(ActionPlatformAuditList) || recs[0].SourceIP != "198.51.100.0/24" {
		t.Fatalf("newest record = %+v", recs[0])
	}
	total := 0
	for cursor := ""; ; {
		page, n, err := f.svc.ListAudit(f.ctx, g.Principal, AuditFilter{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		total += len(page)
		if n == "" {
			break
		}
		cursor = n
	}
	if total != 5 {
		t.Errorf("paged through %d records, want 5", total)
	}
	// Pages of one filter set are one recorded read per five minutes.
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'platform_audit.list'`); got != 1 {
		t.Errorf("%d recorded reads, want 1", got)
	}
	if _, _, err := f.svc.ListAudit(f.ctx, g.Principal, AuditFilter{Action: ActionSignIn}); err != nil {
		t.Fatal(err)
	}
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'platform_audit.list'`); got != 2 {
		t.Errorf("%d recorded reads after a new filter, want 2", got)
	}
	if _, _, err := f.svc.ListAudit(f.ctx, g.Principal, AuditFilter{Cursor: "garbage"}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("ListAudit(bad cursor) = %v", err)
	}
	want := []string{
		"admin.bootstrap success bootstrap",
		"admin.setup_complete success anonymous",
		"admin.sign_in success admin",
		"admin.sign_in failure anonymous",
		"platform_audit.list success admin",
		"platform_audit.list success admin",
	}
	if got := f.events(t); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Append-only for the administration role.
	for _, stmt := range []string{
		`UPDATE platform_admin_audit_events SET reason = 'changed reason text'`,
		`DELETE FROM platform_admin_audit_events`,
		`TRUNCATE platform_admin_audit_events`,
	} {
		if _, err := f.db.Pool().Exec(f.ctx, stmt); err == nil {
			t.Errorf("sms_admin ran %q", stmt)
		}
	}
	// A failure to record the read refuses it (fail closed): a cancelled context cannot write.
	cancelled, cancel := context.WithCancel(f.ctx)
	cancel()
	if _, _, err := f.svc.ListAudit(cancelled, g.Principal, AuditFilter{Action: ActionSignOut}); err == nil {
		t.Fatal("ListAudit() returned records without recording the read")
	}
}

func TestIntegrationPasswordChangeAndOwnSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	other := f.signIn(t, sa)
	g := f.signIn(t, sa)
	list, err := f.svc.ListOwnSessions(f.ctx, g.Principal)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListOwnSessions() = %d, %v", len(list), err)
	}
	p := f.stepUp(t, sa, g)
	if err := f.svc.ChangePassword(f.ctx, p, "wrong current pass", "a brand new passphrase", testReason); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("ChangePassword(wrong current) = %v", err)
	}
	if err := f.svc.ChangePassword(f.ctx, p, testPassword, "a brand new passphrase", testReason); err != nil {
		t.Fatal(err)
	}
	// The other session is revoked; the current one stays.
	if _, err := f.svc.Authenticate(f.ctx, other.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate(other session) = %v", err)
	}
	if _, err := f.svc.Authenticate(f.ctx, g.Token); err != nil {
		t.Fatalf("Authenticate(current session) = %v", err)
	}
	if _, err := f.svc.SignIn(f.ctx, sa.email, "a brand new passphrase"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RevokeOwnSession(f.ctx, g.Principal, g.Principal.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RevokeOwnSession(f.ctx, g.Principal, g.Principal.SessionID); err == nil {
		t.Fatal("RevokeOwnSession() of a revoked session succeeded")
	}
}

func TestIntegrationMFARekey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	// Rotate: version 2 is current, version 1 (the fixture's key) is a previous key.
	newKey := randomKeyHex(t)
	ring, err := ParseMFAKeyRing(newKey, 2, "1:"+f.keyHex)
	if err != nil {
		t.Fatal(err)
	}
	svc := f.newService(t, ring)
	n, err := svc.Rekey(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("Rekey() = %d, %v", n, err)
	}
	if n, err := svc.Rekey(f.ctx); err != nil || n != 0 {
		t.Fatalf("Rekey() again = %d, %v", n, err)
	}
	// Signing in works with the new key alone.
	only, err := ParseMFAKeyRing(newKey, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	f2 := f
	f2.svc = f.newService(t, only)
	f2.signIn(t, sa)
	// Without the right key, the second factor fails closed.
	wrong, _ := ParseMFAKeyRing(randomKeyHex(t), 2, "")
	f3 := f
	f3.svc = f.newService(t, wrong)
	pre, err := f3.svc.SignIn(f.ctx, sa.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f3.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{TOTPCode: f.code(sa)}); err == nil {
		t.Fatal("CompleteSignIn() with the wrong key succeeded")
	}
}
