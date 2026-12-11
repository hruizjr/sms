//go:build integration

package admin

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// tenantEvents returns "action outcome actor_type actor_id-is-null" for every record of one organization's
// audit log, oldest first.
func (f fixture) tenantEvents(t *testing.T, id [16]byte) []string {
	t.Helper()
	rows, err := f.super.Pool().Query(f.ctx, `SELECT action || ' ' || outcome || ' ' || actor_type || ' ' || (actor_id IS NULL)::text
		FROM security_audit_events WHERE tenant_id = $1 ORDER BY occurred_at, id`, uuid(id))
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func i64(v int64) *int64 { return &v }

func TestIntegrationOrganizationLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", RoleOperations)
	fin := f.invite(t, sa, "finance@admin.example.invalid", RoleFinance)
	og := f.signIn(t, ops)
	fg := f.signIn(t, fin)

	// Creation needs tenants:create but neither fresh MFA nor a reason (G8-37); Finance cannot create.
	if _, err := f.svc.CreateOrganization(f.ctx, fg.Principal, "Example Finance Org"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("CreateOrganization(finance) = %v", err)
	}
	if _, err := f.svc.CreateOrganization(f.ctx, og.Principal, "  "); !errors.Is(err, ErrInvalidDisplayName) {
		t.Fatalf("CreateOrganization(blank) = %v", err)
	}
	org, err := f.svc.CreateOrganization(f.ctx, og.Principal, "  Example Retail Co  ")
	if err != nil {
		t.Fatal(err)
	}
	if org.DisplayName != "Example Retail Co" || org.Status != string(tenancy.StatusPending) {
		t.Fatalf("created %+v", org)
	}
	other, err := f.svc.CreateOrganization(f.ctx, og.Principal, "Example Logistics Inc")
	if err != nil {
		t.Fatal(err)
	}

	// Finance reads the registry.
	got, err := f.svc.GetOrganization(f.ctx, fg.Principal, org.ID)
	if err != nil || got.ID != org.ID {
		t.Fatalf("GetOrganization(finance) = %+v, %v", got, err)
	}
	if _, err := f.svc.GetOrganization(f.ctx, fg.Principal, [16]byte{1}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetOrganization(unknown) = %v", err)
	}

	// Status changes need tenants:change_status, fresh MFA and a reason.
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, f.stepUp(t, fin, fg), org.ID, ActionTenantActivate, testReason); !errors.Is(err, ErrForbidden) {
		t.Fatalf("activate(finance) = %v", err)
	}
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, og.Principal, org.ID, ActionTenantActivate, testReason); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("activate(no fresh MFA) = %v", err)
	}
	p := f.stepUp(t, ops, og)
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, p, org.ID, ActionTenantActivate, "short"); !errors.Is(err, ErrInvalidReason) {
		t.Fatalf("activate(short reason) = %v", err)
	}
	// A pending organization cannot be suspended or reactivated; the refusal is recorded.
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, p, org.ID, ActionTenantSuspend, testReason); !errors.Is(err, ErrOrganizationState) {
		t.Fatalf("suspend(pending) = %v", err)
	}
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, p, [16]byte{1}, ActionTenantActivate, testReason); !errors.Is(err, ErrNotFound) {
		t.Fatalf("activate(unknown) = %v", err)
	}
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, p, org.ID, ActionTenantCreate, testReason); err == nil {
		t.Fatal("ChangeOrganizationStatus(create) accepted")
	}
	for _, step := range []struct {
		action Action
		want   tenancy.Status
	}{
		{ActionTenantActivate, tenancy.StatusActive},
		{ActionTenantSuspend, tenancy.StatusSuspended},
		{ActionTenantReactivate, tenancy.StatusActive},
	} {
		changed, err := f.svc.ChangeOrganizationStatus(f.ctx, p, org.ID, step.action, testReason)
		if err != nil || changed.Status != string(step.want) {
			t.Fatalf("%s = %+v, %v", step.action, changed, err)
		}
	}
	// Repeating a change is refused: an active organization cannot be activated or reactivated.
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, p, org.ID, ActionTenantReactivate, testReason); !errors.Is(err, ErrOrganizationState) {
		t.Fatalf("reactivate(active) = %v", err)
	}

	// The organization's own log shows the platform operator, never the administrator (G8-70).
	want := []string{
		"tenant.create success platform_operator true",
		"tenant.activate success platform_operator true",
		"tenant.suspend success platform_operator true",
		"tenant.reactivate success platform_operator true",
	}
	if got := f.tenantEvents(t, org.ID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("organization log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := f.tenantEvents(t, other.ID); len(got) != 1 {
		t.Errorf("other organization's log = %v", got)
	}
	// The platform audit records the administrator, the reason and the status change.
	var details, reason string
	var fresh bool
	if err := f.super.Pool().QueryRow(f.ctx, `SELECT details::text, reason, fresh_mfa FROM platform_admin_audit_events
		WHERE action = 'tenant.suspend' AND outcome = 'success' AND target_tenant_id = $1 AND actor_admin_id = $2`,
		uuid(org.ID), uuid(ops.id)).Scan(&details, &reason, &fresh); err != nil {
		t.Fatal(err)
	}
	if reason != testReason || !fresh || !strings.Contains(details, `"previous_status": "active"`) || !strings.Contains(details, `"new_status": "suspended"`) {
		t.Errorf("tenant.suspend record: %s, %q, fresh %v", details, reason, fresh)
	}
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'tenant.create'
		AND outcome = 'success' AND target_tenant_id IS NOT NULL AND fresh_mfa = false`); got != 2 {
		t.Errorf("%d tenant.create records, want 2", got)
	}
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE outcome = 'denied'
		AND action IN ('tenant.suspend', 'tenant.reactivate') AND target_tenant_id = $1`, uuid(org.ID)); got != 2 {
		t.Errorf("%d recorded status refusals, want 2", got)
	}

	// The registry list: newest first, filtered by status and name, paged by cursor. It is not audited.
	before := f.count(t, `SELECT count(*) FROM platform_admin_audit_events`)
	all, next, err := f.svc.ListOrganizations(f.ctx, fg.Principal, OrganizationFilter{Limit: 1})
	if err != nil || len(all) != 1 || next == "" || all[0].ID != other.ID {
		t.Fatalf("ListOrganizations(limit 1) = %+v, %q, %v", all, next, err)
	}
	page, next, err := f.svc.ListOrganizations(f.ctx, fg.Principal, OrganizationFilter{Limit: 1, Cursor: next})
	if err != nil || len(page) != 1 || page[0].ID != org.ID || next != "" {
		t.Fatalf("ListOrganizations(page 2) = %+v, %q, %v", page, next, err)
	}
	for _, c := range []struct {
		f    OrganizationFilter
		want int
	}{
		{OrganizationFilter{Status: "active"}, 1},
		{OrganizationFilter{Status: "pending"}, 1},
		{OrganizationFilter{Status: "suspended"}, 0},
		{OrganizationFilter{Query: "RETAIL"}, 1},
		{OrganizationFilter{Query: "example"}, 2},
		{OrganizationFilter{Query: "%"}, 0},
	} {
		got, _, err := f.svc.ListOrganizations(f.ctx, fg.Principal, c.f)
		if err != nil || len(got) != c.want {
			t.Errorf("ListOrganizations(%+v) = %d, %v; want %d", c.f, len(got), err, c.want)
		}
	}
	if _, _, err := f.svc.ListOrganizations(f.ctx, fg.Principal, OrganizationFilter{Status: "closed"}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("ListOrganizations(bad status) = %v", err)
	}
	if _, _, err := f.svc.ListOrganizations(f.ctx, fg.Principal, OrganizationFilter{Cursor: "zz"}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("ListOrganizations(bad cursor) = %v", err)
	}
	if after := f.count(t, `SELECT count(*) FROM platform_admin_audit_events`); after != before {
		t.Errorf("listing the registry wrote %d audit records", after-before)
	}
}

