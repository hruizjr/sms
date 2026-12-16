import type { BadgeTone, IconName } from '@sms/ui';
import type { AuditAction, AuditEvent, AuditOutcome } from '../../lib/api/client';
import { formatPesos } from '../../lib/money';

/*
 * Plain-language descriptions of security audit events (contracts/openapi/portal-api-v1.yaml,
 * AuditEvent). Only fields the API returns are shown; nothing is inferred.
 */

/** Filter labels, in the order of the filter menu. */
export const ACTION_LABELS: Record<AuditAction, string> = {
  'portal.sign_in': 'Sign-in',
  'portal.sign_out': 'Sign-out',
  'portal.account_locked': 'Account lock',
  'api_key.create': 'API key creation',
  'api_key.revoke': 'API key revocation',
  'api_key.list': 'API key list access',
  'audit_log.list': 'Audit log access',
  'portal_user.create': 'User creation',
  'portal_user.unlock': 'Account unlock',
  'portal_user.sessions_revoke': 'Session revocation',
  'sender_id.request': 'Sender ID request',
  'sender_id.request_withdraw': 'Sender ID request withdrawal',
  'sender_id.approve': 'Sender ID approval',
  'sender_id.reject': 'Sender ID rejection',
  'sender_id.suspend': 'Sender ID suspension',
  'sender_id.reinstate': 'Sender ID reinstatement',
  'sender_id.revoke': 'Sender ID revocation',
  'sender_id.finalize': 'Revoked sender ID messages rejected',
  'sender_id.share': 'Sender ID sharing',
  'sender_id.unshare': 'Sender ID sharing ended',
  'rate_limit.update': 'Rate limit change',
  'rate_limit.reset': 'Rate limit reset',
  'quota.update': 'Quota change',
  'opt_out.add': 'Opt-out addition',
  'opt_out.remove': 'Opt-out removal',
  'webhook_endpoint.create': 'Callback endpoint creation',
  'webhook_endpoint.update': 'Callback endpoint change',
  'webhook_endpoint.delete': 'Callback endpoint deletion',
  'webhook_endpoint.rotate_secret': 'Callback secret replacement',
  'billing.rate_set': 'Rate change',
  'billing.top_up': 'Credit top-up',
  'billing.adjust': 'Balance adjustment',
  'tenant.create': 'Organization creation',
  'tenant.activate': 'Organization activation',
  'tenant.suspend': 'Organization suspension',
  'tenant.reactivate': 'Organization reactivation',
};

export const ACTIONS = Object.keys(ACTION_LABELS) as AuditAction[];

export const OUTCOME_INFO: Record<
  AuditOutcome,
  { label: string; tone: BadgeTone; icon: IconName }
> = {
  success: { label: 'Success', tone: 'success', icon: 'check' },
  failure: { label: 'Failure', tone: 'danger', icon: 'alert' },
  denied: { label: 'Denied', tone: 'warning', icon: 'x' },
  // A security control was applied (an account lock): the stored outcome, shown as it is.
  enforced: { label: 'Enforced', tone: 'warning', icon: 'lock' },
};

export const OUTCOMES = Object.keys(OUTCOME_INFO) as AuditOutcome[];

/** The badge of an event: exactly its stored outcome (an account lock is stored as "enforced"). */
export function outcomeBadge(event: AuditEvent): {
  label: string;
  tone: BadgeTone;
  icon: IconName;
} {
  return OUTCOME_INFO[event.outcome];
}

