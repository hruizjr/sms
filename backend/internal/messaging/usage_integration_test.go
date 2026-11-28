//go:build integration

package messaging

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Usage metering and quotas at acceptance (Phase 4 Group 7): the records and counters are written in the
// acceptance transaction, replays and refusals record nothing, and concurrent acceptances never exceed a
// quota. Verified against the simulator only.

type usageRow struct {
	Channel   string
	APIKeyID  *[16]byte
	Encoding  string
	Segments  int
	Reference []byte
	RequestID *string
	Accepted  time.Time
	Date      time.Time
}

// usageOf returns the usage record of a message (as the superuser), and whether there is one.
func (e *env) usageOf(tenantID tenancy.ID, id MessageID) (usageRow, bool) {
	e.t.Helper()
	var r usageRow
	var key pgtype.UUID
	err := e.admin.Pool().QueryRow(e.ctx, `SELECT channel, api_key_id, encoding, segment_count, idempotency_reference, request_id, accepted_at, usage_date
		FROM message_usage WHERE tenant_id = $1 AND message_id = $2`, tenantID, [16]byte(id)).
		Scan(&r.Channel, &key, &r.Encoding, &r.Segments, &r.Reference, &r.RequestID, &r.Accepted, &r.Date)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, false
	}
	if err != nil {
		e.t.Fatal(err)
	}
	if key.Valid {
		r.APIKeyID = &key.Bytes
	}
	return r, true
}

// counts returns, as the superuser: messages, usage records, idempotency records and dispatch jobs of the
// tenant, and its day and month counters (message count, segment count).
func (e *env) counts(tenantID tenancy.ID) (messages, records, keys, jobs int, dayMsgs, daySegs, monthMsgs, monthSegs int64) {
	e.t.Helper()
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT
			(SELECT count(*) FROM messages WHERE tenant_id = $1), (SELECT count(*) FROM message_usage WHERE tenant_id = $1),
			(SELECT count(*) FROM idempotency_keys WHERE tenant_id = $1), (SELECT count(*) FROM dispatch_jobs WHERE tenant_id = $1),
			coalesce((SELECT sum(message_count) FROM usage_counters WHERE tenant_id = $1 AND period = 'day'), 0),
			coalesce((SELECT sum(segment_count) FROM usage_counters WHERE tenant_id = $1 AND period = 'day'), 0),
			coalesce((SELECT sum(message_count) FROM usage_counters WHERE tenant_id = $1 AND period = 'month'), 0),
			coalesce((SELECT sum(segment_count) FROM usage_counters WHERE tenant_id = $1 AND period = 'month'), 0)`, tenantID).
		Scan(&messages, &records, &keys, &jobs, &dayMsgs, &daySegs, &monthMsgs, &monthSegs); err != nil {
		e.t.Fatal(err)
	}
	return
}

// assertStored checks that the tenant has exactly messages accepted messages with segments segments, and
// that every table agrees: one usage record, idempotency record and dispatch job per message, and the day
// and month counters equal to the sums of the usage records (no counter kept from a rolled-back acceptance).
func (e *env) assertStored(tenantID tenancy.ID, messages, segments int64, when string) {
	e.t.Helper()
	m, records, keys, jobs, dayMsgs, daySegs, monthMsgs, monthSegs := e.counts(tenantID)
	var recordSegs int64
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT coalesce(sum(segment_count), 0) FROM message_usage WHERE tenant_id = $1`, tenantID).
		Scan(&recordSegs); err != nil {
		e.t.Fatal(err)
	}
	if int64(m) != messages || int64(records) != messages || int64(keys) != messages || int64(jobs) != messages ||
		dayMsgs != messages || monthMsgs != messages || recordSegs != segments || daySegs != segments || monthSegs != segments {
		e.t.Errorf("%s: messages %d, usage records %d (%d segments), idempotency records %d, dispatch jobs %d, "+
			"day counter %d/%d, month counter %d/%d; want %d messages and %d segments everywhere",
			when, m, records, recordSegs, keys, jobs, dayMsgs, daySegs, monthMsgs, monthSegs, messages, segments)
	}
}

func (e *env) setQuota(tenantID tenancy.ID, change usage.QuotaChange) {
	e.t.Helper()
	if _, _, err := usage.NewService(e.app).UpdateQuota(e.ctx, tenantID, change, "test"); err != nil {
		e.t.Fatal(err)
	}
}

func limit(v int64) usage.Change { return usage.Change{Set: true, Value: &v} }

