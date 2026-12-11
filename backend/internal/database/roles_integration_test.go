//go:build integration

package database_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/migration"
	"github.com/hruizjr/sms/backend/migrations"
)

// Database role separation (Phase 4 Group 1, RLS-4; decision log §18): the roles' attributes and
// privileges, the checks of the API and migration roles, and role provisioning on fresh and
// existing databases.

// mustExec runs statements on db, failing the test on the first error.
func mustExec(t *testing.T, ctx context.Context, db *database.DB, statements ...string) {
	t.Helper()
	for _, sql := range statements {
		if _, err := db.Pool().Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
}

func value[T any](t *testing.T, ctx context.Context, db *database.DB, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := db.Pool().QueryRow(ctx, sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func TestIntegrationProvisionedRoleAttributes(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)
	admin := open(t, roles.Admin)

	for _, role := range []string{dbroles.Migrator, dbroles.App, dbroles.Admin, dbroles.AdminBootstrap, dbroles.AdminReview} {
		got := value[string](t, ctx, admin, `
			SELECT format('super=%s bypassrls=%s createrole=%s createdb=%s replication=%s inherit=%s login=%s',
			              rolsuper, rolbypassrls, rolcreaterole, rolcreatedb, rolreplication, rolinherit, rolcanlogin)
			FROM pg_roles WHERE rolname = $1`, role)
		want := "super=f bypassrls=f createrole=f createdb=f replication=f inherit=f login=t"
		if got != want {
			t.Errorf("%s attributes: %s, want %s", role, got, want)
		}
		if n := value[int](t, ctx, admin, `
			SELECT count(*) FROM pg_auth_members WHERE member = $1::regrole OR roleid = $1::regrole`, role); n != 0 {
			t.Errorf("%s has %d role memberships, want none", role, n)
		}
	}
	// Ownership: the migration role owns the application tables; the application role owns nothing.
	owners := value[[]string](t, ctx, admin, `
		SELECT array_agg(tablename || ' ' || tableowner ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public'`)
	if want := []string{
		"admin_bootstrap sms_migrator", "admin_recovery_codes sms_migrator", "admin_sessions sms_migrator",
		"admin_setup_tokens sms_migrator", "admin_sign_in_account_source_throttles sms_migrator",
		"admin_sign_in_account_throttles sms_migrator", "admin_sign_in_source_throttles sms_migrator",
		"admin_users sms_migrator",
		"api_key_rate_buckets sms_migrator", "api_key_rate_limits sms_migrator",
		"api_keys sms_migrator", "billing_balances sms_migrator", "billing_ledger_entries sms_migrator",
		"billing_rates sms_migrator", "blast_bodies sms_migrator", "blast_recipients sms_migrator", "blasts sms_migrator",
		"dispatch_jobs sms_migrator", "goose_db_version sms_migrator",
		"idempotency_keys sms_migrator", "message_bodies sms_migrator", "message_charges sms_migrator",
		"message_receipts sms_migrator",
		"message_status_history sms_migrator", "message_usage sms_migrator", "messages sms_migrator", "opt_outs sms_migrator",
		"organization_rate_buckets sms_migrator", "organization_rate_limits sms_migrator",
		"platform_admin_audit_events sms_migrator", "platform_opt_outs sms_migrator",
		"platform_security_events sms_migrator",
		"portal_login_directory sms_migrator", "portal_sessions sms_migrator",
		"portal_sign_in_failure_budgets sms_migrator", "portal_sign_in_request_buckets sms_migrator",
		"portal_users sms_migrator", "provider_rate_buckets sms_migrator", "provider_receipts sms_migrator", "security_audit_events sms_migrator",
		"sender_id_generations sms_migrator", "sender_id_holders sms_migrator", "sender_id_keys sms_migrator",
		"sender_id_lifecycle_events sms_migrator", "sender_id_registry_operation_steps sms_migrator",
		"sender_id_registry_operations sms_migrator", "sender_id_requests sms_migrator",
		"sender_id_sharing_authorizations sms_migrator", "sender_id_sharing_members sms_migrator",
		"sender_id_sharing_terms sms_migrator",
		"sender_ids sms_migrator", "submission_attempts sms_migrator", "tenants sms_migrator",
		"usage_counters sms_migrator", "usage_quotas sms_migrator",
		"webhook_deliveries sms_migrator", "webhook_endpoints sms_migrator", "webhook_events sms_migrator",
	}; !slices.Equal(owners, want) {
		t.Errorf("table owners = %v, want %v", owners, want)
	}
	for _, role := range []string{dbroles.Admin, dbroles.AdminBootstrap, dbroles.AdminReview} {
		if n := value[int](t, ctx, admin, `SELECT count(*) FROM pg_class WHERE relowner = $1::regrole`, role); n != 0 {
			t.Errorf("%s owns %d relations, want 0", role, n)
		}
	}
	if n := value[int](t, ctx, admin, `SELECT count(*) FROM pg_class WHERE relowner = 'sms_app'::regrole`); n != 0 {
		t.Errorf("sms_app owns %d relations, want 0", n)
	}
	// The application role's table privileges are exactly those the tenancy, API key and messaging
	// code needs: no TRUNCATE anywhere and no DELETE except on the operational sign-in rate-limit
	// counters; history, receipt and audit tables are insert-only (the platform audit table cannot
	// even be read); columns the database sets (IDs, statuses on insert, timestamps) cannot be
	// inserted.
	privileges := value[[]string](t, ctx, admin, `
		SELECT array_agg(p ORDER BY p) FROM (
		    SELECT table_name || ' ' || privilege_type AS p FROM information_schema.role_table_grants
		     WHERE grantee = 'sms_app'
		    UNION ALL
		    SELECT table_name || '.' || column_name || ' ' || privilege_type FROM information_schema.column_privileges
		     WHERE grantee = 'sms_app' AND privilege_type <> 'SELECT') x`)
	var want []string
	grant := func(table string, tablePrivileges []string, columns map[string][]string) {
		for _, p := range tablePrivileges {
			want = append(want, table+" "+p)
		}
		for privilege, cols := range columns {
			for _, c := range cols {
				want = append(want, table+"."+c+" "+privilege)
			}
		}
	}
	grant("tenants", []string{"SELECT"}, map[string][]string{"INSERT": {"display_name"}, "UPDATE": {"status", "updated_at"}})
	grant("api_keys", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "label", "secret_hash", "scopes"}, "UPDATE": {"revoked_at", "last_used_at"}})
	// Sender IDs (Phase 4 Group 8, pull request 8.5a): sms_app reads the projection and holds UPDATE
	// (status_changed_at) only so that the dispatcher may lock it FOR SHARE; a trigger refuses every update.
	grant("sender_ids", []string{"SELECT"}, map[string][]string{"UPDATE": {"status_changed_at"}})
	grant("sender_id_generations", []string{"SELECT"}, map[string][]string{"UPDATE": {"finalized_at"}})
	grant("sender_id_requests", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "sender_id", "comparison_key", "comparison_rule_version", "purpose", "customer_reference",
			"source", "requested_by"},
		"UPDATE": {"status", "decided_at", "updated_at"}})
	grant("sender_id_lifecycle_events", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "sender_id", "request_id", "event", "actor_type", "actor_id", "source"}})
	grant("messages", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "client_reference", "destination", "sender_id", "encoding", "segment_count"},
		"UPDATE": {"status", "status_reason", "status_updated_at", "provider_id", "has_conflicting_reports", "updated_at"}})
	grant("message_bodies", []string{"SELECT", "INSERT"}, map[string][]string{"INSERT": {"tenant_id", "message_id", "body"}})
	grant("idempotency_keys", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "operation", "idempotency_key", "request_fingerprint", "message_id", "expires_at"},
		"UPDATE": {"request_fingerprint", "message_id", "created_at", "expires_at"}})
	grant("dispatch_jobs", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "message_id", "is_blast"}, "UPDATE": {"available_at", "lease_expires_at", "completed_at", "updated_at"}})
	grant("submission_attempts", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "message_id", "attempt_number", "provider_id"},
		"UPDATE": {"state", "provider_message_ref", "provider_result_code", "finished_at"}})
	// Fair sending (Phase 4 Group 14): the provider's throughput bucket, platform-owned.
	grant("provider_rate_buckets", []string{"SELECT"}, map[string][]string{
		"INSERT": {"provider", "tokens", "refilled_at"}, "UPDATE": {"tokens", "refilled_at", "updated_at"}})
	grant("provider_receipts", []string{"SELECT"}, map[string][]string{
		"INSERT": {"provider_id", "provider_message_ref", "identity_key", "receipt_status", "provider_status_code", "provider_reported_at", "raw"},
		"UPDATE": {"matched_at"}})
	grant("message_status_history", []string{"SELECT", "INSERT"}, map[string][]string{"INSERT": {
		"id", "tenant_id", "message_id", "from_status", "to_status", "status_reason", "source", "attempt_id", "receipt_id", "occurred_at"}})
	grant("message_receipts", []string{"SELECT", "INSERT"}, map[string][]string{"INSERT": {
		"id", "tenant_id", "message_id", "provider_receipt_id", "identity_key", "receipt_status", "effect", "processed_at"}})
	// Client portal (Phase 4 Group 3).
	grant("portal_users", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "email", "role", "password_hash"},
		"UPDATE": {"failed_login_count", "locked_until", "last_login_at", "updated_at"}})
	grant("portal_login_directory", []string{"SELECT"}, map[string][]string{"INSERT": {"email", "tenant_id", "user_id"}})
	grant("portal_sessions", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "user_id", "secret_hash", "created_at", "last_seen_at", "expires_at"},
		"UPDATE": {"last_seen_at", "revoked_at"}})
	// Security audit log and sign-in limits (Phase 4 Group 6). No INSERT privilege on an event's id or
	// occurred_at: the database assigns both.
	grant("security_audit_events", []string{"SELECT"}, map[string][]string{"INSERT": {
		"tenant_id", "action", "outcome", "actor_type", "actor_id", "target_type", "target_id",
		"request_id", "source_ip", "user_agent", "details", "dedup_key"}})
	grant("platform_security_events", nil, map[string][]string{"INSERT": {
		"action", "outcome", "request_id", "source_ip", "user_agent", "details"}})
	grant("portal_sign_in_failure_budgets", []string{"SELECT", "DELETE"}, map[string][]string{
		"INSERT": {"source", "window_start_at", "failure_count"},
		"UPDATE": {"window_start_at", "failure_count", "refusal_reported_for"}})
	grant("portal_sign_in_request_buckets", []string{"SELECT", "DELETE"}, map[string][]string{
		"INSERT": {"source", "tokens", "refilled_at", "last_allowed"},
		"UPDATE": {"tokens", "refilled_at", "last_allowed", "last_reported", "refusal_reported_at"}})
	// Request-rate limits, quotas and usage metering (Phase 4 Group 7). Usage records are insert-only and
	// their record time is assigned by the database.
	for _, t := range []string{"organization_rate_limits", "api_key_rate_limits"} {
		cols := []string{"tenant_id", "operation", "requests_per_second", "capacity"}
		if t == "api_key_rate_limits" {
			cols = append(cols, "api_key_id")
		}
		grant(t, []string{"SELECT", "DELETE"}, map[string][]string{"INSERT": cols, "UPDATE": {"requests_per_second", "capacity", "updated_at"}})
	}
	for _, t := range []string{"organization_rate_buckets", "api_key_rate_buckets"} {
		cols := []string{"tenant_id", "operation", "tokens", "refilled_at", "requests_per_second", "capacity"}
		if t == "api_key_rate_buckets" {
			cols = append(cols, "api_key_id")
		}
		grant(t, []string{"SELECT", "DELETE"}, map[string][]string{"INSERT": cols, "UPDATE": {"tokens", "refilled_at", "requests_per_second", "capacity"}})
	}
	grant("usage_quotas", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "daily_messages", "monthly_messages", "daily_segments", "monthly_segments"},
		"UPDATE": {"daily_messages", "monthly_messages", "daily_segments", "monthly_segments", "updated_at"}})
	grant("usage_counters", []string{"SELECT", "DELETE"}, map[string][]string{
		"INSERT": {"tenant_id", "period", "period_start", "message_count", "segment_count"},
		"UPDATE": {"message_count", "segment_count", "updated_at"}})
	grant("message_usage", []string{"SELECT"}, map[string][]string{"INSERT": {
		"tenant_id", "message_id", "channel", "api_key_id", "portal_user_id", "accepted_at", "usage_date", "encoding",
		"segment_count", "idempotency_reference", "request_id"}})
	// SMS blasts (Phase 4 Group 10). The blast's ID and acceptance time are assigned by the database; only the
	// expansion progress can be updated.
	grant("blasts", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "client_reference", "sender_id", "encoding", "segment_count", "recipient_count", "duplicate_count",
			"opted_out_count", "channel", "api_key_id", "portal_user_id", "idempotency_reference", "request_id"},
		"UPDATE": {"messages_created", "expanded_at", "updated_at"}})
	grant("blast_bodies", []string{"SELECT", "INSERT"}, map[string][]string{"INSERT": {"tenant_id", "blast_id", "body"}})
	grant("blast_recipients", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "blast_id", "position", "destination", "opted_out"}, "UPDATE": {"message_id"}})
	// Opt-out lists (Phase 4 Group 11): entries are added and removed, never changed; the database assigns
	// their ID and time.
	grant("opt_outs", []string{"SELECT", "DELETE"}, map[string][]string{
		"INSERT": {"tenant_id", "phone_number", "channel", "portal_user_id", "api_key_id"}})
	grant("platform_opt_outs", []string{"SELECT", "DELETE"}, map[string][]string{"INSERT": {"phone_number"}})
	// Status callbacks (Phase 4 Group 12): events are insert-only; the database assigns IDs and times.
	grant("webhook_endpoints", []string{"SELECT", "DELETE"}, map[string][]string{
		"INSERT": {"tenant_id", "url", "description", "secret_ciphertext", "created_by"},
		"UPDATE": {"description", "is_enabled", "secret_ciphertext", "secret_rotated_at", "updated_at"}})
	grant("webhook_events", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "event_type", "message_id", "status", "status_reason", "status_updated_at"}})
	grant("webhook_deliveries", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "event_id", "endpoint_id", "expires_at"},
		"UPDATE": {"state", "attempt_count", "next_attempt_at", "last_attempt_at", "last_response_status", "last_error", "completed_at"}})
	// Prepaid credits (Phase 4 Group 13): rates and ledger entries are insert-only; only the balance and a
	// message's reservation state change.
	grant("billing_rates", []string{"SELECT"}, map[string][]string{"INSERT": {"tenant_id", "rate_units"}})
	grant("billing_balances", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "available_units", "reserved_units"},
		"UPDATE": {"available_units", "reserved_units", "updated_at"}})
	grant("billing_ledger_entries", []string{"SELECT"}, map[string][]string{"INSERT": {
		"tenant_id", "entry_type", "amount_units", "available_after", "reserved_after", "message_id", "blast_id", "rate_id",
		"reference", "reason"}})
	grant("message_charges", []string{"SELECT"}, map[string][]string{
		"INSERT": {"tenant_id", "message_id", "rate_id", "amount_units", "blast_id"},
		"UPDATE": {"state", "settled_at"}})
	want = append(want, "messages.accepted_at INSERT", "messages.blast_id INSERT", "idempotency_keys.blast_id INSERT",
		"idempotency_keys.blast_id UPDATE", "messages.sender_id_generation INSERT", "blasts.sender_id_generation INSERT",
		"dispatch_jobs.held_at UPDATE", "dispatch_jobs.held_sender_id UPDATE", "dispatch_jobs.held_sender_id_generation UPDATE")
	slices.Sort(want)
	if !slices.Equal(privileges, want) {
		t.Errorf("sms_app privileges = %v, want %v", privileges, want)
	}
}

