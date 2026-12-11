//go:build integration

package admin

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// securityEvent inserts one platform security event as the superuser (the event writers are tested in
// their own packages) and returns its ID.
func (f fixture) securityEvent(t *testing.T, action, outcome string, ip any, ua any) [16]byte {
	t.Helper()
	var id [16]byte
	if err := f.super.Pool().QueryRow(f.ctx, `INSERT INTO platform_security_events (action, outcome, request_id, source_ip, user_agent, details)
		VALUES ($1, $2, 'req-seed', $3::inet, $4, '{"reason":"unknown_account"}') RETURNING id`, action, outcome, ip, ua).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestIntegrationSecurityEvents(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", RoleOperations)
	fin := f.invite(t, sa, "finance@admin.example.invalid", RoleFinance)
	og := f.signIn(t, ops)
	fg := f.signIn(t, fin)

	v4 := f.securityEvent(t, "portal.sign_in", "failure", "203.0.113.77", "Mozilla/5.0 \u202eevil")
	v6 := f.securityEvent(t, "portal.sign_in_rate_limited", "denied", "2001:db8:1234:5678::9", "curl/8.0")
	noIP := f.securityEvent(t, "opt_out.platform_add", "success", nil, nil)
	f.securityEvent(t, "portal.sign_in", "failure", "198.51.100.9", "agent \\ backslash")

	// The security events' time is the database's clock, not the test clock.
	now := time.Now().UTC()
	window := SecurityEventFilter{From: now.Add(-time.Hour), Before: now.Add(time.Hour)}

	// security_events:read: Super Admin and Operations; Finance is refused (G8-12).
	if _, _, err := f.svc.ListSecurityEvents(f.ctx, fg.Principal, window); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ListSecurityEvents(finance) = %v", err)
	}
	evs, next, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, window)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture's own unknown-account sign-ins are none; the four seeded events, newest first.
	if len(evs) != 4 || next != "" {
		t.Fatalf("ListSecurityEvents() = %d events, next %q", len(evs), next)
	}
	byID := map[[16]byte]SecurityEvent{}
	for _, ev := range evs {
		byID[ev.ID] = ev
	}
	// Masked by the server (G8-76): IPv4 /24, IPv6 /48; no full address in any field.
	if got := byID[v4].SourceIPMasked; got != "203.0.113.0/24" {
		t.Errorf("IPv4 masked = %q", got)
	}
	if got := byID[v6].SourceIPMasked; got != "2001:db8:1234::/48" {
		t.Errorf("IPv6 masked = %q", got)
	}
	if got := byID[noIP].SourceIPMasked; got != "" {
		t.Errorf("no address masked = %q", got)
	}
	for _, ev := range evs {
		for _, full := range []string{"203.0.113.77", "2001:db8:1234:5678::9", "198.51.100.9"} {
			if strings.Contains(ev.SourceIPMasked+ev.UserAgent+string(ev.Details), full) {
				t.Errorf("event %x shows the full address %s", ev.ID, full)
			}
		}
	}
	// User agents are display strings (TD-13): format characters escaped visibly.
	if got := byID[v4].UserAgent; got != "Mozilla/5.0 \\u202Eevil" || byID[v4].UserAgentTruncated {
		t.Errorf("user agent = %q (truncated %v)", got, byID[v4].UserAgentTruncated)
	}
	if string(byID[v4].Details) != `{"reason": "unknown_account"}` || byID[v4].RequestID != "req-seed" {
		t.Errorf("details %s, request %q", byID[v4].Details, byID[v4].RequestID)
	}

	// Filters: action, outcome and a masked prefix (TD-12).
	got, _, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before,
		Action: "portal.sign_in", Outcome: "failure"})
	if err != nil || len(got) != 2 {
		t.Fatalf("filtered by action and outcome = %d, %v", len(got), err)
	}
	prefix := netip.MustParsePrefix("203.0.113.0/24")
	got, _, err = f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before, SourcePrefix: &prefix})
	if err != nil || len(got) != 1 || got[0].ID != v4 {
		t.Fatalf("filtered by %s = %+v, %v", prefix, got, err)
	}
	prefix6 := netip.MustParsePrefix("2001:db8::/32")
	got, _, err = f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before, SourcePrefix: &prefix6})
	if err != nil || len(got) != 1 || got[0].ID != v6 {
		t.Fatalf("filtered by %s = %+v, %v", prefix6, got, err)
	}
	// A narrower prefix would confirm more of an address than the list shows; a prefix with host bits is
	// malformed.
	for _, p := range []string{"203.0.113.77/32", "203.0.113.0/25", "2001:db8:1234:5678::/64", "203.0.113.1/24"} {
		bad := netip.MustParsePrefix(p)
		if _, _, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before, SourcePrefix: &bad}); !errors.Is(err, ErrInvalidSourcePrefix) {
			t.Errorf("prefix %s = %v, want ErrInvalidSourcePrefix", p, err)
		}
	}
	// The time range is required and at most 31 days.
	for name, flt := range map[string]SecurityEventFilter{
		"none":     {},
		"no end":   {From: window.From},
		"reversed": {From: window.Before, Before: window.From},
		"32 days":  {From: now.Add(-32 * 24 * time.Hour), Before: now},
	} {
		if _, _, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, flt); !errors.Is(err, ErrInvalidTimeRange) {
			t.Errorf("range %s = %v, want ErrInvalidTimeRange", name, err)
		}
	}
	if _, _, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: now.Add(-31 * 24 * time.Hour), Before: now}); err != nil {
		t.Errorf("31 days = %v", err)
	}
	// Pages are capped at 100 and follow the cursor.
	total := 0
	for cursor := ""; ; {
		page, n, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before, Limit: 3, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		total += len(page)
		if n == "" {
			break
		}
		cursor = n
	}
	if total != 4 {
		t.Errorf("paged through %d events, want 4", total)
	}
	if _, _, err := f.svc.ListSecurityEvents(f.ctx, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before, Cursor: "garbage"}); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("bad cursor = %v", err)
	}

	// Every list request is recorded with its filters, once per administrator and filter set per five
	// minutes (DG-5.3, DG-4.6): the unfiltered list and its pages share one record.
	reads := `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'security_events.list' AND outcome = 'success'`
	if n := f.count(t, reads); n != 5 {
		t.Errorf("%d recorded reads, want 5 (one per distinct, valid filter set)", n)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'security_events.list'
		AND details->'filters'->>'source_prefix' = '203.0.113.0/24'`); n != 1 {
		t.Errorf("the prefix filter is not in the recorded read (%d)", n)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'security_events.list' AND outcome = 'denied'`); n != 1 {
		t.Errorf("Finance's refusal recorded %d times, want 1", n)
	}
	// A failure to record the read refuses it (fail closed).
	cancelled, cancel := context.WithCancel(f.ctx)
	cancel()
	if _, _, err := f.svc.ListSecurityEvents(cancelled, og.Principal, SecurityEventFilter{From: window.From, Before: window.Before, Outcome: "denied"}); err == nil {
		t.Fatal("ListSecurityEvents() returned events without recording the read")
	}
}

