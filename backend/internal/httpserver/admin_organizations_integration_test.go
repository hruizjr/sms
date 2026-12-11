//go:build integration

package httpserver

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/adminapi"
)

// Organizations, rate limits and quotas through HTTP (Phase 4 Group 8, pull request 8.3): creation, the
// status changes with fresh MFA and a reason, validation errors, the registry list and the limits pages.
func TestIntegrationAdminOrganizationsHTTP(t *testing.T) {
	f := newAdminHTTPFixture(t)
	sa, _ := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", adminapi.Operations)
	ops.signInFully("ops@admin.example.invalid")
	const reason = "ticket OPS-2: synthetic organization change"

	// Validation: the display name, the list parameters.
	code, b := ops.do(http.MethodPost, "/admin/v1/organizations", adminapi.CreateOrganizationRequest{DisplayName: "bad\x07name"})
	if code != http.StatusBadRequest || problemType(t, b) != "validation-error" {
		t.Fatalf("create(control character) = %d %s", code, b)
	}
	for _, q := range []string{"?status=closed", "?limit=0", "?limit=101", "?cursor=zz"} {
		if code, b := ops.do(http.MethodGet, "/admin/v1/organizations"+q, nil); code != http.StatusBadRequest {
			t.Errorf("list%s = %d %s, want 400", q, code, b)
		}
	}

	var org adminapi.Organization
	if err := json.Unmarshal(ops.mustDo(http.StatusCreated, http.MethodPost, "/admin/v1/organizations",
		adminapi.CreateOrganizationRequest{DisplayName: "Example Retail Co"}), &org); err != nil {
		t.Fatal(err)
	}
	if org.Status != adminapi.OrganizationStatusPending || org.DisplayName != "Example Retail Co" {
		t.Fatalf("created %+v", org)
	}
	base := "/admin/v1/organizations/" + org.Id.String()
	var list adminapi.OrganizationList
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/organizations?status=pending&q=retail", nil), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Data) != 1 || list.Data[0].Id != org.Id || list.NextCursor != nil {
		t.Fatalf("list = %+v", list)
	}
	ops.mustDo(http.StatusOK, http.MethodGet, base, nil)
	ops.mustDo(http.StatusNotFound, http.MethodGet, "/admin/v1/organizations/0190f7e2-0000-7000-8000-000000000001", nil)

	// Status changes: a reason, the transition rules, then fresh MFA once the window has passed.
	if code, b := ops.do(http.MethodPost, base+"/activate", adminapi.ReasonRequest{Reason: "short"}); code != http.StatusBadRequest {
		t.Fatalf("activate(short reason) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPost, base+"/suspend", adminapi.ReasonRequest{Reason: reason}); code != http.StatusConflict || problemType(t, b) != "invalid-state" {
		t.Fatalf("suspend(pending) = %d %s", code, b)
	}
	var changed adminapi.Organization
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPost, base+"/activate", adminapi.ReasonRequest{Reason: reason}), &changed); err != nil {
		t.Fatal(err)
	}
	if changed.Status != adminapi.OrganizationStatusActive {
		t.Fatalf("activated %+v", changed)
	}
	f.clock.Advance(6 * time.Minute)
	if code, b := ops.do(http.MethodPost, base+"/suspend", adminapi.ReasonRequest{Reason: reason}); code != http.StatusForbidden || problemType(t, b) != "step-up-required" {
		t.Fatalf("suspend(stale MFA) = %d %s", code, b)
	}
	ops.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: ops.code()})
	ops.mustDo(http.StatusOK, http.MethodPost, base+"/suspend", adminapi.ReasonRequest{Reason: reason})
	ops.mustDo(http.StatusOK, http.MethodPost, base+"/reactivate", adminapi.ReasonRequest{Reason: reason})

	// Rate limits: defaults, an override, an invalid policy, an unknown key, a reset.
	var limits adminapi.OrganizationRateLimits
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, base+"/rate-limits", nil), &limits); err != nil {
		t.Fatal(err)
	}
	if len(limits.Organization) != 2 || limits.Organization[0].Operation != adminapi.Submit || !limits.Organization[0].IsDefault ||
		len(limits.ApiKeys) != 0 {
		t.Fatalf("rate limits = %+v", limits)
	}
	if code, b := ops.do(http.MethodPut, base+"/rate-limits/submit", adminapi.RateLimitRequest{RequestsPerSecond: 0, Capacity: 10, Reason: reason}); code != http.StatusBadRequest {
		t.Fatalf("set(invalid) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPut, base+"/rate-limits/write", adminapi.RateLimitRequest{RequestsPerSecond: 5, Capacity: 10, Reason: reason}); code != http.StatusBadRequest {
		t.Fatalf("set(unknown operation) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPut, base+"/api-keys/0190f7e2-0000-7000-8000-000000000001/rate-limits/read",
		adminapi.RateLimitRequest{RequestsPerSecond: 5, Capacity: 10, Reason: reason}); code != http.StatusNotFound {
		t.Fatalf("set(unknown key) = %d %s", code, b)
	}
	var change adminapi.RateLimitChange
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPut, base+"/rate-limits/submit",
		adminapi.RateLimitRequest{RequestsPerSecond: 50, Capacity: 200, Reason: reason}), &change); err != nil {
		t.Fatal(err)
	}
	if !change.Changed || !change.Previous.IsDefault || change.Current.IsDefault || change.Current.RequestsPerSecond != 50 {
		t.Fatalf("set = %+v", change)
	}
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPost, base+"/rate-limits/submit/reset", adminapi.ReasonRequest{Reason: reason}), &change); err != nil {
		t.Fatal(err)
	}
	if !change.Changed || !change.Current.IsDefault {
		t.Fatalf("reset = %+v", change)
	}

	// Quotas: none, then a full replacement, an out-of-range value refused.
	var q adminapi.OrganizationQuotas
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, base+"/quotas", nil), &q); err != nil {
		t.Fatal(err)
	}
	if q.Quotas.DailyMessages != nil || q.Today.Messages != 0 || q.Today.PeriodStart.String() != "2026-12-10" || q.ThisMonth.PeriodStart.String() != "2026-12-01" {
		t.Fatalf("quotas = %+v", q)
	}
	zero := int64(0)
	if code, b := ops.do(http.MethodPut, base+"/quotas", adminapi.QuotasRequest{DailyMessages: &zero, Reason: reason}); code != http.StatusBadRequest {
		t.Fatalf("set quotas(zero) = %d %s", code, b)
	}
	daily := int64(1000)
	var qc adminapi.QuotaChange
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPut, base+"/quotas", adminapi.QuotasRequest{DailyMessages: &daily, Reason: reason}), &qc); err != nil {
		t.Fatal(err)
	}
	if !qc.Changed || qc.Current.DailyMessages == nil || *qc.Current.DailyMessages != 1000 || qc.Previous.DailyMessages != nil {
		t.Fatalf("quota change = %+v", qc)
	}

	// The platform audit shows each change, filterable by organization.
	var events adminapi.AuditEventList
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/platform-audit-events?target_tenant_id="+org.Id.String(), nil), &events); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range events.Data {
		seen[e.Action+" "+string(e.Outcome)]++
	}
	for action, n := range map[string]int{"tenant.create success": 1, "tenant.activate success": 1, "tenant.suspend success": 1,
		"tenant.reactivate success": 1, "tenant.suspend denied": 1, "rate_limit.update success": 1, "rate_limit.reset success": 1,
		"quota.update success": 1, "tenant_data.read success": 2} {
		if seen[action] != n {
			t.Errorf("%d %q records, want %d (all: %v)", seen[action], action, n, seen)
		}
	}
}
