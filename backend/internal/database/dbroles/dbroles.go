// Package dbroles names the PostgreSQL roles of the application and embeds the script that
// provisions them (Phase 4 Group 1, owner decision RLS-4; decision log §18).
//
//   - Migrator (sms_migrator) runs migrations and owns the application tables.
//   - App (sms_app) is the API's login role: it owns nothing, cannot create objects, and receives
//     only the table privileges that each migration grants explicitly (never TRUNCATE).
//   - Admin (sms_admin) is the platform administration process's login role (cmd/admin; Phase 4
//     Group 8, G8-19), with the same limits as App and its own privileges.
//   - AdminBootstrap (sms_admin_bootstrap) is used only to create the first Super Admin (G8-42,
//     G8-48); the database administrator disables it afterwards.
//   - AdminReview (sms_admin_review) is cmd/admin's cross-tenant reviewer role (G8-59, RLS-3): its own
//     credentials and pool, column-limited SELECT privileges and read-only FOR SELECT policies only,
//     used by the sender ID review queue and conflict indicator.
//
// No role is a superuser or has BYPASSRLS, CREATEROLE, CREATEDB or REPLICATION. The API checks
// its own role on every new connection (database.RequireApplicationRole) and the migrate command
// checks its role before running (database.CheckMigrationRole).
//
// ProvisionSQL is provision.sql, the single source of the role definitions. The local Docker
// Compose database runs the same file (infra/local/postgres-init/10-sms-roles.sh), and
// dbtest.NewDatabase runs it in every integration-test database. Production provisioning is out of
// scope for this group.
package dbroles

import _ "embed" // for go:embed

// Role names. Migrations grant table privileges to App, Admin, AdminBootstrap and AdminReview by these names.
const (
	Migrator       = "sms_migrator"
	App            = "sms_app"
	Admin          = "sms_admin"
	AdminBootstrap = "sms_admin_bootstrap"
	AdminReview    = "sms_admin_review"
)

// ProvisionSQL creates and enforces the roles and the privileges of the current database. It
// must be executed by a superuser connected to the application database; it is idempotent, sets no
// passwords, and never drops a role or any data. See the comment at the top of provision.sql.
//
//go:embed provision.sql
var ProvisionSQL string
