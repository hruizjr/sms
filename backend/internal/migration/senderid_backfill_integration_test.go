//go:build integration

package migration_test

import (
	"io/fs"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/migration"
	"github.com/hruizjr/sms/backend/migrations"
)

// migrationsBefore returns the embedded migrations older than version.
func migrationsBefore(t *testing.T, version int64) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		if v, err := strconv.ParseInt(e.Name()[:14], 10, 64); err != nil || v >= version {
			continue
		}
		b, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: b}
	}
	return out
}

// TestIntegrationSenderIDBackfill applies the sender ID lifecycle migrations to a database that already holds
// sender IDs and messages (closure specification §4): every existing sender ID gets approval generation 1, an
// exclusive holder and its comparison key (rule version 1); messages keep generation 1 and reference it; a
// collision of comparison keys stops the migration and changes nothing for the colliding organization (G8-78).
func TestIntegrationSenderIDBackfill(t *testing.T) {
	t.Parallel()

	seed := func(t *testing.T, senderIDs map[string][]string) (*migrationDB, map[string]string) {
		t.Helper()
		ctx := testContext(t)
		cfg := dbtest.NewDatabase(t)
		db, sdb := sqlDB(t, dbtest.RoleConfig(t, cfg, dbroles.Migrator))
		if _, err := newRunner(t, sdb, migrationsBefore(t, senderIDVersion)).Up(ctx); err != nil {
			t.Fatalf("Up() to the migration before: %v", err)
		}
		tenants := map[string]string{}
		for name, ids := range senderIDs {
			var tid string
			if err := db.Pool().QueryRow(ctx, `INSERT INTO tenants (display_name, status) VALUES ($1, 'active') RETURNING id::text`,
				name).Scan(&tid); err != nil {
				t.Fatal(err)
			}
			tenants[name] = tid
			err := pgx.BeginFunc(ctx, db.Pool(), func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tid); err != nil {
					return err
				}
				for _, id := range ids {
					if _, err := tx.Exec(ctx, `INSERT INTO sender_ids (tenant_id, sender_id) VALUES ($1, $2)`, tid, id); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `INSERT INTO messages (tenant_id, destination, sender_id, encoding, segment_count)
						VALUES ($1, '+639170000001', $2, 'gsm7', 1)`, tid, id); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		return &migrationDB{db: db, runner: newRunner(t, sdb, nil)}, tenants
	}

	t.Run("existing sender IDs become exclusive holders", func(t *testing.T) {
		t.Parallel()
		ctx := testContext(t)
		m, tenants := seed(t, map[string][]string{"Alpha Co": {"ALPHA", " Beta "}, "Gamma Co": {"GammaCo"}})
		if _, err := m.runner.Up(ctx); err != nil {
			t.Fatalf("Up(): %v", err)
		}
		assertVersion(t, ctx, m.runner, latestVersion)

		want := map[string]string{"ALPHA": "alpha", " Beta ": "beta", "GammaCo": "gammaco"}
		rows, err := m.db.Pool().Query(ctx, `SELECT original_value, comparison_key, target_tenant_id::text, approval_generation,
			status, mode FROM sender_id_holders ORDER BY comparison_key`)
		if err != nil {
			t.Fatal(err)
		}
		type holder struct {
			Value, Key, Tenant string
			Generation         int32
			Status, Mode       string
		}
		holders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[holder])
		if err != nil {
			t.Fatal(err)
		}
		if len(holders) != 3 {
			t.Fatalf("holders = %+v, want 3", holders)
		}
		for _, h := range holders {
			if want[h.Value] != h.Key || h.Generation != 1 || h.Status != "approved" || h.Mode != "exclusive" {
				t.Errorf("holder %+v, want key %q, generation 1, approved, exclusive", h, want[h.Value])
			}
			if (h.Value == "GammaCo") != (h.Tenant == tenants["Gamma Co"]) {
				t.Errorf("holder %+v belongs to the wrong organization", h)
			}
		}
		for name, tid := range tenants {
			err := pgx.BeginFunc(ctx, m.db.Pool(), func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tid); err != nil {
					return err
				}
				var missing int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM sender_ids s
					WHERE s.comparison_key IS NULL OR s.status <> 'approved' OR s.dispatch_ref IS DISTINCT FROM 'approved'
					   OR NOT EXISTS (SELECT 1 FROM sender_id_generations g WHERE g.tenant_id = s.tenant_id
					                  AND g.sender_id = s.sender_id AND g.approval_generation = 1 AND g.state_ref = 'open')`).
					Scan(&missing); err != nil {
					return err
				}
				if missing != 0 {
					t.Errorf("%s: %d sender IDs were not back-filled", name, missing)
				}
				var wrongGeneration int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM messages WHERE sender_id_generation <> 1`).Scan(&wrongGeneration); err != nil {
					return err
				}
				if wrongGeneration != 0 {
					t.Errorf("%s: %d messages do not have generation 1", name, wrongGeneration)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		var keys int
		if err := m.db.Pool().QueryRow(ctx, `SELECT count(*) FROM sender_id_keys WHERE mode = 'exclusive' AND comparison_rule_version = 1`).
			Scan(&keys); err != nil || keys != 3 {
			t.Errorf("lock rows = %d (%v), want 3", keys, err)
		}
	})

	t.Run("a collision stops the migration", func(t *testing.T) {
		t.Parallel()
		ctx := testContext(t)
		m, _ := seed(t, map[string][]string{"Delta Co": {"ACME"}, "Echo Co": {"acme"}})
		_, err := m.runner.Up(ctx)
		if err == nil || !strings.Contains(err.Error(), "collide") {
			t.Fatalf("Up() = %v, want a collision error", err)
		}
		// The expand step is applied; the back-fill is not recorded, and one organization at most was back-filled.
		assertVersion(t, ctx, m.runner, senderIDVersion)
		var holders int
		if err := m.db.Pool().QueryRow(ctx, `SELECT count(*) FROM sender_id_holders`).Scan(&holders); err != nil || holders != 1 {
			t.Errorf("holders after the collision = %d (%v), want 1 (the first organization only)", holders, err)
		}
	})
}

type migrationDB struct {
	db     *database.DB
	runner *migration.Runner
}
