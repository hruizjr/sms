//go:build integration

package rlsguard_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/database/rlsguard"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func openAdmin(t *testing.T, ctx context.Context) *database.DB {
	t.Helper()
	db, err := database.Open(ctx, dbtest.NewMigratedDatabase(t).Admin, "sms-rlsguard-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// TestIntegrationMigratedSchemaPassesGuard is the CI guard (owner decision RLS-1, testing standards
// §6): after every migration is applied, no tenant-owned table may lack row-level security
// (enabled and forced) or its policy. It fails the build otherwise.
func TestIntegrationMigratedSchemaPassesGuard(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	violations, err := rlsguard.Check(ctx, openAdmin(t, ctx).Pool())
	if err != nil {
		t.Fatalf("Check() error: %v", err)
	}
	for _, v := range violations {
		t.Errorf("unprotected tenant-owned table %s", v)
	}
}

// TestIntegrationGuardDetectsUnprotectedTables adds deliberately unprotected tenant-owned tables to a
// migrated database, including tables whose policies widen or change the approved policy, and
// checks that the guard reports each one, with exactly the expected problems, and only those.
func TestIntegrationGuardDetectsUnprotectedTables(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	db := openAdmin(t, ctx)
	const policy = `(tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)`
	for _, sql := range []string{
		`CREATE SCHEMA guard_test`,
		// Protected correctly: not reported.
		`CREATE TABLE guard_test.protected (tenant_id uuid NOT NULL)`,
		`ALTER TABLE guard_test.protected ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE guard_test.protected FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY p ON guard_test.protected USING ` + policy + ` WITH CHECK ` + policy,
		// No row-level security at all.
		`CREATE TABLE public.no_rls (tenant_id uuid NOT NULL)`,
		// Enabled but not forced (the owner would bypass the policy).
		`CREATE TABLE public.not_forced (tenant_id uuid NOT NULL)`,
		`ALTER TABLE public.not_forced ENABLE ROW LEVEL SECURITY`,
		`CREATE POLICY p ON public.not_forced USING ` + policy + ` WITH CHECK ` + policy,
		// Enabled and forced, but no policy.
		`CREATE TABLE public.no_policy (tenant_id uuid NOT NULL)`,
		`ALTER TABLE public.no_policy ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE public.no_policy FORCE ROW LEVEL SECURITY`,
		// A policy for SELECT only: writes are not checked.
		`CREATE TABLE public.select_only (tenant_id uuid NOT NULL)`,
		`ALTER TABLE public.select_only ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE public.select_only FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY p ON public.select_only FOR SELECT USING ` + policy,
		// A policy that does not use the tenant setting.
		`CREATE TABLE public.wrong_policy (tenant_id uuid NOT NULL)`,
		`ALTER TABLE public.wrong_policy ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE public.wrong_policy FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY p ON public.wrong_policy USING (true) WITH CHECK (true)`,
		// A partitioned table protected on the parent but with an unprotected partition, which can
		// be queried directly.
		`CREATE TABLE public.parted (tenant_id uuid NOT NULL) PARTITION BY HASH (tenant_id)`,
		`ALTER TABLE public.parted ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE public.parted FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY p ON public.parted USING ` + policy + ` WITH CHECK ` + policy,
		`CREATE TABLE public.parted_0 PARTITION OF public.parted FOR VALUES WITH (MODULUS 1, REMAINDER 0)`,
		// Not tenant-owned (no tenant_id column): not checked.
		`CREATE TABLE public.platform_lookup (code text PRIMARY KEY)`,
	} {
		if _, err := db.Pool().Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// Policies that widen or change the approved policy. Each table also has RLS enabled and forced.
	for _, tc := range []struct{ table, policies string }{
		// The approved policy plus a permissive SELECT policy: PostgreSQL ORs permissive policies, so
		// every tenant's rows become readable.
		{"extra_permissive", `CREATE POLICY p ON %[1]s USING ` + policy + ` WITH CHECK ` + policy + `;
			CREATE POLICY open_read ON %[1]s FOR SELECT USING (true)`},
		// The approved policy plus a permissive INSERT policy: any tenant's rows can be written.
		{"extra_permissive_insert", `CREATE POLICY p ON %[1]s USING ` + policy + ` WITH CHECK ` + policy + `;
			CREATE POLICY open_insert ON %[1]s FOR INSERT WITH CHECK (true)`},
		// The tenant condition weakened with OR true: it still mentions app.tenant_id.
		{"or_true", `CREATE POLICY p ON %[1]s USING (` + policy + ` OR true) WITH CHECK (` + policy + ` OR true)`},
		// The right USING, but writes are not checked.
		{"open_with_check", `CREATE POLICY p ON %[1]s USING ` + policy + ` WITH CHECK (true)`},
		// No explicit WITH CHECK.
		{"no_with_check", `CREATE POLICY p ON %[1]s USING ` + policy},
		// Without NULLIF, an empty setting raises an error instead of returning no rows (RLS evaluation §5).
		{"no_nullif", `CREATE POLICY p ON %[1]s USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
			WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid)`},
		// The approved expressions, but only for one role: every other role sees no rows.
		{"one_role", `CREATE POLICY p ON %[1]s TO sms_migrator USING ` + policy + ` WITH CHECK ` + policy},
		// The approved policy plus a restrictive policy: it cannot widen access, but the guard fails
		// closed on any policy that is not approved.
		{"extra_restrictive", `CREATE POLICY p ON %[1]s USING ` + policy + ` WITH CHECK ` + policy + `;
			CREATE POLICY narrow ON %[1]s AS RESTRICTIVE USING (true)`},
	} {
		table := "public." + tc.table
		for _, sql := range []string{
			`CREATE TABLE ` + table + ` (tenant_id uuid NOT NULL)`,
			`ALTER TABLE ` + table + ` ENABLE ROW LEVEL SECURITY`,
			`ALTER TABLE ` + table + ` FORCE ROW LEVEL SECURITY`,
			fmt.Sprintf(tc.policies, table),
		} {
			if _, err := db.Pool().Exec(ctx, sql); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		}
	}

	violations, err := rlsguard.Check(ctx, db.Pool())
	if err != nil {
		t.Fatalf("Check() error: %v", err)
	}
	got := map[string][]string{}
	for _, v := range violations {
		got[v.Table] = v.Problems
	}
	// The approved expression as PostgreSQL 18 prints it.
	const approved = `(tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)`
	const noApproved = "has no approved tenant-isolation policy"
	notApproved := func(name string, reasons ...string) string {
		return fmt.Sprintf("policy %q is not the approved tenant-isolation policy (%s)", name, strings.Join(reasons, "; "))
	}
	want := map[string][]string{
		"public.no_rls":     {"row-level security is not enabled", "row-level security is not forced", "has no policy"},
		"public.not_forced": {"row-level security is not forced"},
		"public.no_policy":  {"has no policy"},
		"public.select_only": {
			notApproved("p", "not for ALL commands: SELECT", "no WITH CHECK expression"), noApproved},
		"public.wrong_policy": {notApproved("p", "USING is true", "WITH CHECK is true"), noApproved},
		"public.parted_0":     {"row-level security is not enabled", "row-level security is not forced", "has no policy"},
		"public.extra_permissive": {
			notApproved("open_read", "not for ALL commands: SELECT", "USING is true", "no WITH CHECK expression")},
		"public.extra_permissive_insert": {
			notApproved("open_insert", "not for ALL commands: INSERT", "no USING expression", "WITH CHECK is true")},
		"public.or_true":         {notApproved("p", "USING is ("+approved+" OR true)", "WITH CHECK is ("+approved+" OR true)"), noApproved},
		"public.open_with_check": {notApproved("p", "WITH CHECK is true"), noApproved},
		"public.no_with_check":   {notApproved("p", "no WITH CHECK expression"), noApproved},
		"public.no_nullif": {notApproved("p",
			"USING is (tenant_id = (current_setting('app.tenant_id'::text, true))::uuid)",
			"WITH CHECK is (tenant_id = (current_setting('app.tenant_id'::text, true))::uuid)"), noApproved},
		"public.one_role":          {notApproved("p", "applies only to specific roles"), noApproved},
		"public.extra_restrictive": {notApproved("narrow", "restrictive", "USING is true", "no WITH CHECK expression")},
	}
	if len(got) != len(want) {
		t.Errorf("Check() reported %d tables, want %d: %v", len(got), len(want), violations)
	}
	for table, problems := range want {
		if !slices.Equal(got[table], problems) {
			t.Errorf("%s: problems %q, want %q", table, got[table], problems)
		}
	}
}

// TestIntegrationGuardAcceptsOnlyExactReviewerPolicies checks the reviewer allowlist (G8-60, G8-74): the
// migrated reviewer policies pass (TestIntegrationMigratedSchemaPassesGuard), but a reviewer policy with a
// wider expression, another role, another name, or on a table that is not in the allowlist is reported.
func TestIntegrationGuardAcceptsOnlyExactReviewerPolicies(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	db := openAdmin(t, ctx)
	for _, sql := range []string{
		// A wider expression: every request, not only pending ones.
		`ALTER POLICY sender_id_review ON public.sender_id_requests USING (true)`,
		// Another role as well.
		`ALTER POLICY sender_id_review ON public.sender_ids TO sms_admin_review, sms_app`,
		// The exact reviewer policy on a table that is not in the allowlist.
		`CREATE POLICY sender_id_review ON public.sender_id_generations FOR SELECT TO sms_admin_review USING (true)`,
		// Another name on an allowlisted table.
		`CREATE POLICY review_all ON public.sender_id_lifecycle_events FOR SELECT TO sms_admin_review USING (true)`,
	} {
		if _, err := db.Pool().Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	violations, err := rlsguard.Check(ctx, db.Pool())
	if err != nil {
		t.Fatalf("Check() error: %v", err)
	}
	got := map[string][]string{}
	for _, v := range violations {
		got[v.Table] = v.Problems
	}
	want := map[string]string{
		"public.sender_id_requests":         "sender_id_review",
		"public.sender_ids":                 "sender_id_review",
		"public.sender_id_generations":      "sender_id_review",
		"public.sender_id_lifecycle_events": "review_all",
	}
	if len(got) != len(want) {
		t.Errorf("Check() reported %v, want exactly %v", violations, want)
	}
	for table, name := range want {
		if len(got[table]) != 1 || !strings.HasPrefix(got[table][0], fmt.Sprintf("policy %q is not", name)) {
			t.Errorf("%s: problems %q, want one about policy %q", table, got[table], name)
		}
	}
}

// TestIntegrationReviewerRolePrivileges checks the reviewer role of G8-74: not a superuser, no BYPASSRLS, owns
// no relation, and holds only the approved column SELECT privileges (no table privilege, no INSERT, UPDATE,
// DELETE, TRUNCATE, REFERENCES or TRIGGER, nothing on other tables).
func TestIntegrationReviewerRolePrivileges(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	db := openAdmin(t, ctx)

	var super, bypass bool
	if err := db.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'sms_admin_review'`).
		Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Errorf("sms_admin_review: superuser %v, BYPASSRLS %v; want neither", super, bypass)
	}
	var owned int
	if err := db.Pool().QueryRow(ctx, `SELECT count(*) FROM pg_class WHERE relowner = to_regrole('sms_admin_review')`).
		Scan(&owned); err != nil || owned != 0 {
		t.Errorf("sms_admin_review owns %d relations (%v), want 0", owned, err)
	}
	var tablePrivileges []string
	rows, err := db.Pool().Query(ctx, `SELECT c.relname || ':' || p.privilege_type
		FROM pg_class c CROSS JOIN LATERAL aclexplode(c.relacl) p
		WHERE c.relnamespace = 'public'::regnamespace AND p.grantee = to_regrole('sms_admin_review')
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		tablePrivileges = append(tablePrivileges, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(tablePrivileges) != 0 {
		t.Errorf("sms_admin_review has table privileges %v, want none (column SELECT only)", tablePrivileges)
	}

	approved := []string{
		"sender_id_holders.authorization_id:SELECT", "sender_id_holders.comparison_key:SELECT",
		"sender_id_holders.mode:SELECT", "sender_id_holders.original_value:SELECT", "sender_id_holders.status:SELECT",
		"sender_id_holders.target_tenant_id:SELECT",
		"sender_id_keys.comparison_key:SELECT", "sender_id_keys.mode:SELECT",
		"sender_id_requests.comparison_key:SELECT", "sender_id_requests.created_at:SELECT",
		"sender_id_requests.customer_reference:SELECT", "sender_id_requests.id:SELECT",
		"sender_id_requests.purpose:SELECT", "sender_id_requests.sender_id:SELECT", "sender_id_requests.status:SELECT",
		"sender_id_requests.tenant_id:SELECT",
		"sender_id_sharing_authorizations.comparison_key:SELECT", "sender_id_sharing_authorizations.id:SELECT",
		"sender_id_sharing_authorizations.state:SELECT",
		"sender_ids.sender_id:SELECT", "sender_ids.status:SELECT", "sender_ids.tenant_id:SELECT",
		"tenants.display_name:SELECT", "tenants.id:SELECT", "tenants.status:SELECT",
	}
	var columns []string
	rows, err = db.Pool().Query(ctx, `SELECT c.relname || '.' || a.attname || ':' || p.privilege_type
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		CROSS JOIN LATERAL aclexplode(a.attacl) p
		WHERE c.relnamespace = 'public'::regnamespace AND p.grantee = to_regrole('sms_admin_review')
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		columns = append(columns, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(columns, approved) {
		t.Errorf("sms_admin_review column privileges\n got  %v\n want %v", columns, approved)
	}
}