// TestIntegrationApplicationRoleCannotCreateOrBypass connects as sms_app and tries everything the
// role must not be able to do.
func TestIntegrationApplicationRoleCannotCreateOrBypass(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)
	app := open(t, roles.App)

	if who := value[string](t, ctx, app, `SELECT current_user || ' ' || session_user`); who != "sms_app sms_app" {
		t.Errorf("connected as %q, want sms_app", who)
	}
	denied := []string{
		`CREATE TABLE public.app_made (id int)`,
		`CREATE TABLE app_made_unqualified (id int)`,
		`CREATE VIEW app_view AS SELECT 1`,
		`CREATE FUNCTION app_fn() RETURNS int LANGUAGE sql AS 'SELECT 1'`,
		`CREATE SCHEMA app_schema`,
		`CREATE TEMPORARY TABLE app_temp (id int)`,
		`TRUNCATE tenants`,
		`DELETE FROM tenants`,
		`INSERT INTO tenants (id, display_name) VALUES (uuidv7(), 'Chosen ID')`,
		`INSERT INTO tenants (display_name, status) VALUES ('Chosen status', 'active')`,
		`UPDATE tenants SET display_name = 'x'`,
		`ALTER TABLE tenants DISABLE ROW LEVEL SECURITY`,
		`DROP TABLE tenants`,
		`SELECT count(*) FROM goose_db_version`,
		`SET ROLE sms_migrator`,
		// Messaging tables (Phase 4 Group 2): no deletion, no rewriting of history or receipts, no
		// moving a row to another tenant, no choosing database-set columns.
		`TRUNCATE messages`,
		`DELETE FROM messages`,
		`DELETE FROM api_keys`,
		`UPDATE messages SET tenant_id = tenant_id`,
		`UPDATE messages SET destination = destination`,
		`UPDATE api_keys SET secret_hash = secret_hash`,
		`UPDATE message_status_history SET source = source`,
		`DELETE FROM message_status_history`,
		`UPDATE message_receipts SET effect = effect`,
		`DELETE FROM provider_receipts`,
		`UPDATE provider_receipts SET receipt_status = receipt_status`,
		`INSERT INTO messages (tenant_id, destination, sender_id, encoding, segment_count, status) VALUES (uuidv7(), '+639000000001', 'X', 'gsm7', 1, 'delivered')`,
		`ALTER TABLE messages DISABLE ROW LEVEL SECURITY`,
		// Portal tables (Phase 4 Group 3): no deletion, no rewriting of credentials, roles or
		// sessions, no moving a user or a directory entry to another tenant.
		`TRUNCATE portal_users`,
		`DELETE FROM portal_users`,
		`DELETE FROM portal_sessions`,
		`DELETE FROM portal_login_directory`,
		`UPDATE portal_users SET password_hash = password_hash`,
		`UPDATE portal_users SET role = role`,
		`UPDATE portal_users SET email = email`,
		`UPDATE portal_users SET tenant_id = tenant_id`,
		`UPDATE portal_sessions SET secret_hash = secret_hash`,
		`UPDATE portal_sessions SET expires_at = expires_at`,
		`UPDATE portal_login_directory SET tenant_id = tenant_id`,
		`ALTER TABLE portal_users DISABLE ROW LEVEL SECURITY`,
		// Security audit log (Phase 4 Group 6): append-only; the platform events cannot be read; no
		// rate-limit counter can be truncated; no audit trigger can be disabled.
		`UPDATE security_audit_events SET outcome = outcome`,
		`DELETE FROM security_audit_events`,
		`TRUNCATE security_audit_events`,
		`ALTER TABLE security_audit_events DISABLE TRIGGER security_audit_events_append_only`,
		`ALTER TABLE security_audit_events DISABLE ROW LEVEL SECURITY`,
		`SELECT count(*) FROM platform_security_events`,
		`UPDATE platform_security_events SET outcome = outcome`,
		`DELETE FROM platform_security_events`,
		`TRUNCATE platform_security_events`,
		`TRUNCATE portal_sign_in_failure_budgets`,
		`TRUNCATE portal_sign_in_request_buckets`,
		`UPDATE api_keys SET created_at = created_at`,
		`INSERT INTO security_audit_events (id, tenant_id, occurred_at, action, outcome, actor_type) VALUES (uuidv7(), uuidv7(), now(), 'portal.sign_in', 'success', 'system')`,
		// Usage metering (Phase 4 Group 7): records are append-only, their time is the database's, and
		// no limit or usage table can be truncated.
		`UPDATE message_usage SET segment_count = segment_count`,
		`DELETE FROM message_usage`,
		`TRUNCATE message_usage`,
		`ALTER TABLE message_usage DISABLE TRIGGER message_usage_append_only`,
		`ALTER TABLE message_usage DISABLE ROW LEVEL SECURITY`,
		`INSERT INTO message_usage (tenant_id, message_id, channel, accepted_at, usage_date, encoding, segment_count, idempotency_reference, recorded_at) VALUES (uuidv7(), uuidv7(), 'api', now(), current_date, 'gsm7', 1, '\x00', now())`,
		`UPDATE usage_counters SET period_start = period_start`,
		`UPDATE usage_counters SET tenant_id = tenant_id`,
		`UPDATE usage_quotas SET tenant_id = tenant_id`,
		`TRUNCATE usage_counters`,
		`TRUNCATE usage_quotas`,
		`DELETE FROM usage_quotas`,
		`TRUNCATE organization_rate_buckets`,
		`TRUNCATE api_key_rate_buckets`,
		`TRUNCATE organization_rate_limits`,
		`TRUNCATE api_key_rate_limits`,
		`UPDATE api_key_rate_buckets SET api_key_id = api_key_id`,
	}
	for _, sql := range denied {
		_, err := app.Pool().Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "42501" && pgErr.Code != "42939") {
			t.Errorf("as sms_app, %q: error = %v, want permission denied (42501)", sql, err)
		}
	}
}