func TestIntegrationSourceAddressReveal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", RoleOperations)
	fin := f.invite(t, sa, "finance@admin.example.invalid", RoleFinance)
	og := f.signIn(t, ops)
	v4 := f.securityEvent(t, "portal.sign_in", "failure", "203.0.113.77", "agent")
	v6 := f.securityEvent(t, "admin.sign_in", "failure", "::ffff:198.51.100.200", nil)
	noIP := f.securityEvent(t, "opt_out.platform_add", "success", nil, nil)
	const justification = "Investigating repeated failures (ticket SEC-12)."

	// Finance has no reveal permission; Operations needs the fresh-MFA window and a justification.
	if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, f.stepUp(t, fin, f.signIn(t, fin)), v4, justification); !errors.Is(err, ErrForbidden) {
		t.Fatalf("reveal(finance) = %v", err)
	}
	if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, og.Principal, v4, justification); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("reveal(no fresh MFA) = %v", err)
	}
	op := f.stepUp(t, ops, og)
	for _, bad := range []string{"", "too short", strings.Repeat("x", 501), "line\nbreak in the justification"} {
		if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, op, v4, bad); !errors.Is(err, ErrInvalidReason) {
			t.Errorf("reveal(justification %q) = %v", bad, err)
		}
	}
	addr, err := f.svc.RevealSecurityEventSourceIP(f.ctx, op, v4, justification)
	if err != nil || addr.String() != "203.0.113.77" {
		t.Fatalf("reveal = %v, %v", addr, err)
	}
	// Never deduplicated: a second reveal of the same event is a second record.
	if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, op, v4, justification); err != nil {
		t.Fatal(err)
	}
	// An IPv4-mapped address is returned as IPv4.
	if addr, err := f.svc.RevealSecurityEventSourceIP(f.ctx, op, v6, justification); err != nil || addr.String() != "198.51.100.200" {
		t.Fatalf("reveal(mapped) = %v, %v", addr, err)
	}
	if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, op, noIP, justification); !errors.Is(err, ErrNoSourceAddress) {
		t.Errorf("reveal(no address) = %v", err)
	}
	if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, op, [16]byte{9}, justification); !errors.Is(err, ErrNotFound) {
		t.Errorf("reveal(unknown) = %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'security_events.reveal_source_ip'
		AND outcome = 'success' AND fresh_mfa AND reason = $1 AND target_type = 'platform_security_event' AND target_id = $2`,
		justification, idString(v4)); n != 2 {
		t.Errorf("%d reveal records of the IPv4 event, want 2", n)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'security_events.reveal_source_ip' AND outcome = 'success'`); n != 3 {
		t.Errorf("%d successful reveal records, want 3 (none for unknown or address-less events)", n)
	}
	// A recovery code never opens the fresh-MFA window (G8-31), so it never opens a reveal.
	pre, err := f.svc.SignIn(f.ctx, ops.email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	rg, err := f.svc.CompleteSignIn(f.ctx, pre.Principal, SecondFactor{RecoveryCode: ops.codes[0]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RevealSecurityEventSourceIP(f.ctx, rg.Principal, v4, justification); !errors.Is(err, ErrStepUpRequired) {
		t.Errorf("reveal(recovery-code session) = %v", err)
	}
	// The reveal fails closed: no address without its record.
	cancelled, cancel := context.WithCancel(f.ctx)
	cancel()
	if _, err := f.svc.RevealSecurityEventSourceIP(cancelled, op, v4, justification); err == nil {
		t.Error("reveal returned an address without recording it")
	}

	// The platform audit's addresses (TD-14): masked in the list; revealed by Super Admins only.
	recs, _, err := f.svc.ListAudit(f.ctx, f.stepUp(t, sa, f.signIn(t, sa)), AuditFilter{Action: ActionSecurityEventsRevealSourceIP})
	if err != nil || len(recs) == 0 {
		t.Fatalf("ListAudit() = %d, %v", len(recs), err)
	}
	rec := recs[0]
	if rec.SourceIP != "198.51.100.0/24" || rec.UserAgent != "integration-test" || rec.UserAgentTruncated {
		t.Errorf("audit record source %q, agent %q", rec.SourceIP, rec.UserAgent)
	}
	if _, err := f.svc.RevealAuditSourceIP(f.ctx, op, rec.ID, justification); !errors.Is(err, ErrForbidden) {
		t.Errorf("audit reveal(operations) = %v", err)
	}
	sp := f.stepUp(t, sa, f.signIn(t, sa))
	if addr, err := f.svc.RevealAuditSourceIP(f.ctx, sp, rec.ID, justification); err != nil || addr.String() != "198.51.100.23" {
		t.Fatalf("audit reveal = %v, %v", addr, err)
	}
	if _, err := f.svc.RevealAuditSourceIP(f.ctx, sp, [16]byte{9}, justification); !errors.Is(err, ErrNotFound) {
		t.Errorf("audit reveal(unknown) = %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'platform_audit.reveal_source_ip'
		AND outcome = 'success' AND fresh_mfa AND reason = $1 AND target_type = 'platform_audit_event' AND target_id = $2`,
		justification, idString(rec.ID)); n != 1 {
		t.Errorf("%d audit reveal records, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'platform_audit.reveal_source_ip' AND outcome = 'denied'`); n != 1 {
		t.Errorf("Operations' refused audit reveal recorded %d times, want 1", n)
	}
	// The table still refuses a successful reveal without fresh MFA or a justification.
	if _, err := f.super.Pool().Exec(f.ctx, `INSERT INTO platform_admin_audit_events (actor_type, actor_admin_id, actor_role, action, outcome,
		target_type, target_id) VALUES ('admin', $1, 'super_admin', 'security_events.reveal_source_ip', 'success', 'platform_security_event', 'x')`,
		uuid(sa.id)); err == nil || !strings.Contains(err.Error(), "ck_platform_admin_audit_events__step_up") {
		t.Errorf("a reveal without fresh MFA and a justification: %v, want the step-up constraint", err)
	}
}

func TestIntegrationSecurityEventsReadAccess(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// sms_admin reads security events (DG-5.4) but cannot change them; sms_app still cannot read them (G6-1).
	if _, err := f.db.Pool().Exec(f.ctx, `SELECT count(*) FROM platform_security_events`); err != nil {
		t.Errorf("sms_admin cannot read security events: %v", err)
	}
	for _, stmt := range []string{
		`UPDATE platform_security_events SET outcome = 'success'`,
		`DELETE FROM platform_security_events`,
		`TRUNCATE platform_security_events`,
	} {
		if _, err := f.db.Pool().Exec(f.ctx, stmt); err == nil {
			t.Errorf("sms_admin ran %q", stmt)
		}
	}
	var appReads bool
	if err := f.super.Pool().QueryRow(f.ctx, `SELECT has_table_privilege('sms_app', 'platform_security_events', 'SELECT')`).Scan(&appReads); err != nil || appReads {
		t.Errorf("sms_app can read platform security events (%v)", err)
	}
}
