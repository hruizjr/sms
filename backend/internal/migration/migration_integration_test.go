//go:build integration

package migration_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/migration"
	"github.com/hruizjr/sms/backend/migrations"
)

// Versions of the embedded migrations.
const (
	baselineVersion  = 20261125041208 // migrations/20261125041208_baseline.sql
	tenantsVersion   = 20261126175603 // migrations/20261126175603_create_tenants.sql
	messagingVersion = 20261127150000 // migrations/20261127150000_create_messaging.sql
	portalVersion    = 20261127200000 // migrations/20261127200000_create_portal_accounts.sql
	securityVersion  = 20261128120000 // migrations/20261128120000_create_security_audit_and_sign_in_limits.sql
	limitsVersion    = 20261128180000 // migrations/20261128180000_create_api_limits_and_usage.sql
	blastsVersion    = 20261209120000 // migrations/20261209120000_create_blasts.sql
	optOutsVersion   = 20261210120000 // migrations/20261210120000_create_opt_outs.sql
	webhooksVersion  = 20261210180000 // migrations/20261210180000_create_webhooks.sql
	billingVersion   = 20261210230000 // migrations/20261210230000_create_billing.sql
	fairVersion      = 20261210235000 // migrations/20261210235000_fair_sending.sql
	adminVersion     = 20261211090000 // migrations/20261211090000_create_platform_administration.sql
	orgsVersion      = 20261212090000 // migrations/20261212090000_admin_organizations_and_limits.sql
	eventsVersion    = 20261213090000 // migrations/20261213090000_admin_security_events.sql
	senderIDVersion  = 20261214090000 // migrations/20261214090000_sender_id_lifecycle.sql
	backfillVersion  = 20261214090100 // migrations/20261214090100_sender_id_backfill.sql
	indexesVersion   = 20261214090200 // migrations/20261214090200_sender_id_indexes.sql
	validateVersion  = 20261214090300 // migrations/20261214090300_sender_id_validate.sql
	latestVersion    = 20261215090000 // migrations/20261215090000_sender_id_sharing.sql
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// sqlDB opens a database/sql handle on cfg backed by the shared pool package, as cmd/migrate does.
func sqlDB(t *testing.T, cfg config.DatabaseConfig) (*database.DB, *sql.DB) {
	t.Helper()
	db, err := database.Open(context.Background(), cfg, "sms-migration-test")
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	sdb := stdlib.OpenDBFromPool(db.Pool())
	t.Cleanup(func() {
		_ = sdb.Close()
		db.Close()
	})
	return db, sdb
}

func newRunner(t *testing.T, sdb *sql.DB, fsys fstest.MapFS) *migration.Runner {
	t.Helper()
	var r *migration.Runner
	var err error
	if fsys == nil {
		r, err = migration.New(sdb, migrations.FS)
	} else {
		r, err = migration.New(sdb, fsys)
	}
	if err != nil {
		t.Fatalf("migration.New() error: %v", err)
	}
	return r
}

// TestIntegrationEmbeddedMigrations applies, rolls back and re-applies the real migrations as the
// migration role, as the migrate command does, and checks the resulting tables and their owner.
func TestIntegrationEmbeddedMigrations(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	db, sdb := sqlDB(t, dbtest.RoleConfig(t, dbtest.NewDatabase(t), dbroles.Migrator))
	runner := newRunner(t, sdb, nil)

	statuses, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if len(statuses) == 0 || statuses[0].State != goose.StatePending {
		t.Fatalf("a fresh database must have every migration pending, got %+v", statuses)
	}

	results, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up() error: %v", err)
	}
	if len(results) != len(statuses) {
		t.Errorf("Up() applied %d migrations, want %d", len(results), len(statuses))
	}
	assertVersion(t, ctx, runner, latestVersion)

	statuses, err = runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	for _, s := range statuses {
		if s.State != goose.StateApplied || s.AppliedAt.IsZero() {
			t.Errorf("after Up(), %s is %s, want applied", s.Source.Path, s.State)
		}
	}

	// The complete list of tables, each owned by the migration role. Update this list deliberately
	// with every migration that adds or removes a table.
	want := []string{
		"public.admin_bootstrap sms_migrator", "public.admin_recovery_codes sms_migrator", "public.admin_sessions sms_migrator",
		"public.admin_setup_tokens sms_migrator", "public.admin_sign_in_account_source_throttles sms_migrator",
		"public.admin_sign_in_account_throttles sms_migrator", "public.admin_sign_in_source_throttles sms_migrator",
		"public.admin_users sms_migrator",
		"public.api_key_rate_buckets sms_migrator", "public.api_key_rate_limits sms_migrator",
		"public.api_keys sms_migrator", "public.billing_balances sms_migrator", "public.billing_ledger_entries sms_migrator",
		"public.billing_rates sms_migrator", "public.blast_bodies sms_migrator", "public.blast_recipients sms_migrator",
		"public.blasts sms_migrator", "public.dispatch_jobs sms_migrator", "public.goose_db_version sms_migrator",
		"public.idempotency_keys sms_migrator", "public.message_bodies sms_migrator", "public.message_charges sms_migrator",
		"public.message_receipts sms_migrator",
		"public.message_status_history sms_migrator", "public.message_usage sms_migrator", "public.messages sms_migrator",
		"public.opt_outs sms_migrator", "public.organization_rate_buckets sms_migrator",
		"public.organization_rate_limits sms_migrator", "public.platform_admin_audit_events sms_migrator",
		"public.platform_opt_outs sms_migrator",
		"public.platform_security_events sms_migrator", "public.portal_login_directory sms_migrator",
		"public.portal_sessions sms_migrator", "public.portal_sign_in_failure_budgets sms_migrator",
		"public.portal_sign_in_request_buckets sms_migrator", "public.portal_users sms_migrator",
		"public.provider_rate_buckets sms_migrator",
		"public.provider_receipts sms_migrator", "public.security_audit_events sms_migrator",
		"public.sender_id_generations sms_migrator", "public.sender_id_holders sms_migrator", "public.sender_id_keys sms_migrator", "public.sender_id_lifecycle_events sms_migrator",
		"public.sender_id_registry_operation_steps sms_migrator", "public.sender_id_registry_operations sms_migrator", "public.sender_id_requests sms_migrator",
		"public.sender_id_sharing_authorizations sms_migrator", "public.sender_id_sharing_members sms_migrator", "public.sender_id_sharing_terms sms_migrator",
		"public.sender_ids sms_migrator", "public.submission_attempts sms_migrator", "public.tenants sms_migrator",
		"public.usage_counters sms_migrator", "public.usage_quotas sms_migrator",
		"public.webhook_deliveries sms_migrator", "public.webhook_endpoints sms_migrator", "public.webhook_events sms_migrator",
	}
	group8SenderIDs := []string{"public.sender_id_generations sms_migrator", "public.sender_id_holders sms_migrator", "public.sender_id_keys sms_migrator", "public.sender_id_lifecycle_events sms_migrator", "public.sender_id_registry_operation_steps sms_migrator", "public.sender_id_registry_operations sms_migrator", "public.sender_id_requests sms_migrator", "public.sender_id_sharing_authorizations sms_migrator", "public.sender_id_sharing_members sms_migrator", "public.sender_id_sharing_terms sms_migrator"}
	afterEvents := slices.DeleteFunc(slices.Clone(want), func(s string) bool { return slices.Contains(group8SenderIDs, s) })
	group13 := []string{"public.billing_balances sms_migrator", "public.billing_ledger_entries sms_migrator",
		"public.billing_rates sms_migrator", "public.message_charges sms_migrator"}
	group12 := []string{"public.webhook_deliveries sms_migrator", "public.webhook_endpoints sms_migrator",
		"public.webhook_events sms_migrator"}
	group11 := []string{"public.opt_outs sms_migrator", "public.platform_opt_outs sms_migrator"}
	group10 := []string{"public.blast_bodies sms_migrator", "public.blast_recipients sms_migrator", "public.blasts sms_migrator"}
	group7 := []string{"public.api_key_rate_buckets sms_migrator", "public.api_key_rate_limits sms_migrator",
		"public.message_usage sms_migrator", "public.organization_rate_buckets sms_migrator",
		"public.organization_rate_limits sms_migrator", "public.usage_counters sms_migrator", "public.usage_quotas sms_migrator"}
	group6 := []string{"public.platform_security_events sms_migrator", "public.portal_sign_in_failure_budgets sms_migrator",
		"public.portal_sign_in_request_buckets sms_migrator", "public.security_audit_events sms_migrator"}
	group14 := []string{"public.provider_rate_buckets sms_migrator"}
	afterFair := slices.DeleteFunc(slices.Clone(afterEvents), func(s string) bool {
		return strings.HasPrefix(s, "public.admin_") || s == "public.platform_admin_audit_events sms_migrator"
	})
	afterBilling := slices.DeleteFunc(slices.Clone(afterFair), func(s string) bool { return slices.Contains(group14, s) })
	afterWebhooks := slices.DeleteFunc(slices.Clone(afterBilling), func(s string) bool { return slices.Contains(group13, s) })
	afterOptOuts := slices.DeleteFunc(slices.Clone(afterWebhooks), func(s string) bool { return slices.Contains(group12, s) })
	afterBlasts := slices.DeleteFunc(slices.Clone(afterOptOuts), func(s string) bool { return slices.Contains(group11, s) })
	afterLimits := slices.DeleteFunc(slices.Clone(afterBlasts), func(s string) bool { return slices.Contains(group10, s) })
	afterSecurity := slices.DeleteFunc(slices.Clone(afterLimits), func(s string) bool { return slices.Contains(group7, s) })
	afterPortal := slices.DeleteFunc(slices.Clone(afterSecurity), func(s string) bool { return slices.Contains(group6, s) })
	afterMessaging := slices.DeleteFunc(slices.Clone(afterPortal), func(s string) bool { return strings.HasPrefix(s, "public.portal_") })
	afterTenants := []string{"public.goose_db_version sms_migrator", "public.tenants sms_migrator"}
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, want) {
		t.Errorf("tables after migrating = %v, want %v", got, want)
	}

	// Up is idempotent.
	again, err := runner.Up(ctx)
	if err != nil || len(again) != 0 {
		t.Errorf("second Up() = %d results, %v; want 0, nil", len(again), err)
	}

	// Down rolls back one migration at a time (local development and tests only): first the sender ID sharing
	// migration of pull request 8.5b (columns and audit lists only, no table), then the four sender ID
	// lifecycle migrations of pull request 8.5a (the validation's foreign keys, the indexes, the back-fill's
	// comparison function, then the expand step's tables, columns, grants and audit lists), then the security events
	// grant and audit constraints of pull request 8.4 (no table; sms_admin can no longer read security
	// events), then the administration grants and audit constraints of pull request 8.3 (no table; sms_admin
	// loses its access to the registry), then the platform administration tables, then the fair sending changes, then the billing tables, then the webhook tables, then
	// the opt-out tables, then the blast tables,
	// then the API limits and usage tables, then the security audit and sign-in limit tables, then the portal
	// tables, then the messaging tables, then the tenants table, then the baseline. Rolling back past
	// zero is reported.
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, validateVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, want) {
		t.Errorf("tables after rolling back the sender ID sharing migration = %v, want %v", got, want)
	}
	var hasShared bool
	if err := db.Pool().QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'sender_ids' AND column_name = 'is_shared')`).Scan(&hasShared); err != nil || hasShared {
		t.Errorf("sender_ids.is_shared still exists after rolling back the sharing migration (%v)", err)
	}
	for _, v := range []int64{indexesVersion, backfillVersion, senderIDVersion} {
		if _, err := runner.Down(ctx); err != nil {
			t.Fatalf("Down() error: %v", err)
		}
		assertVersion(t, ctx, runner, v)
		if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, want) {
			t.Errorf("tables after rolling back to %d = %v, want %v", v, got, want)
		}
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, eventsVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterEvents) {
		t.Errorf("tables after rolling back the sender ID lifecycle migration = %v, want %v", got, afterEvents)
	}
	var appInsertsSenderIDs bool
	if err := db.Pool().QueryRow(ctx, `SELECT has_table_privilege('sms_app', 'sender_ids', 'INSERT')`).Scan(&appInsertsSenderIDs); err != nil || !appInsertsSenderIDs {
		t.Errorf("sms_app cannot insert sender IDs after the rollback (%v)", err)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, orgsVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterEvents) {
		t.Errorf("tables after rolling back the admin security events migration = %v, want %v", got, afterEvents)
	}
	var adminReadsEvents bool
	if err := db.Pool().QueryRow(ctx, `SELECT has_table_privilege('sms_admin', 'platform_security_events', 'SELECT')`).Scan(&adminReadsEvents); err != nil || adminReadsEvents {
		t.Errorf("sms_admin can still read platform security events after the rollback (%v)", err)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, adminVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterEvents) {
		t.Errorf("tables after rolling back the admin organizations migration = %v, want %v", got, afterEvents)
	}
	var adminReadsTenants bool
	if err := db.Pool().QueryRow(ctx, `SELECT has_table_privilege('sms_admin', 'tenants', 'SELECT')`).Scan(&adminReadsTenants); err != nil || adminReadsTenants {
		t.Errorf("sms_admin can still read tenants after the rollback (%v)", err)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, fairVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterFair) {
		t.Errorf("tables after rolling back the platform administration migration = %v, want %v", got, afterFair)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, billingVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterBilling) {
		t.Errorf("tables after rolling back the fair sending migration = %v, want %v", got, afterBilling)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, webhooksVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterWebhooks) {
		t.Errorf("tables after rolling back the billing migration = %v, want %v", got, afterWebhooks)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, optOutsVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterOptOuts) {
		t.Errorf("tables after rolling back the webhooks migration = %v, want %v", got, afterOptOuts)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, blastsVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterBlasts) {
		t.Errorf("tables after rolling back the opt-outs migration = %v, want %v", got, afterBlasts)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, limitsVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterLimits) {
		t.Errorf("tables after rolling back the blasts migration = %v, want %v", got, afterLimits)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, securityVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterSecurity) {
		t.Errorf("tables after rolling back the API limits migration = %v, want %v", got, afterSecurity)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, portalVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterPortal) {
		t.Errorf("tables after rolling back the security audit migration = %v, want %v", got, afterPortal)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, messagingVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterMessaging) {
		t.Errorf("tables after rolling back the portal migration = %v, want %v", got, afterMessaging)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, tenantsVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterTenants) {
		t.Errorf("tables after rolling back the messaging migration = %v, want %v", got, afterTenants)
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, baselineVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, afterTenants[:1]) {
		t.Errorf("tables after rolling back the tenants migration = %v, want %v", got, afterTenants[:1])
	}
	if _, err := runner.Down(ctx); err != nil {
		t.Fatalf("Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, 0)
	if _, err := runner.Down(ctx); !errors.Is(err, migration.ErrNothingToRollBack) {
		t.Errorf("Down() at version 0 = %v, want ErrNothingToRollBack", err)
	}

	// And the migrations apply cleanly again after a rollback.
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("Up() after Down() error: %v", err)
	}
	assertVersion(t, ctx, runner, latestVersion)
	if got := tablesAndOwners(t, ctx, db); !slices.Equal(got, want) {
		t.Errorf("tables after re-applying = %v, want %v", got, want)
	}
}

// tablesAndOwners lists "schema.table owner" for every table outside the system schemas.
func tablesAndOwners(t *testing.T, ctx context.Context, db *database.DB) []string {
	t.Helper()
	rows, err := db.Pool().Query(ctx, `
		SELECT schemaname || '.' || tablename || ' ' || tableowner FROM pg_tables
		WHERE schemaname NOT IN ('pg_catalog', 'information_schema') ORDER BY 1`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	return tables
}

func assertVersion(t *testing.T, ctx context.Context, r *migration.Runner, want int64) {
	t.Helper()
	got, err := r.Version(ctx)
	if err != nil {
		t.Fatalf("Version() error: %v", err)
	}
	if got != want {
		t.Errorf("Version() = %d, want %d", got, want)
	}
}

// Test-only migrations, applied to throwaway databases to exercise the runner. They are not part
// of the application schema.
func testMigrations(second string) fstest.MapFS {
	return fstest.MapFS{
		"20000101000001_first.sql": {Data: []byte(`
