package httpserver

import (
	"context"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// PortalUsageService reads an organization's usage (implemented by usage.Service).
type PortalUsageService interface {
	Summary(ctx context.Context, tenantID tenancy.ID) (usage.Summary, error)
}

// GetUsage implements GET /portal/v1/usage: the organization's accepted messages and segments and its
// configured quotas, for every role (usage:read, G7-12). The tenant comes from the session; row-level
// security limits the queries to it as well.
func (a *portalAPI) GetUsage(w http.ResponseWriter, r *http.Request, _ portalapi.GetUsageParams) {
	p, ok := a.require(w, r, portal.PermissionUsageRead)
	if !ok {
		return
	}
	sum, err := a.usage.Summary(r.Context(), p.TenantID)
	if err != nil {
		a.serverError(w, r, "read usage", err)
		return
	}
	out := portalapi.UsageSummary{
		TimeZone:  portalapi.UsageSummaryTimeZone(usage.TimeZone),
		Today:     toPortalUsagePeriod(sum.Today),
		ThisMonth: toPortalUsagePeriod(sum.ThisMonth),
		Days:      make([]portalapi.UsagePeriod, len(sum.Days)),
		Months:    make([]portalapi.UsagePeriod, len(sum.Months)),
		Quotas:    make([]portalapi.UsageQuota, len(sum.Quotas)),
	}
	for i, d := range sum.Days {
		out.Days[i] = toPortalUsagePeriod(d)
	}
	for i, m := range sum.Months {
		out.Months[i] = toPortalUsagePeriod(m)
	}
	for i, q := range sum.Quotas {
		out.Quotas[i] = portalapi.UsageQuota{
			Metric: portalapi.UsageQuotaMetric(q.Metric), Period: portalapi.UsageQuotaPeriod(q.Period), Limit: q.Value, Used: q.Used,
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func toPortalUsagePeriod(t usage.Totals) portalapi.UsagePeriod {
	return portalapi.UsagePeriod{PeriodStart: openapi_types.Date{Time: t.Start}, AcceptedMessages: t.Messages, AcceptedSegments: t.Segments}
}