func TestIntegrationUsageRecordedWithAcceptance(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Metered")
	for i, tc := range []struct {
		body     string
		encoding Encoding
		segments int
	}{
		{"Your code is 000000.", EncodingGSM7, 1},
		{strings.Repeat("a", 160), EncodingGSM7, 1},
		{strings.Repeat("a", 161), EncodingGSM7, 2},
		{strings.Repeat("€", 81), EncodingGSM7, 2}, // extension characters take two septets each (162)
		{strings.Repeat("ñ", 70), EncodingGSM7, 1}, // ñ is in the GSM-7 basic alphabet
		{strings.Repeat("ā", 70), EncodingUCS2, 1},
		{strings.Repeat("ā", 71), EncodingUCS2, 2},
		{strings.Repeat("😀", 36), EncodingUCS2, 2}, // 72 UTF-16 code units, a pair never split
	} {
		req := e.request(tid, "+639000000001", "seg-"+string(rune('a'+i)))
		req.Body = tc.body
		req.Origin.RequestID = "req-usage-1"
		res, err := e.svc.Accept(e.ctx, tid, req)
		if err != nil {
			t.Fatalf("Accept(%q): %v", tc.encoding, err)
		}
		m := res.Message
		u, ok := e.usageOf(tid, m.ID)
		want := Segment(tc.body)
		switch {
		case !ok:
			t.Fatalf("no usage record for %q", tc.encoding)
		case want.Encoding != tc.encoding || want.Segments != tc.segments:
			t.Errorf("Segment(%q) = %+v, want %s/%d", tc.encoding, want, tc.encoding, tc.segments)
		case u.Encoding != string(m.Encoding) || u.Segments != m.SegmentCount || u.Segments != want.Segments:
			t.Errorf("usage %s/%d, message %s/%d, Segment %+v", u.Encoding, u.Segments, m.Encoding, m.SegmentCount, want)
		case u.Channel != "api" || u.APIKeyID == nil || *u.APIKeyID != e.keys[tid] || u.RequestID == nil || *u.RequestID != "req-usage-1":
			t.Errorf("usage origin %+v", u)
		case !u.Accepted.Equal(m.AcceptedAt) || !u.Date.Equal(usage.Day(m.AcceptedAt)):
			t.Errorf("usage time %s / %s, message accepted %s", u.Accepted, u.Date, m.AcceptedAt)
		}
		if ref := sha256.Sum256([]byte("create_message\n" + req.IdempotencyKey)); !bytes.Equal(u.Reference, ref[:]) {
			t.Error("idempotency reference is not the SHA-256 of the scope and key")
		}
		if bytes.Contains(u.Reference, []byte(req.IdempotencyKey)) {
			t.Error("the raw idempotency key is stored")
		}
	}
	_, records, _, _, dayMsgs, daySegs, monthMsgs, monthSegs := e.counts(tid)
	if records != 8 || dayMsgs != 8 || monthMsgs != 8 || daySegs != 12 || monthSegs != 12 {
		t.Errorf("records %d, counters day %d/%d month %d/%d; want 8 messages and 12 segments", records, dayMsgs, daySegs, monthMsgs, monthSegs)
	}

	// The records reconcile with the counters (per Asia/Manila date).
	var recMsgs, recSegs int64
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT count(*), sum(segment_count) FROM message_usage WHERE tenant_id = $1`, tid).Scan(&recMsgs, &recSegs); err != nil {
		t.Fatal(err)
	}
	if recMsgs != dayMsgs || recSegs != daySegs {
		t.Errorf("records %d/%d do not reconcile with the counters %d/%d", recMsgs, recSegs, dayMsgs, daySegs)
	}
}

func TestIntegrationUsageNotRecordedForReplaysOrRejections(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Replays")
	first := e.accept(tid, "+639000000001", "replay-1")
	res, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "replay-1"))
	if err != nil || !res.Replayed || res.Message.ID != first.ID {
		t.Fatalf("replay: %+v %v", res, err)
	}
	// Concurrent duplicates of a new request: one acceptance, one record.
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000002", "replay-2"))
		}()
	}
	wg.Wait()
	// Rejected: sender ID, destination, length, a reused key.
	bad := e.request(tid, "+639000000003", "reject-1")
	bad.SenderID = "NOTAPPROVED"
	if _, err := e.svc.Accept(e.ctx, tid, bad); !errors.Is(err, ErrSenderIDNotApproved) {
		t.Fatal(err)
	}
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+15550000001", "reject-2")); !errors.Is(err, ErrDestinationNotSupported) {
		t.Fatal(err)
	}
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000009", "replay-1")); !errors.Is(err, ErrIdempotencyKeyReused) {
		t.Fatal(err)
	}
	messages, records, keys, jobs, dayMsgs, _, monthMsgs, _ := e.counts(tid)
	if messages != 2 || records != 2 || keys != 2 || jobs != 2 || dayMsgs != 2 || monthMsgs != 2 {
		t.Errorf("messages %d, records %d, keys %d, jobs %d, counters %d/%d; want 2 of each", messages, records, keys, jobs, dayMsgs, monthMsgs)
	}
}

func TestIntegrationUsageSurvivesProviderOutcomes(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Outcomes")
	// Rejected by the provider, uncertain submission, undelivered, never reported: usage stays.
	var ids []MessageID
	for _, to := range []string{"+639000000010", "+639000000030", "+639000000040", "+639000000025"} {
		ids = append(ids, e.accept(tid, to, "outcome-"+to).ID)
	}
	for range 5 {
		e.cycle()
	}
	for i, id := range ids {
		m, err := e.svc.Get(e.ctx, tid, id)
		if err != nil {
			t.Fatal(err)
		}
		if m.State == StateQueued {
			t.Errorf("message %d was not dispatched", i)
		}
		if u, ok := e.usageOf(tid, id); !ok || u.Segments != m.SegmentCount {
			t.Errorf("message %d (%s): usage %+v %v after the provider outcome", i, m.State, u, ok)
		}
	}
	if _, records, _, _, dayMsgs, _, _, _ := e.counts(tid); records != 4 || dayMsgs != 4 {
		t.Errorf("records %d, day counter %d after provider outcomes; want 4 (never refunded)", records, dayMsgs)
	}
}

func TestIntegrationUsageAcrossKeyRotationAndPortal(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Rotation")
	old := e.keys[tid]
	e.accept(tid, "+639000000001", "rot-1")
	keys := apikey.NewService(e.app)
	k, _, err := keys.Create(e.ctx, tid, "rotated", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Revoke(e.ctx, tid, old, audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	e.keys[tid] = k.ID
	e.accept(tid, "+639000000001", "rot-2")
	var perKey map[string]int
	rows, err := e.admin.Pool().Query(e.ctx, `SELECT api_key_id::text, count(*) FROM message_usage WHERE tenant_id = $1 GROUP BY 1`, tid)
	if err != nil {
		t.Fatal(err)
	}
	perKey = map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			t.Fatal(err)
		}
		perKey[id] = n
	}
	if len(perKey) != 2 {
		t.Errorf("usage per key %v, want one record for each key", perKey)
	}
	if _, _, _, _, dayMsgs, _, _, _ := e.counts(tid); dayMsgs != 2 {
		t.Errorf("organization counter %d, want 2 (shared by both keys)", dayMsgs)
	}
	// An origin that names no identity is refused before anything runs.
	req := e.request(tid, "+639000000001", "rot-3")
	req.Origin = usage.Origin{Channel: usage.ChannelPortal}
	if _, err := e.svc.Accept(e.ctx, tid, req); !errors.Is(err, usage.ErrInvalidOrigin) {
		t.Errorf("invalid origin: %v", err)
	}
}

func TestIntegrationQuotaEnforcement(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Quota")
	// No quota: accepted and counted.
	for i := range 3 {
		e.accept(tid, "+639000000001", "q-free-"+string(rune('a'+i)))
	}
	// A quota introduced during the period counts everything since the period started.
	e.setQuota(tid, usage.QuotaChange{DailyMessages: limit(4)})
	e.accept(tid, "+639000000001", "q-4") // exactly the quota
	_, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "q-5"))
	var qe *usage.QuotaExceededError
	if !errors.As(err, &qe) || !errors.Is(err, usage.ErrQuotaExceeded) || qe.Reason != usage.ReasonQuotaExhausted {
		t.Fatalf("over the daily quota: %+v %v", qe, err)
	}
	end := usage.PeriodEnd(usage.PeriodDay, time.Now())
	if qe.RetryAfter <= 0 || qe.RetryAfter > time.Until(end)+2*time.Second {
		t.Errorf("Retry-After %s, want the time until the Manila day ends (%s)", qe.RetryAfter, time.Until(end))
	}
	messages, records, keys, jobs, dayMsgs, _, _, _ := e.counts(tid)
	if messages != 4 || records != 4 || keys != 4 || jobs != 4 || dayMsgs != 4 {
		t.Errorf("after the refusal: messages %d, records %d, keys %d, jobs %d, counter %d; want 4 of each (nothing kept)", messages, records, keys, jobs, dayMsgs)
	}
	// A replay of an accepted message still works at the limit and consumes nothing.
	if res, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "q-4")); err != nil || !res.Replayed {
		t.Errorf("replay at the quota: %+v %v", res, err)
	}
	// The refused key was not recorded: after the quota is raised by one, the same key is a new request.
	e.setQuota(tid, usage.QuotaChange{DailyMessages: limit(5)})
	res, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "q-5"))
	if err != nil || res.Replayed {
		t.Fatalf("retry of the refused key after raising the quota: %+v %v", res, err)
	}
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "q-6")); !errors.Is(err, usage.ErrQuotaExceeded) {
		t.Errorf("the raised quota allowed more than one: %v", err)
	}

	// Segments: a daily segment quota counts the segments of each message.
	e.setQuota(tid, usage.QuotaChange{DailyMessages: usage.Change{Set: true}, DailySegments: limit(8)}) // 5 segments used
	long := e.request(tid, "+639000000001", "q-seg-1")
	long.Body = strings.Repeat("a", 300) // 2 segments
	if _, err := e.svc.Accept(e.ctx, tid, long); err != nil {
		t.Fatalf("2 segments within the quota: %v", err) // 7 of 8
	}
	long.IdempotencyKey = "q-seg-2"
	if _, err := e.svc.Accept(e.ctx, tid, long); !errors.Is(err, usage.ErrQuotaExceeded) {
		t.Errorf("2 segments over the quota (9 of 8): %v", err)
	}
	short := e.request(tid, "+639000000001", "q-seg-3")
	if _, err := e.svc.Accept(e.ctx, tid, short); err != nil {
		t.Errorf("1 segment exactly at the quota: %v", err) // 8 of 8
	}
	// A message larger than the quota itself: refused without a retry time.
	e.setQuota(tid, usage.QuotaChange{DailySegments: usage.Change{Set: true}, MonthlySegments: limit(1000)})
	e.setQuota(tid, usage.QuotaChange{DailySegments: limit(1)})
	huge := e.request(tid, "+639000000001", "q-huge")
	huge.Body = strings.Repeat("a", 400)
	if _, err := e.svc.Accept(e.ctx, tid, huge); !errors.As(err, &qe) || qe.RetryAfter != 0 || qe.Reason != usage.ReasonMessageExceedsQuota {
		t.Errorf("a message larger than the daily quota: %+v %v, want message_exceeds_quota without Retry-After", qe, err)
	}
	e.assertStored(tid, 7, 8, "after the oversized refusal") // 7 messages, 8 segments: nothing kept
	// The same oversized message while another quota is merely exhausted: still message_exceeds_quota.
	e.setQuota(tid, usage.QuotaChange{DailyMessages: limit(7)})
	if _, err := e.svc.Accept(e.ctx, tid, huge); !errors.As(err, &qe) || qe.RetryAfter != 0 || qe.Reason != usage.ReasonMessageExceedsQuota ||
		len(qe.Exceeded) != 2 {
		t.Errorf("oversized and exhausted at once: %+v %v, want message_exceeds_quota without Retry-After", qe, err)
	}
	e.setQuota(tid, usage.QuotaChange{DailyMessages: usage.Change{Set: true}, DailySegments: usage.Change{Set: true}})
	// Monthly exhaustion alone: Retry-After until the Manila month ends.
	e.setQuota(tid, usage.QuotaChange{MonthlySegments: usage.Change{Set: true}, MonthlyMessages: limit(7)})
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "q-month")); !errors.As(err, &qe) ||
		qe.Reason != usage.ReasonQuotaExhausted || len(qe.Exceeded) != 1 || qe.Exceeded[0].Period != usage.PeriodMonth {
		t.Fatalf("over the monthly quota: %+v %v", qe, err)
	}
	if monthEnd := usage.PeriodEnd(usage.PeriodMonth, time.Now()); qe.RetryAfter < time.Until(monthEnd)-2*time.Second ||
		qe.RetryAfter > time.Until(monthEnd)+2*time.Second {
		t.Errorf("monthly Retry-After %s, want until the month ends (%s)", qe.RetryAfter, time.Until(monthEnd))
	}
	e.assertStored(tid, 7, 8, "after the monthly refusal")
	e.setQuota(tid, usage.QuotaChange{MonthlyMessages: usage.Change{Set: true}})
	// Daily and monthly both exceeded: Retry-After is the later reset (the month's end).
	e.setQuota(tid, usage.QuotaChange{DailySegments: limit(8), MonthlySegments: limit(8)}) // 8 used
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", "q-both")); !errors.As(err, &qe) || len(qe.Exceeded) != 2 ||
		qe.Reason != usage.ReasonQuotaExhausted {
		t.Fatalf("both quotas: %+v %v", qe, err)
	}
	e.assertStored(tid, 7, 8, "after the daily and monthly refusal")
	if monthEnd := usage.PeriodEnd(usage.PeriodMonth, time.Now()); qe.RetryAfter < time.Until(monthEnd)-2*time.Second {
		t.Errorf("Retry-After %s, want until the month ends (%s)", qe.RetryAfter, time.Until(monthEnd))
	}
}

func TestIntegrationQuotaUnderConcurrency(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Boundary")
	other := e.tenant("Unlimited")
	e.setQuota(tid, usage.QuotaChange{MonthlyMessages: limit(10)})
	var accepted, refused, replayed, failed atomic.Int64
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Every key is sent twice (duplicates at the boundary), on the limited tenant; and once on another.
			key := "c-" + strconv.Itoa(i/2)
			res, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000001", key))
			switch {
			case errors.Is(err, usage.ErrQuotaExceeded):
				refused.Add(1)
			case errors.Is(err, ErrIdempotencyInProgress), errors.Is(err, usage.ErrBusy):
				failed.Add(1)
			case err != nil:
				t.Error(err)
			case res.Replayed:
				replayed.Add(1)
			default:
				accepted.Add(1)
			}
			if _, err := e.svc.Accept(e.ctx, other, e.request(other, "+639000000001", key+"-other")); err != nil {
				t.Errorf("tenant without a quota: %v", err)
			}
		}()
	}
	wg.Wait()
	messages, records, keys, jobs, _, _, monthMsgs, _ := e.counts(tid)
	if accepted.Load() != 10 || messages != 10 || records != 10 || keys != 10 || jobs != 10 || monthMsgs != 10 {
		t.Errorf("accepted %d (refused %d, replayed %d, in progress %d); stored messages %d, records %d, keys %d, jobs %d, counter %d; want exactly 10",
			accepted.Load(), refused.Load(), replayed.Load(), failed.Load(), messages, records, keys, jobs, monthMsgs)
	}
	if _, records, _, _, _, _, monthMsgs, _ := e.counts(other); records != 20 || monthMsgs != 20 {
		t.Errorf("the other tenant: %d records, counter %d; want its 20 distinct requests (quotas do not interfere)", records, monthMsgs)
	}
	// Every refused or contended acceptance rolled back completely: the counters equal the usage records.
	e.assertStored(tid, 10, 10, "the limited tenant after the race")
	e.assertStored(other, 20, 20, "the other tenant after the race")
}

func TestIntegrationUsageTenantIsolation(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	a, b := e.tenant("Usage A"), e.tenant("Usage B")
	e.accept(a, "+639000000001", "iso-1")
	e.setQuota(a, usage.QuotaChange{DailyMessages: limit(100)})
	var n int
	if err := e.app.InTenantTx(e.ctx, b, func(tx pgx.Tx) error {
		return tx.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM message_usage) + (SELECT count(*) FROM usage_counters)
			+ (SELECT count(*) FROM usage_quotas) + (SELECT count(*) FROM message_usage WHERE tenant_id = $1)`, a).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("tenant B sees %d usage rows of tenant A", n)
	}
	// Writes for another tenant are refused by row-level security, also inside the invoker functions;
	// A's counters cannot be changed from B's context.
	msg := e.accept(a, "+639000000001", "iso-2")
	err := e.app.InTenantTx(e.ctx, b, func(tx pgx.Tx) error {
		_, err := tx.Exec(e.ctx, `SELECT * FROM record_message_usage($1, $2, 'api', uuidv7(), NULL, now(), current_date,
			date_trunc('month', current_date)::date, 'gsm7', 1, '\x00'::bytea, NULL)`, a, msg.ID)
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("record_message_usage for tenant A in B's context: %v, want a row-level security refusal", err)
	}
	if err := e.app.InTenantTx(e.ctx, b, func(tx pgx.Tx) error {
		tag, err := tx.Exec(e.ctx, `UPDATE usage_counters SET message_count = 0 WHERE tenant_id = $1`, a)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("B reset %d of A's counters", tag.RowsAffected())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.assertStored(a, 2, 2, "tenant A after B's attempts")
	sum, err := usage.NewService(e.app).Summary(e.ctx, b)
	if err != nil || sum.Today.Messages != 0 || len(sum.Quotas) != 0 {
		t.Errorf("B's summary %+v %v", sum, err)
	}
	if sum, err := usage.NewService(e.app).Summary(e.ctx, a); err != nil || sum.Today.Messages != 2 || len(sum.Quotas) != 1 || sum.Quotas[0].Used != 2 {
		t.Errorf("A's summary %+v %v", sum, err)
	}
}
