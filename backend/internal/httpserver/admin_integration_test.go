//go:build integration

package httpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // G505: TOTP is HMAC-SHA-1 by the approved design (G8-27, RFC 6238).
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/observability"
)

const adminTestPassword = "correct horse battery staple"

type adminTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *adminTestClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *adminTestClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// adminHTTPFixture is the admin router over a real admin service and database.
type adminHTTPFixture struct {
	ctx       context.Context
	router    http.Handler
	clock     *adminTestClock
	bootstrap *database.DB
	app       *database.DB // sms_app, for the customer side of sender ID requests (pull request 8.5a)
}

func newAdminHTTPFixture(t *testing.T) adminHTTPFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	open := func(role, name string, check database.Option) *database.DB {
		db, err := database.Open(ctx, dbtest.RoleConfig(t, roles.Admin, role), name, check)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		return db
	}
	db := open(dbroles.Admin, "sms-admin-http-test", database.RequireAdministrationRole())
	review := open(dbroles.AdminReview, "sms-admin-http-test-review", database.RequireReviewRole())
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	keys, err := admin.ParseMFAKeyRing(hex.EncodeToString(key), 1, "")
	if err != nil {
		t.Fatal(err)
	}
	clk := &adminTestClock{now: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}
	svc, err := admin.NewService(db, keys, admin.WithClock(clk.Now), admin.WithReviewDB(review),
		admin.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err != nil {
		t.Fatal(err)
	}
	readiness := &Readiness{}
	readiness.SetReady(true)
	router := NewAdminRouter(AdminRouterDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Metrics: observability.NewMetrics(), Readiness: readiness, Database: db, Admin: svc, Origin: testAdminOrigin,
		Environment: "test"})
	app, err := database.Open(ctx, roles.App, "sms-admin-http-test-app", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return adminHTTPFixture{ctx: ctx, router: router, clock: clk, app: app,
		bootstrap: open(dbroles.AdminBootstrap, "sms-admin-http-test-bootstrap", database.RequireBootstrapRole())}
}

// adminClient keeps one administrator's session cookie and CSRF token, like the admin application.
type adminClient struct {
	t      *testing.T
	f      adminHTTPFixture
	cookie string
	csrf   string
	extra  http.Header
	secret []byte // the TOTP secret, known only to the administrator
}

func (f adminHTTPFixture) client(t *testing.T) *adminClient { return &adminClient{t: t, f: f} }

// do sends one request and returns the status and body. It updates the session cookie and the CSRF
// token from the response, as a browser and the admin application would.
func (c *adminClient) do(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequestWithContext(c.f.ctx, method, path, rd)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		r.Header.Set("Origin", testAdminOrigin)
		if c.csrf != "" {
			r.Header.Set("X-CSRF-Token", c.csrf)
		}
	}
	if c.cookie != "" {
		r.Header.Set("Cookie", AdminSessionCookie+"="+c.cookie)
	}
	for k, v := range c.extra {
		r.Header[k] = v
	}
	rec := httptest.NewRecorder()
	c.f.router.ServeHTTP(rec, r)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == AdminSessionCookie {
			c.cookie = ck.Value
			if ck.MaxAge < 0 {
				c.cookie = ""
			}
		}
	}
	var s struct {
		CSRFToken string `json:"csrf_token"`
		Session   *struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"session"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &s) == nil {
		switch {
		case s.CSRFToken != "":
			c.csrf = s.CSRFToken
		case s.Session != nil && s.Session.CSRFToken != "":
			c.csrf = s.Session.CSRFToken
		}
	}
	return rec.Code, rec.Body.Bytes()
}

// mustDo is do that fails the test unless the status is want.
func (c *adminClient) mustDo(want int, method, path string, body any) []byte {
	c.t.Helper()
	code, b := c.do(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s = %d %s, want %d", method, path, code, b, want)
	}
	return b
}

