// Package usage is the durable usage metering of accepted messages and the organization quotas (Phase 4
// Group 7; owner decisions G7-6 to G7-13, engineering decisions G7-18 to G7-22, decision log §24).
//
// # Metering, not billing
//
// A usage record says that the platform accepted one message: it was validated and durably stored with
// its dispatch job. It does not say that the message was submitted to a provider or delivered, and it is
// not a charge: accepted messages and segments are operational quantities. Records are never changed,
// refunded or reversed when a message later fails, expires, is rejected or has an uncertain submission
// outcome; financial treatment needs an approved billing policy (ADR-0019, D-080).
//
// # Same transaction
//
// Record runs inside the message-acceptance transaction (internal/messaging): the usage record and the
// counters commit with the message, its dispatch job, its status history and its idempotency record, or
// not at all. An idempotent replay never reaches Record, so it records nothing. The segment count and
// encoding are the message's own, computed by the one shared segmentation function (messaging.Segment).
//
// # Counters and quotas
//
// Every acceptance adds one message and its segments to the organization's counter of the current
// Asia/Manila calendar day and month (usage_counters), whether or not a quota is configured, so a quota
// introduced during a period applies to everything accepted since the period started. The counters are
// updated last in the transaction (day before month); the increment locks each row until the transaction
// ends, so concurrent acceptances of one organization are counted one after another, and each checks the
// totals that include every committed acceptance. When a total would exceed a configured quota, Record
// returns a *QuotaExceededError and the caller rolls the whole transaction back: no message, idempotency
// record, usage record, dispatch job or counter change remains. Concurrent requests therefore never exceed
// a quota. The cost is that one organization's acceptances are serialized on its two counter rows from the
// counter update to the commit (measured in the Group 7 load test; production measurement is gate S-15).
//
// Periods use the acceptance time that PostgreSQL assigned to the message, so the counters always agree
// with the records (each record stores its Asia/Manila date, usage_date).
package usage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
	_ "time/tzdata" // the Asia/Manila zone, whatever the host's time zone database

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// TimeZone is the zone of the calendar days and months of usage and quotas (owner decision G7-8).
const TimeZone = "Asia/Manila"

// Manila is the location of TimeZone.
var Manila = mustLoad(TimeZone)

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err) // embedded by time/tzdata: cannot fail
	}
	return loc
}

// Channel is how a message was submitted.
type Channel string

// Channels.
const (
	ChannelAPI    Channel = "api"    // the public API, with an API key
	ChannelPortal Channel = "portal" // the client portal, by a signed-in user
)

// Origin is who submitted a message: an API key (ChannelAPI) or a portal user (ChannelPortal), and the
// request's ID for correlation.
type Origin struct {
	Channel      Channel
	APIKeyID     [16]byte
	PortalUserID [16]byte
	// RequestID is the request's X-Request-ID (optional).
	RequestID string
}

// ErrInvalidOrigin reports an origin the code should never build (a programmer error).
var ErrInvalidOrigin = errors.New("invalid usage origin")

// Validate checks that the origin names exactly the identity of its channel.
func (o Origin) Validate() error {
	zero := [16]byte{}
	switch {
	case o.Channel == ChannelAPI && o.APIKeyID != zero && o.PortalUserID == zero:
	case o.Channel == ChannelPortal && o.PortalUserID != zero && o.APIKeyID == zero:
	default:
		return fmt.Errorf("%w: channel %q", ErrInvalidOrigin, o.Channel)
	}
	return nil
}

// Acceptance is one accepted message as Record meters it.
type Acceptance struct {
	MessageID  [16]byte
	AcceptedAt time.Time // the message's accepted_at, assigned by PostgreSQL
	Encoding   string
	Segments   int
	// IdempotencyReference is the SHA-256 of the idempotency scope and key (never the key itself).
	IdempotencyReference [32]byte
	Origin               Origin
}

// MaxQuota bounds a configured quota (G7-16).
const MaxQuota = 1_000_000_000_000

// Quota is an organization's quotas; nil is no quota (the default, G7-8).
type Quota struct {
	DailyMessages   *int64
	MonthlyMessages *int64
	DailySegments   *int64
	MonthlySegments *int64
}

