import type { CostEstimate } from './api/client';

/*
 * Plain-language formatting of prepaid credit amounts (contracts/openapi/portal-api-v1.yaml, MoneyAmount; Phase 4
 * Group 13). The server sends every amount as a string of pesos with exactly 4 decimals ("1234.5000"). The portal
 * never converts it to a JavaScript number or calculates with it (AGENTS.md §8.10): formatting only groups the whole
 * pesos.
 */

const AMOUNT = /^(-?)(\d+)\.(\d{4})$/;

/** "₱1,234.5000" (and "−₱5.0000" for a negative amount); an unexpected value is shown as received. */
export function formatPesos(amount: string): string {
  const m = AMOUNT.exec(amount);
  if (m === null) return amount;
  const [, sign = '', whole = '', fraction = ''] = m;
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return `${sign === '-' && !isZero(amount) ? '−' : ''}₱${grouped}.${fraction}`;
}

/** Whether an amount string is exactly zero ("0.0000"), without converting it to a number. */
export function isZero(amount: string): boolean {
  return /^-?0+\.0{4}$/.test(amount);
}

/** Whether an amount string is negative, without converting it to a number. */
export function isNegative(amount: string): boolean {
  return amount.startsWith('-') && !isZero(amount);
}

/** The estimated cost line of a send review, as computed by the server. */
export function costText(cost: CostEstimate): string {
  if (!cost.rate_configured || cost.estimated_cost === null || cost.rate_per_segment === null) {
    return 'Not available: no rate is set for your organization yet.';
  }
  return `${formatPesos(cost.estimated_cost)} at ${formatPesos(cost.rate_per_segment)} per segment`;
}

/**
 * Why sending would be refused for credit now, or undefined when it would not. The server decides again when the
 * message is submitted; the balance can change in between.
 */
export function costProblem(cost: CostEstimate): { title: string; detail: string } | undefined {
  if (!cost.rate_configured) {
    return {
      title: 'Your organization cannot send yet',
      detail:
        'No rate per SMS segment is set for your organization, so messages are refused. Contact the platform to set it up.',
    };
  }
  if (!cost.sufficient) {
    return {
      title: 'Not enough credit',
      detail: `The estimated cost is more than your available balance of ${formatPesos(cost.available_balance)}, so sending would be refused. Contact the platform to top up.`,
    };
  }
  return undefined;
}
