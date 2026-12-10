package usage

import (
	"errors"
	"testing"
	"time"
)

func ptr(v int64) *int64 { return &v }

func TestManilaPeriods(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		at               string // UTC
		day, month       string
		dayEnd, monthEnd string // UTC
	}{
		// 15:59:59 UTC is 23:59:59 in Manila (UTC+8): still the 30th.
		{"2026-11-30T15:59:59Z", "2026-11-30", "2026-11-01", "2026-11-30T16:00:00Z", "2026-11-30T16:00:00Z"},
		// 16:00 UTC is midnight in Manila: a new day and a new month.
		{"2026-11-30T16:00:00Z", "2026-12-01", "2026-12-01", "2026-12-01T16:00:00Z", "2026-12-31T16:00:00Z"},
		// New Year in Manila, still 31 December in UTC.
		{"2026-12-31T16:30:00Z", "2027-01-01", "2027-01-01", "2027-01-01T16:00:00Z", "2027-01-31T16:00:00Z"},
		// February of a non-leap year.
		{"2027-02-10T00:00:00Z", "2027-02-10", "2027-02-01", "2027-02-10T16:00:00Z", "2027-02-28T16:00:00Z"},
	} {
		at, _ := time.Parse(time.RFC3339, tc.at)
		if got := Day(at).Format(time.DateOnly); got != tc.day {
			t.Errorf("Day(%s) = %s, want %s", tc.at, got, tc.day)
		}
		if got := Month(at).Format(time.DateOnly); got != tc.month {
			t.Errorf("Month(%s) = %s, want %s", tc.at, got, tc.month)
		}
		if got := PeriodEnd(PeriodDay, at).UTC().Format(time.RFC3339); got != tc.dayEnd {
			t.Errorf("day end of %s = %s, want %s", tc.at, got, tc.dayEnd)
		}
		if got := PeriodEnd(PeriodMonth, at).UTC().Format(time.RFC3339); got != tc.monthEnd {
			t.Errorf("month end of %s = %s, want %s", tc.at, got, tc.monthEnd)
		}
	}
}

func TestCheckQuota(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC) // 12:00 in Manila, 12 h before the day and month end
	totals := func(dayMsgs, daySegs, monthMsgs, monthSegs int64) map[PeriodKind]Totals {
		return map[PeriodKind]Totals{
			PeriodDay: {Messages: dayMsgs, Segments: daySegs}, PeriodMonth: {Messages: monthMsgs, Segments: monthSegs},
		}
	}
	msg := request{messages: 1, segments: 3, at: at, tooLarge: ReasonMessageExceedsQuota}
	for _, tc := range []struct {
		name       string
		quota      Quota
		totals     map[PeriodKind]Totals
		exceeded   int
		reason     QuotaReason
		retryAfter time.Duration
	}{
		{"no quota", Quota{}, totals(1e6, 3e6, 1e6, 3e6), 0, "", 0},
		{"exactly at the quota", Quota{DailyMessages: ptr(10), DailySegments: ptr(30)}, totals(10, 30, 10, 30), 0, "", 0},
		{"one message over", Quota{DailyMessages: ptr(10)}, totals(11, 33, 11, 33), 1, ReasonQuotaExhausted, 12 * time.Hour},
		{"segments over, messages not", Quota{DailyMessages: ptr(100), DailySegments: ptr(31)}, totals(11, 33, 11, 33), 1, ReasonQuotaExhausted, 12 * time.Hour},
		{"monthly over", Quota{MonthlySegments: ptr(32)}, totals(1, 3, 11, 33), 1, ReasonQuotaExhausted, 12 * time.Hour},
		{"message exactly the quota's size", Quota{DailySegments: ptr(3)}, totals(1, 3, 1, 3), 0, "", 0},
		{"message larger than the quota", Quota{DailySegments: ptr(2)}, totals(1, 3, 1, 3), 1, ReasonMessageExceedsQuota, 0},
		{"message larger than the quota, on an empty period", Quota{MonthlySegments: ptr(2)}, totals(1, 3, 1, 3), 1, ReasonMessageExceedsQuota, 0},
		// One quota exhausted by earlier usage, another the message alone exceeds: waiting cannot help.
		{"exhausted and larger at once", Quota{DailyMessages: ptr(5), MonthlySegments: ptr(2)}, totals(6, 18, 6, 18), 2, ReasonMessageExceedsQuota, 0},
	} {
		err := checkQuota(tc.quota, tc.totals, msg)
		var qe *QuotaExceededError
		switch {
		case tc.exceeded == 0 && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.exceeded > 0 && (!errors.As(err, &qe) || !errors.Is(err, ErrQuotaExceeded)):
			t.Errorf("%s: err = %v, want a quota error", tc.name, err)
		case tc.exceeded > 0 && (len(qe.Exceeded) != tc.exceeded || qe.Reason != tc.reason || qe.RetryAfter != tc.retryAfter):
			t.Errorf("%s: %+v, want %d exceeded, reason %s and Retry-After %s", tc.name, qe, tc.exceeded, tc.reason, tc.retryAfter)
		}
	}

	// Daily and monthly both exceeded on the 15th: Retry-After is the later reset (the month's).
	mid := time.Date(2026, 11, 15, 4, 0, 0, 0, time.UTC)
	err := checkQuota(Quota{DailyMessages: ptr(1), MonthlyMessages: ptr(1)}, totals(2, 2, 2, 2), request{messages: 1, segments: 1, at: mid, tooLarge: ReasonMessageExceedsQuota})
	var qe *QuotaExceededError
	if !errors.As(err, &qe) || qe.Reason != ReasonQuotaExhausted || qe.RetryAfter != PeriodEnd(PeriodMonth, mid).Sub(mid) {
		t.Errorf("both exceeded: %+v", qe)
	}
}

