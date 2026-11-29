package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// UnmatchedRoute is the route label used when no route pattern matched (for example a 404).
const UnmatchedRoute = "unmatched"

// otherMethod is the method label used for any non-standard HTTP method, keeping cardinality bounded.
const otherMethod = "OTHER"

// Metrics owns a dedicated Prometheus registry and the HTTP server metrics.
//
// Labels are deliberately bounded: the HTTP method (normalised to a fixed set), the matched route
// pattern (never the raw URL), and the status code. Identifiers such as phone numbers, message IDs,
// tenant IDs, or API keys must never be used as labels.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec

	// Sign-in limit cleanup (internal/signinlimit): one observation per cleanup cycle.
	cleanupRuns        *prometheus.CounterVec
	cleanupIncomplete  prometheus.Counter
	cleanupDuration    prometheus.Histogram
	cleanupDeleted     *prometheus.CounterVec
	cleanupLastSuccess prometheus.Gauge

	// Public API protection and usage (Phase 4 Group 7): refusals and the cleanup of buckets and counters.
	rateLimitRefusals       *prometheus.CounterVec
	quotaRefusals           *prometheus.CounterVec
	limitCleanupRuns        *prometheus.CounterVec
	limitCleanupIncomplete  *prometheus.CounterVec
	limitCleanupDuration    *prometheus.HistogramVec
	limitCleanupDeleted     *prometheus.CounterVec
	limitCleanupLastSuccess *prometheus.GaugeVec
}

// Label values of the Group 7 metrics (fixed sets; no tenant, key or user).
var (
	limitOperations = []string{"submit", "read"}
	limitChannels   = []string{"api", "portal"}
	limitLayers     = []string{"organization", "api_key", "both"}
	limitComponents = map[string][]string{
		"rate_limit_buckets": {"organization_rate_buckets", "api_key_rate_buckets"},
		"usage_counters":     {"usage_counters"},
	}
)

// Label values of the sign-in limit cleanup metrics (fixed; no source address, user or tenant).
const (
	cleanupResultSuccess = "success"
	cleanupResultFailure = "failure"
	cleanupTableBudgets  = "failure_budgets"
	cleanupTableBuckets  = "request_buckets"
)

// NewMetrics creates a registry with Go runtime, process, and HTTP request metrics.
func NewMetrics() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "sms",
			Subsystem: "http",
			Name:      "requests_total",
			Help:      "Total HTTP requests handled by the API, by method, matched route pattern, and status code.",
		}, []string{"method", "route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "sms",
			Subsystem: "http",
			Name:      "request_duration_seconds",
			Help:      "HTTP request duration in seconds, by method and matched route pattern.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"method", "route"}),
	}
	m.cleanupRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms",
		Subsystem: "signin_limit",
		Name:      "cleanup_runs_total",
		Help:      "Sign-in limit cleanup cycles, by result (success or failure); their sum is the number of attempts.",
	}, []string{"result"})
	m.cleanupIncomplete = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "sms",
		Subsystem: "signin_limit",
		Name:      "cleanup_incomplete_runs_total",
		Help:      "Sign-in limit cleanup cycles that stopped at their work bound or failed with rows possibly left to delete.",
	})
	m.cleanupDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: "sms",
		Subsystem: "signin_limit",
		Name:      "cleanup_duration_seconds",
		Help:      "Duration of sign-in limit cleanup cycles in seconds, successful or not.",
		Buckets:   []float64{0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
	})
	m.cleanupDeleted = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms",
		Subsystem: "signin_limit",
		Name:      "cleanup_deleted_rows_total",
		Help:      "Rows deleted by sign-in limit cleanup, by table (failure_budgets or request_buckets).",
	}, []string{"table"})
	m.cleanupLastSuccess = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "sms",
		Subsystem: "signin_limit",
		Name:      "cleanup_last_success_timestamp_seconds",
		Help:      "Unix time of the last successful sign-in limit cleanup cycle of this process; 0 until one succeeds.",
	})
	// Every series exists from the start, so a process whose cleanup never succeeds shows 0 successes
	// and a last-success time of 0 rather than no data.
	m.cleanupRuns.WithLabelValues(cleanupResultSuccess)
	m.cleanupRuns.WithLabelValues(cleanupResultFailure)
	m.cleanupDeleted.WithLabelValues(cleanupTableBudgets)
	m.cleanupDeleted.WithLabelValues(cleanupTableBuckets)
	m.rateLimitRefusals = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "rate_limit_refusals_total",
		Help: "Requests refused by the request-rate limits, by operation (submit, read), channel (api, portal) and refusing layer (organization, api_key, both).",
	}, []string{"operation", "channel", "layer"})
	m.quotaRefusals = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "quota_refusals_total",
		Help: "Message submissions refused because they would exceed a usage quota, by channel (api, portal).",
	}, []string{"channel"})
	m.limitCleanupRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "cleanup_runs_total",
		Help: "Cleanup cycles of rate-limit buckets and usage counters, by component and result (success or failure).",
	}, []string{"component", "result"})
	m.limitCleanupIncomplete = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "cleanup_incomplete_runs_total",
		Help: "Cleanup cycles that stopped at their work bound or failed with rows possibly left to delete, by component.",
	}, []string{"component"})
	m.limitCleanupDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "cleanup_duration_seconds",
		Help:    "Duration of cleanup cycles in seconds, successful or not, by component.",
		Buckets: []float64{0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
	}, []string{"component"})
	m.limitCleanupDeleted = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "cleanup_deleted_rows_total",
		Help: "Rows deleted by cleanup, by table.",
	}, []string{"table"})
	m.limitCleanupLastSuccess = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "sms", Subsystem: "api_limits", Name: "cleanup_last_success_timestamp_seconds",
		Help: "Unix time of the last successful cleanup cycle of this process, by component; 0 until one succeeds.",
	}, []string{"component"})
	for _, op := range limitOperations {
		for _, ch := range limitChannels {
			for _, l := range limitLayers {
				m.rateLimitRefusals.WithLabelValues(op, ch, l)
			}
		}
	}
	for _, ch := range limitChannels {
		m.quotaRefusals.WithLabelValues(ch)
	}
	for c, tables := range limitComponents {
		m.limitCleanupRuns.WithLabelValues(c, cleanupResultSuccess)
		m.limitCleanupRuns.WithLabelValues(c, cleanupResultFailure)
		m.limitCleanupIncomplete.WithLabelValues(c)
		m.limitCleanupLastSuccess.WithLabelValues(c)
		for _, t := range tables {
			m.limitCleanupDeleted.WithLabelValues(t)
		}
	}
	m.registry.MustRegister(
		m.rateLimitRefusals, m.quotaRefusals, m.limitCleanupRuns, m.limitCleanupIncomplete,
		m.limitCleanupDuration, m.limitCleanupDeleted, m.limitCleanupLastSuccess,
	)
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.requests,
		m.duration,
		m.cleanupRuns,
		m.cleanupIncomplete,
		m.cleanupDuration,
		m.cleanupDeleted,
		m.cleanupLastSuccess,
	)
	return m
}

