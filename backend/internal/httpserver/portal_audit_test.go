package httpserver

import (
	"testing"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/portalapi"
)

// Every tenant audit action is in the client portal contract's AuditAction enum, so the audit log page never returns
// an undocumented action (for example the sharing actions of pull request 8.5b).
func TestPortalContractListsEveryTenantAuditAction(t *testing.T) {
	t.Parallel()
	for _, a := range audit.TenantActions {
		if !portalapi.AuditAction(a).Valid() {
			t.Errorf("audit action %q is not in contracts/openapi/portal-api-v1.yaml AuditAction", a)
		}
	}
}
