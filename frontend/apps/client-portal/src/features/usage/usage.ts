import type { UsageQuota } from '../../lib/api/client';

/*
 * Plain-language formatting of the usage API (contracts/openapi/portal-api-v1.yaml, UsageSummary).
 * Dates are Asia/Manila calendar dates sent as YYYY-MM-DD; they are formatted as dates, never
 * converted through a time zone.
 */

/** A quota is "near" its limit from this share of it. */
export const QUOTA_NEAR_RATIO = 0.8;

const counts = new Intl.NumberFormat('en-PH');
const days = new Intl.DateTimeFormat('en-PH', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC',
});
const weekdays = new Intl.DateTimeFormat('en-PH', { weekday: 'short', timeZone: 'UTC' });
const months = new Intl.DateTimeFormat('en-PH', {
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC',
});

export function formatCount(n: number): string {
  return counts.format(n);
}

function parseDate(date: string): Date | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return undefined;
  const d = new Date(`${date}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

/** "Sat, 28 Nov 2026" for a calendar date. */
export function formatDay(date: string): string {
  const d = parseDate(date);
  return d === undefined ? date : `${weekdays.format(d)}, ${days.format(d)}`;
}

/** "November 2026" for the first day of a month. */
export function formatMonth(date: string): string {
  const d = parseDate(date);
  return d === undefined ? date : months.format(d);
}

/** "Daily messages", "Monthly segments" and so on. */
export function quotaLabel(q: Pick<UsageQuota, 'metric' | 'period'>): string {
  const period = q.period === 'day' ? 'Daily' : 'Monthly';
  return `${period} ${q.metric === 'messages' ? 'messages' : 'SMS segments'}`;
}

export type QuotaState = 'ok' | 'near' | 'reached';

/** Reached at or above the limit; near from QUOTA_NEAR_RATIO of it. */
export function quotaState(q: Pick<UsageQuota, 'used' | 'limit'>): QuotaState {
  if (q.used >= q.limit) return 'reached';
  return q.used >= q.limit * QUOTA_NEAR_RATIO ? 'near' : 'ok';
}

/** When the quota's period resets, in Philippine Time. */
export function quotaResetText(q: Pick<UsageQuota, 'period'>): string {
  return q.period === 'day'
    ? 'Resets at midnight Philippine Time'
    : 'Resets on the 1st of next month, midnight Philippine Time';
}
