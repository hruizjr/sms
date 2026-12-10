// Package billingtest prepares organizations for tests that send messages: since Phase 4 Group 13, an organization
// needs a rate and an available balance to send (G13-3, G13-5). Test code only.
package billingtest

import (
	"context"
	"errors"
	"testing"

	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Rate is the synthetic rate per segment that Fund sets: ₱0.3500.
const Rate billing.Amount = 3500

// Credit is the synthetic balance that Fund adds: ₱1,000,000.0000, more than any test sends.
const Credit billing.Amount = 1_000_000 * billing.UnitsPerPeso

// Fund gives tenantID the synthetic Rate and a top-up of Credit, through the billing service (so the changes are
// audited like smsctl's). Calling it again for the same organization adds no second top-up.
func Fund(ctx context.Context, t testing.TB, db *database.DB, tenantID tenancy.ID) {
	t.Helper()
	svc := billing.NewService(db)
	if _, err := svc.SetRate(ctx, tenantID, Rate, "test"); err != nil {
		t.Fatalf("billingtest: set rate: %v", err)
	}
	if _, err := svc.TopUp(ctx, tenantID, Credit, "test-funding", "test"); err != nil && !isReferenceUsed(err) {
		t.Fatalf("billingtest: top up: %v", err)
	}
}

func isReferenceUsed(err error) bool { return errors.Is(err, billing.ErrReferenceUsed) }