// code returns a TOTP code (RFC 6238: HMAC-SHA-1, 6 digits, 30 s) for a new time step: the clock moves
// on 30 seconds first, so every code is accepted once.
func (c *adminClient) code() string {
	c.f.clock.Advance(30 * time.Second)
	mac := hmac.New(sha1.New, c.secret)
	_ = binary.Write(mac, binary.BigEndian, uint64(c.f.clock.Now().Unix()/30)) //nolint:gosec // G115: the test clock is after 1970; writes to a hash never fail
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// setUp completes a setup link through the API and returns the new administrator's client, signed out.
func (f adminHTTPFixture) setUp(t *testing.T, token string) (*adminClient, string) {
	t.Helper()
	c := f.client(t)
	var start adminapi.SetupStart
	if err := json.Unmarshal(c.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/setup/start",
		adminapi.SetupTokenRequest{Token: token}), &start); err != nil {
		t.Fatal(err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(start.Enrolment.Secret, "="))
	if err != nil {
		t.Fatal(err)
	}
	c.secret = secret
	var codes adminapi.RecoveryCodes
	if err := json.Unmarshal(c.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/setup/completion",
		adminapi.CompleteSetupRequest{Token: token, Password: adminTestPassword, TotpCode: c.code()}), &codes); err != nil {
		t.Fatal(err)
	}
	if len(codes.RecoveryCodes) != 10 {
		t.Fatalf("setup returned %d recovery codes, want 10", len(codes.RecoveryCodes))
	}
	return c, start.Email
}

// signIn signs c in with the password only (a pre-MFA session).
func (c *adminClient) signIn(email string) {
	c.t.Helper()
	c.mustDo(http.StatusCreated, http.MethodPost, "/admin/v1/session", adminapi.SignInRequest{Email: email, Password: adminTestPassword})
}

// signInFully signs c in with the password and a TOTP code, then opens the fresh-MFA window.
func (c *adminClient) signInFully(email string) {
	c.t.Helper()
	c.signIn(email)
	code := c.code()
	c.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/second-factor", adminapi.SecondFactorRequest{TotpCode: &code})
	c.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: c.code()})
}

