package observability

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Label values of the admin metrics (Phase 4 Group 8, G8-47 item 8; security baseline §9.1). Fixed sets:
// no email, address, account or session is ever a label.
var (
	adminThrottleLayers = []string{"source", "account_source", "account"}
	adminFactors        = []string{"password", "totp", "recovery_code"}
	adminThrottleTables = []string{"admin_sign_in_source_throttles", "admin_sign_in_account_source_throttles",
		"admin_sign_in_account_throttles"}
)

// AdminMetrics are the metrics of the admin process (cmd/admin). They implement admin.Metrics and are
// registered in the process's own registry, never in the API's.
type AdminMetrics struct {
	throttled          *prometheus.CounterVec
	failures           *prometheus.CounterVec
	recoveryCodeUses   prometheus.Counter
	auditWriteFailures prometheus.Counter
	accountDelayActive prometheus.Gauge
	restrictedMode     prometheus.Gauge
	cleanupRuns        *prometheus.CounterVec
	cleanupDeleted     *prometheus.CounterVec
	cleanupDuration    prometheus.Histogram
	cleanupLastSuccess prometheus.Gauge
	// Sender ID sharing (pull request 8.5b, closure specification §1.1, TD-3).
	sharingSteps        *prometheus.CounterVec
	sharingStalled      prometheus.Gauge
	sharingExpiringSoon prometheus.Gauge
	sharingAbandoned    prometheus.Counter
}

// NewAdminMetrics creates the admin metrics and registers them in m's registry.
func NewAdminMetrics(m *Metrics) *AdminMetrics {
	a := &AdminMetrics{
		throttled: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "throttled_total",
			Help: "Admin sign-in attempts refused by throttling, by refusing layer (source, account_source, account).",
		}, []string{"layer"}),
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "failures_total",
			Help: "Refused admin authentication factors, by factor (password, totp, recovery_code).",
		}, []string{"factor"}),
		recoveryCodeUses: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "admin", Name: "recovery_code_uses_total",
			Help: "Recovery codes used to sign in.",
		}),
		auditWriteFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "admin", Name: "audit_write_failures_total",
			Help: "Platform administration audit records of refusals or sign-in events that could not be written.",
		}),
		accountDelayActive: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "account_delay_active",
			Help: "Administrator accounts currently under the account-wide delay (any value above 0 deserves an alert).",
		}),
		restrictedMode: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "sms", Subsystem: "admin", Name: "restricted_mode",
			Help: "1 while production has fewer than two active, MFA-enrolled Super Admins (G8-49), else 0.",
		}),
		cleanupRuns: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "cleanup_runs_total",
			Help: "Admin sign-in throttle cleanup cycles, by result (success or failure).",
		}, []string{"result"}),
		cleanupDeleted: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "cleanup_deleted_rows_total",
			Help: "Idle admin sign-in throttle rows deleted, by table.",
		}, []string{"table"}),
		cleanupDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "cleanup_duration_seconds",
			Help:    "Duration of admin sign-in throttle cleanup cycles in seconds, successful or not.",
			Buckets: []float64{0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
		}),
		cleanupLastSuccess: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "sms", Subsystem: "admin_signin", Name: "cleanup_last_success_timestamp_seconds",
			Help: "Unix time of the last successful admin throttle cleanup of this process; 0 until one succeeds.",
		}),
		sharingSteps: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "sender_id_sharing", Name: "steps_total",
			Help: "Sender ID sharing operation steps run by this process, by result (completed, failed, retry).",
		}, []string{"result"}),
		sharingStalled: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "sms", Subsystem: "sender_id_sharing", Name: "operations_stalled",
			Help: "Sender ID sharing operations in progress without progress for an hour (any value above 0 deserves an alert).",
		}),
		sharingExpiringSoon: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "sms", Subsystem: "sender_id_sharing", Name: "authorizations_expiring_soon",
			Help: "Active sender ID sharing authorizations whose terms end within 14 days (the pre-expiry alert, TD-3).",
		}),
		sharingAbandoned: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "sms", Subsystem: "sender_id_sharing", Name: "system_abandoned_total",
			Help: "Sender ID sharing operations the system abandoned because a step could no longer succeed.",
		}),
	}
	for _, r := range sharingStepResults {
		a.sharingSteps.WithLabelValues(r)
	}
	for _, l := range adminThrottleLayers {
		a.throttled.WithLabelValues(l)
	}
	for _, f := range adminFactors {
		a.failures.WithLabelValues(f)
	}
	a.cleanupRuns.WithLabelValues(cleanupResultSuccess)
	a.cleanupRuns.WithLabelValues(cleanupResultFailure)
	for _, t := range adminThrottleTables {
		a.cleanupDeleted.WithLabelValues(t)
	}
	m.registry.MustRegister(a.throttled, a.failures, a.recoveryCodeUses, a.auditWriteFailures, a.accountDelayActive,
		a.restrictedMode, a.cleanupRuns, a.cleanupDeleted, a.cleanupDuration, a.cleanupLastSuccess,
		a.sharingSteps, a.sharingStalled, a.sharingExpiringSoon, a.sharingAbandoned)
	return a
}

