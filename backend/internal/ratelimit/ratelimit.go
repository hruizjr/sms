// Package ratelimit is the request-rate limit of the public API per organization and per API key (Phase 4
// Group 7; owner decisions G7-1 to G7-5, engineering decisions G7-15 to G7-17 and G7-23, decision log §24).
//
// # Buckets
//
// Every organization and every API key has two token buckets, one per Operation: submit (POST
// /v1/messages, and portal message submissions for the organization) and read (the GET operations). A
// public API request must be allowed by its key's bucket and by its organization's bucket; the
// organization's buckets are shared by all of its keys (and its submit bucket by the portal), so more keys,
// or the portal, never raise the organization's limit. Take takes one token from each bucket atomically: if
// either bucket is empty, neither loses a token. A portal submission takes only the organization's submit
// bucket (TakeOrganization).
//
// The policy of a bucket (Policy: requests per second and capacity) is the organization's or the key's
// override row, if there is one, or otherwise the approved default (DefaultOrganization, DefaultAPIKey).
// Overrides are set through the local administration tool (SetPolicy, ResetPolicy) and recorded in the
// organization's audit log in the same transaction. Policies live in PostgreSQL, so every API instance
// applies the same values.
//
// # Shared and atomic
//
// The buckets live in PostgreSQL (organization_rate_buckets, api_key_rate_buckets) and every API instance
// shares them. A token is taken by one atomic upsert on the bucket's row, so concurrent requests, on one
// instance or several, are serialized on the row and never take more tokens than the bucket holds. The key
// bucket is always locked before the organization bucket (and the portal takes only the organization
// bucket), so the lock order is the same everywhere. Both are locked, checked and changed by one call of
// the database function take_rate_tokens (one round trip, measured in the Group 7 load test): a token is
// taken from each only when both have one, and a refusal changes nothing. The transaction runs with
// synchronous_commit off: a database crash can lose at most a fraction of a second of token use (a few
// extra requests could be allowed), never a message or usage. A lock wait longer than LockTimeout is
// reported as ErrBusy (the HTTP layer answers 503).
//
// # Retry-After
//
// A refused request is told when both of its buckets would have a token again, assuming no other request
// takes one meanwhile: the larger of the two refill times, rounded up to whole seconds (at least one
// second). The refusal does not reveal which bucket refused (Decision.Layer is for metrics only).
//
// # Storage and cleanup
//
// One bucket row per organization or key and operation used recently: the tables are bounded by the number
// of organizations and keys, never by client-controlled values. Cleanup deletes the buckets that have
// refilled completely under the policy they last used (an absent bucket is a full one) and every bucket of
// a revoked key, per organization, in bounded batches whose rows are chosen with FOR UPDATE SKIP LOCKED: it
// never waits for a bucket a request holds, so it cannot deadlock with a request. Correctness never
// depends on cleanup.
package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Operation is the class of request a bucket limits.
type Operation string

// Operations.
const (
	OperationSubmit Operation = "submit" // message submissions
	OperationRead   Operation = "read"   // reads of messages
)

// Operations lists the operations in display order.
var Operations = []Operation{OperationSubmit, OperationRead}

// Valid reports whether o is a known operation.
func (o Operation) Valid() bool { return o == OperationSubmit || o == OperationRead }

// Policy is a token bucket's refill rate and capacity.
type Policy struct {
	RequestsPerSecond int
	Capacity          int
}

// Validation bounds of a policy (G7-16). There is no unlimited value.
const (
	MaxRequestsPerSecond = 10_000
	MaxCapacity          = 100_000
)

// ErrInvalidPolicy reports a policy outside the bounds.
var ErrInvalidPolicy = errors.New("invalid rate-limit policy")

// Validate checks p against the bounds.
func (p Policy) Validate() error {
	switch {
	case p.RequestsPerSecond < 1 || p.RequestsPerSecond > MaxRequestsPerSecond:
		return fmt.Errorf("%w: requests per second must be from 1 to %d", ErrInvalidPolicy, MaxRequestsPerSecond)
	case p.Capacity < 1 || p.Capacity > MaxCapacity:
		return fmt.Errorf("%w: capacity must be from 1 to %d", ErrInvalidPolicy, MaxCapacity)
	}
	return nil
}

// Approved defaults (owner decision G7-1): the same for submit and read.
var (
	DefaultOrganization = Policy{RequestsPerSecond: 20, Capacity: 100}
	DefaultAPIKey       = Policy{RequestsPerSecond: 10, Capacity: 50}
)

// LockTimeout bounds the wait for a bucket row held by a concurrent request.
const LockTimeout = time.Second

// ErrBusy: a bucket row stayed locked longer than LockTimeout (database contention).
var ErrBusy = errors.New("rate-limit state busy")