func TestIntegrationRequireApplicationRole(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)

	// The application role passes, on every connection of the pool.
	cfg := roles.App
	cfg.MinConns = 2
	app, err := database.Open(ctx, cfg, "sms-roleguard-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	if err := app.Ping(ctx); err != nil {
		t.Fatalf("Ping() as sms_app with RequireApplicationRole: %v", err)
	}

	// Every other role is refused, with the reasons from the catalog (lists in the database's
	// collation order, in which "messages" sorts before "message_status_history").
	refused := []struct {
		name string
		cfg  config.DatabaseConfig
		want []string
	}{
		{"bootstrap superuser", roles.Admin, []string{"is a superuser", "has BYPASSRLS", "has CREATEROLE"}},
		{"migration role", roles.Migrator, []string{
			"owns tables or other relations: admin_bootstrap, admin_recovery_codes, admin_sessions, admin_setup_tokens, " +
				"admin_sign_in_account_source_throttles, admin_sign_in_account_throttles, admin_sign_in_source_throttles, " +
				"admin_users, api_key_rate_buckets, api_key_rate_limits, api_keys, " +
				"billing_balances, billing_ledger_entries, billing_rates, blast_bodies, blast_recipients, blasts, dispatch_jobs, " +
				"goose_db_version, goose_db_version_id_seq, " +
				"idempotency_keys, message_bodies, message_charges, message_receipts, messages, message_status_history, message_usage, " +
				"opt_outs, organization_rate_buckets, organization_rate_limits, platform_admin_audit_events, " +
				"platform_admin_audit_events_seq_seq, platform_opt_outs, platform_security_events, " +
				"portal_login_directory, portal_sessions, portal_sign_in_failure_budgets, portal_sign_in_request_buckets, " +
				"portal_users, provider_rate_buckets, provider_receipts, " +
				"security_audit_events, sender_id_generations, sender_id_holders, sender_id_keys, sender_id_lifecycle_events, " +
				"sender_id_registry_operations, sender_id_registry_operation_steps, sender_id_requests, sender_ids, " +
				"sender_id_sharing_authorizations, sender_id_sharing_members, sender_id_sharing_terms, " +
				"submission_attempts, tenants, usage_counters, usage_quotas, " +
				"webhook_deliveries, webhook_endpoints, webhook_events",
			"owns functions: record_message_usage(uuid,uuid,text,uuid,uuid,timestamp with time zone,date,date,text,integer,bytea,text), " +
				"reject_audit_event_change(), reject_usage_record_change(), restrict_bootstrap_audit_event(), " +
				"sender_id_comparison_key_v1(text), sender_id_registry_guard(), " +
				"take_rate_tokens(uuid,uuid,text,timestamp with time zone,text,integer,integer,integer,integer)",
			"may create objects in schemas: public",
			"has TRUNCATE on: admin_bootstrap, admin_recovery_codes, admin_sessions, admin_setup_tokens, " +
				"admin_sign_in_account_source_throttles, admin_sign_in_account_throttles, admin_sign_in_source_throttles, " +
				"admin_users, api_key_rate_buckets, api_key_rate_limits, api_keys, " +
				"billing_balances, billing_ledger_entries, billing_rates, blast_bodies, blast_recipients, blasts, dispatch_jobs, goose_db_version, " +
				"idempotency_keys, message_bodies, message_charges, message_receipts, " +
				"messages, message_status_history, message_usage, opt_outs, organization_rate_buckets, organization_rate_limits, " +
				"platform_admin_audit_events, platform_opt_outs, platform_security_events, portal_login_directory, portal_sessions, " +
				"portal_sign_in_failure_budgets, portal_sign_in_request_buckets, portal_users, provider_rate_buckets, provider_receipts, " +
				"security_audit_events, sender_id_generations, sender_id_holders, sender_id_keys, sender_id_lifecycle_events, " +
				"sender_id_registry_operations, sender_id_registry_operation_steps, sender_id_requests, sender_ids, " +
				"sender_id_sharing_authorizations, sender_id_sharing_members, sender_id_sharing_terms, " +
				"submission_attempts, tenants, usage_counters, usage_quotas, webhook_deliveries, webhook_endpoints, webhook_events"}},
	}
	for _, tc := range refused {
		db, err := database.Open(ctx, tc.cfg, "sms-roleguard-test", database.RequireApplicationRole())
		if err != nil {
			t.Fatal(err)
		}
		err = db.Ping(ctx)
		db.Close()
		var unsafe *database.UnsafeRoleError
		if !errors.Is(err, database.ErrUnsafeRole) || !errors.As(err, &unsafe) {
			t.Errorf("%s: Ping() = %v, want an UnsafeRoleError", tc.name, err)
			continue
		}
		for _, want := range tc.want {
			if !slices.Contains(unsafe.Problems, want) {
				t.Errorf("%s: problems %q do not include %q", tc.name, unsafe.Problems, want)
			}
		}
		if strings.Contains(err.Error(), tc.cfg.Password.Reveal()) {
			t.Errorf("%s: the error contains the password", tc.name)
		}
	}
}

