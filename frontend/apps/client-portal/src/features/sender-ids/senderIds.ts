import type { BadgeTone, IconName } from '@sms/ui';
import { ApiError, NetworkError } from '../../lib/api/client';

/** New requests follow M360's documented limit (R7); older sender IDs may be longer. */
export const MAX_SENDER_ID = 11;
export const MIN_PURPOSE = 10;
export const MAX_PURPOSE = 500;
export const MAX_REFERENCE = 64;

/** How each sender ID status is shown: never by colour alone (AGENTS.md §8.9). */
export const SENDER_ID_STATUS: Record<
  string,
  { label: string; tone: BadgeTone; icon: IconName; description: string }
> = {
  approved: {
    label: 'Approved',
    tone: 'success',
    icon: 'check',
    description: 'Messages can use this sender ID.',
  },
  suspended: {
    label: 'Suspended',
    tone: 'warning',
    icon: 'clock',
    description:
      'New messages cannot use it. Messages already accepted wait until it is reinstated, or expire.',
  },
  revoked: {
    label: 'Revoked',
    tone: 'danger',
    icon: 'ban',
    description: 'It can no longer be used. Messages not yet sent with it are rejected.',
  },
};

export const REQUEST_STATUS: Record<string, { label: string; tone: BadgeTone } | undefined> = {
  pending: { label: 'Pending review', tone: 'info' },
  approved: { label: 'Approved', tone: 'success' },
  rejected: { label: 'Rejected', tone: 'danger' },
  withdrawn: { label: 'Withdrawn', tone: 'neutral' },
};

/** A status the server added after this page was written is shown as it is (clients accept unknown values). */
export function senderIdStatus(status: string) {
  return (
    SENDER_ID_STATUS[status] ?? {
      label: status,
      tone: 'neutral' as const,
      icon: 'info' as const,
      description: '',
    }
  );
}

export function requestStatus(status: string) {
  return REQUEST_STATUS[status] ?? { label: status, tone: 'neutral' as const };
}

/** The number of characters as the server counts them (code points). */
export function characters(text: string): number {
  return Array.from(text).length;
}

/** A user-facing message for a failed request; the server's conflict types have their own wording. */
export function senderIdErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof NetworkError) {
    return 'The server could not be reached. Check your connection and try again.';
  }
  if (error instanceof ApiError) {
    switch (error.problemType) {
      case 'sender-id-already-held':
        return 'Your organization already holds this sender ID.';
      case 'sender-id-request-pending':
        return 'A request for this sender ID is already pending.';
      case 'sender-id-request-limit':
        return 'Your organization has 10 pending requests. Wait for a decision or withdraw one.';
      case 'request-not-pending':
        return 'This request is no longer pending.';
      case 'forbidden':
        return 'Only owners of your organization can request sender IDs.';
    }
  }
  return fallback;
}
