//go:build integration

package usage

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Integration tests of metering at Asia/Manila period boundaries, quota administration, rollback, the
// summary and counter cleanup, against a throwaway PostgreSQL database as sms_app. Record is called
// directly with chosen acceptance times (the messaging tests cover it through message acceptance, with the
// database's own clock).

type env struct {
	t     *testing.T
	ctx   context.Context
	app   *database.DB
	admin *database.DB
	roles dbtest.Roles
	svc   *Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	app, err := database.Open(ctx, roles.App, "sms-usage-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	admin, err := database.Open(ctx, roles.Admin, "sms-usage-test-admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	return &env{t: t, ctx: ctx, app: app, admin: admin, roles: roles, svc: NewService(app)}
}

func (e *env) tenant() (tenancy.ID, [16]byte) {
	e.t.Helper()
	repo := tenancy.NewRepository(e.app.Pool())
	t, err := repo.Create(e.ctx, "Usage test")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := repo.Activate(e.ctx, t.ID); err != nil {
		e.t.Fatal(err)
	}
	// The messages record names an approved sender ID (generation 1, Phase 4 Group 8).
	senderidtest.Approve(e.t, e.ctx, e.roles, t.ID, "EXAMPLECO")
	k, _, err := apikey.NewService(e.app).Create(e.ctx, t.ID, "usage", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test")
	if err != nil {
		e.t.Fatal(err)
	}
	return t.ID, k.ID
}

// record stores a message and meters it as accepted at `at`, in one transaction (committed only if Record
// succeeds and rollback is false).
func (e *env) record(tenantID tenancy.ID, keyID [16]byte, at time.Time, segments int, rollback bool) error {
	e.t.Helper()
	errRollback := errors.New("rollback")
	err := e.app.InTenantTx(e.ctx, tenantID, func(tx pgx.Tx) error {
		row, err := sqlcgen.New(tx).InsertMessage(e.ctx, sqlcgen.InsertMessageParams{
			TenantID: pgtype.UUID{Bytes: tenantID, Valid: true}, Destination: "+639000000001", SenderID: "EXAMPLECO",
			SenderIDGeneration: 1, Encoding: "gsm7", SegmentCount: int32(segments), //nolint:gosec // small test values
		})
		if err != nil {
			return err
		}
		if err := Record(e.ctx, tx, tenantID, Acceptance{
			MessageID: row.ID.Bytes, AcceptedAt: at, Encoding: "gsm7", Segments: segments,
			Origin: Origin{Channel: ChannelAPI, APIKeyID: keyID},
		}); err != nil {
			return err
		}
		if rollback {
			return errRollback
		}
		return nil
	})
	if errors.Is(err, errRollback) {
		return nil
	}
	return err
}

func (e *env) counter(tenantID tenancy.ID, period PeriodKind, start string) (msgs, segs int64) {
	e.t.Helper()
	err := e.admin.Pool().QueryRow(e.ctx, `SELECT message_count, segment_count FROM usage_counters
		WHERE tenant_id = $1 AND period = $2 AND period_start = $3::date`, tenantID, string(period), start).Scan(&msgs, &segs)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return msgs, segs
}

func setQuota(e *env, tenantID tenancy.ID, c QuotaChange) {
	e.t.Helper()
	if _, _, err := e.svc.UpdateQuota(e.ctx, tenantID, c, "test"); err != nil {
		e.t.Fatal(err)
	}
}

func v(n int64) Change { return Change{Set: true, Value: &n} }

func TestIntegrationManilaDayAndMonthBoundaries(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid, key := e.tenant()
	setQuota(e, tid, QuotaChange{DailyMessages: v(1), MonthlySegments: v(5)})
	lastSecond := time.Date(2026, 11, 30, 15, 59, 59, 0, time.UTC) // 23:59:59 on 30 November in Manila
	midnight := time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)     // 00:00 on 1 December in Manila

	if err := e.record(tid, key, lastSecond, 2, false); err != nil {
		t.Fatal(err)
	}
	// The day's quota is used up; Retry-After is the one second until Manila midnight.
	err := e.record(tid, key, lastSecond.Add(100*time.Millisecond), 1, false)
	var qe *QuotaExceededError
	if !errors.As(err, &qe) || qe.RetryAfter != time.Second || qe.Exceeded[0] != (Limit{MetricMessages, PeriodDay, 1}) {
		t.Fatalf("second message on 30 November: %+v %v", qe, err)
	}
	// After the reset: a new day and a new month.
	if err := e.record(tid, key, midnight, 4, false); err != nil {
		t.Fatalf("first message on 1 December: %v", err)
	}
	for _, c := range []struct {
		period     PeriodKind
		start      string
		msgs, segs int64
	}{
		{PeriodDay, "2026-11-30", 1, 2}, {PeriodMonth, "2026-11-01", 1, 2},
		{PeriodDay, "2026-12-01", 1, 4}, {PeriodMonth, "2026-12-01", 1, 4},
	} {
		if m, s := e.counter(tid, c.period, c.start); m != c.msgs || s != c.segs {
			t.Errorf("%s %s: %d/%d, want %d/%d", c.period, c.start, m, s, c.msgs, c.segs)
		}
	}
	// The monthly segment quota: 4 of 5 used in December, a 2-segment message is refused until January.
	err = e.record(tid, key, midnight.Add(time.Hour), 2, false)
	if !errors.As(err, &qe) {
		t.Fatalf("over the monthly segments: %v", err)
	}
	if want := PeriodEnd(PeriodMonth, midnight).Sub(midnight.Add(time.Hour)); qe.RetryAfter != want {
		t.Errorf("Retry-After %s, want %s (both daily and monthly are exceeded; the month ends later)", qe.RetryAfter, want)
	}
	// The usage records carry their Manila dates.
	rows, err := e.admin.Pool().Query(e.ctx, `SELECT usage_date::text FROM message_usage WHERE tenant_id = $1 ORDER BY accepted_at`, tid)
	if err != nil {
		t.Fatal(err)
	}
	dates, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(dates) != 2 || dates[0] != "2026-11-30" || dates[1] != "2026-12-01" {
		t.Errorf("usage dates %v %v", dates, err)
	}
}

func TestIntegrationRollbackLeavesNoUsage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid, key := e.tenant()
	now := time.Now()
	if err := e.record(tid, key, now, 3, true); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT (SELECT count(*) FROM message_usage WHERE tenant_id = $1)
		+ (SELECT count(*) FROM usage_counters WHERE tenant_id = $1) + (SELECT count(*) FROM messages WHERE tenant_id = $1)`, tid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d rows left behind by a rolled-back acceptance", n)
	}
	// A quota refusal leaves the counters where they were: raising the quota by one allows exactly one.
	setQuota(e, tid, QuotaChange{DailyMessages: v(1)})
	if err := e.record(tid, key, now, 1, false); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := e.record(tid, key, now, 1, false); !errors.Is(err, ErrQuotaExceeded) {
			t.Fatalf("over the quota: %v", err)
		}
	}
	if m, _ := e.counter(tid, PeriodDay, Day(now).Format(time.DateOnly)); m != 1 {
		t.Errorf("day counter %d after refusals, want 1", m)
	}
	setQuota(e, tid, QuotaChange{DailyMessages: v(2)})
	if err := e.record(tid, key, now, 1, false); err != nil {
		t.Errorf("one more after raising the quota: %v", err)
	}
	if err := e.record(tid, key, now, 1, false); !errors.Is(err, ErrQuotaExceeded) {
		t.Errorf("two more after raising the quota by one: %v", err)
	}
}

func TestIntegrationQuotaAdministration(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid, _ := e.tenant()
	if q, err := e.svc.Quota(e.ctx, tid); err != nil || len(q.Limits()) != 0 {
		t.Fatalf("default quota %+v %v, want none", q, err)
	}
	for _, c := range []QuotaChange{{DailyMessages: v(0)}, {MonthlySegments: v(-3)}, {DailySegments: v(MaxQuota + 1)}} {
		if _, _, err := e.svc.UpdateQuota(e.ctx, tid, c, "smsctl"); !errors.Is(err, ErrInvalidQuota) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	q, changed, err := e.svc.UpdateQuota(e.ctx, tid, QuotaChange{DailyMessages: v(100), MonthlySegments: v(5000)}, "smsctl")
	if err != nil || !changed || *q.DailyMessages != 100 || *q.MonthlySegments != 5000 || q.MonthlyMessages != nil {
		t.Fatalf("set: %+v %v %v", q, changed, err)
	}
	if _, changed, _ := e.svc.UpdateQuota(e.ctx, tid, QuotaChange{DailyMessages: v(100)}, "smsctl"); changed {
		t.Error("an unchanged quota was recorded as a change")
	}
	q, changed, err = e.svc.UpdateQuota(e.ctx, tid, QuotaChange{DailyMessages: Change{Set: true}}, "smsctl") // none
	if err != nil || !changed || q.DailyMessages != nil || *q.MonthlySegments != 5000 {
		t.Fatalf("remove one quota: %+v %v %v", q, changed, err)
	}
	rows, err := e.admin.Pool().Query(e.ctx, `SELECT actor_type, details FROM security_audit_events WHERE tenant_id = $1 AND action = 'quota.update' ORDER BY occurred_at, id`, tid)
	if err != nil {
		t.Fatal(err)
	}
	type ev struct {
		actor string
		d     audit.Details
	}
	var evs []ev
	for rows.Next() {
		var actor string
		var raw []byte
		if err := rows.Scan(&actor, &raw); err != nil {
			t.Fatal(err)
		}
		var d audit.Details
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		evs = append(evs, ev{actor, d})
	}
	if len(evs) != 2 {
		t.Fatalf("%d quota.update events, want 2", len(evs))
	}
	first, second := evs[0].d, evs[1].d
	if evs[0].actor != "system" || first.Via != "smsctl" || first.PreviousQuota.DailyMessages != nil || *first.Quota.DailyMessages != 100 ||
		*second.PreviousQuota.DailyMessages != 100 || second.Quota.DailyMessages != nil || *second.Quota.MonthlySegments != 5000 {
		t.Errorf("events %+v", evs)
	}
}

func TestIntegrationSummary(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid, key := e.tenant()
	now := time.Date(2026, 11, 28, 6, 0, 0, 0, time.UTC) // 14:00 in Manila
	svc := NewService(e.app, WithClock(func() time.Time { return now }))
	for _, r := range []struct {
		at   time.Time
		segs int
	}{{now, 1}, {now, 3}, {now.AddDate(0, 0, -2), 2}, {now.AddDate(0, -2, 0), 5}, {now.AddDate(-1, 0, 0), 1}} {
		if err := e.record(tid, key, r.at, r.segs, false); err != nil {
			t.Fatal(err)
		}
	}
	setQuota(e, tid, QuotaChange{DailySegments: v(10), MonthlyMessages: v(3)})
	sum, err := svc.Summary(e.ctx, tid)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Days) != SummaryDays || len(sum.Months) != SummaryMonths {
		t.Fatalf("%d days and %d months", len(sum.Days), len(sum.Months))
	}
	if sum.Today != (Totals{Start: Day(now), Messages: 2, Segments: 4}) || sum.Days[SummaryDays-1] != sum.Today {
		t.Errorf("today %+v", sum.Today)
	}
	if d := sum.Days[SummaryDays-3]; d.Messages != 1 || d.Segments != 2 || sum.Days[SummaryDays-2].Messages != 0 {
		t.Errorf("history %+v", sum.Days[SummaryDays-3:])
	}
	if sum.ThisMonth.Messages != 3 || sum.ThisMonth.Segments != 6 || sum.Months[SummaryMonths-3].Segments != 5 {
		t.Errorf("months %+v", sum.Months)
	}
	if sum.Months[0].Start != Month(now).AddDate(0, -11, 0) || sum.Months[0].Messages != 0 {
		t.Errorf("a year ago is outside the 12 months shown: %+v", sum.Months[0])
	}
	if len(sum.Quotas) != 2 || sum.Quotas[0] != (QuotaUse{Limit{MetricMessages, PeriodMonth, 3}, 3}) ||
		sum.Quotas[1] != (QuotaUse{Limit{MetricSegments, PeriodDay, 10}, 4}) {
		t.Errorf("quotas %+v", sum.Quotas)
	}
}

func TestIntegrationCounterCleanup(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tid, key := e.tenant()
	now := time.Date(2026, 11, 28, 6, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{now, now.AddDate(0, 0, -(DayCountersKept - 1)), now.AddDate(0, 0, -DayCountersKept), now.AddDate(0, -14, 0)} {
		if err := e.record(tid, key, at, 1, false); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(e.app, WithClock(func() time.Time { return now }))
	res, err := svc.Cleanup(e.ctx)
	if err != nil || !res.Complete {
		t.Fatalf("Cleanup: %+v %v", res, err)
	}
	// Deleted: the day counter of 92 days ago and of 14 months ago, and the month counter of 14 months ago.
	if res.Counters != 3 {
		t.Errorf("deleted %d counters, want 3", res.Counters)
	}
	var days, months, records int
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT count(*) FILTER (WHERE period = 'day'), count(*) FILTER (WHERE period = 'month'),
		(SELECT count(*) FROM message_usage WHERE tenant_id = $1) FROM usage_counters WHERE tenant_id = $1`, tid).Scan(&days, &months, &records); err != nil {
		t.Fatal(err)
	}
	if days != 2 || months != 2 || records != 4 { // months kept: November and August 2026
		t.Errorf("kept %d day and %d month counters and %d records; want 2, 2 and all 4 records", days, months, records)
	}
	// The current day's counter, held by an acceptance in progress, is never touched or waited for.
	tx, err := e.app.Pool().Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	if _, err := tx.Exec(e.ctx, `SELECT set_config('app.tenant_id', $1::uuid::text, true)`, tid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(e.ctx, `SELECT 1 FROM usage_counters WHERE tenant_id = $1 FOR UPDATE`, tid); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := NewService(e.app, WithClock(func() time.Time { return now.AddDate(1, 0, 0) })).Cleanup(e.ctx); err != nil || time.Since(start) > 5*time.Second {
		t.Errorf("cleanup with every counter locked: %v after %s", err, time.Since(start))
	}
}