// Metric is what a quota counts.
type Metric string

// Metrics.
const (
	MetricMessages Metric = "messages"
	MetricSegments Metric = "segments"
)

// PeriodKind is a quota period.
type PeriodKind string

// Periods.
const (
	PeriodDay   PeriodKind = "day"
	PeriodMonth PeriodKind = "month"
)

// Limit is one configured quota.
type Limit struct {
	Metric Metric
	Period PeriodKind
	Value  int64
}

// Limits returns the configured quotas in a fixed order.
func (q Quota) Limits() []Limit {
	var out []Limit
	for _, l := range []struct {
		m Metric
		p PeriodKind
		v *int64
	}{
		{MetricMessages, PeriodDay, q.DailyMessages}, {MetricMessages, PeriodMonth, q.MonthlyMessages},
		{MetricSegments, PeriodDay, q.DailySegments}, {MetricSegments, PeriodMonth, q.MonthlySegments},
	} {
		if l.v != nil {
			out = append(out, Limit{l.m, l.p, *l.v})
		}
	}
	return out
}

// ErrInvalidQuota reports a quota outside the bounds.
var ErrInvalidQuota = errors.New("invalid quota")

// Validate checks every configured quota against the bounds.
func (q Quota) Validate() error {
	for _, l := range q.Limits() {
		if l.Value < 1 || l.Value > MaxQuota {
			return fmt.Errorf("%w: a quota must be from 1 to %d, or none", ErrInvalidQuota, int64(MaxQuota))
		}
	}
	return nil
}

// ErrQuotaExceeded is matched (errors.Is) by every *QuotaExceededError.
var ErrQuotaExceeded = errors.New("usage quota exceeded")

// ErrBusy: a counter row stayed locked by concurrent acceptances longer than the acceptance transaction's
// lock timeout (database contention; the HTTP layer answers 503).
var ErrBusy = errors.New("usage counters busy")

// QuotaReason says why a quota refused a message (the problem's machine-readable reason, G7-20).
type QuotaReason string

const (
	// ReasonQuotaExhausted: the usage already counted in the current period leaves no room for the
	// message; it fits once every exceeded quota's period has reset (RetryAfter > 0).
	ReasonQuotaExhausted QuotaReason = "quota_exhausted"
	// ReasonMessageExceedsQuota: the message alone is larger than a quota (for example more segments than
	// a daily segment quota), so no period reset helps (RetryAfter == 0).
	ReasonMessageExceedsQuota QuotaReason = "message_exceeds_quota"
	// ReasonBlastExceedsQuota: the blast alone (all its messages or segments) is larger than a quota, so no
	// period reset helps (RetryAfter == 0; G10-4).
	ReasonBlastExceedsQuota QuotaReason = "blast_exceeds_quota"
)

// QuotaExceededError reports that accepting the message would exceed one or more configured quotas.
type QuotaExceededError struct {
	// Exceeded are the quotas that would be exceeded.
	Exceeded []Limit
	// Reason is ReasonMessageExceedsQuota (ReasonBlastExceedsQuota for a blast) if the message (the blast)
	// alone is larger than any exceeded quota (even when another exceeded quota would reset), otherwise
	// ReasonQuotaExhausted.
	Reason QuotaReason
	// RetryAfter is the time until every exceeded quota's period has reset (the latest of them), in whole
	// seconds and at least one second. It is zero for ReasonMessageExceedsQuota: waiting cannot help.
	RetryAfter time.Duration
}

func (e *QuotaExceededError) Error() string { return ErrQuotaExceeded.Error() }

// Is makes errors.Is(err, ErrQuotaExceeded) true.
func (e *QuotaExceededError) Is(target error) bool { return target == ErrQuotaExceeded }

