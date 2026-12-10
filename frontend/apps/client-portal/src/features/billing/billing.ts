import type { BillingEntryType } from '../../lib/api/client';
import { isNegative } from '../../lib/money';

export const ENTRY_TYPE: Record<BillingEntryType, { label: string; description: string }> = {
  top_up: { label: 'Top-up', description: 'Credit added to your balance.' },
  adjustment: {
    label: 'Adjustment',
    description: 'A correction made by the platform, with its reason.',
  },
  reservation: {
    label: 'Reserved',
    description: 'Set aside from your available balance when a message or blast was accepted.',
  },
  charge: {
    label: 'Charged',
    description: 'Paid for when the provider accepted the message.',
  },
  release: {
    label: 'Released',
    description: 'Returned to your available balance because the message was not sent.',
  },
};

/**
 * How an entry changes the available balance, for display: top-ups and releases add to it, reservations take from
 * it, a charge only removes an amount already reserved, an adjustment can go either way.
 */
export function availableEffect(type: BillingEntryType, amount: string): 'in' | 'out' | 'none' {
  switch (type) {
    case 'top_up':
    case 'release':
      return 'in';
    case 'reservation':
      return 'out';
    case 'charge':
      return 'none';
    case 'adjustment':
      return isNegative(amount) ? 'out' : 'in';
  }
}
