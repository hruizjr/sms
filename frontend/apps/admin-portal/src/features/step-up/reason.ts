import { characterCount } from '../../lib/text';

/*
 * The internal reason every sensitive administrative action records (G8-15, DG-3.5): 10 to 500
 * characters, no control characters. The server applies the same rule and records the reason in the
 * platform administration audit.
 */
export const MIN_REASON = 10;
export const MAX_REASON = 500;

// eslint-disable-next-line no-control-regex -- the rule is precisely "no control characters"
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;

/** Returns an error message, or undefined when the reason is acceptable. */
export function validateReason(reason: string): string | undefined {
  const length = characterCount(reason);
  if (reason.trim() === '') return 'Enter the reason for this action.';
  if (length < MIN_REASON) return `Enter at least ${String(MIN_REASON)} characters.`;
  if (length > MAX_REASON) return `Use at most ${String(MAX_REASON)} characters.`;
  if (CONTROL.test(reason)) return 'Use one line of text, without line breaks or tabs.';
  return undefined;
}