// Day returns the Asia/Manila calendar date of t (as midnight UTC of that date, the form of a SQL date).
func Day(t time.Time) time.Time {
	y, m, d := t.In(Manila).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Month returns the first day of the Asia/Manila calendar month of t (as midnight UTC of that date).
func Month(t time.Time) time.Time {
	y, m, _ := t.In(Manila).Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

// PeriodEnd returns the instant the Asia/Manila period of kind containing t ends (the next one starts).
func PeriodEnd(kind PeriodKind, t time.Time) time.Time {
	y, m, d := t.In(Manila).Date()
	if kind == PeriodMonth {
		return time.Date(y, m+1, 1, 0, 0, 0, 0, Manila)
	}
	return time.Date(y, m, d+1, 0, 0, 0, 0, Manila)
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// Record meters an accepted message through tx, which MUST be the acceptance transaction of
// database.DB.InTenantTx for tenantID. It writes the usage record, adds the message to the day and month
// counters, and checks the configured quotas. It returns a *QuotaExceededError when a quota would be
// exceeded, or ErrBusy when a counter stayed locked too long; the caller MUST then roll the transaction back
// (return the error from the transaction function).
func Record(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, a Acceptance) error {
	if err := a.Origin.Validate(); err != nil {
		return err
	}
	if a.Segments < 1 {
		return fmt.Errorf("%w: segment count %d", ErrInvalidOrigin, a.Segments)
	}
	p := sqlcgen.RecordMessageUsageParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true}, MessageID: pgtype.UUID{Bytes: a.MessageID, Valid: true},
		Channel: string(a.Origin.Channel), AcceptedAt: a.AcceptedAt, UsageDate: pgDate(Day(a.AcceptedAt)),
		MonthStart: pgDate(Month(a.AcceptedAt)), Encoding: a.Encoding,
		SegmentCount: int32(a.Segments), IdempotencyReference: a.IdempotencyReference[:], //nolint:gosec // G115: at most 1,600 segments
	}
	if a.Origin.RequestID != "" {
		p.RequestID = &a.Origin.RequestID
	}
	if a.Origin.Channel == ChannelAPI {
		p.ApiKeyID = pgtype.UUID{Bytes: a.Origin.APIKeyID, Valid: true}
	} else {
		p.PortalUserID = pgtype.UUID{Bytes: a.Origin.PortalUserID, Valid: true}
	}
	// One call: the usage record, then the day and the month counter (locked until the transaction ends,
	// which follows at once), and the quotas.
	row, err := sqlcgen.New(tx).RecordMessageUsage(ctx, p)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" { // lock_not_available
		return ErrBusy
	}
	if err != nil {
		return fmt.Errorf("record usage: %w", err)
	}
	quota := Quota{row.DailyMessages, row.MonthlyMessages, row.DailySegments, row.MonthlySegments}
	return checkQuota(quota, map[PeriodKind]Totals{
		PeriodDay:   {Messages: row.DayMessages, Segments: row.DaySegments},
		PeriodMonth: {Messages: row.MonthMessages, Segments: row.MonthSegments},
	}, request{messages: 1, segments: int64(a.Segments), at: a.AcceptedAt, tooLarge: ReasonMessageExceedsQuota})
}

// BlastReservation is a whole blast as ReserveBlast adds it to the counters (G10-4).
type BlastReservation struct {
	AcceptedAt time.Time // the blast's accepted_at, assigned by PostgreSQL
	Messages   int       // distinct recipients: one message each
	Segments   int       // segments of each message
}