// ErrKeyNotFound: no such active API key of the organization (policy administration).
var ErrKeyNotFound = errors.New("api key not found or revoked")

// Layer names the bucket that refused a request (metrics only; never shown to the client).
type Layer string

// Layers.
const (
	LayerOrganization Layer = "organization"
	LayerAPIKey       Layer = "api_key"
	LayerBoth         Layer = "both"
)

// Decision is the result of taking a token.
type Decision struct {
	Allowed bool
	// RetryAfter is, for a refusal, when every bucket of the request would have a token again, in whole
	// seconds (at least one second).
	RetryAfter time.Duration
	// Layer is the bucket that refused (metrics only).
	Layer Layer
}

// Limiter takes tokens and manages policies. It is safe for concurrent use.
type Limiter struct {
	db      *database.DB
	now     func() time.Time
	metrics CleanupMetrics
	batch   int32
	batches int
}

// Option configures a Limiter.
type Option func(*Limiter)

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(l *Limiter) { l.now = now } }

// WithCleanupMetrics reports every cleanup cycle to m.
func WithCleanupMetrics(m CleanupMetrics) Option { return func(l *Limiter) { l.metrics = m } }

// WithCleanupBounds overrides the cleanup batch size and the batches per table, organization and cycle
// (tests).
func WithCleanupBounds(batchSize, maxBatches int) Option {
	return func(l *Limiter) { l.batch, l.batches = int32(min(max(batchSize, 1), 1_000_000)), max(maxBatches, 1) } //nolint:gosec // bounded above
}

// New returns a Limiter using db (connected as the application role).
func New(db *database.DB, opts ...Option) *Limiter {
	l := &Limiter{db: db, now: time.Now, batch: CleanupBatchSize, batches: CleanupMaxBatches}
	for _, o := range opts {
		o(l)
	}
	return l
}

// Take takes one token of operation op from API key keyID's bucket and from its organization's bucket,
// both or neither.
func (l *Limiter) Take(ctx context.Context, tenantID tenancy.ID, keyID [16]byte, op Operation) (Decision, error) {
	return l.take(ctx, tenantID, &keyID, op)
}

// TakeOrganization takes one token of operation op from the organization's bucket only (portal message
// submissions, G7-3).
func (l *Limiter) TakeOrganization(ctx context.Context, tenantID tenancy.ID, op Operation) (Decision, error) {
	return l.take(ctx, tenantID, nil, op)
}

func (l *Limiter) take(ctx context.Context, tenantID tenancy.ID, keyID *[16]byte, op Operation) (Decision, error) {
	if !op.Valid() {
		return Decision{}, fmt.Errorf("ratelimit: unknown operation %q", op)
	}
	params := sqlcgen.TakeRateTokensParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true}, Operation: string(op), Now: l.now(),
		LockTimeout:    fmt.Sprintf("%dms", LockTimeout.Milliseconds()),
		KeyDefaultRate: int32(DefaultAPIKey.RequestsPerSecond), KeyDefaultCapacity: int32(DefaultAPIKey.Capacity), //nolint:gosec // G115: small constants
		OrgDefaultRate: int32(DefaultOrganization.RequestsPerSecond), OrgDefaultCapacity: int32(DefaultOrganization.Capacity), //nolint:gosec // G115: small constants
	}
	if keyID != nil {
		params.ApiKeyID = pgtype.UUID{Bytes: *keyID, Valid: true}
	}
	var row sqlcgen.TakeRateTokensRow
	err := l.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		row, err = sqlcgen.New(tx).TakeRateTokens(ctx, params)
		return err
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "55P03": // lock_not_available
		return Decision{}, ErrBusy
	case err != nil:
		return Decision{}, fmt.Errorf("take rate-limit token: %w", err)
	case row.Allowed:
		return Decision{Allowed: true}, nil
	}
	keyRefused, orgRefused := row.KeyAvailable < 1, row.OrgAvailable < 1
	var keyWait, orgWait time.Duration
	if keyRefused {
		keyWait = refill(row.KeyAvailable, row.KeyRate)
	}
	if orgRefused {
		orgWait = refill(row.OrgAvailable, row.OrgRate)
	}
	layer := LayerOrganization
	switch {
	case keyRefused && orgRefused:
		layer = LayerBoth
	case keyRefused:
		layer = LayerAPIKey
	}
	return Decision{RetryAfter: wholeSeconds(max(keyWait, orgWait)), Layer: layer}, nil
}

// refill is the time until a bucket holding tokens (< 1) holds one token at rate tokens per second.
func refill(tokens float64, rate int32) time.Duration {
	if rate < 1 {
		return time.Second
	}
	return time.Duration((1 - tokens) / float64(rate) * float64(time.Second))
}

