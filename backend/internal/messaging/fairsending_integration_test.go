//go:build integration

package messaging

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Fair sending (Phase 4 Group 14, decision log §32): singles before blast messages, the provider's throughput
// limit shared by every dispatcher, max-min fair shares between organizations and returned tokens. Verified
// against the simulator only; synthetic numbers only.

// noRefill is a rate so small that the bucket does not refill during a test: only the burst is available.
const noRefill = 0.0001

// submittedTo counts the simulator's submissions to each of the given number ranges.
func (e *env) submittedTo(ranges map[string][]string) map[string]int {
	e.t.Helper()
	counts := map[string]int{}
	for _, s := range e.sim.Submissions() {
		for name, nums := range ranges {
			if slices.Contains(nums, s.Destination) {
				counts[name]++
			}
		}
	}
	return counts
}

// expandedBlast accepts a blast to recipients and creates its messages, without dispatching any.
func (e *env) expandedBlast(tenantID tenancy.ID, key string, recipients []string) {
	e.t.Helper()
	if _, err := e.svc.AcceptBlast(e.ctx, tenantID, e.blastRequest(tenantID, key, recipients)); err != nil {
		e.t.Fatalf("AcceptBlast: %v", err)
	}
	if _, err := e.d.expandBlasts(e.ctx, tenantID); err != nil {
		e.t.Fatalf("expandBlasts: %v", err)
	}
}

func (e *env) bucketTokens() float64 {
	e.t.Helper()
	return adminValue[float64](e, `SELECT tokens FROM provider_rate_buckets WHERE provider = $1`, simulator.ID)
}

func TestIntegrationSinglesGoBeforeBlastMessages(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *DispatcherConfig) { c.BatchSize = 5 })
	tid := e.tenant("Singles first")
	blast := numbers(100, 30)
	e.expandedBlast(tid, "blast-1", blast)
	// Accepted after the blast's messages were queued: single messages still go first.
	singles := numbers(500, 3)
	for i, to := range singles {
		e.accept(tid, to, fmt.Sprintf("single-%d", i))
	}
	if n := adminValue[int](e, `SELECT count(*) FROM dispatch_jobs WHERE tenant_id = $1 AND is_blast`, tid); n != len(blast) {
		t.Errorf("%d blast jobs marked is_blast, want %d", n, len(blast))
	}
	if n := adminValue[int](e, `SELECT count(*) FROM dispatch_jobs WHERE tenant_id = $1 AND NOT is_blast`, tid); n != len(singles) {
		t.Errorf("%d single jobs, want %d", n, len(singles))
	}

	stats, err := e.d.RunOnce(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := e.submittedTo(map[string][]string{"singles": singles, "blast": blast})
	if stats.Dispatched != 5 || got["singles"] != 3 || got["blast"] != 2 {
		t.Errorf("first cycle: dispatched %d, submissions %v; want 5 with all 3 singles", stats.Dispatched, got)
	}
	// Without DISPATCH_MAX_RATE nothing is limited and the bucket is never used.
	if stats.Held != 0 {
		t.Errorf("held %d without a limit", stats.Held)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM provider_rate_buckets`); n != 0 {
		t.Errorf("%d provider buckets without a limit, want 0", n)
	}
}

func TestIntegrationFairSharesBetweenOrganizations(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *DispatcherConfig) { c.BatchSize = 50; c.MaxRate = noRefill; c.RateBurst = 12 })
	big, small, other := e.tenant("Big blast"), e.tenant("Two singles"), e.tenant("Many singles")
	bigNums, smallNums, otherNums := numbers(1000, 100), numbers(2000, 2), numbers(3000, 50)
	e.expandedBlast(big, "big", bigNums)
	for i, to := range smallNums {
		e.accept(small, to, fmt.Sprintf("s-%d", i))
	}
	for i, to := range otherNums {
		e.accept(other, to, fmt.Sprintf("o-%d", i))
	}

	// Demands 50 (capped at the batch size), 2 and 50 share 12 tokens: 5, 2 and 5.
	stats, err := e.d.RunOnce(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := e.submittedTo(map[string][]string{"big": bigNums, "small": smallNums, "other": otherNums})
	if stats.Dispatched != 12 || got["big"] != 5 || got["small"] != 2 || got["other"] != 5 {
		t.Errorf("first cycle: dispatched %d, submissions %v; want 12 shared 5, 2 and 5", stats.Dispatched, got)
	}
	if stats.Held != 102-12 {
		t.Errorf("held %d, want %d", stats.Held, 102-12)
	}
	// The bucket is empty: the next cycle sends nothing and nothing fails; the messages wait.
	stats, err = e.d.RunOnce(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Demands now 50 (95 left, capped at the batch size) and 45.
	if stats.Dispatched != 0 || stats.Held != 95 {
		t.Errorf("second cycle: dispatched %d, held %d; want 0 and 95", stats.Dispatched, stats.Held)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM messages WHERE status = 'queued'`); n != 150-10 {
		t.Errorf("%d messages queued, want %d", n, 150-10)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM messages WHERE status NOT IN ('queued', 'submitted')`); n != 0 {
		t.Errorf("%d messages failed or changed by the limit", n)
	}
}

func TestIntegrationThroughputLimitIsSharedByDispatchers(t *testing.T) {
	t.Parallel()
	const burst = 10
	e := newEnv(t, func(c *DispatcherConfig) { c.BatchSize = 20; c.MaxRate = noRefill; c.RateBurst = burst })
	a, b := e.tenant("Shared A"), e.tenant("Shared B")
	for i, to := range numbers(4000, 20) {
		e.accept(a, to, fmt.Sprintf("a-%d", i))
	}
	for i, to := range numbers(5000, 20) {
		e.accept(b, to, fmt.Sprintf("b-%d", i))
	}
	dispatchers := []*Dispatcher{e.d, e.dispatcher(e.sim), e.dispatcher(e.sim)}
	var wg sync.WaitGroup
	for _, d := range dispatchers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				if _, err := d.RunOnce(e.ctx); err != nil {
					t.Errorf("RunOnce: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if n := len(e.sim.Submissions()); n != burst {
		t.Errorf("%d submissions by three dispatchers, want exactly the burst of %d", n, burst)
	}
	if tokens := e.bucketTokens(); tokens >= 1 {
		t.Errorf("bucket holds %v tokens after the burst was used, want less than 1", tokens)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM (SELECT message_id FROM submission_attempts GROUP BY message_id HAVING count(*) <> 1) x`); n != 0 {
		t.Errorf("%d messages with other than one attempt", n)
	}
}

func TestIntegrationUnusedTokensAreReturned(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *DispatcherConfig) { c.MaxRate = noRefill; c.RateBurst = 10 })
	tid := e.tenant("Returns tokens")
	for i, to := range numbers(6000, 3) {
		e.accept(tid, to, fmt.Sprintf("r-%d", i))
	}
	// The dispatcher counted 10 due jobs, but only 3 can still be claimed (another dispatcher took the rest).
	var stats CycleStats
	n, err := e.d.dispatchFair(e.ctx, []tenantDemand{{id: tid, due: 10}}, &stats)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(e.sim.Submissions()) != 3 {
		t.Errorf("claimed %d, submitted %d; want 3", n, len(e.sim.Submissions()))
	}
	if tokens := e.bucketTokens(); tokens < 7 || tokens >= 7.01 {
		t.Errorf("bucket holds %v tokens, want the 7 unused ones back", tokens)
	}
}