// ReserveBlast adds a whole blast to the organization's day and month counters through tx, which MUST be the
// blast-acceptance transaction of database.DB.InTenantTx for tenantID, and checks the configured quotas
// against the totals that include every message of the blast (owner decision G10-4: a blast that does not fit
// is refused whole). It returns a *QuotaExceededError (reason quota_exhausted, or blast_exceeds_quota when the
// blast alone is larger than a quota) or ErrBusy; the caller MUST then roll the transaction back. The blast's
// usage records are written later, when its messages are created, without counting them again.
func ReserveBlast(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, b BlastReservation) error {
	if b.Messages < 1 || b.Segments < 1 {
		return fmt.Errorf("%w: blast of %d messages of %d segments", ErrInvalidOrigin, b.Messages, b.Segments)
	}
	q := sqlcgen.New(tx)
	tid := pgtype.UUID{Bytes: tenantID, Valid: true}
	messages, segments := int64(b.Messages), int64(b.Messages)*int64(b.Segments)
	totals := map[PeriodKind]Totals{}
	// Day before month, the order of record_message_usage, so acceptances never wait for each other in a cycle.
	for _, period := range []struct {
		kind  PeriodKind
		start time.Time
	}{{PeriodDay, Day(b.AcceptedAt)}, {PeriodMonth, Month(b.AcceptedAt)}} {
		row, err := q.AddToUsageCounter(ctx, sqlcgen.AddToUsageCounterParams{
			TenantID: tid, Period: string(period.kind), PeriodStart: pgDate(period.start), Messages: messages, Segments: segments,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" { // lock_not_available
			return ErrBusy
		}
		if err != nil {
			return fmt.Errorf("reserve blast usage: %w", err)
		}
		totals[period.kind] = Totals{Messages: row.MessageCount, Segments: row.SegmentCount}
	}
	quota, err := getQuota(ctx, q, tid)
	if err != nil {
		return fmt.Errorf("reserve blast usage: %w", err)
	}
	return checkQuota(quota, totals, request{messages: messages, segments: segments, at: b.AcceptedAt, tooLarge: ReasonBlastExceedsQuota})
}

// request is what checkQuota checks: the messages and segments of one acceptance (a message or a blast).
type request struct {
	messages, segments int64
	at                 time.Time
	// tooLarge is the reason when the request alone is larger than an exceeded quota.
	tooLarge QuotaReason
}

// checkQuota returns a *QuotaExceededError if a total (which includes the request) exceeds its quota.
func checkQuota(quota Quota, totals map[PeriodKind]Totals, req request) error {
	var exceeded []Limit
	var latestReset time.Time
	impossible := false
	for _, l := range quota.Limits() {
		total, own := totals[l.Period].Messages, req.messages
		if l.Metric == MetricSegments {
			total, own = totals[l.Period].Segments, req.segments
		}
		if total <= l.Value {
			continue
		}
		exceeded = append(exceeded, l)
		if own > l.Value {
			impossible = true // the request alone exceeds the quota: no period reset helps
		}
		if end := PeriodEnd(l.Period, req.at); end.After(latestReset) {
			latestReset = end
		}
	}
	if len(exceeded) == 0 {
		return nil
	}
	e := &QuotaExceededError{Exceeded: exceeded, Reason: req.tooLarge}
	if !impossible {
		e.Reason = ReasonQuotaExhausted
		e.RetryAfter = time.Duration(max(int64(math.Ceil(latestReset.Sub(req.at).Seconds())), 1)) * time.Second
	}
	return e
}

func getQuota(ctx context.Context, q *sqlcgen.Queries, tid pgtype.UUID) (Quota, error) {
	row, err := q.GetUsageQuota(ctx, tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quota{}, nil
	}
	if err != nil {
		return Quota{}, err
	}
	return Quota{row.DailyMessages, row.MonthlyMessages, row.DailySegments, row.MonthlySegments}, nil
}

// Service reads usage and manages quotas. It is safe for concurrent use.
type Service struct {
	db      *database.DB
	now     func() time.Time
	metrics CleanupMetrics
	batch   int32
	batches int
}

// Option configures a Service.
type Option func(*Service)

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithCleanupMetrics reports every cleanup cycle to m.
func WithCleanupMetrics(m CleanupMetrics) Option { return func(s *Service) { s.metrics = m } }

// WithCleanupBounds overrides the cleanup batch size and batches per organization and cycle (tests).
func WithCleanupBounds(batchSize, maxBatches int) Option {
	return func(s *Service) { s.batch, s.batches = int32(min(max(batchSize, 1), 1_000_000)), max(maxBatches, 1) } //nolint:gosec // bounded above
}

// NewService returns a Service using db (connected as the application role).
func NewService(db *database.DB, opts ...Option) *Service {
	s := &Service{db: db, now: time.Now, batch: CleanupBatchSize, batches: CleanupMaxBatches}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Quota returns the organization's quotas.
func (s *Service) Quota(ctx context.Context, tenantID tenancy.ID) (Quota, error) {
	var out Quota
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = getQuota(ctx, sqlcgen.New(tx), pgtype.UUID{Bytes: tenantID, Valid: true})
		return err
	})
	if err != nil {
		return Quota{}, fmt.Errorf("read usage quota: %w", err)
	}
	return out, nil
}

// Change is one quota field of an update: Set false leaves it unchanged; Set with a nil Value removes the
// quota ("none").
type Change struct {
	Set   bool
	Value *int64
}