// TestIntegrationApplicationRoleCheckDetectsExtraPrivileges grants the application role, in one
// database only, each privilege it must not have, and checks that the guard reports it.
func TestIntegrationApplicationRoleCheckDetectsExtraPrivileges(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)
	admin := open(t, roles.Admin)
	app := open(t, roles.App)

	if err := database.CheckApplicationRole(ctx, app.Pool()); err != nil {
		t.Fatalf("CheckApplicationRole() before any change: %v", err)
	}
	cases := []struct {
		grant, revoke, want string
	}{
		{`GRANT CREATE ON SCHEMA public TO sms_app`, `REVOKE CREATE ON SCHEMA public FROM sms_app`,
			"may create objects in schemas: public"},
		{`GRANT TRUNCATE ON tenants TO sms_app`, `REVOKE TRUNCATE ON tenants FROM sms_app`,
			"has TRUNCATE on: tenants"},
		{`GRANT CREATE ON DATABASE ` + pgx.Identifier{roles.Admin.Name}.Sanitize() + ` TO sms_app`,
			`REVOKE CREATE ON DATABASE ` + pgx.Identifier{roles.Admin.Name}.Sanitize() + ` FROM sms_app`,
			"may create schemas in the database"},
		{`CREATE TABLE public.handed_over (id int); ALTER TABLE public.handed_over OWNER TO sms_app`,
			`DROP TABLE public.handed_over`, "owns tables or other relations: handed_over"},
		{`CREATE SCHEMA app_owned AUTHORIZATION sms_app`, `DROP SCHEMA app_owned`, "owns schemas: app_owned"},
	}
	for _, tc := range cases {
		mustExec(t, ctx, admin, tc.grant)
		err := database.CheckApplicationRole(ctx, app.Pool())
		var unsafe *database.UnsafeRoleError
		if !errors.As(err, &unsafe) || !slices.Contains(unsafe.Problems, tc.want) {
			t.Errorf("after %q: CheckApplicationRole() = %v, want a problem %q", tc.grant, err, tc.want)
		}
		mustExec(t, ctx, admin, tc.revoke)
		if err := database.CheckApplicationRole(ctx, app.Pool()); err != nil {
			t.Errorf("after %q: CheckApplicationRole() = %v, want nil", tc.revoke, err)
		}
	}
}

