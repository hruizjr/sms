import { describe, expect, it } from 'vitest';
import { costFixture } from '../test/fake-api';
import { costProblem, costText, formatPesos, isNegative, isZero } from './money';

describe('formatPesos', () => {
  it('groups whole pesos and keeps the four decimals as sent', () => {
    expect(formatPesos('0.3500')).toBe('₱0.3500');
    expect(formatPesos('1234.5000')).toBe('₱1,234.5000');
    expect(formatPesos('922337203685477.5807')).toBe('₱922,337,203,685,477.5807');
    expect(formatPesos('-5.0000')).toBe('−₱5.0000');
    expect(formatPesos('-0.0000')).toBe('₱0.0000');
  });

  it('shows an unexpected value as received', () => {
    expect(formatPesos('1.5')).toBe('1.5');
    expect(formatPesos('abc')).toBe('abc');
  });
});

describe('isZero and isNegative', () => {
  it('compare strings without converting them to numbers', () => {
    expect(isZero('0.0000')).toBe(true);
    expect(isZero('-0.0000')).toBe(true);
    expect(isZero('0.0001')).toBe(false);
    expect(isNegative('-0.0001')).toBe(true);
    expect(isNegative('-0.0000')).toBe(false);
    expect(isNegative('5.0000')).toBe(false);
  });
});

describe('cost estimate text', () => {
  it('shows the cost and rate, or that no rate is set', () => {
    expect(costText(costFixture({ estimated_cost: '1.0500' }))).toBe(
      '₱1.0500 at ₱0.3500 per segment',
    );
    expect(
      costText(
        costFixture({ rate_configured: false, rate_per_segment: null, estimated_cost: null }),
      ),
    ).toBe('Not available: no rate is set for your organization yet.');
  });

  it('explains a refusal for credit, or nothing when sending would be allowed', () => {
    expect(costProblem(costFixture())).toBeUndefined();
    expect(costProblem(costFixture({ rate_configured: false }))?.title).toBe(
      'Your organization cannot send yet',
    );
    expect(
      costProblem(costFixture({ sufficient: false, available_balance: '0.1000' }))?.detail,
    ).toContain('₱0.1000');
  });
});
