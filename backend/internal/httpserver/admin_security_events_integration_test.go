//go:build integration

package httpserver

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/adminapi"
)

// Platform security events and source-address reveals through HTTP (Phase 4 Group 8, pull request 8.4): the
// required time range and masked-prefix filter, masked addresses, the reveals with fresh MFA and a
// justification, and the role rules (TD-11, TD-14).
func TestIntegrationAdminSecurityEventsHTTP(t *testing.T) {
	f := newAdminHTTPFixture(t)
	sa, _ := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", adminapi.Operations)
	ops.signInFully("ops@admin.example.invalid")
	fin := f.invite(t, sa, "finance@admin.example.invalid", adminapi.Finance)
	fin.signInFully("finance@admin.example.invalid")
	const justification = "Investigating repeated failures (ticket SEC-12)."

	// An unknown-account admin sign-in is a platform security event (DG-5.1); httptest's client address is
	// 192.0.2.1.
	anon := f.client(t)
	anon.mustDo(http.StatusUnauthorized, http.MethodPost, "/admin/v1/session",
		adminapi.SignInRequest{Email: "nobody@admin.example.invalid", Password: adminTestPassword})

	now := time.Now().UTC()
	window := "from=" + url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339)) + "&before=" + url.QueryEscape(now.Add(time.Hour).Format(time.RFC3339))
	list := "/admin/v1/security-events?" + window

	// Validation: the required, bounded time range; the masked prefix; the page size; the action.
	for _, q := range []string{
		"",
		"?from=" + url.QueryEscape(now.Format(time.RFC3339)),
		"?from=" + url.QueryEscape(now.Add(-32*24*time.Hour).Format(time.RFC3339)) + "&before=" + url.QueryEscape(now.Format(time.RFC3339)),
		"?" + window + "&source_prefix=" + url.QueryEscape("192.0.2.1/32"),
		"?" + window + "&source_prefix=" + url.QueryEscape("192.0.2.7/24"),
		"?" + window + "&source_prefix=garbage-prefix",
		"?" + window + "&limit=101",
		"?" + window + "&action=portal.sign_out",
		"?" + window + "&cursor=zz",
	} {
		if code, b := ops.do(http.MethodGet, "/admin/v1/security-events"+q, nil); code != http.StatusBadRequest {
			t.Errorf("list%s = %d %s, want 400", q, code, b)
		}
	}
	// Finance has no access (G8-12).
	if code, b := fin.do(http.MethodGet, list, nil); code != http.StatusForbidden {
		t.Fatalf("list(finance) = %d %s", code, b)
	}

	var events adminapi.SecurityEventList
	body := ops.mustDo(http.StatusOK, http.MethodGet, list+"&action=admin.sign_in&source_prefix="+url.QueryEscape("192.0.2.0/24"), nil)
	if err := json.Unmarshal(body, &events); err != nil {
		t.Fatal(err)
	}
	if len(events.Data) != 1 {
		t.Fatalf("events = %s", body)
	}
	ev := events.Data[0]
	if ev.Action != "admin.sign_in" || ev.Outcome != adminapi.SecurityEventOutcomeFailure || ev.SourceIpMasked == nil ||
		*ev.SourceIpMasked != "192.0.2.0/24" || ev.UserAgentTruncated {
		t.Fatalf("event = %s", body)
	}
	// The list never contains the full address (G8-76).
	if strings.Contains(string(body), "192.0.2.1\"") || strings.Contains(string(body), "nobody@") {
		t.Fatalf("the list shows the full address or the address tried: %s", body)
	}

	// The reveal: a justification, fresh MFA, then the full address of that one event.
	reveal := "/admin/v1/security-events/" + ev.Id.String() + "/source-ip"
	code, b := ops.do(http.MethodPost, reveal, adminapi.RevealRequest{Justification: "short"})
	if code != http.StatusBadRequest || !strings.Contains(string(b), "/justification") {
		t.Fatalf("reveal(short justification) = %d %s", code, b)
	}
	var revealed adminapi.RevealedSourceAddress
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPost, reveal, adminapi.RevealRequest{Justification: justification}), &revealed); err != nil {
		t.Fatal(err)
	}
	if revealed.SourceIp != "192.0.2.1" {
		t.Fatalf("revealed %q", revealed.SourceIp)
	}
	ops.mustDo(http.StatusNotFound, http.MethodPost, "/admin/v1/security-events/0190f7e2-0000-7000-8000-000000000001/source-ip",
		adminapi.RevealRequest{Justification: justification})
	if code, b := fin.do(http.MethodPost, reveal, adminapi.RevealRequest{Justification: justification}); code != http.StatusForbidden {
		t.Fatalf("reveal(finance) = %d %s", code, b)
	}

	// The platform audit's reveal is for Super Admins only (TD-14); the record shows the reveal above.
	var audit adminapi.AuditEventList
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/platform-audit-events?action=security_events.reveal_source_ip&outcome=success", nil), &audit); err != nil {
		t.Fatal(err)
	}
	if len(audit.Data) != 1 || audit.Data[0].Reason == nil || *audit.Data[0].Reason != justification || !audit.Data[0].FreshMfa ||
		audit.Data[0].TargetId == nil || *audit.Data[0].TargetId != ev.Id.String() || *audit.Data[0].SourceIp != "192.0.2.0/24" {
		t.Fatalf("reveal record = %+v", audit.Data)
	}
	auditReveal := "/admin/v1/platform-audit-events/" + audit.Data[0].Id.String() + "/source-ip"
	if code, b := ops.do(http.MethodPost, auditReveal, adminapi.RevealRequest{Justification: justification}); code != http.StatusForbidden {
		t.Fatalf("audit reveal(operations) = %d %s", code, b)
	}
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodPost, auditReveal, adminapi.RevealRequest{Justification: justification}), &revealed); err != nil {
		t.Fatal(err)
	}
	if revealed.SourceIp != "192.0.2.1" {
		t.Fatalf("audit revealed %q", revealed.SourceIp)
	}

	// After the five-minute window, a reveal needs a new TOTP code.
	f.clock.Advance(6 * time.Minute)
	if code, b := ops.do(http.MethodPost, reveal, adminapi.RevealRequest{Justification: justification}); code != http.StatusForbidden || problemType(t, b) != "step-up-required" {
		t.Fatalf("reveal(stale MFA) = %d %s", code, b)
	}
	ops.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: ops.code()})
	ops.mustDo(http.StatusOK, http.MethodPost, reveal, adminapi.RevealRequest{Justification: justification})
}