func TestIntegrationCheckMigrationRole(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)
	if err := database.CheckMigrationRole(ctx, open(t, roles.Migrator).Pool()); err != nil {
		t.Errorf("CheckMigrationRole() as sms_migrator = %v, want nil", err)
	}
	err := database.CheckMigrationRole(ctx, open(t, roles.Admin).Pool())
	var unsafe *database.UnsafeRoleError
	if !errors.As(err, &unsafe) || !slices.Contains(unsafe.Problems, "is a superuser") {
		t.Errorf("CheckMigrationRole() as the superuser = %v, want a refusal", err)
	}
}

// The platform administration roles (Phase 4 Group 8, G8-19, G8-48) pass their own checks and refuse
// each other's purpose: cmd/admin never runs as sms_app or sms_admin_bootstrap, and the bootstrap never
// runs as sms_admin.
func TestIntegrationCheckAdministrationAndBootstrapRoles(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)
	adminRole := open(t, dbtest.RoleConfig(t, roles.Admin, dbroles.Admin))
	bootstrap := open(t, dbtest.RoleConfig(t, roles.Admin, dbroles.AdminBootstrap))
	app := open(t, roles.App)
	super := open(t, roles.Admin)

	if err := database.CheckAdministrationRole(ctx, adminRole.Pool()); err != nil {
		t.Errorf("CheckAdministrationRole() as sms_admin = %v, want nil", err)
	}
	if err := database.CheckBootstrapRole(ctx, bootstrap.Pool()); err != nil {
		t.Errorf("CheckBootstrapRole() as sms_admin_bootstrap = %v, want nil", err)
	}
	if err := database.CheckApplicationRole(ctx, adminRole.Pool()); err != nil {
		t.Errorf("CheckApplicationRole() as sms_admin = %v, want nil (the same limits)", err)
	}
	for _, tc := range []struct {
		name  string
		check func(context.Context, database.Querier) error
		db    *database.DB
		want  string
	}{
		{"administration as sms_app", database.CheckAdministrationRole, app, "is not sms_admin"},
		{"administration as sms_admin_bootstrap", database.CheckAdministrationRole, bootstrap, "is not sms_admin"},
		{"administration as the superuser", database.CheckAdministrationRole, super, "is a superuser"},
		{"bootstrap as sms_admin", database.CheckBootstrapRole, adminRole, "is not sms_admin_bootstrap"},
		{"bootstrap as sms_app", database.CheckBootstrapRole, app, "is not sms_admin_bootstrap"},
		{"bootstrap as the superuser", database.CheckBootstrapRole, super, "is a superuser"},
	} {
		err := tc.check(ctx, tc.db.Pool())
		var unsafe *database.UnsafeRoleError
		if !errors.As(err, &unsafe) || !slices.Contains(unsafe.Problems, tc.want) {
			t.Errorf("%s: %v, want a refusal with %q", tc.name, err, tc.want)
		}
	}

	// Every new connection is checked.
	cfg := dbtest.RoleConfig(t, roles.Admin, dbroles.Admin)
	ok, err := database.Open(ctx, cfg, "sms-roleguard-test", database.RequireAdministrationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ok.Close)
	if err := ok.Ping(ctx); err != nil {
		t.Errorf("Ping() as sms_admin with RequireAdministrationRole: %v", err)
	}
	wrong, err := database.Open(ctx, roles.App, "sms-roleguard-test", database.RequireAdministrationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wrong.Close)
	if err := wrong.Ping(ctx); !errors.Is(err, database.ErrUnsafeRole) {
		t.Errorf("Ping() as sms_app with RequireAdministrationRole = %v, want ErrUnsafeRole", err)
	}
	boot, err := database.Open(ctx, cfg, "sms-roleguard-test", database.RequireBootstrapRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(boot.Close)
	if err := boot.Ping(ctx); !errors.Is(err, database.ErrUnsafeRole) {
		t.Errorf("Ping() as sms_admin with RequireBootstrapRole = %v, want ErrUnsafeRole", err)
	}
}

