package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/publicapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Request-rate limits and usage quotas at the HTTP boundary (Phase 4 Group 7, decision log §24).

// RequestRateLimiter takes request-rate tokens (implemented by ratelimit.Limiter).
type RequestRateLimiter interface {
	// Take takes a token from the API key's and the organization's bucket of op, both or neither.
	Take(ctx context.Context, tenantID tenancy.ID, keyID [16]byte, op ratelimit.Operation) (ratelimit.Decision, error)
	// TakeOrganization takes a token from the organization's bucket of op only (portal submissions).
	TakeOrganization(ctx context.Context, tenantID tenancy.ID, op ratelimit.Operation) (ratelimit.Decision, error)
}

// LimitMetrics counts refusals (implemented by observability.Metrics). Labels are fixed values only: no
// tenant, key or user.
type LimitMetrics interface {
	ObserveRateLimitRefusal(operation, channel, layer string)
	ObserveQuotaRefusal(channel string)
}

// problemWriter writes a problem document of one API (writePublicProblem or writePortalProblem without
// field errors).
type problemWriter func(w http.ResponseWriter, r *http.Request, status int, slug, title, detail string)

func publicProblem(w http.ResponseWriter, r *http.Request, status int, slug, title, detail string) {
	if status == http.StatusServiceUnavailable {
		// The public contract's 503 uses about:blank (contracts/openapi/README.md §5).
		writeProblem(w, r, status, "The service is temporarily unavailable. Retry after the indicated delay.")
		return
	}
	writePublicProblem(w, r, status, slug, title, detail, nil)
}

func portalProblem(w http.ResponseWriter, r *http.Request, status int, slug, title, detail string) {
	writePortalProblem(w, r, status, slug, title, detail, nil)
}

func setRetryAfter(w http.ResponseWriter, d time.Duration) {
	w.Header().Set("Retry-After", strconv.FormatInt(max(int64(d/time.Second), 1), 10))
}

// rateLimited answers 429 rate-limited with Retry-After. It never says which limit refused (G7-4).
func rateLimited(w http.ResponseWriter, r *http.Request, write problemWriter, retryAfter time.Duration) {
	setRetryAfter(w, retryAfter)
	write(w, r, http.StatusTooManyRequests, "rate-limited", "Too many requests",
		"The request rate limit was exceeded. Retry after the indicated delay.")
}

// limitsBusy answers 503 with Retry-After: 1 (rate-limit or usage contention, G7-17, G7-19): about:blank in
// the public API, service-unavailable in the portal API. Nothing was stored.
func limitsBusy(w http.ResponseWriter, r *http.Request, write problemWriter) {
	w.Header().Set("Retry-After", "1")
	write(w, r, http.StatusServiceUnavailable, "service-unavailable", "Service unavailable",
		"The service is temporarily unavailable. Retry after the indicated delay.")
}

// quotaProblemWriter writes the 429 quota-exceeded problem of one API with its reason member
// (writePublicQuotaProblem or writePortalQuotaProblem).
type quotaProblemWriter func(w http.ResponseWriter, r *http.Request, detail string, reason usage.QuotaReason)

func writePublicQuotaProblem(w http.ResponseWriter, r *http.Request, detail string, reason usage.QuotaReason) {
	why := string(reason)
	body := publicapi.Problem{Type: problemTypeBase + "quota-exceeded", Title: "Usage quota exceeded",
		Status: http.StatusTooManyRequests, Detail: &detail, Reason: &why}
	if requestID := middleware.RequestIDFromContext(r.Context()); requestID != "" {
		body.RequestId = &requestID
	}
	writeJSONProblem(w, http.StatusTooManyRequests, body)
}

func writePortalQuotaProblem(w http.ResponseWriter, r *http.Request, detail string, reason usage.QuotaReason) {
	why := string(reason)
	body := portalapi.Problem{Type: problemTypeBase + "quota-exceeded", Title: "Usage quota exceeded",
		Status: http.StatusTooManyRequests, Detail: &detail, Reason: &why}
	if requestID := middleware.RequestIDFromContext(r.Context()); requestID != "" {
		body.RequestId = &requestID
	}
	writeJSONProblem(w, http.StatusTooManyRequests, body)
}

func writeJSONProblem(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // see writeProblem for why the error is not actionable
}

// quotaExceeded answers 429 quota-exceeded (G7-10, G7-20) with a machine-readable reason:
// quota_exhausted with Retry-After (the usage already counted leaves no room until the exceeded periods
// reset), or message_exceeds_quota without Retry-After (the message alone is larger than a quota, so
// waiting cannot help). subject is "account" (public API) or "organization" (portal).
func quotaExceeded(w http.ResponseWriter, r *http.Request, write quotaProblemWriter, err error, subject string) {
	reason, retryAfter := usage.ReasonMessageExceedsQuota, time.Duration(0)
	var qe *usage.QuotaExceededError
	if errors.As(err, &qe) {
		reason, retryAfter = qe.Reason, qe.RetryAfter
	}
	if reason == usage.ReasonQuotaExhausted && retryAfter > 0 {
		setRetryAfter(w, retryAfter)
		write(w, r, "Accepting this message would exceed a usage quota of the "+subject+". Retry after the indicated delay.", reason)
		return
	}
	write(w, r, "This message alone is larger than a usage quota of the "+subject+
		", so it cannot be accepted under the current quotas.", usage.ReasonMessageExceedsQuota)
}

// limitPublicAPI enforces the request-rate limits of the public API (G7-1, G7-2): it runs after
// requireAPIKey (the key is authenticated and authorized) and before the handler reads the body. POST uses
// the submit buckets, every other method the read buckets.
func limitPublicAPI(limiter RequestRateLimiter, metrics LimitMetrics, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := principalFrom(r.Context())
			if !ok {
				internalError(w, r) // programmer error: mounted without requireAPIKey
				return
			}
			op := ratelimit.OperationRead
			if r.Method == http.MethodPost {
				op = ratelimit.OperationSubmit
			}
			d, err := limiter.Take(r.Context(), p.TenantID, p.KeyID, op)
			switch {
			case errors.Is(err, ratelimit.ErrBusy):
				limitsBusy(w, r, publicProblem)
				return
			case err != nil:
				logger.ErrorContext(r.Context(), "rate limit check failed",
					slog.String("request_id", middleware.RequestIDFromContext(r.Context())), slog.String("error", err.Error()))
				internalError(w, r)
				return
			case !d.Allowed:
				if metrics != nil {
					metrics.ObserveRateLimitRefusal(string(op), string(usage.ChannelAPI), string(d.Layer))
				}
				rateLimited(w, r, publicProblem, d.RetryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
