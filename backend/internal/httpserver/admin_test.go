package httpserver

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/observability"
)

const testAdminOrigin = "https://admin.example.invalid"

// contractOperation is what the admin contract declares for one operation.
type contractOperation struct {
	method, path string
	adminOperation
}

// readAdminContract reads operationId, x-required-permission, x-session-stage and
// x-step-up-required of every operation of contracts/openapi/admin-api-v1.yaml. The file's layout is
// regular (paths at two spaces, methods at four, operation fields at six), so a line scanner is enough
// and no YAML dependency is needed.
func readAdminContract(t *testing.T) map[string]contractOperation {
	t.Helper()
	f, err := os.Open("../../../contracts/openapi/admin-api-v1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }() // read-only
	ops := map[string]contractOperation{}
	var path, method, id string
	var cur contractOperation
	flush := func() {
		if id != "" {
			if cur.stage == "" {
				cur.stage = stageFull
				if cur.permission == admin.PermPublic {
					cur.stage = stageNone
				}
			}
			cur.method, cur.path = method, path
			ops[id] = cur
		}
		id, cur = "", contractOperation{}
	}
	inPaths := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "paths:":
			inPaths = true
		case inPaths && line != "" && !strings.HasPrefix(line, " "):
			flush()
			inPaths = false
		case !inPaths:
		case strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":"):
			flush()
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		case len(line) > 4 && strings.HasPrefix(line, "    ") && line[4] != ' ' && strings.HasSuffix(line, ":"):
			flush()
			method = strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(line), ":"))
		case strings.HasPrefix(line, "      operationId: "):
			id = strings.TrimPrefix(line, "      operationId: ")
		case strings.HasPrefix(line, "      x-required-permission: "):
			cur.permission = admin.Permission(strings.TrimPrefix(line, "      x-required-permission: "))
		case strings.HasPrefix(line, "      x-session-stage: "):
			cur.stage = strings.TrimPrefix(line, "      x-session-stage: ")
		case line == "      x-step-up-required: true":
			cur.stepUp = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	flush()
	return ops
}

// Every contract operation declares a known permission, and the server's access table is exactly the
// contract's (DG-1.6). Every G8-37 action of this pull request is marked x-step-up-required.
func TestAdminOperationsMatchContract(t *testing.T) {
	t.Parallel()
	contract := readAdminContract(t)
	if len(contract) != len(adminOperations) {
		t.Errorf("contract has %d operations, the server %d", len(contract), len(adminOperations))
	}
	for id, c := range contract {
		if c.permission != admin.PermSelf && c.permission != admin.PermPublic && !slices.Contains(admin.Permissions, c.permission) {
			t.Errorf("%s: x-required-permission %q is not an AdminPermission", id, c.permission)
		}
		if got, ok := adminOperations[id]; !ok || got != c.adminOperation {
			t.Errorf("%s: server rule %+v, contract %+v", id, got, c.adminOperation)
		}
	}
	stepUp := []string{"changeOwnPassword", "regenerateRecoveryCodes", "inviteAdminUser", "changeAdminUserRole",
		"disableAdminUser", "enableAdminUser", "resetAdminUserMfa", "resetAdminUserCredentials",
		"revokeAdminUserInvitation", "revokeAdminUserSessions",
		// Pull request 8.3: organization status changes, rate-limit and quota changes (G8-37).
		"activateOrganization", "suspendOrganization", "reactivateOrganization", "setOrganizationRateLimit",
		"resetOrganizationRateLimit", "setApiKeyRateLimit", "resetApiKeyRateLimit", "setOrganizationQuotas",
		// Pull request 8.4: the source-address reveals (G8-76, TD-11, TD-14).
		"revealSecurityEventSourceIp", "revealPlatformAuditSourceIp",
		// Pull request 8.5a: the sender ID decisions (G8-62).
		"approveSenderIdRequest", "rejectSenderIdRequest", "suspendSenderId", "reinstateSenderId", "revokeSenderId",
		// Pull request 8.5b: the sharing authorizations (G8-69, TD-3).
		"recordSenderIdSharing", "renewSenderIdSharing", "endSenderIdSharing", "abandonSenderIdSharing"}
	for id, op := range adminOperations {
		if op.stepUp != slices.Contains(stepUp, id) {
			t.Errorf("%s: x-step-up-required = %v", id, op.stepUp)
		}
	}
}

// fakeAdmin authenticates one token as a full Super Admin session; every other call is refused.
type fakeAdmin struct {
	AdminService
	authorized []admin.Permission
}

func (f *fakeAdmin) Authenticate(_ context.Context, token string) (admin.Principal, error) {
	if token != "good" {
		return admin.Principal{}, admin.ErrSessionInvalid
	}
	return admin.Principal{Role: admin.RoleSuperAdmin, CSRFToken: "csrf-ok"}, nil
}

func (f *fakeAdmin) Authorize(_ context.Context, _ admin.Principal, perm admin.Permission) error {
	f.authorized = append(f.authorized, perm)
	return admin.ErrForbidden
}