// aclSnapshot returns the privileges and owners provisioning manages, to compare runs.
func aclSnapshot(t *testing.T, ctx context.Context, admin *database.DB) string {
	t.Helper()
	return value[string](t, ctx, admin, `
		SELECT concat_ws(' | ',
		    (SELECT datacl::text FROM pg_database WHERE datname = current_database()),
		    (SELECT nspacl::text FROM pg_namespace WHERE nspname = 'public'),
		    (SELECT string_agg(defaclacl::text, ',') FROM pg_default_acl),
		    (SELECT string_agg(relname || ':' || pg_get_userbyid(relowner) || ':' || coalesce(relacl::text, ''), ','
		                       ORDER BY relname) FROM pg_class WHERE relnamespace = 'public'::regnamespace))`)
}

func TestIntegrationProvisioningIsIdempotent(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t) // provisioned once, then migrated
	admin := open(t, roles.Admin)
	before := aclSnapshot(t, ctx, admin)
	for range 2 {
		mustExec(t, ctx, admin, dbroles.ProvisionSQL)
	}
	if after := aclSnapshot(t, ctx, admin); after != before {
		t.Errorf("provisioning again changed privileges or owners:\nbefore %s\nafter  %s", before, after)
	}
	if n := value[int](t, ctx, admin, `SELECT count(*) FROM tenants`); n != 0 {
		t.Errorf("tenants has %d rows", n)
	}
}