// QuotaChange is an update of some of an organization's quotas.
type QuotaChange struct {
	DailyMessages, MonthlyMessages, DailySegments, MonthlySegments Change
}

func apply(cur *int64, c Change) *int64 {
	if !c.Set {
		return cur
	}
	return c.Value
}

func equal(a, b *int64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// UpdateQuota applies change to the organization's quotas and records quota.update in its audit log in the
// same transaction (system actor; via names the administration tool), with the quotas before and after. A
// change that leaves every quota as it is changes and records nothing. It returns the resulting quotas.
func (s *Service) UpdateQuota(ctx context.Context, tenantID tenancy.ID, change QuotaChange, via string) (Quota, bool, error) {
	var c QuotaUpdate
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		c, err = UpdateQuotaTx(ctx, tx, tenantID, change, audit.System, via)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrInvalidQuota) {
			return Quota{}, false, err
		}
		return Quota{}, false, fmt.Errorf("update usage quota: %w", err)
	}
	return c.Current, c.Changed, nil
}

// QuotaUpdate is the result of UpdateQuotaTx: the quotas before and after. Changed is false when the change
// left every quota as it was (nothing was written or recorded).
type QuotaUpdate struct {
	Previous, Current Quota
	Changed           bool
}

// UpdateQuotaTx is UpdateQuota inside the caller's transaction, which must run in the organization's
// transaction-local context (database.InTenantTx), with actor as the recorded actor: audit.System for the
// local administration tool (via "smsctl", G7-5) or audit.PlatformOperator for an administrator (G8-70).
func UpdateQuotaTx(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, change QuotaChange, actor audit.Actor, via string) (QuotaUpdate, error) {
	q := sqlcgen.New(tx)
	tid := pgtype.UUID{Bytes: tenantID, Valid: true}
	var prev Quota
	row, err := q.LockUsageQuota(ctx, tid)
	switch {
	case err == nil:
		prev = Quota{row.DailyMessages, row.MonthlyMessages, row.DailySegments, row.MonthlySegments}
	case !errors.Is(err, pgx.ErrNoRows):
		return QuotaUpdate{}, err
	}
	next := Quota{
		apply(prev.DailyMessages, change.DailyMessages), apply(prev.MonthlyMessages, change.MonthlyMessages),
		apply(prev.DailySegments, change.DailySegments), apply(prev.MonthlySegments, change.MonthlySegments),
	}
	if err := next.Validate(); err != nil {
		return QuotaUpdate{}, err
	}
	if equal(prev.DailyMessages, next.DailyMessages) && equal(prev.MonthlyMessages, next.MonthlyMessages) &&
		equal(prev.DailySegments, next.DailySegments) && equal(prev.MonthlySegments, next.MonthlySegments) {
		return QuotaUpdate{Previous: prev, Current: prev}, nil
	}
	if err := q.UpsertUsageQuota(ctx, sqlcgen.UpsertUsageQuotaParams{
		TenantID: tid, DailyMessages: next.DailyMessages, MonthlyMessages: next.MonthlyMessages,
		DailySegments: next.DailySegments, MonthlySegments: next.MonthlySegments,
	}); err != nil {
		return QuotaUpdate{}, err
	}
	if err := audit.Insert(ctx, tx, tenantID, audit.Event{
		Action: audit.ActionQuotaUpdate, Outcome: audit.OutcomeSuccess, Actor: actor,
		Details: audit.Details{Via: via, Quota: auditLimits(next), PreviousQuota: auditLimits(prev)},
	}); err != nil {
		return QuotaUpdate{}, err
	}
	return QuotaUpdate{Previous: prev, Current: next, Changed: true}, nil
}

// QuotaTx returns the organization's quotas inside the caller's transaction (in the organization's context).
func QuotaTx(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID) (Quota, error) {
	return getQuota(ctx, sqlcgen.New(tx), pgtype.UUID{Bytes: tenantID, Valid: true})
}