/** A one-line title of what happened, by action and outcome. */
export function eventTitle(event: AuditEvent): string {
  const { action, outcome } = event;
  switch (action) {
    case 'portal.sign_in':
      return outcome === 'success'
        ? 'Signed in'
        : outcome === 'denied'
          ? 'Sign-in refused'
          : 'Sign-in failed';
    case 'portal.sign_out':
      return 'Signed out';
    case 'portal.account_locked':
      return 'Account locked';
    case 'api_key.create':
      return outcome === 'success'
        ? 'API key created'
        : outcome === 'denied'
          ? 'API key creation refused'
          : 'API key creation failed';
    case 'api_key.revoke':
      return outcome === 'success' ? 'API key revoked' : 'API key revocation refused';
    case 'api_key.list':
      return 'API key list refused';
    case 'audit_log.list':
      return 'Audit log access refused';
    case 'portal_user.create':
      return 'User created';
    case 'portal_user.unlock':
      return 'Account unlocked';
    case 'portal_user.sessions_revoke':
      return 'Sessions ended';
    case 'sender_id.request':
      return outcome === 'success' ? 'Sender ID requested' : 'Sender ID request refused';
    case 'sender_id.request_withdraw':
      return outcome === 'success'
        ? 'Sender ID request withdrawn'
        : 'Sender ID request withdrawal refused';
    case 'sender_id.approve':
      return 'Sender ID approved';
    case 'sender_id.reject':
      return 'Sender ID request rejected';
    case 'sender_id.suspend':
      return 'Sender ID suspended';
    case 'sender_id.reinstate':
      return 'Sender ID reinstated';
    case 'sender_id.revoke':
      return 'Sender ID revoked';
    case 'sender_id.finalize':
      return 'Messages of a revoked sender ID rejected';
    case 'sender_id.share':
      return 'Sender ID shared under an authorization';
    case 'sender_id.unshare':
      return 'Sender ID sharing ended';
    case 'rate_limit.update':
      return 'Rate limit changed';
    case 'rate_limit.reset':
      return 'Rate limit reset to the default';
    case 'quota.update':
      return 'Usage quotas changed';
    case 'opt_out.add':
      return 'Added to the opt-out list';
    case 'opt_out.remove':
      return 'Removed from the opt-out list';
    case 'webhook_endpoint.create':
      return outcome === 'success'
        ? 'Callback endpoint added'
        : outcome === 'denied'
          ? 'Callback endpoint creation refused'
          : 'Callback endpoint creation failed';
    case 'webhook_endpoint.update':
      return outcome === 'success'
        ? 'Callback endpoint changed'
        : 'Callback endpoint change refused';
    case 'webhook_endpoint.delete':
      return outcome === 'success'
        ? 'Callback endpoint deleted'
        : 'Callback endpoint deletion refused';
    case 'webhook_endpoint.rotate_secret':
      return outcome === 'success'
        ? 'Callback signing secret replaced'
        : outcome === 'denied'
          ? 'Callback secret replacement refused'
          : 'Callback secret replacement failed';
    case 'billing.rate_set':
      return 'Rate per SMS segment set';
    case 'billing.top_up':
      return 'Credit added';
    case 'billing.adjust':
      return 'Balance adjusted';
    case 'tenant.create':
      return 'Organization created';
    case 'tenant.activate':
      return 'Organization activated';
    case 'tenant.suspend':
      return 'Organization suspended';
    case 'tenant.reactivate':
      return 'Organization reactivated';
  }
}

const REASONS: Record<string, string> = {
  invalid_password: 'The password was wrong',
  account_locked: 'The account was locked',
  organization_not_active: 'The organization is not active',
  insufficient_role: 'The user’s role does not allow it',
  too_many_attempts: 'Too many failed attempts in a row',
};

/** The reason in plain language ("" when the event has none). */
export function reasonText(event: AuditEvent): string {
  const reason = event.details.reason;
  if (reason === undefined) return '';
  return REASONS[reason] ?? reason;
}

type RatePolicy = NonNullable<AuditEvent['details']['rate_limit']>;
type QuotaValues = NonNullable<AuditEvent['details']['quota']>;

/** "5 requests per second, capacity 25" (and "(default)" for the platform's default policy). */
export function ratePolicyText(p: RatePolicy): string {
  const text = `${String(p.requests_per_second)} per second, capacity ${String(p.capacity)}`;
  return p.default ? `${text} (default)` : text;
}

/** "Submit requests of the organization" or "Read requests of the API key". */
export function rateLimitSubject(event: AuditEvent): string {
  const op = event.details.rate_limit_operation === 'read' ? 'Read' : 'Submit';
  const whose = event.details.rate_limit_scope === 'api_key' ? 'the API key' : 'the organization';
  return `${op} requests of ${whose}`;
}

const QUOTA_FIELDS: { key: keyof QuotaValues; label: string }[] = [
  { key: 'daily_messages', label: 'Daily messages' },
  { key: 'monthly_messages', label: 'Monthly messages' },
  { key: 'daily_segments', label: 'Daily segments' },
  { key: 'monthly_segments', label: 'Monthly segments' },
];

/** The quotas as "Daily messages 100 · Monthly segments 5,000" ("No quotas" when none is set). */
export function quotaText(q: QuotaValues): string {
  const parts = QUOTA_FIELDS.flatMap(({ key, label }) => {
    const value = q[key];
    return value === null ? [] : [`${label} ${value.toLocaleString('en-PH')}`];
  });
  return parts.length === 0 ? 'No quotas' : parts.join(' · ');
}

/** A short secondary line: the key concerned, the user administered, the sender ID, or the reason. */
export function eventSummary(event: AuditEvent): string {
  if (event.details.rate_limit !== undefined) {
    return `${rateLimitSubject(event)}: ${ratePolicyText(event.details.rate_limit)}`;
  }
  if (event.details.quota !== undefined) return quotaText(event.details.quota);
  if (event.action.startsWith('billing.')) return billingText(event);
  if (event.action === 'opt_out.add' || event.action === 'opt_out.remove') return optOutText(event);
  if (event.action.startsWith('portal_user.') && event.target?.email) return event.target.email;
  if (event.details.webhook_host !== undefined) return webhookText(event);
  if (event.details.sender_id !== undefined) return senderIdText(event);
  const name = event.details.api_key_name;
  const reason = reasonText(event);
  if (name !== undefined) return reason === '' ? `“${name}”` : `“${name}” · ${reason}`;
  return reason;
}