// ObserveSignInLimitCleanup records one sign-in limit cleanup cycle (signinlimit.CleanupMetrics).
// A failed cycle never updates the last-success time.
func (m *Metrics) ObserveSignInLimitCleanup(succeeded, complete bool, duration time.Duration, failureBudgetsDeleted, requestBucketsDeleted int64) {
	result := cleanupResultFailure
	if succeeded {
		result = cleanupResultSuccess
		m.cleanupLastSuccess.SetToCurrentTime()
	}
	m.cleanupRuns.WithLabelValues(result).Inc()
	if !complete {
		m.cleanupIncomplete.Inc()
	}
	m.cleanupDuration.Observe(duration.Seconds())
	m.cleanupDeleted.WithLabelValues(cleanupTableBudgets).Add(float64(max(failureBudgetsDeleted, 0)))
	m.cleanupDeleted.WithLabelValues(cleanupTableBuckets).Add(float64(max(requestBucketsDeleted, 0)))
}

// ObserveRateLimitRefusal counts one request refused by the request-rate limits. Unknown label values are
// folded into "other" so cardinality stays bounded.
func (m *Metrics) ObserveRateLimitRefusal(operation, channel, layer string) {
	m.rateLimitRefusals.WithLabelValues(known(operation, limitOperations), known(channel, limitChannels), known(layer, limitLayers)).Inc()
}

// ObserveQuotaRefusal counts one message submission refused by a usage quota.
func (m *Metrics) ObserveQuotaRefusal(channel string) {
	m.quotaRefusals.WithLabelValues(known(channel, limitChannels)).Inc()
}

// ObserveAPILimitCleanup records one cleanup cycle of a component (ratelimit.CleanupMetrics,
// usage.CleanupMetrics). A failed cycle never updates the last-success time.
func (m *Metrics) ObserveAPILimitCleanup(component string, succeeded, complete bool, duration time.Duration, deleted map[string]int64) {
	tables, ok := limitComponents[component]
	if !ok {
		return
	}
	result := cleanupResultFailure
	if succeeded {
		result = cleanupResultSuccess
		m.limitCleanupLastSuccess.WithLabelValues(component).SetToCurrentTime()
	}
	m.limitCleanupRuns.WithLabelValues(component, result).Inc()
	if !complete {
		m.limitCleanupIncomplete.WithLabelValues(component).Inc()
	}
	m.limitCleanupDuration.WithLabelValues(component).Observe(duration.Seconds())
	for _, t := range tables {
		m.limitCleanupDeleted.WithLabelValues(t).Add(float64(max(deleted[t], 0)))
	}
}

func known(v string, allowed []string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return "other"
}

// ObserveHTTPRequest records one completed HTTP request.
func (m *Metrics) ObserveHTTPRequest(method, route string, status int, duration time.Duration) {
	method = normaliseMethod(method)
	if route == "" {
		route = UnmatchedRoute
	}
	m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.duration.WithLabelValues(method, route).Observe(duration.Seconds())
}

// Handler serves the registry in the Prometheus exposition format. It must only be mounted on
// the separate, non-public metrics listener.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Registry exposes the underlying registry for tests and future collectors.
func (m *Metrics) Registry() *prometheus.Registry {
	return m.registry
}

func normaliseMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return otherMethod
	}
}