// CurrentTx returns the organization's accepted messages and segments of the current Asia/Manila day and
// month at now, from its day and month counters (never from individual usage records), inside the caller's
// transaction (in the organization's context).
func CurrentTx(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, now time.Time) (today, thisMonth Totals, err error) {
	day, month := Day(now), Month(now)
	rows, err := sqlcgen.New(tx).ListUsageCounters(ctx, sqlcgen.ListUsageCountersParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true}, DayFrom: pgDate(day), MonthFrom: pgDate(month)})
	if err != nil {
		return Totals{}, Totals{}, err
	}
	today, thisMonth = Totals{Start: day}, Totals{Start: month}
	for _, r := range rows {
		start := r.PeriodStart.Time.UTC()
		switch {
		case r.Period == string(PeriodDay) && start.Equal(day):
			today.Messages, today.Segments = r.MessageCount, r.SegmentCount
		case r.Period == string(PeriodMonth) && start.Equal(month):
			thisMonth.Messages, thisMonth.Segments = r.MessageCount, r.SegmentCount
		}
	}
	return today, thisMonth, nil
}

func auditLimits(q Quota) *audit.QuotaLimits {
	return &audit.QuotaLimits{DailyMessages: q.DailyMessages, MonthlyMessages: q.MonthlyMessages, DailySegments: q.DailySegments, MonthlySegments: q.MonthlySegments}
}

// Totals are the accepted messages and segments of one period.
type Totals struct {
	Start    time.Time // the period's first Asia/Manila date (midnight UTC of that date)
	Messages int64
	Segments int64
}

// QuotaUse is one configured quota and the usage counted against it in the current period.
type QuotaUse struct {
	Limit
	Used int64
}

// Summary is an organization's usage as the portal shows it.
type Summary struct {
	Today     Totals
	ThisMonth Totals
	// Days are the last SummaryDays days and Months the last SummaryMonths months, oldest first, the
	// current one last; a period without usage has zero totals.
	Days   []Totals
	Months []Totals
	Quotas []QuotaUse
}

// History shown by Summary.
const (
	SummaryDays   = 31
	SummaryMonths = 12
)

// Summary returns the organization's usage at the current time.
func (s *Service) Summary(ctx context.Context, tenantID tenancy.ID) (Summary, error) {
	now := s.now()
	today, month := Day(now), Month(now)
	firstDay := today.AddDate(0, 0, -(SummaryDays - 1))
	firstMonth := month.AddDate(0, -(SummaryMonths - 1), 0)
	var (
		rows  []sqlcgen.ListUsageCountersRow
		quota Quota
	)
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgtype.UUID{Bytes: tenantID, Valid: true}
		var err error
		if rows, err = q.ListUsageCounters(ctx, sqlcgen.ListUsageCountersParams{TenantID: tid, DayFrom: pgDate(firstDay), MonthFrom: pgDate(firstMonth)}); err != nil {
			return err
		}
		quota, err = getQuota(ctx, q, tid)
		return err
	})
	if err != nil {
		return Summary{}, fmt.Errorf("read usage summary: %w", err)
	}
	byKey := map[string]Totals{}
	for _, r := range rows {
		start := r.PeriodStart.Time.UTC()
		byKey[r.Period+start.Format(time.DateOnly)] = Totals{Start: start, Messages: r.MessageCount, Segments: r.SegmentCount}
	}
	get := func(kind PeriodKind, start time.Time) Totals {
		if t, ok := byKey[string(kind)+start.Format(time.DateOnly)]; ok {
			return t
		}
		return Totals{Start: start}
	}
	var sum Summary
	for d := firstDay; !d.After(today); d = d.AddDate(0, 0, 1) {
		sum.Days = append(sum.Days, get(PeriodDay, d))
	}
	for m := firstMonth; !m.After(month); m = m.AddDate(0, 1, 0) {
		sum.Months = append(sum.Months, get(PeriodMonth, m))
	}
	sum.Today, sum.ThisMonth = get(PeriodDay, today), get(PeriodMonth, month)
	for _, l := range quota.Limits() {
		cur := sum.Today
		if l.Period == PeriodMonth {
			cur = sum.ThisMonth
		}
		used := cur.Messages
		if l.Metric == MetricSegments {
			used = cur.Segments
		}
		sum.Quotas = append(sum.Quotas, QuotaUse{Limit: l, Used: used})
	}
	return sum, nil
}
