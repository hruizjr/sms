//go:build integration

package optout

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Opt-out lists (Phase 4 Group 11, decision log §29) against PostgreSQL as the application role: adding,
// listing and removing entries, tenant isolation, the platform-wide list and the audit events of every change.
// Synthetic numbers only (AGENTS.md rule 20).

type fixture struct {
	ctx   context.Context
	svc   *Service
	app   *database.DB
	admin *database.DB
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	app, err := database.Open(ctx, roles.App, "sms-optout-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	admin, err := database.Open(ctx, roles.Admin, "sms-optout-test-admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	return fixture{ctx: ctx, svc: NewService(app), app: app, admin: admin}
}

// tenant creates an active organization with an owner and an API key, and returns the origins of both.
func (f fixture) tenant(t *testing.T, name string) (tenancy.ID, usage.Origin, usage.Origin) {
	t.Helper()
	repo := tenancy.NewRepository(f.app.Pool())
	tn, err := repo.Create(f.ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Activate(f.ctx, tn.ID); err != nil {
		t.Fatal(err)
	}
	accounts, err := portal.NewService(f.app)
	if err != nil {
		t.Fatal(err)
	}
	email := strings.ToLower(strings.ReplaceAll(name, " ", "")) + "@example.invalid"
	user, err := accounts.CreateUser(f.ctx, tn.ID, email, portal.RoleOwner, "a long synthetic password")
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := apikey.NewService(f.app).Create(f.ctx, tn.ID, "opt-out test", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test")
	if err != nil {
		t.Fatal(err)
	}
	return tn.ID, usage.Origin{Channel: usage.ChannelPortal, PortalUserID: user.ID},
		usage.Origin{Channel: usage.ChannelAPI, APIKeyID: key.ID}
}

type auditRow struct {
	action, outcome, actorType string
	details                    string
}

func (f fixture) auditEvents(t *testing.T, tenantID tenancy.ID) []auditRow {
	t.Helper()
	rows, err := f.admin.Pool().Query(f.ctx, `SELECT action, outcome, actor_type, details::text FROM security_audit_events
		WHERE tenant_id = $1 AND action LIKE 'opt_out.%' ORDER BY occurred_at, id`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.action, &r.outcome, &r.actorType, &r.details); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIntegrationAddListRemove(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, owner, key := f.tenant(t, "Tenant A")

	// A portal user adds one number; duplicates in the request are counted, not added twice.
	res, err := f.svc.Add(f.ctx, a, []string{"+639000000001", "+639000000001"}, owner)
	if err != nil || res != (AddResult{Added: 1, Duplicates: 1}) {
		t.Fatalf("Add = %+v, %v", res, err)
	}
	// An API key adds two more; one is already listed.
	res, err = f.svc.Add(f.ctx, a, []string{"+639000000001", "+639000000002", "+639000000003"}, key)
	if err != nil || res != (AddResult{Added: 2, AlreadyListed: 1}) {
		t.Fatalf("Add = %+v, %v", res, err)
	}
	// Adding only listed numbers changes nothing and records nothing.
	res, err = f.svc.Add(f.ctx, a, []string{"+639000000002"}, key)
	if err != nil || res != (AddResult{AlreadyListed: 1}) {
		t.Fatalf("Add = %+v, %v", res, err)
	}

	// Newest first, in pages of two, with who added each number.
	var all []Entry
	cursor := ""
	for {
		page, next, err := f.svc.List(f.ctx, a, Filter{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page...)
		if next == "" {
			break
		}
		cursor = next
	}
	if len(all) != 3 {
		t.Fatalf("%d entries, want 3", len(all))
	}
	byNumber := map[string]Entry{}
	for _, e := range all {
		byNumber[e.PhoneNumber] = e
	}
	if e := byNumber["+639000000001"]; e.Channel != usage.ChannelPortal || e.PortalUserEmail != "tenanta@example.invalid" || e.APIKeyID != nil {
		t.Errorf("portal entry = %+v", e)
	}
	if e := byNumber["+639000000003"]; e.Channel != usage.ChannelAPI || e.APIKeyID == nil || *e.APIKeyID != key.APIKeyID || e.PortalUserID != nil {
		t.Errorf("API entry = %+v", e)
	}
	if !all[0].CreatedAt.After(all[2].CreatedAt) && !all[0].CreatedAt.Equal(all[2].CreatedAt) {
		t.Errorf("not newest first: %v then %v", all[0].CreatedAt, all[2].CreatedAt)
	}

	// Finding one number; a cursor of another filter is refused.
	number := "+639000000002"
	page, _, err := f.svc.List(f.ctx, a, Filter{Limit: 10, PhoneNumber: &number})
	if err != nil || len(page) != 1 || page[0].PhoneNumber != number {
		t.Fatalf("find: %+v, %v", page, err)
	}
	_, next, err := f.svc.List(f.ctx, a, Filter{Limit: 1})
	if err != nil || next == "" {
		t.Fatalf("first page: %q, %v", next, err)
	}
	if _, _, err := f.svc.List(f.ctx, a, Filter{Limit: 1, PhoneNumber: &number, Cursor: next}); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("cursor of another filter: %v", err)
	}

	// The owner removes one number; removing it again is not found.
	removed := byNumber["+639000000003"]
	if err := f.svc.Remove(f.ctx, a, removed.ID, audit.PortalUser(owner.PortalUserID)); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Remove(f.ctx, a, removed.ID, audit.PortalUser(owner.PortalUserID)); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Remove = %v, want ErrNotFound", err)
	}

	// Every change is in the organization's audit log, with counts and masked numbers only.
	events := f.auditEvents(t, a)
	want := []struct{ action, actor, details string }{
		{"opt_out.add", "portal_user", `"phone_number_masked": "+63900****001"`},
		{"opt_out.add", "api_key", `"opt_out_count": 2`},
		{"opt_out.remove", "portal_user", `"phone_number_masked": "+63900****003"`},
	}
	if len(events) != len(want) {
		t.Fatalf("audit events = %+v", events)
	}
	for i, w := range want {
		ev := events[i]
		if ev.action != w.action || ev.actorType != w.actor || ev.outcome != "success" || !strings.Contains(ev.details, w.details) {
			t.Errorf("event %d = %+v, want %+v", i, ev, w)
		}
		for n := 1; n <= 3; n++ {
			if strings.Contains(ev.details, fmt.Sprintf("+63900000000%d", n)) {
				t.Errorf("event %d holds a full phone number: %s", i, ev.details)
			}
		}
	}
}

func TestIntegrationTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, ownerA, _ := f.tenant(t, "Tenant A")
	b, ownerB, _ := f.tenant(t, "Tenant B")
	if _, err := f.svc.Add(f.ctx, a, []string{"+639000000001"}, ownerA); err != nil {
		t.Fatal(err)
	}
	// The same number can be on both lists independently.
	if res, err := f.svc.Add(f.ctx, b, []string{"+639000000001"}, ownerB); err != nil || res.Added != 1 {
		t.Fatalf("Add for B = %+v, %v", res, err)
	}
	listA, _, err := f.svc.List(f.ctx, a, Filter{Limit: 10})
	if err != nil || len(listA) != 1 {
		t.Fatalf("A's list: %+v, %v", listA, err)
	}
	// B cannot remove A's entry, and A's entry stays.
	if err := f.svc.Remove(f.ctx, b, listA[0].ID, audit.PortalUser(ownerB.PortalUserID)); !errors.Is(err, ErrNotFound) {
		t.Errorf("Remove across tenants = %v, want ErrNotFound", err)
	}
	if again, _, err := f.svc.List(f.ctx, a, Filter{Limit: 10}); err != nil || len(again) != 1 {
		t.Errorf("A's list after B's attempt: %+v, %v", again, err)
	}
	// An origin of another organization is refused by the database (composite foreign keys).
	if _, err := f.svc.Add(f.ctx, a, []string{"+639000000009"}, ownerB); err == nil {
		t.Error("an entry of A was added by B's user")
	}
	// Row-level security: the application role cannot read another organization's rows even without a filter.
	var n int
	err = f.app.InTenantTx(f.ctx, b, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx, `SELECT count(*) FROM opt_outs`).Scan(&n)
	})
	if err != nil || n != 1 {
		t.Errorf("rows visible in B's context = %d, %v; want 1", n, err)
	}
}

func TestIntegrationAddValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, owner, _ := f.tenant(t, "Tenant A")
	if _, err := f.svc.Add(f.ctx, a, nil, owner); !errors.Is(err, ErrNoNumbers) {
		t.Errorf("no numbers: %v", err)
	}
	_, err := f.svc.Add(f.ctx, a, []string{"+639000000001", "12345", "+15551234567"}, owner)
	var invalid *messaging.InvalidRecipientsError
	if !errors.As(err, &invalid) || invalid.Total != 2 {
		t.Errorf("invalid numbers: %v", err)
	}
	many := make([]string, MaxNumbersPerRequest+1)
	for i := range many {
		many[i] = fmt.Sprintf("+6390%08d", i)
	}
	if _, err := f.svc.Add(f.ctx, a, many, owner); !errors.Is(err, ErrTooManyNumbers) {
		t.Errorf("too many numbers: %v", err)
	}
	if list, _, err := f.svc.List(f.ctx, a, Filter{Limit: 10}); err != nil || len(list) != 0 {
		t.Errorf("a refused request added %d numbers (%v)", len(list), err)
	}
	if events := f.auditEvents(t, a); len(events) != 0 {
		t.Errorf("refused requests were audited: %+v", events)
	}
}

func TestIntegrationPlatformList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	added, err := f.svc.AddPlatform(f.ctx, []string{"+639000000002", "+639000000001", "+639000000002"}, "smsctl")
	if err != nil || added != 2 {
		t.Fatalf("AddPlatform = %d, %v", added, err)
	}
	if added, err := f.svc.AddPlatform(f.ctx, []string{"+639000000001"}, "smsctl"); err != nil || added != 0 {
		t.Fatalf("AddPlatform again = %d, %v", added, err)
	}
	list, err := f.svc.ListPlatform(f.ctx, "", 10)
	if err != nil || len(list) != 2 || list[0].PhoneNumber != "+639000000001" || list[1].PhoneNumber != "+639000000002" {
		t.Fatalf("ListPlatform = %+v, %v", list, err)
	}
	if after, err := f.svc.ListPlatform(f.ctx, "+639000000001", 10); err != nil || len(after) != 1 {
		t.Fatalf("ListPlatform after = %+v, %v", after, err)
	}
	if err := f.svc.RemovePlatform(f.ctx, "+639000000001", "smsctl"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemovePlatform(f.ctx, "+639000000001", "smsctl"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second RemovePlatform = %v, want ErrNotFound", err)
	}

	// Platform events: the application could only insert them; read here as the superuser.
	rows, err := f.admin.Pool().Query(f.ctx, `SELECT action, details::text FROM platform_security_events
		WHERE action LIKE 'opt_out.%' ORDER BY occurred_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, details string
		if err := rows.Scan(&action, &details); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(details, "+639000000001") || strings.Contains(details, "+639000000002") {
			t.Errorf("platform event holds a full number: %s", details)
		}
		got = append(got, action+" "+details)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !strings.HasPrefix(got[0], "opt_out.platform_add") || !strings.Contains(got[0], `"opt_out_count": 2`) ||
		!strings.Contains(got[0], `"via": "smsctl"`) ||
		!strings.HasPrefix(got[1], "opt_out.platform_remove") || !strings.Contains(got[1], `"phone_number_masked": "+63900****001"`) {
		t.Errorf("platform events = %v", got)
	}
	// The application role cannot read platform events.
	if _, err := f.app.Pool().Exec(f.ctx, `SELECT 1 FROM platform_security_events LIMIT 1`); err == nil {
		t.Error("the application role read platform_security_events")
	}
}