-- +goose Up
CREATE TABLE runner_probes (id int PRIMARY KEY);
-- +goose Down
DROP TABLE runner_probes;
`)},
		"20000101000002_second.sql": {Data: []byte(second)},
	}
}

func TestIntegrationFailedMigrationRollsBack(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	db, sdb := sqlDB(t, dbtest.NewDatabase(t))
	runner := newRunner(t, sdb, testMigrations(`
-- +goose Up
CREATE TABLE half_applied (id int);
INSERT INTO runner_probes (id) VALUES ('not a number');
-- +goose Down
DROP TABLE half_applied;
`))

	_, err := runner.Up(ctx)
	var partial *goose.PartialError
	if !errors.As(err, &partial) {
		t.Fatalf("Up() error = %v, want a *goose.PartialError", err)
	}
	if len(partial.Applied) != 1 || partial.Failed == nil {
		t.Errorf("PartialError applied %d, failed %v; want 1 applied and the second failed", len(partial.Applied), partial.Failed)
	}
	assertVersion(t, ctx, runner, 20000101000001)

	// The failing migration ran in a transaction, so its first statement was rolled back too.
	var exists bool
	if err := db.Pool().QueryRow(ctx, "SELECT to_regclass('public.half_applied') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check table: %v", err)
	}
	if exists {
		t.Error("table from the failed migration exists; the migration was not atomic")
	}
}

func TestIntegrationUpWaitsForMigrationLock(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	cfg := dbtest.NewDatabase(t)

	// Another migrate process holds goose's session-level advisory lock.
	holder, _ := sqlDB(t, cfg)
	conn, err := holder.Pool().Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire connection: %v", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lock.DefaultLockID); err != nil {
		t.Fatalf("take migration lock: %v", err)
	}

	_, sdb := sqlDB(t, cfg)
	runner := newRunner(t, sdb, nil)
	done := make(chan error, 1)
	go func() {
		_, err := runner.Up(ctx)
		done <- err
	}()

	// While the lock is held, Up must wait and apply nothing.
	select {
	case err := <-done:
		t.Fatalf("Up() finished while another session held the migration lock (error: %v)", err)
	case <-time.After(1500 * time.Millisecond):
	}
	// (goose may already have created its empty version table while checking for pending
	// migrations; what matters is that no migration version has been recorded.)
	var applied int
	if err := conn.QueryRow(ctx, `
		SELECT CASE WHEN to_regclass('public.goose_db_version') IS NULL THEN 0
		ELSE (SELECT count(*) FROM goose_db_version WHERE version_id > 0) END`).Scan(&applied); err != nil {
		t.Fatalf("count applied versions: %v", err)
	}
	if applied != 0 {
		t.Errorf("%d migrations were applied while another session held the migration lock", applied)
	}

	// Once the lock is released, Up proceeds (goose retries the lock every 5 seconds).
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", lock.DefaultLockID); err != nil {
		t.Fatalf("release migration lock: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Up() error after the lock was released: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Up() did not proceed after the lock was released")
	}
	assertVersion(t, ctx, runner, latestVersion)
}

// The security audit, API limits, blasts, opt-outs, webhooks, billing, fair sending and platform administration
// migrations set lock_timeout (AGENTS.md §10.1): while another
// transaction holds a lock on a busy table (api_keys, read by every public API request, or messages), each
// fails within
// seconds and rolls back, instead of queueing behind that transaction and blocking every later query on
// the table.
func TestIntegrationSecurityMigrationLockTimeout(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		version int64 // the migration under test
		before  int64 // the version before it
		// leftover reports a change the migration would have made.
		leftover string
		// locked is the busy table a long transaction reads while the migration runs.
		locked string
	}{
		{"security audit migration", securityVersion, portalVersion, `SELECT to_regclass('security_audit_events') IS NOT NULL
			OR EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'api_keys' AND column_name = 'last_used_at')`, "api_keys"},
		{"API limits migration", limitsVersion, securityVersion, `SELECT to_regclass('message_usage') IS NOT NULL
			OR EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ux_api_keys__tenant_id_id')`, "api_keys"},
		{"blasts migration", blastsVersion, limitsVersion, `SELECT to_regclass('blasts') IS NOT NULL
			OR EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'messages' AND column_name = 'blast_id')`, "messages"},
		{"opt-outs migration", optOutsVersion, blastsVersion, `SELECT to_regclass('opt_outs') IS NOT NULL
			OR EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'blasts' AND column_name = 'opted_out_count')`,
			"security_audit_events"},
		{"webhooks migration", webhooksVersion, optOutsVersion, `SELECT to_regclass('webhook_endpoints') IS NOT NULL
			OR EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ck_security_audit_events__action'
				AND pg_get_constraintdef(oid) LIKE '%webhook_endpoint%')`,
			"security_audit_events"},
		{"billing migration", billingVersion, webhooksVersion, `SELECT to_regclass('billing_ledger_entries') IS NOT NULL
			OR EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ck_security_audit_events__action'
				AND pg_get_constraintdef(oid) LIKE '%billing.%')`,
			"security_audit_events"},
		{"fair sending migration", fairVersion, billingVersion, `SELECT to_regclass('provider_rate_buckets') IS NOT NULL
			OR EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'dispatch_jobs' AND column_name = 'is_blast')`,
			"dispatch_jobs"},
		{"platform administration migration", adminVersion, fairVersion, `SELECT to_regclass('admin_users') IS NOT NULL
			OR EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ck_platform_security_events__action'
				AND pg_get_constraintdef(oid) LIKE '%admin.sign_in%')`,
			"platform_security_events"},
		{"admin organizations and limits migration", orgsVersion, adminVersion, `SELECT EXISTS (SELECT 1 FROM pg_constraint
			WHERE conname = 'ck_security_audit_events__actor' AND pg_get_constraintdef(oid) LIKE '%platform_operator%')
			OR has_table_privilege('sms_admin', 'tenants', 'SELECT')`,
			"security_audit_events"},
		{"admin security events migration", eventsVersion, orgsVersion, `SELECT EXISTS (SELECT 1 FROM pg_constraint
			WHERE conname = 'ck_platform_admin_audit_events__action' AND pg_get_constraintdef(oid) LIKE '%security_events.list%')
			OR has_table_privilege('sms_admin', 'platform_security_events', 'SELECT')`,
			"platform_admin_audit_events"},
		{"sender ID lifecycle migration", senderIDVersion, eventsVersion, `SELECT to_regclass('sender_id_keys') IS NOT NULL
			OR EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'sender_ids' AND column_name = 'status')`,
			"sender_ids"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := testContext(t)
			adminCfg := dbtest.NewDatabase(t)
			db, sdb := sqlDB(t, dbtest.RoleConfig(t, adminCfg, dbroles.Migrator))

			// Every migration before the one under test.
			earlier := fstest.MapFS{}
			entries, err := fs.ReadDir(migrations.FS, ".")
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if !strings.HasSuffix(e.Name(), ".sql") {
					continue
				}
				if v, err := strconv.ParseInt(e.Name()[:14], 10, 64); err != nil || v >= tc.version {
					continue
				}
				b, err := fs.ReadFile(migrations.FS, e.Name())
				if err != nil {
					t.Fatal(err)
				}
				earlier[e.Name()] = &fstest.MapFile{Data: b}
			}
			if _, err := newRunner(t, sdb, earlier).Up(ctx); err != nil {
				t.Fatalf("Up() to the migration before: %v", err)
			}
			runner := newRunner(t, sdb, nil)
			assertVersion(t, ctx, runner, tc.before)

			// A long transaction holds an ACCESS SHARE lock on the busy table (an ordinary read).
			admin, err := database.Open(ctx, adminCfg, "sms-migration-lock-test")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(admin.Close)
			tx, err := admin.Pool().Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, `SELECT count(*) FROM `+tc.locked); err != nil {
				t.Fatal(err)
			}

			start := time.Now()
			_, err = runner.Up(ctx)
			elapsed := time.Since(start)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "55P03" { // lock_not_available
				t.Fatalf("Up() while %s is locked = %v, want a lock timeout (55P03)", tc.locked, err)
			}
			if elapsed > 20*time.Second {
				t.Errorf("Up() waited %v for the lock, want about 5s", elapsed)
			}
			assertVersion(t, ctx, runner, tc.before)
			var exists bool
			if err := db.Pool().QueryRow(ctx, tc.leftover).Scan(&exists); err != nil || exists {
				t.Errorf("the timed-out migration left changes behind (%v)", err)
			}

			// Once the lock is released, the migrations apply.
			if err := tx.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := runner.Up(ctx); err != nil {
				t.Fatalf("Up() after the lock was released: %v", err)
			}
			assertVersion(t, ctx, runner, latestVersion)
		})
	}
}
