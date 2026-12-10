//go:build integration

package messaging

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Prepaid credits (Phase 4 Group 13, decision log §31): reservation at acceptance, charge at provider acceptance,
// release when the message ends before it, uncertain submissions kept reserved, whole refusal of what the balance
// cannot cover, and a balance that always equals its ledger. Verified against the simulator only; synthetic numbers
// only.

// fundTenant sets tenantID's rate and tops it up with amount (both in units of ₱0.0001).
func (e *env) fundTenant(tenantID tenancy.ID, rate, amount billing.Amount) {
	e.t.Helper()
	svc := billing.NewService(e.app)
	if _, err := svc.SetRate(e.ctx, tenantID, rate, "test"); err != nil {
		e.t.Fatal(err)
	}
	if amount > 0 {
		if _, err := svc.TopUp(e.ctx, tenantID, amount, fmt.Sprintf("test-%d", amount), "test"); err != nil {
			e.t.Fatal(err)
		}
	}
}

// billingSummary returns tenantID's balance and fails the test unless it equals the sum of its ledger entries.
func (e *env) billingSummary(tenantID tenancy.ID) billing.Summary {
	e.t.Helper()
	sum, err := billing.NewService(e.app).Summary(e.ctx, tenantID)
	if err != nil {
		e.t.Fatal(err)
	}
	if !sum.Consistent() {
		e.t.Fatalf("balance %+v does not equal its ledger %+v", sum.Balance, sum.LedgerBalance)
	}
	return sum
}