// TestIntegrationProvisioningUpgradesAnExistingDatabase reproduces a database created before role
// separation: the baseline migration applied by the bootstrap superuser, so goose's version table
// belongs to it. Provisioning transfers that table to sms_migrator and keeps its rows; the migration
// role can then apply the remaining migrations.
func TestIntegrationProvisioningUpgradesAnExistingDatabase(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	adminCfg := dbtest.NewDatabase(t)
	admin := open(t, adminCfg)

	// The pre-role-separation state: privileges of a plain database, baseline applied as superuser.
	// (Not DROP OWNED BY: it would also revoke the roles' privileges on every other database.)
	dbName := pgx.Identifier{adminCfg.Name}.Sanitize()
	mustExec(t, ctx, admin,
		`REVOKE ALL ON DATABASE `+dbName+` FROM sms_migrator, sms_app`,
		`REVOKE ALL ON SCHEMA public FROM sms_migrator, sms_app`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE sms_migrator GRANT EXECUTE ON FUNCTIONS TO PUBLIC`,
		`GRANT CONNECT, TEMPORARY ON DATABASE `+dbName+` TO PUBLIC`,
		`GRANT USAGE ON SCHEMA public TO PUBLIC`)
	baseline, err := migrations.FS.ReadFile("20261125041208_baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	runMigrations(t, ctx, admin, fstest.MapFS{"20261125041208_baseline.sql": {Data: baseline}})
	if owner := value[string](t, ctx, admin, `SELECT tableowner FROM pg_tables WHERE tablename = 'goose_db_version'`); owner != adminCfg.User {
		t.Fatalf("goose_db_version owner = %s, want the bootstrap role %s", owner, adminCfg.User)
	}
	rowsBefore := value[string](t, ctx, admin, `SELECT string_agg(version_id || ':' || tstamp, ',' ORDER BY id) FROM goose_db_version`)

	// The upgrade: provisioning, then the migrate command's work as the migration role.
	mustExec(t, ctx, admin, dbroles.ProvisionSQL)
	if owner := value[string](t, ctx, admin, `SELECT tableowner FROM pg_tables WHERE tablename = 'goose_db_version'`); owner != dbroles.Migrator {
		t.Errorf("after provisioning, goose_db_version owner = %s, want %s", owner, dbroles.Migrator)
	}
	if rowsAfter := value[string](t, ctx, admin, `SELECT string_agg(version_id || ':' || tstamp, ',' ORDER BY id) FROM goose_db_version`); rowsAfter != rowsBefore {
		t.Errorf("goose_db_version rows changed: %s -> %s", rowsBefore, rowsAfter)
	}
	migrator := open(t, dbtest.RoleConfig(t, adminCfg, dbroles.Migrator))
	if err := database.CheckMigrationRole(ctx, migrator.Pool()); err != nil {
		t.Fatal(err)
	}
	runMigrations(t, ctx, migrator, migrations.FS)
	if v := value[int64](t, ctx, admin, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`); v != 20261214090300 {
		t.Errorf("version after upgrade = %d", v)
	}
	if err := database.CheckApplicationRole(ctx, open(t, dbtest.RoleConfig(t, adminCfg, dbroles.App)).Pool()); err != nil {
		t.Errorf("application role after upgrade: %v", err)
	}
}