// A blast is checked as a whole (G10-4): every one of its messages and segments counts, and a blast larger
// than a quota on its own is reported as blast_exceeds_quota.
func TestCheckQuotaBlast(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC)
	totals := func(msgs, segs int64) map[PeriodKind]Totals {
		return map[PeriodKind]Totals{PeriodDay: {Messages: msgs, Segments: segs}, PeriodMonth: {Messages: msgs, Segments: segs}}
	}
	blast := request{messages: 1000, segments: 2000, at: at, tooLarge: ReasonBlastExceedsQuota}
	for _, tc := range []struct {
		name   string
		quota  Quota
		totals map[PeriodKind]Totals
		reason QuotaReason // "" when the blast fits
	}{
		{"fits exactly", Quota{DailyMessages: ptr(1500)}, totals(1500, 3000), ""},
		{"one message too many", Quota{DailyMessages: ptr(1499)}, totals(1500, 3000), ReasonQuotaExhausted},
		{"blast alone larger", Quota{DailySegments: ptr(1999)}, totals(1000, 2000), ReasonBlastExceedsQuota},
	} {
		err := checkQuota(tc.quota, tc.totals, blast)
		var qe *QuotaExceededError
		switch {
		case tc.reason == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.reason != "" && (!errors.As(err, &qe) || qe.Reason != tc.reason):
			t.Errorf("%s: err = %v, want reason %s", tc.name, err, tc.reason)
		case tc.reason == ReasonBlastExceedsQuota && qe.RetryAfter != 0:
			t.Errorf("%s: Retry-After %s, want none", tc.name, qe.RetryAfter)
		}
	}
}

func TestQuotaValidate(t *testing.T) {
	t.Parallel()
	for _, q := range []Quota{{DailyMessages: ptr(0)}, {MonthlySegments: ptr(-1)}, {DailySegments: ptr(MaxQuota + 1)}} {
		if !errors.Is(q.Validate(), ErrInvalidQuota) {
			t.Errorf("%+v accepted", q)
		}
	}
	if err := (Quota{DailyMessages: ptr(1), MonthlySegments: ptr(MaxQuota)}).Validate(); err != nil {
		t.Error(err)
	}
}

func TestOriginValidate(t *testing.T) {
	t.Parallel()
	id := [16]byte{1}
	for _, o := range []Origin{{}, {Channel: ChannelAPI}, {Channel: ChannelPortal, APIKeyID: id}, {Channel: ChannelAPI, APIKeyID: id, PortalUserID: id}, {Channel: "batch", APIKeyID: id}} {
		if o.Validate() == nil {
			t.Errorf("%+v accepted", o)
		}
	}
	for _, o := range []Origin{{Channel: ChannelAPI, APIKeyID: id}, {Channel: ChannelPortal, PortalUserID: id}} {
		if err := o.Validate(); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
}