// chargeState returns a message's reservation state and the ledger entry types recorded for it, as the superuser.
func (e *env) chargeState(tenantID tenancy.ID, id MessageID) (state, entries string) {
	e.t.Helper()
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT
			coalesce((SELECT state FROM message_charges WHERE tenant_id = $1 AND message_id = $2), 'none'),
			coalesce((SELECT string_agg(entry_type, ',' ORDER BY created_at, id) FROM billing_ledger_entries
				WHERE tenant_id = $1 AND message_id = $2), '')`, tenantID, id[:]).Scan(&state, &entries); err != nil {
		e.t.Fatal(err)
	}
	return state, entries
}

func TestIntegrationBillingFollowsTheMessageLifecycle(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.unfundedTenant("Ledger Co")
	const rate billing.Amount = 3575 // ₱0.3575 per segment; every test message is one segment
	e.fundTenant(tid, rate, 100*billing.UnitsPerPeso)

	cases := map[string]struct{ state, entries string }{
		"+639000000001": {"charged", "reservation,charge"},   // delivered
		"+639000000010": {"released", "reservation,release"}, // rejected by the provider
		"+639000000020": {"released", "reservation,release"}, // retries exhausted
		"+639000000025": {"released", "reservation,release"}, // permanent submission error
		"+639000000030": {"reserved", "reservation"},         // uncertain: kept reserved, never released or charged
		"+639000000040": {"charged", "reservation,charge"},   // undelivered after provider acceptance: still charged
		"+639000000050": {"charged", "reservation,charge"},   // duplicate receipts: charged once
		"+639000000060": {"charged", "reservation,charge"},   // provider accepted, no receipt yet
	}
	ids := map[string]MessageID{}
	for to := range cases {
		ids[to] = e.accept(tid, to, "k"+to).ID
	}
	// At acceptance, every message is reserved and nothing is charged.
	sum := e.billingSummary(tid)
	if want := 100*billing.UnitsPerPeso - 8*rate; sum.Balance.Available != want || sum.Balance.Reserved != 8*rate {
		t.Fatalf("after acceptance: %+v, want available %s reserved %s", sum.Balance, want, 8*rate)
	}
	for range 6 {
		e.cycle()
	}
	for to, w := range cases {
		if state, entries := e.chargeState(tid, ids[to]); state != w.state || entries != w.entries {
			t.Errorf("%s: %s %s, want %s %s", to, state, entries, w.state, w.entries)
		}
	}
	// Four charged, three released, one still reserved.
	sum = e.billingSummary(tid)
	if want := 100*billing.UnitsPerPeso - 4*rate - rate; sum.Balance.Available != want || sum.Balance.Reserved != rate {
		t.Errorf("after dispatch: %+v, want available %s reserved %s", sum.Balance, want, rate)
	}

	// The uncertain message stays reserved however long dispatch runs: it is never retried, so neither charged nor
	// released until the owner's uncertain-outcome policy (D-095) resolves it.
	e.adminExec(`UPDATE dispatch_jobs SET lease_expires_at = now() - interval '1 hour', available_at = now() - interval '1 hour'`)
	e.cycle()
	if state, entries := e.chargeState(tid, ids["+639000000030"]); state != "reserved" || entries != "reservation" {
		t.Errorf("uncertain message later: %s %s, want still reserved", state, entries)
	}
}

func TestIntegrationBillingRefusesWhatTheBalanceCannotCover(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)

	// Without a rate, nothing can be sent.
	noRate := e.unfundedTenant("No Rate Co")
	if _, err := e.svc.Accept(e.ctx, noRate, e.request(noRate, "+639000000001", "k1")); !errors.Is(err, billing.ErrRateNotConfigured) {
		t.Fatalf("Accept without a rate = %v, want ErrRateNotConfigured", err)
	}

	// Enough for exactly two messages.
	tid := e.unfundedTenant("Short Co")
	e.fundTenant(tid, 3500, 7000)
	e.accept(tid, "+639000000001", "k1")
	e.accept(tid, "+639000000002", "k2")
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000003", "k3")); !errors.Is(err, billing.ErrInsufficientCredit) {
		t.Fatalf("third Accept = %v, want ErrInsufficientCredit", err)
	}
	// The refused message left nothing behind: no message, usage record, counter, idempotency record or entry.
	if n := adminValue[int64](e, `SELECT (SELECT count(*) FROM messages WHERE tenant_id = $1) * 1000000
			+ (SELECT count(*) FROM message_usage WHERE tenant_id = $1) * 10000
			+ (SELECT coalesce(sum(message_count), 0) FROM usage_counters WHERE tenant_id = $1 AND period = 'day') * 100
			+ (SELECT count(*) FROM idempotency_keys WHERE tenant_id = $1)`, tid); n != 2020202 {
		t.Errorf("after the refusal: messages, records, counter, keys = %d, want 2, 2, 2, 2", n)
	}
	sum := e.billingSummary(tid)
	if sum.Balance.Available != 0 || sum.Balance.Reserved != 7000 || sum.EntryCount != 3 {
		t.Errorf("after the refusal: %+v with %d entries, want 0 / 7000 with 3", sum.Balance, sum.EntryCount)
	}

	// After a top-up, the same idempotency key creates the message (the refusal was not stored).
	if _, err := billing.NewService(e.app).TopUp(e.ctx, tid, 3500, "test-more", "test"); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000003", "k3"))
	if err != nil || res.Replayed {
		t.Fatalf("Accept after the top-up = %+v, %v; want a new message", res, err)
	}

	// A message released by the provider's rejection makes its amount available again.
	rejected := e.unfundedTenant("Release Co")
	e.fundTenant(rejected, 3500, 3500)
	e.accept(rejected, "+639000000010", "k1")
	if _, err := e.svc.Accept(e.ctx, rejected, e.request(rejected, "+639000000001", "k2")); !errors.Is(err, billing.ErrInsufficientCredit) {
		t.Fatalf("Accept while the balance is reserved = %v, want ErrInsufficientCredit", err)
	}
	e.cycle()
	e.accept(rejected, "+639000000001", "k2")
}

// Concurrent acceptances never spend more than the available balance.
func TestIntegrationBillingConcurrentAcceptancesNeverOverspend(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.unfundedTenant("Race Co")
	e.fundTenant(tid, 3500, 5*3500)
	var (
		wg                sync.WaitGroup
		mu                sync.Mutex
		accepted, refused int
	)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.Accept(e.ctx, tid, e.request(tid, fmt.Sprintf("+63900000%04d", 100+i), fmt.Sprintf("race-%d", i)))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				accepted++
			case errors.Is(err, billing.ErrInsufficientCredit):
				refused++
			default:
				t.Errorf("Accept: %v", err)
			}
		}()
	}
	wg.Wait()
	if accepted != 5 || refused != 15 {
		t.Errorf("accepted %d, refused %d; want 5 and 15", accepted, refused)
	}
	if sum := e.billingSummary(tid); sum.Balance.Available != 0 || sum.Balance.Reserved != 5*3500 {
		t.Errorf("balance %+v, want 0 available and 17500 reserved", sum.Balance)
	}
}

// A blast is reserved whole at acceptance and refused whole when the balance cannot cover it; its messages are
// charged and released one by one.
func TestIntegrationBillingBlasts(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.unfundedTenant("Blast Billing Co")
	e.fundTenant(tid, 2000, 10*2000) // ₱0.20 per segment, enough for 10 one-segment messages

	// 11 recipients: refused whole, nothing stored.
	if _, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "too-big", numbers(1, 11))); !errors.Is(err, billing.ErrInsufficientCredit) {
		t.Fatalf("AcceptBlast beyond the balance = %v, want ErrInsufficientCredit", err)
	}
	if blasts, recs, _, _, keys, _, _ := e.blastCounts(tid); blasts != 0 || recs != 0 || keys != 0 {
		t.Fatalf("after the refusal: blasts %d, recipients %d, keys %d", blasts, recs, keys)
	}

	// 10 recipients (one of them rejected by the provider): one reservation entry for the whole blast.
	recipients := append(numbers(1, 9), "+639000000010")
	res, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "fits", recipients))
	if err != nil {
		t.Fatal(err)
	}
	sum := e.billingSummary(tid)
	if sum.Balance.Available != 0 || sum.Balance.Reserved != 20000 || sum.EntryCount != 2 {
		t.Fatalf("after acceptance: %+v with %d entries, want 0 / 20000 with 2", sum.Balance, sum.EntryCount)
	}
	// A rate change after acceptance does not change the blast's price.
	if _, err := billing.NewService(e.app).SetRate(e.ctx, tid, 9999, "test"); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		e.cycle()
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM message_charges WHERE tenant_id = $1 AND blast_id = $2 AND amount_units = 2000`,
		tid, res.Blast.ID[:]); n != 10 {
		t.Errorf("%d of 10 blast messages have a reservation at the blast's rate", n)
	}
	// Nine charged, one released: ₱0.20 is available again, nothing stays reserved.
	sum = e.billingSummary(tid)
	if sum.Balance.Available != 2000 || sum.Balance.Reserved != 0 {
		t.Errorf("after dispatch: %+v, want 2000 available and 0 reserved", sum.Balance)
	}
	var charged, released int64
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT count(*) FILTER (WHERE entry_type = 'charge'),
			count(*) FILTER (WHERE entry_type = 'release') FROM billing_ledger_entries WHERE tenant_id = $1`, tid).
		Scan(&charged, &released); err != nil || charged != 9 || released != 1 {
		t.Errorf("entries: %d charges, %d releases (%v); want 9 and 1", charged, released, err)
	}
}

// One organization's spending never touches another's balance or ledger.
func TestIntegrationBillingTenantIsolation(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	a, b := e.unfundedTenant("Billing A"), e.unfundedTenant("Billing B")
	e.fundTenant(a, 3500, 3500)
	e.fundTenant(b, 3500, 3500)
	e.accept(a, "+639000000001", "k1")
	if sum := e.billingSummary(b); sum.Balance.Available != 3500 || sum.Balance.Reserved != 0 || sum.EntryCount != 1 {
		t.Errorf("B after A's message: %+v with %d entries", sum.Balance, sum.EntryCount)
	}
	entries, _, err := billing.NewService(e.app).Entries(e.ctx, b, 10, nil)
	if err != nil || len(entries) != 1 || entries[0].Type != billing.EntryTopUp {
		t.Errorf("B's entries = %+v, %v; want only its top-up", entries, err)
	}
	// The ledger and rates cannot be changed by the application role, even for its own tenant.
	for _, stmt := range []string{
		`UPDATE billing_ledger_entries SET amount_units = 1`,
		`DELETE FROM billing_ledger_entries`,
		`UPDATE billing_rates SET rate_units = 1`,
		`DELETE FROM message_charges`,
	} {
		if _, err := e.app.Pool().Exec(e.ctx, stmt); err == nil {
			t.Errorf("%s succeeded as the application role", stmt)
		}
	}
}
