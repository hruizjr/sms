//go:build integration

package ratelimit

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Integration tests of the request-rate limits against a throwaway PostgreSQL database, as the application
// role sms_app with row-level security in force. The limiter's clock is frozen unless a test moves it, so a
// bucket never refills during a test by accident.

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type env struct {
	t     *testing.T
	ctx   context.Context
	roles dbtest.Roles
	app   *database.DB
	admin *database.DB
	clock *clock
	l     *Limiter
	keys  *apikey.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	e := &env{t: t, ctx: ctx, roles: roles, clock: &clock{t: time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC)}}
	e.app = e.open(roles.App, true)
	e.admin = e.open(roles.Admin, false)
	e.l = e.limiter(e.app)
	e.keys = apikey.NewService(e.app)
	return e
}

func (e *env) open(cfg config.DatabaseConfig, appRole bool) *database.DB {
	e.t.Helper()
	var opts []database.Option
	if appRole {
		opts = append(opts, database.RequireApplicationRole())
	}
	db, err := database.Open(e.ctx, cfg, "sms-ratelimit-test", opts...)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	return db
}

// limiter is another API instance: its own limiter on db, sharing the clock.
func (e *env) limiter(db *database.DB, opts ...Option) *Limiter {
	return New(db, append([]Option{WithClock(e.clock.now)}, opts...)...)
}

func (e *env) tenant(name string) tenancy.ID {
	e.t.Helper()
	repo := tenancy.NewRepository(e.app.Pool())
	t, err := repo.Create(e.ctx, name)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := repo.Activate(e.ctx, t.ID); err != nil {
		e.t.Fatal(err)
	}
	return t.ID
}

func (e *env) key(tenantID tenancy.ID) [16]byte {
	e.t.Helper()
	k, _, err := e.keys.Create(e.ctx, tenantID, "rate test", []apikey.Scope{apikey.ScopeMessagesSend, apikey.ScopeMessagesRead}, audit.System, "test")
	if err != nil {
		e.t.Fatal(err)
	}
	return k.ID
}

