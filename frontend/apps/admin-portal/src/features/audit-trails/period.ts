/*
 * The time periods of the audit pages. Security events need a range of at most 31 days (DG-5.4); the
 * range is computed when the administrator searches and kept while they page through it.
 */

export type Period = '1h' | '24h' | '7d' | '31d';

export const PERIODS: Period[] = ['1h', '24h', '7d', '31d'];

export const PERIOD_LABELS: Record<Period, string> = {
  '1h': 'Last hour',
  '24h': 'Last 24 hours',
  '7d': 'Last 7 days',
  '31d': 'Last 31 days',
};

const HOUR = 60 * 60 * 1000;

const PERIOD_LENGTHS: Record<Period, number> = {
  '1h': HOUR,
  '24h': 24 * HOUR,
  '7d': 7 * 24 * HOUR,
  '31d': 31 * 24 * HOUR,
};

/** The RFC 3339 range [from, before) of a period ending now. */
export function periodRange(
  period: Period,
  now: number = Date.now(),
): { from: string; before: string } {
  return {
    from: new Date(now - PERIOD_LENGTHS[period]).toISOString(),
    before: new Date(now).toISOString(),
  };
}