// firstSuperAdmin bootstraps, sets up and fully signs in the first Super Admin.
func (f adminHTTPFixture) firstSuperAdmin(t *testing.T) (*adminClient, string) {
	t.Helper()
	link, err := admin.Bootstrap(f.ctx, f.bootstrap, admin.BootstrapInput{Email: "root@admin.example.invalid"}, f.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, email := f.setUp(t, link.Token)
	c.signInFully(email)
	return c, email
}

// invite has the Super Admin sa invite an administrator of role through the API and sets it up.
func (f adminHTTPFixture) invite(t *testing.T, sa *adminClient, email string, role adminapi.AdminRole) *adminClient {
	t.Helper()
	var inv adminapi.Invitation
	if err := json.Unmarshal(sa.mustDo(http.StatusCreated, http.MethodPost, "/admin/v1/admin-users",
		adminapi.InviteRequest{Email: email, Role: role, Reason: "ticket OPS-1: synthetic invitation"}), &inv); err != nil {
		t.Fatal(err)
	}
	c, _ := f.setUp(t, inv.SetupLink.Token)
	return c
}

// The whole administrator life cycle through HTTP: bootstrap, setup link, sign-in with the second
// factor, session cookie and CSRF, step-up, invitation, the audit and sign-out (DG-2, DG-3, DG-4, DG-8).
func TestIntegrationAdminHTTPLifecycle(t *testing.T) {
	f := newAdminHTTPFixture(t)
	link, err := admin.Bootstrap(f.ctx, f.bootstrap, admin.BootstrapInput{Email: "root@admin.example.invalid"}, f.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	sa, email := f.setUp(t, link.Token)
	// The link is single use.
	if code, _ := f.client(t).do(http.MethodPost, "/admin/v1/setup/start", adminapi.SetupTokenRequest{Token: link.Token}); code < 400 || code >= 500 {
		t.Errorf("used setup link = %d, want a 4xx refusal", code)
	}

	// Sign-in: a wrong password is refused uniformly; the right one gives a pre-MFA session in a
	// __Host- cookie that is Secure, HttpOnly and SameSite=Strict.
	if code, b := sa.do(http.MethodPost, "/admin/v1/session", adminapi.SignInRequest{Email: email, Password: "wrong password!"}); code != http.StatusUnauthorized ||
		problemType(t, b) != "invalid-credentials" {
		t.Errorf("wrong password = %d %s", code, b)
	}
	r := httptest.NewRequestWithContext(f.ctx, http.MethodPost, "/admin/v1/session",
		strings.NewReader(`{"email":"root@admin.example.invalid","password":"`+adminTestPassword+`"}`))
	r.Header.Set("Origin", testAdminOrigin)
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, r)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	setCookie := rec.Header().Get("Set-Cookie")
	for _, attr := range []string{AdminSessionCookie + "=", "Path=/", "Secure", "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(setCookie, attr) {
			t.Errorf("Set-Cookie %q lacks %q", setCookie, attr)
		}
	}
	if strings.Contains(setCookie, "Domain=") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Set-Cookie %q, Cache-Control %q", setCookie, rec.Header().Get("Cache-Control"))
	}

	sa.signIn(email)
	var s adminapi.Session
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/session", nil), &s); err != nil {
		t.Fatal(err)
	}
	if s.Stage != adminapi.PreMfa || s.Role != adminapi.SuperAdmin || s.Environment != adminapi.Test {
		t.Errorf("pre-MFA session = %+v", s)
	}
	// A pre-MFA session cannot use a full-session endpoint.
	if code, b := sa.do(http.MethodGet, "/admin/v1/admin-users", nil); code != http.StatusForbidden || problemType(t, b) != "mfa-required" {
		t.Errorf("admin-users with a pre-MFA session = %d %s", code, b)
	}
	code := sa.code()
	sa.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/second-factor", adminapi.SecondFactorRequest{TotpCode: &code})
	// A replayed code is refused (G8-28).
	if c, b := sa.do(http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: code}); c != http.StatusUnprocessableEntity {
		t.Errorf("replayed code = %d %s", c, b)
	}

	// Step-up is required for an invitation, then the invitation works.
	f.clock.Advance(admin.FreshMFAWindow)
	if c, b := sa.do(http.MethodPost, "/admin/v1/admin-users", adminapi.InviteRequest{Email: "ops@admin.example.invalid",
		Role: adminapi.Operations, Reason: "ticket OPS-1: synthetic invitation"}); c != http.StatusForbidden || problemType(t, b) != "step-up-required" {
		t.Errorf("invitation without step-up = %d %s", c, b)
	}
	// Without the CSRF token, a state-changing request is refused before anything else.
	saved := sa.csrf
	sa.csrf = ""
	if c, b := sa.do(http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: sa.code()}); c != http.StatusForbidden ||
		problemType(t, b) != "csrf-token-invalid" {
		t.Errorf("step-up without CSRF = %d %s", c, b)
	}
	sa.csrf = saved
	sa.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: sa.code()})
	ops := f.invite(t, sa, "ops@admin.example.invalid", adminapi.Operations)
	ops.signInFully("ops@admin.example.invalid")

	var users adminapi.AdminUserList
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/admin-users", nil), &users); err != nil {
		t.Fatal(err)
	}
	if len(users.Data) != 2 {
		t.Errorf("admin users = %d, want 2", len(users.Data))
	}
	var events adminapi.AuditEventList
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/platform-audit-events?limit=100", nil), &events); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range events.Data {
		seen[e.Action] = true
	}
	for _, a := range []string{"admin.bootstrap", "admin.setup_complete", "admin.invite", "admin.step_up"} {
		if !seen[a] {
			t.Errorf("platform audit lacks %s (has %v)", a, seen)
		}
	}

	// Sign-out ends the session and clears the cookie; the old cookie no longer works.
	old := sa.cookie
	sa.mustDo(http.StatusNoContent, http.MethodDelete, "/admin/v1/session", nil)
	if sa.cookie != "" {
		t.Error("sign-out did not clear the cookie")
	}
	sa.cookie = old
	if c, _ := sa.do(http.MethodGet, "/admin/v1/session", nil); c != http.StatusUnauthorized {
		t.Errorf("session after sign-out = %d", c)
	}
}