// wholeSeconds rounds d up to whole seconds, at least one second (Retry-After is in whole seconds).
func wholeSeconds(d time.Duration) time.Duration {
	return time.Duration(max(int64(math.Ceil(d.Seconds()-1e-9)), 1)) * time.Second
}

// EffectivePolicy is the policy that applies to a bucket.
type EffectivePolicy struct {
	Policy
	// Override is true when an override row sets it, false for the approved default.
	Override bool
}

// Policies returns the effective policy of every operation for the organization (keyID nil) or for one of
// its active API keys.
func (l *Limiter) Policies(ctx context.Context, tenantID tenancy.ID, keyID *[16]byte) (map[Operation]EffectivePolicy, error) {
	var out map[Operation]EffectivePolicy
	err := l.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = policies(ctx, sqlcgen.New(tx), tenantID, keyID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read rate-limit policies: %w", err)
	}
	return out, nil
}

// policies reads (and locks, for a change in the same transaction) the override rows.
func policies(ctx context.Context, q *sqlcgen.Queries, tenantID tenancy.ID, keyID *[16]byte) (map[Operation]EffectivePolicy, error) {
	tid := pgtype.UUID{Bytes: tenantID, Valid: true}
	def := DefaultOrganization
	out := map[Operation]EffectivePolicy{}
	if keyID != nil {
		def = DefaultAPIKey
		kid := pgtype.UUID{Bytes: *keyID, Valid: true}
		active, err := q.IsAPIKeyActive(ctx, sqlcgen.IsAPIKeyActiveParams{TenantID: tid, ID: kid})
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, ErrKeyNotFound
		}
		rows, err := q.ListAPIKeyRateLimits(ctx, sqlcgen.ListAPIKeyRateLimitsParams{TenantID: tid, ApiKeyID: kid})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[Operation(r.Operation)] = EffectivePolicy{Policy{int(r.RequestsPerSecond), int(r.Capacity)}, true}
		}
	} else {
		rows, err := q.ListOrganizationRateLimits(ctx, tid)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[Operation(r.Operation)] = EffectivePolicy{Policy{int(r.RequestsPerSecond), int(r.Capacity)}, true}
		}
	}
	for _, op := range Operations {
		if _, ok := out[op]; !ok {
			out[op] = EffectivePolicy{Policy: def}
		}
	}
	return out, nil
}

// Change is a policy change made by SetPolicyTx or ResetPolicyTx: the effective policy before and after.
// Changed is false when the request left the policy as it was (nothing was written or recorded).
type Change struct {
	Previous, Current EffectivePolicy
	Changed           bool
}

// Changer is who changes a policy, as recorded in the organization's audit log: the local administration
// tool (audit.System with Via "smsctl", G7-5) or a platform administrator (audit.PlatformOperator, G8-70).
type Changer struct {
	Actor audit.Actor
	Via   string
}

// SetPolicy sets the organization's (keyID nil) or an active API key's policy for op, and records
// rate_limit.update in the organization's audit log in the same transaction (system actor; via names the
// administration tool). Setting the policy that already applies changes and records nothing.
func (l *Limiter) SetPolicy(ctx context.Context, tenantID tenancy.ID, keyID *[16]byte, op Operation, p Policy, via string) (changed bool, err error) {
	var c Change
	err = l.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		c, err = SetPolicyTx(ctx, tx, tenantID, keyID, op, p, Changer{Actor: audit.System, Via: via})
		return err
	})
	if err != nil {
		if errors.Is(err, ErrKeyNotFound) || errors.Is(err, ErrInvalidPolicy) {
			return false, err
		}
		return false, fmt.Errorf("set rate-limit policy: %w", err)
	}
	return c.Changed, nil
}

