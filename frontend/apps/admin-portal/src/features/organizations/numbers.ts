/*
 * Whole numbers typed by an administrator: rate limits and quotas. They are counts, never money, and
 * the server checks the same bounds (G7-16, G7-8).
 */

/** Rate-limit bounds (G7-16). */
export const MAX_REQUESTS_PER_SECOND = 10_000;
export const MAX_CAPACITY = 100_000;
/** The largest quota the server accepts. */
export const MAX_QUOTA = 1_000_000_000_000;

/**
 * Parses a whole number from min to max, allowing thousands separators ("1,000"). Returns the number,
 * or an error message.
 */
export function parseWholeNumber(
  text: string,
  min: number,
  max: number,
): { value: number } | { error: string } {
  const cleaned = text.trim().replace(/[,\s]/g, '');
  if (cleaned === '') return { error: 'Enter a number.' };
  if (!/^\d+$/.test(cleaned)) return { error: 'Enter a whole number, without decimals.' };
  const value = Number(cleaned);
  if (value < min || value > max) {
    return {
      error: `Enter a number from ${min.toLocaleString('en-PH')} to ${max.toLocaleString('en-PH')}.`,
    };
  }
  return { value };
}

/** Like parseWholeNumber, but an empty field means "no quota" (undefined). */
export function parseOptionalQuota(
  text: string,
): { value: number | undefined } | { error: string } {
  if (text.trim() === '') return { value: undefined };
  return parseWholeNumber(text, 1, MAX_QUOTA);
}