// AdminThrottled counts a throttled attempt. An unknown layer is counted as "source" so labels stay bounded.
func (a *AdminMetrics) AdminThrottled(layer string) {
	a.throttled.WithLabelValues(bounded(layer, adminThrottleLayers)).Inc()
}

// AdminFactorFailure counts a refused factor.
func (a *AdminMetrics) AdminFactorFailure(factor string) {
	a.failures.WithLabelValues(bounded(factor, adminFactors)).Inc()
}

// AdminRecoveryCodeUsed counts a recovery code used to sign in.
func (a *AdminMetrics) AdminRecoveryCodeUsed() { a.recoveryCodeUses.Inc() }

// AdminAuditWriteFailure counts an audit record that could not be written.
func (a *AdminMetrics) AdminAuditWriteFailure() { a.auditWriteFailures.Inc() }

// SetAccountsUnderDelay sets the number of accounts under the account-wide delay.
func (a *AdminMetrics) SetAccountsUnderDelay(n int64) { a.accountDelayActive.Set(float64(n)) }

// SetRestrictedMode records whether the two-Super-Admin restricted mode is active.
func (a *AdminMetrics) SetRestrictedMode(on bool) {
	v := 0.0
	if on {
		v = 1
	}
	a.restrictedMode.Set(v)
}

// ObserveThrottleCleanup records one cleanup cycle and the rows it deleted from each throttle table.
func (a *AdminMetrics) ObserveThrottleCleanup(succeeded bool, duration time.Duration, sources, accountSources, accounts int64) {
	result := cleanupResultFailure
	if succeeded {
		result = cleanupResultSuccess
		a.cleanupLastSuccess.SetToCurrentTime()
	}
	a.cleanupRuns.WithLabelValues(result).Inc()
	a.cleanupDuration.Observe(duration.Seconds())
	for i, n := range []int64{sources, accountSources, accounts} {
		a.cleanupDeleted.WithLabelValues(adminThrottleTables[i]).Add(float64(max(n, 0)))
	}
}

// Sharing step results.
const (
	SharingStepCompleted = "completed"
	SharingStepFailed    = "failed"
	SharingStepRetry     = "retry"
)

var sharingStepResults = []string{SharingStepCompleted, SharingStepFailed, SharingStepRetry}

// SharingStep counts one sharing operation step by result.
func (a *AdminMetrics) SharingStep(result string) {
	a.sharingSteps.WithLabelValues(bounded(result, sharingStepResults)).Inc()
}

// SetSharingGauges sets the stalled operations and the authorizations expiring within the alert window.
func (a *AdminMetrics) SetSharingGauges(stalled, expiringSoon int64) {
	a.sharingStalled.Set(float64(stalled))
	a.sharingExpiringSoon.Set(float64(expiringSoon))
}

// SharingAbandonedBySystem counts an operation the system abandoned.
func (a *AdminMetrics) SharingAbandonedBySystem() { a.sharingAbandoned.Inc() }

// bounded returns v if it is one of allowed, else allowed[0].
func bounded(v string, allowed []string) string {
	for _, a := range allowed {
		if a == v {
			return v
		}
	}
	return allowed[0]
}