// SetPolicyTx is SetPolicy inside the caller's transaction, which must run in the organization's
// transaction-local context (database.InTenantTx), so that the caller can record its own records in the same
// transaction (the platform audit, G8-54).
func SetPolicyTx(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, keyID *[16]byte, op Operation, p Policy, by Changer) (Change, error) {
	if !op.Valid() {
		return Change{}, fmt.Errorf("%w: unknown operation %q", ErrInvalidPolicy, op)
	}
	if err := p.Validate(); err != nil {
		return Change{}, err
	}
	q := sqlcgen.New(tx)
	current, err := policies(ctx, q, tenantID, keyID)
	if err != nil {
		return Change{}, err
	}
	prev, next := current[op], EffectivePolicy{p, true}
	if prev.Override && prev.Policy == p {
		return Change{Previous: prev, Current: prev}, nil
	}
	tid := pgtype.UUID{Bytes: tenantID, Valid: true}
	rate, capacity := int32(p.RequestsPerSecond), int32(p.Capacity) //nolint:gosec // G115: validated bounds
	if keyID != nil {
		err = q.UpsertAPIKeyRateLimit(ctx, sqlcgen.UpsertAPIKeyRateLimitParams{
			TenantID: tid, ApiKeyID: pgtype.UUID{Bytes: *keyID, Valid: true}, Operation: string(op), RequestsPerSecond: rate, Capacity: capacity,
		})
	} else {
		err = q.UpsertOrganizationRateLimit(ctx, sqlcgen.UpsertOrganizationRateLimitParams{
			TenantID: tid, Operation: string(op), RequestsPerSecond: rate, Capacity: capacity,
		})
	}
	if err != nil {
		return Change{}, err
	}
	if err := audit.Insert(ctx, tx, tenantID, policyEvent(audit.ActionRateLimitUpdate, keyID, op, prev, next, by)); err != nil {
		return Change{}, err
	}
	return Change{Previous: prev, Current: next, Changed: true}, nil
}

// ResetPolicy removes the organization's (keyID nil) or an active API key's override for op, so the
// approved default applies again, and records rate_limit.reset in the same transaction. Without an override
// it changes and records nothing.
func (l *Limiter) ResetPolicy(ctx context.Context, tenantID tenancy.ID, keyID *[16]byte, op Operation, via string) (changed bool, err error) {
	var c Change
	err = l.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		c, err = ResetPolicyTx(ctx, tx, tenantID, keyID, op, Changer{Actor: audit.System, Via: via})
		return err
	})
	if err != nil {
		if errors.Is(err, ErrKeyNotFound) || errors.Is(err, ErrInvalidPolicy) {
			return false, err
		}
		return false, fmt.Errorf("reset rate-limit policy: %w", err)
	}
	return c.Changed, nil
}

// ResetPolicyTx is ResetPolicy inside the caller's transaction (see SetPolicyTx).
func ResetPolicyTx(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, keyID *[16]byte, op Operation, by Changer) (Change, error) {
	if !op.Valid() {
		return Change{}, fmt.Errorf("%w: unknown operation %q", ErrInvalidPolicy, op)
	}
	q := sqlcgen.New(tx)
	current, err := policies(ctx, q, tenantID, keyID)
	if err != nil {
		return Change{}, err
	}
	prev := current[op]
	if !prev.Override {
		return Change{Previous: prev, Current: prev}, nil
	}
	tid := pgtype.UUID{Bytes: tenantID, Valid: true}
	def := DefaultOrganization
	if keyID != nil {
		def = DefaultAPIKey
		_, err = q.DeleteAPIKeyRateLimit(ctx, sqlcgen.DeleteAPIKeyRateLimitParams{
			TenantID: tid, ApiKeyID: pgtype.UUID{Bytes: *keyID, Valid: true}, Operation: string(op),
		})
	} else {
		_, err = q.DeleteOrganizationRateLimit(ctx, sqlcgen.DeleteOrganizationRateLimitParams{TenantID: tid, Operation: string(op)})
	}
	if err != nil {
		return Change{}, err
	}
	next := EffectivePolicy{Policy: def}
	if err := audit.Insert(ctx, tx, tenantID, policyEvent(audit.ActionRateLimitReset, keyID, op, prev, next, by)); err != nil {
		return Change{}, err
	}
	return Change{Previous: prev, Current: next, Changed: true}, nil
}

// PoliciesTx returns the effective policies (see Policies) inside the caller's transaction, which must run in
// the organization's context.
func PoliciesTx(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, keyID *[16]byte) (map[Operation]EffectivePolicy, error) {
	return policies(ctx, sqlcgen.New(tx), tenantID, keyID)
}

func policyEvent(action audit.Action, keyID *[16]byte, op Operation, prev, next EffectivePolicy, by Changer) audit.Event {
	ev := audit.Event{
		Action: action, Outcome: audit.OutcomeSuccess, Actor: by.Actor,
		Details: audit.Details{
			RateLimitScope: "organization", RateLimitOperation: string(op), Via: by.Via,
			RateLimit:         &audit.RatePolicy{RequestsPerSecond: next.RequestsPerSecond, Capacity: next.Capacity, Default: !next.Override},
			PreviousRateLimit: &audit.RatePolicy{RequestsPerSecond: prev.RequestsPerSecond, Capacity: prev.Capacity, Default: !prev.Override},
		},
	}
	if keyID != nil {
		ev.Details.RateLimitScope = "api_key"
		ev.Target = &audit.Target{Type: audit.TargetAPIKey, ID: *keyID}
	}
	return ev
}