func (e *env) setPolicy(tenantID tenancy.ID, keyID *[16]byte, op Operation, rate, capacity int) {
	e.t.Helper()
	if _, err := e.l.SetPolicy(e.ctx, tenantID, keyID, op, Policy{rate, capacity}, "test"); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) take(tenantID tenancy.ID, keyID [16]byte, op Operation) Decision {
	e.t.Helper()
	d, err := e.l.Take(e.ctx, tenantID, keyID, op)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

// tokens returns a bucket's stored tokens (as the superuser; -1 when there is no row).
func (e *env) tokens(tenantID tenancy.ID, keyID *[16]byte, op Operation) float64 {
	e.t.Helper()
	var v float64
	var err error
	if keyID == nil {
		err = e.admin.Pool().QueryRow(e.ctx, `SELECT tokens FROM organization_rate_buckets WHERE tenant_id = $1 AND operation = $2`, tenantID, string(op)).Scan(&v)
	} else {
		err = e.admin.Pool().QueryRow(e.ctx, `SELECT tokens FROM api_key_rate_buckets WHERE tenant_id = $1 AND api_key_id = $2 AND operation = $3`, tenantID, *keyID, string(op)).Scan(&v)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return -1
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func count(ds []Decision) (allowed int) {
	for _, d := range ds {
		if d.Allowed {
			allowed++
		}
	}
	return allowed
}

func TestIntegrationOrganizationLimitIsSharedByItsKeys(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Shared")
	keys := [][16]byte{e.key(tid), e.key(tid), e.key(tid)}
	e.setPolicy(tid, nil, OperationSubmit, 1, 6)
	var ds []Decision
	for i := range 9 {
		ds = append(ds, e.take(tid, keys[i%3], OperationSubmit))
	}
	if n := count(ds); n != 6 {
		t.Fatalf("allowed %d of 9 across three keys, want the organization's 6", n)
	}
	// A new key (rotation) gets a full key bucket, but the organization bucket stays empty.
	rotated := e.key(tid)
	if _, err := e.keys.Revoke(e.ctx, tid, keys[0], audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	if d := e.take(tid, rotated, OperationSubmit); d.Allowed {
		t.Error("a new key escaped the organization's exhausted bucket")
	}
	// The refusal took nothing from the new key's bucket: it is full.
	if got := e.tokens(tid, &rotated, OperationSubmit); got != float64(DefaultAPIKey.Capacity) {
		t.Errorf("the refused request took a token from the new key: %v left", got)
	}
}

func TestIntegrationKeyLimitAndAtomicity(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Keys")
	a, b := e.key(tid), e.key(tid)
	e.setPolicy(tid, &a, OperationSubmit, 1, 3)
	for i := range 3 {
		if !e.take(tid, a, OperationSubmit).Allowed {
			t.Fatalf("request %d refused", i+1)
		}
	}
	orgBefore := e.tokens(tid, nil, OperationSubmit)
	d := e.take(tid, a, OperationSubmit)
	if d.Allowed || d.Layer != LayerAPIKey || d.RetryAfter != time.Second {
		t.Fatalf("key over its limit: %+v", d)
	}
	if got := e.tokens(tid, nil, OperationSubmit); got != orgBefore {
		t.Errorf("a key refusal took an organization token: %v -> %v", orgBefore, got)
	}
	if !e.take(tid, b, OperationSubmit).Allowed {
		t.Error("another key of the organization was refused")
	}

	// The organization refuses: the key that allowed loses nothing.
	e.setPolicy(tid, nil, OperationSubmit, 1, 1) // a lower capacity caps the stored tokens at 1
	if !e.take(tid, b, OperationSubmit).Allowed {
		t.Fatal("the organization's last token was refused")
	}
	keyBefore := e.tokens(tid, &b, OperationSubmit)
	if d := e.take(tid, b, OperationSubmit); d.Allowed || d.Layer != LayerOrganization {
		t.Fatalf("organization over its limit: %+v", d)
	}
	if got := e.tokens(tid, &b, OperationSubmit); got != keyBefore {
		t.Errorf("an organization refusal took a key token: %v -> %v", keyBefore, got)
	}
	// Both refuse.
	if d := e.take(tid, a, OperationSubmit); d.Allowed || d.Layer != LayerBoth {
		t.Errorf("both over their limits: %+v", d)
	}
}

func TestIntegrationSubmitAndReadBudgetsAreSeparate(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Separate")
	k := e.key(tid)
	e.setPolicy(tid, nil, OperationSubmit, 1, 2)
	e.take(tid, k, OperationSubmit)
	e.take(tid, k, OperationSubmit)
	if e.take(tid, k, OperationSubmit).Allowed {
		t.Fatal("submit bucket not exhausted")
	}
	for i := range 20 {
		if !e.take(tid, k, OperationRead).Allowed {
			t.Fatalf("read %d refused while only the submit bucket is empty", i+1)
		}
	}
}

func TestIntegrationPortalSubmissionsShareTheOrganizationBucket(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Portal")
	k := e.key(tid)
	e.setPolicy(tid, nil, OperationSubmit, 1, 4)
	for range 3 {
		d, err := e.l.TakeOrganization(e.ctx, tid, OperationSubmit)
		if err != nil || !d.Allowed {
			t.Fatalf("portal submission: %+v %v", d, err)
		}
	}
	if e.tokens(tid, &k, OperationSubmit) != -1 {
		t.Error("a portal submission used an API key bucket")
	}
	if !e.take(tid, k, OperationSubmit).Allowed {
		t.Fatal("the organization's last token was refused")
	}
	if d, _ := e.l.TakeOrganization(e.ctx, tid, OperationSubmit); d.Allowed {
		t.Error("the portal escaped the organization's exhausted submit bucket")
	}
	if d, _ := e.l.TakeOrganization(e.ctx, tid, OperationRead); !d.Allowed {
		t.Error("the read bucket was affected by submissions")
	}
}

func TestIntegrationRetryAfterAndRefill(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Refill")
	k := e.key(tid)
	e.setPolicy(tid, &k, OperationRead, 2, 2)
	e.take(tid, k, OperationRead)
	e.take(tid, k, OperationRead)
	d := e.take(tid, k, OperationRead)
	if d.Allowed || d.RetryAfter != time.Second {
		t.Fatalf("empty bucket: %+v, want Retry-After 1s (a token after 0.5 s, rounded up)", d)
	}
	e.clock.advance(400 * time.Millisecond) // 0.8 tokens
	if e.take(tid, k, OperationRead).Allowed {
		t.Fatal("allowed before a whole token refilled")
	}
	e.clock.advance(d.RetryAfter) // as the client was told
	if !e.take(tid, k, OperationRead).Allowed {
		t.Error("refused after waiting Retry-After")
	}
	// A bucket refills to its capacity and no more.
	e.clock.advance(time.Hour)
	allowed := 0
	for range 5 {
		if e.take(tid, k, OperationRead).Allowed {
			allowed++
		}
	}
	if allowed != 2 {
		t.Errorf("after an hour idle, %d allowed, want the capacity 2", allowed)
	}
	// A clock behind the row's adds no tokens and does not move the refill time back.
	e.clock.advance(-10 * time.Minute)
	if e.take(tid, k, OperationRead).Allowed {
		t.Error("a clock behind the row refilled the bucket")
	}
}

func TestIntegrationConcurrentInstancesNeverExceedTheLimit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Concurrent")
	keys := [][16]byte{e.key(tid), e.key(tid), e.key(tid), e.key(tid)}
	e.setPolicy(tid, nil, OperationSubmit, 1, 25)
	// Two API instances: separate pools, separate limiters, the same database.
	instances := []*Limiter{e.l, e.limiter(e.open(e.roles.App, true))}
	var allowed, refused atomic.Int64
	var wg sync.WaitGroup
	for i := range 120 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := instances[i%2].Take(e.ctx, tid, keys[i%4], OperationSubmit)
			if err != nil {
				t.Error(err)
				return
			}
			if d.Allowed {
				allowed.Add(1)
			} else {
				refused.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 25 || refused.Load() != 95 {
		t.Errorf("allowed %d, refused %d; want exactly 25 and 95", allowed.Load(), refused.Load())
	}
	if got := e.tokens(tid, nil, OperationSubmit); got != 0 {
		t.Errorf("organization tokens = %v, want 0", got)
	}
	// Every key bucket lost exactly the tokens of its allowed requests: 50 minus its allowed count, and
	// together 4 × 50 − 25.
	total := 0.0
	for _, k := range keys {
		total += e.tokens(tid, &k, OperationSubmit)
	}
	if total != float64(4*DefaultAPIKey.Capacity-25) {
		t.Errorf("key tokens together = %v, want %d (refusals must not take key tokens)", total, 4*DefaultAPIKey.Capacity-25)
	}
}

func TestIntegrationOrganizationsDoNotInterfere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.tenant("A"), e.tenant("B")
	ka, kb := e.key(a), e.key(b)
	e.setPolicy(a, nil, OperationSubmit, 1, 1)
	e.take(a, ka, OperationSubmit)
	if e.take(a, ka, OperationSubmit).Allowed {
		t.Fatal("A not limited")
	}
	for range 10 {
		if !e.take(b, kb, OperationSubmit).Allowed {
			t.Fatal("B limited by A's bucket")
		}
	}
	// B's context cannot see A's buckets or policies (row-level security).
	var n int
	if err := e.app.InTenantTx(e.ctx, b, func(tx pgx.Tx) error {
		return tx.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM organization_rate_buckets) + (SELECT count(*) FROM api_key_rate_buckets)
			+ (SELECT count(*) FROM organization_rate_limits WHERE tenant_id = $1) + (SELECT count(*) FROM api_key_rate_buckets WHERE tenant_id = $1)`, a).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	if n != 2 { // B's own organization and key buckets only
		t.Errorf("B sees %d rows, want only its own 2 buckets", n)
	}
	// A key of another organization cannot be named in a policy.
	if _, err := e.l.SetPolicy(e.ctx, b, &ka, OperationSubmit, Policy{1, 1}, "test"); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("policy for another organization's key: %v", err)
	}
}

func TestIntegrationPolicyAdministrationIsValidatedAndAudited(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Policies")
	k := e.key(tid)
	for _, p := range []Policy{{0, 10}, {-1, 10}, {10, 0}, {MaxRequestsPerSecond + 1, 10}, {10, MaxCapacity + 1}} {
		if _, err := e.l.SetPolicy(e.ctx, tid, nil, OperationSubmit, p, "test"); !errors.Is(err, ErrInvalidPolicy) {
			t.Errorf("%+v: %v, want ErrInvalidPolicy", p, err)
		}
	}
	if _, err := e.l.SetPolicy(e.ctx, tid, nil, "write", Policy{1, 1}, "test"); !errors.Is(err, ErrInvalidPolicy) {
		t.Errorf("unknown operation: %v", err)
	}
	if ch, err := e.l.SetPolicy(e.ctx, tid, &k, OperationRead, Policy{5, 15}, "smsctl"); err != nil || !ch {
		t.Fatalf("set: %v %v", ch, err)
	}
	if ch, err := e.l.SetPolicy(e.ctx, tid, &k, OperationRead, Policy{5, 15}, "smsctl"); err != nil || ch {
		t.Errorf("setting the same policy again: changed %v, %v", ch, err)
	}
	p, err := e.l.Policies(e.ctx, tid, &k)
	if err != nil || p[OperationRead] != (EffectivePolicy{Policy{5, 15}, true}) || p[OperationSubmit] != (EffectivePolicy{Policy: DefaultAPIKey}) {
		t.Errorf("policies %+v %v", p, err)
	}
	if ch, err := e.l.ResetPolicy(e.ctx, tid, &k, OperationRead, "smsctl"); err != nil || !ch {
		t.Fatalf("reset: %v %v", ch, err)
	}
	if ch, err := e.l.ResetPolicy(e.ctx, tid, &k, OperationRead, "smsctl"); err != nil || ch {
		t.Errorf("resetting a default again: changed %v, %v", ch, err)
	}
	if _, err := e.keys.Revoke(e.ctx, tid, k, audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.l.SetPolicy(e.ctx, tid, &k, OperationRead, Policy{1, 1}, "smsctl"); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("policy for a revoked key: %v", err)
	}

	// Exactly two events, in the organization's log, with the policies before and after.
	type event struct {
		Action, Actor, TargetType string
		Details                   audit.Details
	}
	var events []event
	rows, err := e.admin.Pool().Query(e.ctx, `SELECT action, actor_type, coalesce(target_type, ''), details FROM security_audit_events
		WHERE tenant_id = $1 AND action LIKE 'rate_limit.%' ORDER BY occurred_at, id`, tid)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var ev event
		var raw []byte
		if err := rows.Scan(&ev.Action, &ev.Actor, &ev.TargetType, &raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &ev.Details); err != nil {
			t.Fatal(err)
		}
		events = append(events, ev)
	}
	if len(events) != 2 {
		t.Fatalf("events %+v, want 2", events)
	}
	set, reset := events[0], events[1]
	if set.Action != "rate_limit.update" || set.Actor != "system" || set.TargetType != "api_key" || set.Details.Via != "smsctl" ||
		set.Details.RateLimitScope != "api_key" || set.Details.RateLimitOperation != "read" ||
		*set.Details.RateLimit != (audit.RatePolicy{RequestsPerSecond: 5, Capacity: 15}) ||
		*set.Details.PreviousRateLimit != (audit.RatePolicy{RequestsPerSecond: 10, Capacity: 50, Default: true}) {
		t.Errorf("update event %+v", set)
	}
	if reset.Action != "rate_limit.reset" || *reset.Details.RateLimit != (audit.RatePolicy{RequestsPerSecond: 10, Capacity: 50, Default: true}) ||
		*reset.Details.PreviousRateLimit != (audit.RatePolicy{RequestsPerSecond: 5, Capacity: 15}) {
		t.Errorf("reset event %+v", reset)
	}
}

func TestIntegrationCleanup(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Cleanup")
	full, partial, revoked := e.key(tid), e.key(tid), e.key(tid)
	e.take(tid, full, OperationRead)        // key bucket 49/50, org bucket 99/100
	e.clock.advance(150 * time.Millisecond) // key full again after 0.1 s; org after 0.05 s
	for range 30 {
		e.take(tid, partial, OperationSubmit) // key 20/50 (refills in 3 s), org submit 70/100 (1.5 s)
	}
	e.take(tid, revoked, OperationSubmit)
	if _, err := e.keys.Revoke(e.ctx, tid, revoked, audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	res, err := e.l.Cleanup(e.ctx)
	if err != nil || !res.Complete {
		t.Fatalf("Cleanup: %+v %v", res, err)
	}
	if res.OrganizationBuckets != 1 || res.APIKeyBuckets != 2 {
		t.Errorf("deleted %+v, want the full read bucket of the organization, and the full and the revoked key buckets", res)
	}
	if e.tokens(tid, &full, OperationRead) != -1 || e.tokens(tid, &revoked, OperationSubmit) != -1 {
		t.Error("a full or revoked bucket was kept")
	}
	if e.tokens(tid, &partial, OperationSubmit) == -1 || e.tokens(tid, nil, OperationSubmit) == -1 {
		t.Error("a bucket that had not refilled was deleted")
	}

	// A bucket a request holds is skipped, not waited for.
	e.clock.advance(time.Hour) // everything is full now
	tx, err := e.app.Pool().Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	if _, err := tx.Exec(e.ctx, `SELECT set_config('app.tenant_id', $1::uuid::text, true)`, tid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(e.ctx, `SELECT 1 FROM organization_rate_buckets WHERE tenant_id = $1 FOR UPDATE`, tid); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err = e.l.Cleanup(e.ctx)
	if err != nil || time.Since(start) > 5*time.Second {
		t.Fatalf("Cleanup while a bucket is locked: %+v %v after %s", res, err, time.Since(start))
	}
	if res.OrganizationBuckets != 0 || res.APIKeyBuckets != 1 {
		t.Errorf("deleted %+v while the organization bucket was locked", res)
	}
	_ = tx.Rollback(e.ctx)
	if res, err = e.l.Cleanup(e.ctx); err != nil || res.OrganizationBuckets != 1 {
		t.Errorf("after the lock was released: %+v %v", res, err)
	}

	// Bounded: with a batch of 1 and one batch per table, a cycle stops and says so.
	for range 3 {
		e.take(tid, e.key(tid), OperationRead)
	}
	e.clock.advance(time.Hour)
	bounded := e.limiter(e.app, WithCleanupBounds(1, 1))
	if res, err := bounded.Cleanup(e.ctx); err != nil || res.Complete || res.APIKeyBuckets != 1 {
		t.Errorf("bounded cycle: %+v %v, want 1 key bucket and incomplete", res, err)
	}
}

func TestIntegrationCleanupUnderConcurrentTraffic(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid := e.tenant("Traffic")
	keys := make([][16]byte, 8)
	for i := range keys {
		keys[i] = e.key(tid)
	}
	// Real time, so buckets refill and become deletable while requests keep taking tokens.
	l := New(e.app)
	ctx, cancel := context.WithTimeout(e.ctx, 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var errs atomic.Int64
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				if _, err := l.Take(ctx, tid, keys[i%8], Operations[i%2]); err != nil && ctx.Err() == nil {
					errs.Add(1)
				}
			}
		}()
	}
	cycles := 0
	for ctx.Err() == nil {
		if _, err := l.Cleanup(ctx); err != nil && ctx.Err() == nil {
			t.Errorf("cleanup during traffic: %v", err)
		}
		cycles++
	}
	wg.Wait()
	if errs.Load() != 0 {
		t.Errorf("%d request errors during cleanup (deadlock or lock timeout)", errs.Load())
	}
	if cycles < 2 {
		t.Errorf("only %d cleanup cycles ran", cycles)
	}
}