/** "BRAND", "BRAND · 25 messages" for a finalization, or "BRAND · <reason for the customer>". */
export function senderIdText(event: AuditEvent): string {
  const { sender_id: senderId, finalized_messages: count, customer_reason: reason } = event.details;
  if (senderId === undefined) return '';
  if (count !== undefined) {
    return `${senderId} · ${count === 1 ? '1 message' : `${count.toLocaleString('en-PH')} messages`}`;
  }
  return reason === undefined ? senderId : `${senderId} · ${reason}`;
}

/** "+63917****567" for one number, or "25 numbers" (numbers are never shown in full here). */
export function optOutText(event: AuditEvent): string {
  const { phone_number_masked: masked, opt_out_count: count } = event.details;
  if (masked !== undefined) return masked;
  if (count === undefined) return '';
  return count === 1 ? '1 number' : `${count.toLocaleString('en-PH')} numbers`;
}

/** "hooks.example.com · enabled" (the endpoint's host only; its path is never recorded). */
export function webhookText(event: AuditEvent): string {
  const { webhook_host: host, webhook_enabled: enabled } = event.details;
  if (host === undefined) return '';
  if (enabled === undefined) return host;
  return `${host} · ${enabled ? 'enabled' : 'disabled'}`;
}

/**
 * "₱0.3500 per segment (was ₱0.3000)", "₱500.0000 · reference INV-1" or "−₱5.0000 · duplicate top-up" for a billing
 * event; amounts are shown as the server recorded them.
 */
export function billingText(event: AuditEvent): string {
  const d = event.details;
  if (d.billing_rate !== undefined) {
    const rate = `${formatPesos(d.billing_rate)} per segment`;
    return d.previous_billing_rate === undefined
      ? rate
      : `${rate} (was ${formatPesos(d.previous_billing_rate)})`;
  }
  if (d.billing_amount === undefined) return '';
  const note =
    d.billing_reference !== undefined
      ? ` · reference ${d.billing_reference}`
      : d.billing_reason !== undefined
        ? ` · ${d.billing_reason}`
        : '';
  return `${formatPesos(d.billing_amount)}${note}`;
}

/** "5 minutes" (or seconds) for a deduplication interval. */
export function dedupIntervalText(seconds: number): string {
  if (seconds % 60 !== 0) return seconds === 1 ? '1 second' : `${String(seconds)} seconds`;
  const minutes = seconds / 60;
  return minutes === 1 ? '1 minute' : `${String(minutes)} minutes`;
}

/** Who acted: the user's email address, "Not signed in", "System", "Platform administrator", or an API key. */
export function actorText(event: AuditEvent): string {
  const { actor } = event;
  if (actor.email !== null) return actor.email;
  if (actor.type === 'anonymous') return 'Not signed in';
  if (actor.type === 'system') {
    return event.details.via !== undefined ? `System (${event.details.via})` : 'System';
  }
  // A platform administrator is never identified to the organization (G8-70).
  if (actor.type === 'platform_operator') return 'Platform administrator';
  if (actor.type === 'api_key')
    return actor.id !== null ? `API key …${actor.id.slice(-8)}` : 'API key';
  return actor.id ?? 'Unknown user';
}

/** What the event concerned, in words ("" when nothing in particular). */
export function targetText(event: AuditEvent): string {
  const { target } = event;
  if (target === null) return '';
  switch (target.type) {
    case 'portal_user':
      return target.email ?? 'A portal user';
    case 'portal_session':
      return 'Portal session';
    case 'api_key':
      return event.details.api_key_name !== undefined
        ? `API key “${event.details.api_key_name}”`
        : 'API key';
    case 'webhook_endpoint':
      return event.details.webhook_host !== undefined
        ? `Callback endpoint ${event.details.webhook_host}`
        : 'Callback endpoint';
    case 'sender_id_request':
      return event.details.sender_id !== undefined
        ? `Request for sender ID ${event.details.sender_id}`
        : 'Sender ID request';
    default:
      return target.type;
  }
}

const MANILA_OFFSET = '+08:00'; // Philippine Time has no daylight saving time

/**
 * The UTC instant at which a calendar date (YYYY-MM-DD) starts in Philippine Time, as RFC 3339, or
 * undefined for an invalid date. dayOffset 1 gives the start of the next day (an exclusive end).
 */
export function manilaDayStart(date: string, dayOffset = 0): string | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return undefined;
  const start = new Date(`${date}T00:00:00${MANILA_OFFSET}`);
  if (Number.isNaN(start.getTime())) return undefined;
  return new Date(start.getTime() + dayOffset * 86_400_000).toISOString();
}
