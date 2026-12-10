import { describe, expect, it } from 'vitest';
import { validateReason } from './reason';

describe('reason rule', () => {
  it('needs 10 to 500 characters of one line', () => {
    expect(validateReason('')).toBe('Enter the reason for this action.');
    expect(validateReason('   ')).toBe('Enter the reason for this action.');
    expect(validateReason('too short')).toMatch(/at least 10/);
    expect(validateReason('a'.repeat(10))).toBeUndefined();
    expect(validateReason('a'.repeat(500))).toBeUndefined();
    expect(validateReason('a'.repeat(501))).toMatch(/at most 500/);
    expect(validateReason('first line\nsecond line')).toMatch(/one line/);
    expect(validateReason('a reason\twith a tab')).toMatch(/one line/);
    // Characters, not bytes or UTF-16 units.
    expect(validateReason('😀'.repeat(500))).toBeUndefined();
  });
});