func TestIntegrationOrganizationLimitsAndQuotas(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", RoleOperations)
	fin := f.invite(t, sa, "finance@admin.example.invalid", RoleFinance)
	og := f.signIn(t, ops)
	fg := f.signIn(t, fin)
	org, err := f.svc.CreateOrganization(f.ctx, og.Principal, "Example Retail Co")
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.svc.CreateOrganization(f.ctx, og.Principal, "Example Logistics Inc")
	if err != nil {
		t.Fatal(err)
	}
	keys := apikey.NewService(f.super)
	key, _, err := keys.Create(f.ctx, tenancy.ID(org.ID), "billing system", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test")
	if err != nil {
		t.Fatal(err)
	}
	revoked, _, err := keys.Create(f.ctx, tenancy.ID(org.ID), "old system", []apikey.Scope{apikey.ScopeMessagesRead}, audit.System, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Revoke(f.ctx, tenancy.ID(org.ID), revoked.ID, audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	otherKey, _, err := keys.Create(f.ctx, tenancy.ID(other.ID), "other system", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test")
	if err != nil {
		t.Fatal(err)
	}

	// Finance has no rate_limits:read (G8-14).
	if _, err := f.svc.OrganizationRateLimits(f.ctx, fg.Principal, org.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("OrganizationRateLimits(finance) = %v", err)
	}
	// The read shows the defaults and the active keys only, and is recorded once per five minutes (DG-4.6).
	for range 2 {
		limits, err := f.svc.OrganizationRateLimits(f.ctx, og.Principal, org.ID)
		if err != nil {
			t.Fatal(err)
		}
		if p := limits.Organization[ratelimit.OperationSubmit]; p.Override || p.Policy != ratelimit.DefaultOrganization {
			t.Fatalf("organization submit policy = %+v", p)
		}
		if len(limits.APIKeys) != 1 || limits.APIKeys[0].ID != key.ID || limits.APIKeys[0].Label != "billing system" {
			t.Fatalf("API keys = %+v", limits.APIKeys)
		}
		if p := limits.APIKeys[0].Policies[ratelimit.OperationRead]; p.Policy != ratelimit.DefaultAPIKey {
			t.Fatalf("key read policy = %+v", p)
		}
	}
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'tenant_data.read'
		AND target_tenant_id = $1 AND details->>'data_area' = 'rate_limits'`, uuid(org.ID)); got != 1 {
		t.Errorf("%d recorded rate-limit reads, want 1", got)
	}
	if _, err := f.svc.OrganizationRateLimits(f.ctx, og.Principal, [16]byte{1}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("OrganizationRateLimits(unknown) = %v", err)
	}

	// Changes need fresh MFA and a reason; invalid policies are refused before anything is written.
	policy := ratelimit.Policy{RequestsPerSecond: 50, Capacity: 200}
	if _, err := f.svc.SetRateLimit(f.ctx, og.Principal, org.ID, nil, ratelimit.OperationSubmit, policy, testReason); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("SetRateLimit(no fresh MFA) = %v", err)
	}
	p := f.stepUp(t, ops, og)
	if _, err := f.svc.SetRateLimit(f.ctx, p, org.ID, nil, ratelimit.OperationSubmit, ratelimit.Policy{RequestsPerSecond: 0, Capacity: 10}, testReason); !errors.Is(err, ErrInvalidRateLimit) {
		t.Fatalf("SetRateLimit(invalid) = %v", err)
	}
	if _, err := f.svc.SetRateLimit(f.ctx, p, org.ID, nil, "write", policy, testReason); !errors.Is(err, ErrInvalidRateLimit) {
		t.Fatalf("SetRateLimit(unknown operation) = %v", err)
	}
	change, err := f.svc.SetRateLimit(f.ctx, p, org.ID, nil, ratelimit.OperationSubmit, policy, testReason)
	if err != nil || !change.Changed || change.Previous.Override || change.Current.Policy != policy || !change.Current.Override {
		t.Fatalf("SetRateLimit() = %+v, %v", change, err)
	}
	// The same policy again changes and records nothing.
	if change, err := f.svc.SetRateLimit(f.ctx, p, org.ID, nil, ratelimit.OperationSubmit, policy, testReason); err != nil || change.Changed {
		t.Fatalf("SetRateLimit(same) = %+v, %v", change, err)
	}
	keyID := key.ID
	if _, err := f.svc.SetRateLimit(f.ctx, p, org.ID, &keyID, ratelimit.OperationRead, ratelimit.Policy{RequestsPerSecond: 2, Capacity: 4}, testReason); err != nil {
		t.Fatal(err)
	}
	// A revoked key, or another organization's key, is not found (tenant isolation).
	for name, id := range map[string][16]byte{"revoked": revoked.ID, "other organization": otherKey.ID} {
		if _, err := f.svc.SetRateLimit(f.ctx, p, org.ID, &id, ratelimit.OperationRead, policy, testReason); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetRateLimit(%s key) = %v", name, err)
		}
	}
	otherLimits, err := f.svc.OrganizationRateLimits(f.ctx, og.Principal, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p := otherLimits.Organization[ratelimit.OperationSubmit]; p.Override {
		t.Errorf("the other organization's policy changed: %+v", p)
	}
	reset, err := f.svc.ResetRateLimit(f.ctx, p, org.ID, nil, ratelimit.OperationSubmit, testReason)
	if err != nil || !reset.Changed || reset.Current.Override || reset.Current.Policy != ratelimit.DefaultOrganization {
		t.Fatalf("ResetRateLimit() = %+v, %v", reset, err)
	}
	if reset, err := f.svc.ResetRateLimit(f.ctx, p, org.ID, nil, ratelimit.OperationSubmit, testReason); err != nil || reset.Changed {
		t.Fatalf("ResetRateLimit(no override) = %+v, %v", reset, err)
	}

	// Quotas: Finance reads them (quotas:read) but cannot change them.
	if _, err := f.svc.SetQuotas(f.ctx, f.stepUp(t, fin, fg), org.ID, usage.Quota{DailyMessages: i64(10)}, testReason); !errors.Is(err, ErrForbidden) {
		t.Fatalf("SetQuotas(finance) = %v", err)
	}
	if _, err := f.super.Pool().Exec(f.ctx, `INSERT INTO usage_counters (tenant_id, period, period_start, message_count, segment_count)
		VALUES ($1, 'day', '2026-12-10', 3, 5), ($1, 'day', '2026-12-09', 7, 7), ($1, 'month', '2026-12-01', 10, 12)`, uuid(org.ID)); err != nil {
		t.Fatal(err)
	}
	q, err := f.svc.OrganizationQuotas(f.ctx, fg.Principal, org.ID)
	if err != nil {
		t.Fatal(err)
	}
	if q.Quota.Limits() != nil || q.Today.Messages != 3 || q.Today.Segments != 5 || q.ThisMonth.Messages != 10 ||
		q.ThisMonth.Segments != 12 || q.Today.Start.Format("2006-01-02") != "2026-12-10" || q.ThisMonth.Start.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("OrganizationQuotas() = %+v", q)
	}
	if _, err := f.svc.SetQuotas(f.ctx, p, org.ID, usage.Quota{DailyMessages: i64(0)}, testReason); !errors.Is(err, ErrInvalidQuota) {
		t.Fatalf("SetQuotas(zero) = %v", err)
	}
	quota := usage.Quota{DailyMessages: i64(1000), MonthlySegments: i64(20000)}
	u, err := f.svc.SetQuotas(f.ctx, p, org.ID, quota, testReason)
	if err != nil || !u.Changed || u.Current.DailyMessages == nil || *u.Current.DailyMessages != 1000 || u.Current.MonthlyMessages != nil {
		t.Fatalf("SetQuotas() = %+v, %v", u, err)
	}
	if u, err := f.svc.SetQuotas(f.ctx, p, org.ID, quota, testReason); err != nil || u.Changed {
		t.Fatalf("SetQuotas(same) = %+v, %v", u, err)
	}
	// Full replacement: an absent quota is removed.
	if u, err := f.svc.SetQuotas(f.ctx, p, org.ID, usage.Quota{MonthlySegments: i64(20000)}, testReason); err != nil || !u.Changed || u.Current.DailyMessages != nil {
		t.Fatalf("SetQuotas(remove daily) = %+v, %v", u, err)
	}

	want := []string{
		"tenant.create success platform_operator true",
		"rate_limit.update success platform_operator true",
		"rate_limit.update success platform_operator true",
		"rate_limit.reset success platform_operator true",
		"quota.update success platform_operator true",
		"quota.update success platform_operator true",
	}
	var got []string
	for _, e := range f.tenantEvents(t, org.ID) {
		if !strings.HasPrefix(e, "api_key.") {
			got = append(got, e)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("organization log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for action, n := range map[string]int{"rate_limit.update": 2, "rate_limit.reset": 1, "quota.update": 2} {
		if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = $1 AND outcome = 'success'
			AND fresh_mfa AND reason = $2 AND target_tenant_id = $3`, action, testReason, uuid(org.ID)); got != n {
			t.Errorf("%d platform %s records, want %d", got, action, n)
		}
	}
	var details string
	if err := f.super.Pool().QueryRow(f.ctx, `SELECT details::text FROM platform_admin_audit_events
		WHERE action = 'rate_limit.update' AND target_id LIKE 'api_key:%'`).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(details, `"rate_limit_scope": "api_key"`) || !strings.Contains(details, `"requests_per_second": 2`) {
		t.Errorf("api key rate_limit.update details: %s", details)
	}
}

// The administration role reaches only what DG-6.2 grants it: no message contents, portal users, sessions,
// usage records, API key secrets or audit reads, and no other change to the registry.
func TestIntegrationAdminRoleTableAccess(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, stmt := range []string{
		`SELECT 1 FROM messages LIMIT 1`,
		`SELECT 1 FROM message_bodies LIMIT 1`,
		`SELECT 1 FROM blast_bodies LIMIT 1`,
		`SELECT 1 FROM portal_users LIMIT 1`,
		`SELECT 1 FROM portal_sessions LIMIT 1`,
		`SELECT 1 FROM message_usage LIMIT 1`,
		`SELECT 1 FROM security_audit_events LIMIT 1`,
		`SELECT secret_hash FROM api_keys LIMIT 1`,
		`SELECT 1 FROM billing_ledger_entries LIMIT 1`,
		`SELECT 1 FROM opt_outs LIMIT 1`,
		`SELECT 1 FROM webhook_endpoints LIMIT 1`,
		`UPDATE tenants SET display_name = 'renamed'`,
		`DELETE FROM tenants`,
		`TRUNCATE tenants`,
		`INSERT INTO tenants (id, display_name) VALUES (uuidv7(), 'chosen id')`,
		`UPDATE security_audit_events SET outcome = 'success'`,
		`DELETE FROM usage_counters`,
		`UPDATE usage_counters SET message_count = 0`,
	} {
		if _, err := f.db.Pool().Exec(f.ctx, stmt); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("sms_admin ran %q: %v", stmt, err)
		}
	}
	// Tenant-owned rows are visible only in the organization's context (RLS).
	sa := f.firstSuperAdmin(t)
	org, err := f.svc.CreateOrganization(f.ctx, f.signIn(t, sa).Principal, "Example Retail Co")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := apikey.NewService(f.super).Create(f.ctx, tenancy.ID(org.ID), "billing system", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.db.Pool().QueryRow(f.ctx, `SELECT count(*) FROM api_keys`).Scan(&n); err != nil || n != 0 {
		t.Errorf("api_keys outside an organization's context: %d rows, %v", n, err)
	}
}