// Every operation of the contract, for every kind of caller: no session, client portal credentials, a
// pre-MFA session, and a full session of each admin role. The expected answer follows from the
// operation's access rule and the approved permission matrix (DG-1).
func TestIntegrationAdminAuthorizationMatrix(t *testing.T) {
	f := newAdminHTTPFixture(t)
	sa, _ := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", adminapi.Operations)
	ops.signInFully("ops@admin.example.invalid")
	fin := f.invite(t, sa, "finance@admin.example.invalid", adminapi.Finance)
	fin.signInFully("finance@admin.example.invalid")
	pre := f.invite(t, sa, "pre@admin.example.invalid", adminapi.Operations)
	pre.signIn("pre@admin.example.invalid")

	anonymous := f.client(t)
	portalCookie := f.client(t)
	portalCookie.extra = http.Header{"Cookie": {"sms_session=synthetic-portal-session"}}
	apiKey := f.client(t)
	apiKey.extra = http.Header{"Authorization": {"Bearer smsk_synthetic_not_a_key"}}

	contract := readAdminContract(t)
	target := "0190f7e2-0000-7000-8000-000000000001" // an id that names no administrator or session
	checked := 0
	for id, op := range contract {
		if op.stage == stageNone || id == "signOut" {
			continue // public operations are covered by the life cycle test; sign-out would end the session
		}
		checked++
		path := strings.NewReplacer("{admin_user_id}", target, "{session_id}", target, "{organization_id}", target,
			"{api_key_id}", target, "{operation}", "submit", "{audit_event_id}", target, "{security_event_id}", target,
			"{request_id}", target, "{authorization_id}", target).Replace(op.path)
		if id == "listSecurityEvents" {
			path += "?from=2026-12-10T00:00:00Z&before=2026-12-11T00:00:00Z" // a required time range
		}
		var body any
		if op.method != http.MethodGet && op.method != http.MethodDelete {
			body = map[string]any{}
		}
		for _, c := range []struct {
			name   string
			client *adminClient
		}{{"no session", anonymous}, {"client portal cookie", portalCookie}, {"API key", apiKey}} {
			if code, _ := c.client.do(op.method, path, body); code != http.StatusUnauthorized {
				t.Errorf("%s with %s = %d, want 401", id, c.name, code)
			}
		}
		// A pre-MFA session reaches only its own stage's operations.
		code, b := pre.do(op.method, path, body)
		switch op.stage {
		case stageFull:
			if code != http.StatusForbidden || problemType(t, b) != "mfa-required" {
				t.Errorf("%s with a pre-MFA session = %d %s, want 403 mfa-required", id, code, b)
			}
		default:
			if code == http.StatusUnauthorized || code == http.StatusForbidden || code >= 500 {
				t.Errorf("%s with a pre-MFA session = %d %s", id, code, b)
			}
		}
		for _, r := range []struct {
			role   admin.Role
			client *adminClient
		}{{admin.RoleSuperAdmin, sa}, {admin.RoleOperations, ops}, {admin.RoleFinance, fin}} {
			code, b := r.client.do(op.method, path, body)
			switch {
			case op.stage == stagePreMFA:
				if code != http.StatusConflict {
					t.Errorf("%s as %s (full session) = %d %s, want 409", id, r.role, code, b)
				}
			case op.permission == admin.PermSelf || admin.Can(r.role, op.permission):
				if code == http.StatusUnauthorized || code == http.StatusForbidden || code >= 500 {
					t.Errorf("%s as %s = %d %s, want it allowed", id, r.role, code, b)
				}
			default:
				if code != http.StatusForbidden || problemType(t, b) != "forbidden" {
					t.Errorf("%s as %s = %d %s, want 403 forbidden", id, r.role, code, b)
				}
			}
		}
	}
	if want := len(adminOperations) - 4; checked != want { // three public operations and sign-out
		t.Errorf("checked %d operations, want %d", checked, want)
	}
}