func TestIntegrationProvisioningRefusesUnsafeStates(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	adminCfg := dbtest.NewDatabase(t)
	admin := open(t, adminCfg)

	// An object in schema public owned by someone else is reported, not taken over or dropped.
	mustExec(t, ctx, admin, `CREATE TABLE public.left_behind (id int)`, `INSERT INTO public.left_behind VALUES (7)`)
	before := aclSnapshot(t, ctx, admin)
	_, err := admin.Pool().Exec(ctx, dbroles.ProvisionSQL)
	if err == nil || !strings.Contains(err.Error(), "left_behind (owner "+adminCfg.User+")") {
		t.Errorf("provisioning with a foreign-owned table: error = %v, want it to name left_behind", err)
	}
	if after := aclSnapshot(t, ctx, admin); after != before {
		t.Errorf("a failed provisioning changed privileges or owners:\nbefore %s\nafter  %s", before, after)
	}
	if n := value[int](t, ctx, admin, `SELECT id FROM public.left_behind`); n != 7 {
		t.Errorf("left_behind data changed: %d", n)
	}
	mustExec(t, ctx, admin, `DROP TABLE public.left_behind`)

	// Only a superuser may provision.
	migrator := open(t, dbtest.RoleConfig(t, adminCfg, dbroles.Migrator))
	if _, err := migrator.Pool().Exec(ctx, dbroles.ProvisionSQL); err == nil ||
		!strings.Contains(err.Error(), "must run as a superuser") {
		t.Errorf("provisioning as sms_migrator: error = %v, want a refusal", err)
	}
}

func runMigrations(t *testing.T, ctx context.Context, db *database.DB, fsys fs.FS) {
	t.Helper()
	sqlDB := stdlib.OpenDBFromPool(db.Pool())
	defer func() { _ = sqlDB.Close() }() // the pool stays open; nothing to report
	runner, err := migration.New(sqlDB, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// TestIntegrationLimitFunctionsAreInvoker checks the two Group 7 hot-path functions (owner decision G7-25,
// decision log §24): SECURITY INVOKER, no function-level setting but a fixed search_path (no row_security
// or role change), owned
// by the migration role, EXECUTE for sms_app only (not PUBLIC), and row-level security still applied to
// what they write: without a tenant context, or for another tenant, the write is refused.
func TestIntegrationLimitFunctionsAreInvoker(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	roles := dbtest.NewMigratedDatabase(t)
	admin := open(t, roles.Admin)
	app := open(t, roles.App)

	rows, err := admin.Pool().Query(ctx, `
		SELECT p.proname, p.prosecdef, coalesce(array_to_string(p.proconfig, ','), ''), pg_get_userbyid(p.proowner),
		       coalesce((SELECT string_agg(g.name, ',' ORDER BY g.name COLLATE "C")
		                 FROM (SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee)::text END AS name
		                       FROM aclexplode(p.proacl) AS a WHERE a.privilege_type = 'EXECUTE') AS g), '')
		FROM pg_proc AS p JOIN pg_namespace AS n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.proname IN ('take_rate_tokens', 'record_message_usage')
		ORDER BY p.proname`)
	if err != nil {
		t.Fatal(err)
	}
	type fn struct {
		name, config, owner, execute string
		definer                      bool
	}
	var got []fn
	for rows.Next() {
		var f fn
		if err := rows.Scan(&f.name, &f.definer, &f.config, &f.owner, &f.execute); err != nil {
			t.Fatal(err)
		}
		got = append(got, f)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("functions %+v, want record_message_usage and take_rate_tokens", got)
	}
	for _, f := range got {
		if f.definer || f.config != "search_path=pg_catalog, public" || f.owner != "sms_migrator" || f.execute != "sms_app,sms_migrator" {
			t.Errorf("%s: SECURITY DEFINER %t, settings %q, owner %s, EXECUTE %q; want invoker, the search_path only, sms_migrator, sms_app and the owner",
				f.name, f.definer, f.config, f.owner, f.execute)
		}
	}
	if n := value[int64](t, ctx, admin, `SELECT count(*) FROM pg_proc AS p JOIN pg_namespace AS n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.prosecdef`); n != 0 {
		t.Errorf("%d SECURITY DEFINER functions in public, want none", n)
	}

	// Row-level security applies inside the functions: they write as sms_app, so without a tenant context
	// (and so for any tenant other than the context's) the insert is refused by the policies.
	tenant := value[string](t, ctx, admin, `INSERT INTO tenants (display_name) VALUES ('Invoker check') RETURNING id::text`)
	_, err = app.Pool().Exec(ctx, `SELECT * FROM take_rate_tokens($1::uuid, NULL, 'submit', now(), NULL, 0, 0, 20, 100)`, tenant)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("take_rate_tokens without a tenant context: %v, want a row-level security refusal (42501)", err)
	}
	_, err = app.Pool().Exec(ctx, `SELECT * FROM record_message_usage($1::uuid, uuidv7(), 'api', uuidv7(), NULL, now(),
		current_date, date_trunc('month', current_date)::date, 'gsm7', 1, '\x00'::bytea, NULL)`, tenant)
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("record_message_usage without a tenant context: %v, want a row-level security refusal (42501)", err)
	}
}
