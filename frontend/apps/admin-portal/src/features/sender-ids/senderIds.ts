import type { BadgeTone, IconName } from '@sms/ui';
import type { SenderIdStatus } from '../../lib/api/client';
import { characterCount } from '../../lib/text';

/*
 * Labels and rules of the sender ID review (Phase 4 Group 8, pull request 8.5a; G8-25, G8-62 to G8-71).
 * The server may add statuses and history events later (the contract says so), so an unknown value is
 * shown as its code.
 */

export const STATUS_LABELS: Record<string, { label: string; tone: BadgeTone; icon: IconName }> = {
  approved: { label: 'Approved', tone: 'success', icon: 'check' },
  suspended: { label: 'Suspended', tone: 'warning', icon: 'clock' },
  revoked: { label: 'Revoked', tone: 'danger', icon: 'ban' },
  pending: { label: 'Requested', tone: 'info', icon: 'question' },
};

export function statusLabel(status: string): { label: string; tone: BadgeTone; icon: IconName } {
  return STATUS_LABELS[status] ?? { label: status, tone: 'neutral', icon: 'info' };
}

const REQUEST_STATUS_LABELS: Record<string, { label: string; tone: BadgeTone } | undefined> = {
  pending: { label: 'Pending', tone: 'info' },
  approved: { label: 'Approved', tone: 'success' },
  rejected: { label: 'Rejected', tone: 'danger' },
  withdrawn: { label: 'Withdrawn', tone: 'neutral' },
};

export function requestStatusLabel(status: string): { label: string; tone: BadgeTone } {
  return REQUEST_STATUS_LABELS[status] ?? { label: status, tone: 'neutral' };
}

const EVENT_LABELS: Record<string, string | undefined> = {
  requested: 'Requested',
  request_withdrawn: 'Request withdrawn',
  approved: 'Approved',
  rejected: 'Request rejected',
  suspended: 'Suspended',
  reinstated: 'Reinstated',
  revoked: 'Revoked',
  shared: 'Shared under an authorization',
  unshared: 'No longer shared',
};

export function eventLabel(event: string): string {
  return EVENT_LABELS[event] ?? event;
}

const ACTOR_LABELS: Record<string, string | undefined> = {
  portal_user: 'Customer',
  platform_operator: 'Platform administrator',
  system: 'System',
};

const SOURCE_LABELS: Record<string, string | undefined> = {
  portal: 'client portal',
  admin: 'admin portal',
  fixture: 'development fixture',
};

/** "Platform administrator · admin portal"; the administrator is named only in the platform audit. */
export function actorText(actorType: string, source: string): string {
  return `${ACTOR_LABELS[actorType] ?? actorType} · ${SOURCE_LABELS[source] ?? source}`;
}

/** The status changes of a held sender ID that each status allows (others answer 409 invalid-state). */
export function statusActions(status: SenderIdStatus): ('suspend' | 'reinstate' | 'revoke')[] {
  switch (status) {
    case 'approved':
      return ['suspend', 'revoke'];
    case 'suspended':
      return ['reinstate', 'revoke'];
    case 'revoked':
      return [];
  }
}

export const MIN_CUSTOMER_REASON = 10;
export const MAX_CUSTOMER_REASON = 500;
export const MAX_PROVISIONING_REFERENCE = 128;

// eslint-disable-next-line no-control-regex -- the rule is precisely "no control characters"
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;

/** The reason written for the customer (G8-70); undefined when acceptable. */
export function validateCustomerReason(text: string, required: boolean): string | undefined {
  const length = characterCount(text);
  if (text === '') return required ? 'Enter the reason the customer will see.' : undefined;
  if (length < MIN_CUSTOMER_REASON)
    return `Enter at least ${String(MIN_CUSTOMER_REASON)} characters.`;
  if (length > MAX_CUSTOMER_REASON) return `Use at most ${String(MAX_CUSTOMER_REASON)} characters.`;
  if (CONTROL.test(text)) return 'Use one line of text, without line breaks or tabs.';
  return undefined;
}

/** M360's provisioning reference of an approval (R7); undefined when acceptable. */
export function validateProvisioningReference(text: string): string | undefined {
  if (text === '') return 'Enter M360’s provisioning reference for this sender ID.';
  if (characterCount(text) > MAX_PROVISIONING_REFERENCE)
    return `Use at most ${String(MAX_PROVISIONING_REFERENCE)} characters.`;
  if (CONTROL.test(text)) return 'Use one line of text, without line breaks or tabs.';
  return undefined;
}
