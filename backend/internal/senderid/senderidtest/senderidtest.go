//go:build integration

// Package senderidtest approves sender IDs in integration tests through the development fixture (G8-67), as the
// platform administration role sms_admin: the application role sms_app cannot approve sender IDs.
package senderidtest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// AdminDB opens an sms_admin pool on the database of cfg (any role's settings), closed at the end of the test.
func AdminDB(t testing.TB, ctx context.Context, cfg dbtest.Roles) *database.DB {
	t.Helper()
	adminCfg := dbtest.RoleConfig(t, cfg.Admin, dbroles.Admin)
	adminCfg.MaxConns, adminCfg.MinConns = 2, 0
	db, err := database.Open(ctx, adminCfg, "sms-senderid-test", database.RequireAdministrationRole())
	if err != nil {
		t.Fatalf("open sms_admin pool: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

// Approve approves senderID for tenantID through the fixture, failing the test on an error. Approving a sender ID
// the organization already holds approved changes nothing; one held by another organization fails (G8-69).
func Approve(t testing.TB, ctx context.Context, roles dbtest.Roles, tenantID tenancy.ID, senderID string) {
	t.Helper()
	ApproveWith(t, ctx, AdminDB(t, ctx, roles), tenantID, senderID)
}

// ApproveWith is Approve through an sms_admin pool the test already has (AdminDB).
func ApproveWith(t testing.TB, ctx context.Context, admin *database.DB, tenantID tenancy.ID, senderID string) {
	t.Helper()
	err := admin.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := senderid.ApproveFixture(ctx, tx, tenantID, senderID)
		return err
	})
	if err != nil {
		t.Fatalf("approve sender ID %q: %v", senderID, err)
	}
}