func newTestAdminRouter() (http.Handler, *fakeAdmin) {
	svc := &fakeAdmin{}
	var buf safeBuffer
	readiness := &Readiness{}
	readiness.SetReady(true)
	return NewAdminRouter(AdminRouterDeps{Logger: testLogger(&buf), Metrics: observability.NewMetrics(), Readiness: readiness,
		Database: &fakePinger{}, NewRequestID: func() string { return "req-test" }, Admin: svc, Origin: testAdminOrigin, Environment: "test"}), svc
}

func adminRequest(method, target, origin, cookie, csrf string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != "" {
		r.Header.Set("Cookie", AdminSessionCookie+"="+cookie)
	}
	if csrf != "" {
		r.Header.Set("X-CSRF-Token", csrf)
	}
	return r
}

func TestAdminRequestProtections(t *testing.T) {
	t.Parallel()
	h, svc := newTestAdminRouter()
	cases := []struct {
		name                         string
		method, target               string
		origin, cookie, csrf, wantTy string
		status                       int
	}{
		{"sign-in without Origin", http.MethodPost, "/admin/v1/session", "", "", "", "origin-not-allowed", 403},
		{"sign-in from another origin", http.MethodPost, "/admin/v1/session", "https://portal.example.invalid", "", "", "origin-not-allowed", 403},
		{"setup from another origin", http.MethodPost, "/admin/v1/setup/start", "null", "", "", "origin-not-allowed", 403},
		{"read without a session", http.MethodGet, "/admin/v1/admin-users", "", "", "", "unauthenticated", 401},
		{"read with a bad session", http.MethodGet, "/admin/v1/admin-users", "", "bad", "", "unauthenticated", 401},
		{"write without CSRF", http.MethodPost, "/admin/v1/admin-users", testAdminOrigin, "good", "", "csrf-token-invalid", 403},
		{"write with a wrong CSRF", http.MethodPost, "/admin/v1/admin-users", testAdminOrigin, "good", "csrf-bad", "csrf-token-invalid", 403},
		{"write with CSRF but no Origin", http.MethodPost, "/admin/v1/admin-users", "", "good", "csrf-ok", "origin-not-allowed", 403},
		{"write reaching the permission check", http.MethodPost, "/admin/v1/admin-users", testAdminOrigin, "good", "csrf-ok", "forbidden", 403},
		{"read reaching the permission check", http.MethodGet, "/admin/v1/platform-audit-events", "", "good", "", "forbidden", 403},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, adminRequest(tc.method, tc.target, tc.origin, tc.cookie, tc.csrf))
		p := decodeProblem(t, rec, rec.Body.Bytes())
		if rec.Code != tc.status || p.Type != problemTypeBase+tc.wantTy {
			t.Errorf("%s: %d %s, want %d %s", tc.name, rec.Code, p.Type, tc.status, tc.wantTy)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s: Access-Control-Allow-Origin = %q", tc.name, got)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control = %q", tc.name, rec.Header().Get("Cache-Control"))
		}
	}
	if want := []admin.Permission{admin.PermAdminUsersManage, admin.PermPlatformAuditRead}; !slices.Equal(svc.authorized, want) {
		t.Errorf("permission checks = %v, want %v", svc.authorized, want)
	}
	// No CORS preflight is ever granted.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, adminRequest(http.MethodOptions, "/admin/v1/session", "https://evil.example.invalid", "", ""))
	if rec.Code < 400 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("OPTIONS = %d, %v", rec.Code, rec.Header())
	}
}

// Each process serves only its own routes (G8-18): the admin router answers 404 for the client
// API's paths, and the client router answers 404 for /admin.
func TestRoutersDoNotServeEachOther(t *testing.T) {
	t.Parallel()
	adminRouter, _ := newTestAdminRouter()
	for _, target := range []string{"/v1/messages", "/portal/v1/session", "/portal/v1/messages", "/metrics"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := httptest.NewRecorder()
			adminRouter.ServeHTTP(rec, adminRequest(method, target, testAdminOrigin, "good", "csrf-ok"))
			if rec.Code != http.StatusNotFound {
				t.Errorf("admin router %s %s = %d, want 404", method, target, rec.Code)
			}
		}
	}
	deps, _ := testDeps(true)
	client := NewRouter(deps)
	for _, target := range []string{"/admin/v1/session", "/admin/v1/admin-users", "/admin/v1/platform-audit-events"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := httptest.NewRecorder()
			client.ServeHTTP(rec, adminRequest(method, target, testAdminOrigin, "good", "csrf-ok"))
			if rec.Code != http.StatusNotFound {
				t.Errorf("client router %s %s = %d, want 404", method, target, rec.Code)
			}
		}
	}
	rec := httptest.NewRecorder()
	adminRouter.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("admin /healthz = %d", rec.Code)
	}
}

func TestNewAdminRouterRequiresAValidEnvironment(t *testing.T) {
	t.Parallel()
	for _, env := range []string{"", "staging", "Production"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Environment %q: NewAdminRouter did not refuse it", env)
				}
			}()
			var buf safeBuffer
			NewAdminRouter(AdminRouterDeps{Logger: testLogger(&buf), Metrics: observability.NewMetrics(),
				Readiness: &Readiness{}, Database: &fakePinger{}, Admin: &fakeAdmin{}, Origin: testAdminOrigin,
				Environment: env})
		}()
	}
}
