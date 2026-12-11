import type {
  AdminPermission,
  AdminRole,
  AdminStatus,
  OrganizationStatus,
  RateLimitOperation,
  Session,
} from './api/client';

/*
 * Presentation helpers of the admin application: Philippine time (AGENTS.md §7.10), role, status and
 * environment labels.
 */

const dateTime = new Intl.DateTimeFormat('en-PH', {
  timeZone: 'Asia/Manila',
  year: 'numeric',
  month: 'short',
  day: 'numeric',
  hour: 'numeric',
  minute: '2-digit',
});

/** An RFC 3339 timestamp in Philippine time, to the minute. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return `${dateTime.format(date)} PHT`;
}

export const ROLE_LABELS: Record<AdminRole, string> = {
  super_admin: 'Super Admin',
  operations: 'Operations',
  finance: 'Finance',
};

export const ROLES: AdminRole[] = ['super_admin', 'operations', 'finance'];

export const STATUS_LABELS: Record<AdminStatus, string> = {
  invited: 'Invited',
  active: 'Active',
  disabled: 'Disabled',
};

export const ENVIRONMENT_LABELS: Record<Session['environment'], string> = {
  development: 'Development',
  test: 'Test',
  production: 'Production',
};

export function hasPermission(session: Session, permission: AdminPermission): boolean {
  return session.permissions.includes(permission);
}

/** "about N minutes" (or seconds) for a Retry-After delay; "a few minutes" when it is unknown. */
export function waitText(seconds: number | undefined): string {
  if (seconds === undefined) return 'a few minutes';
  if (seconds < 60) return seconds === 1 ? '1 second' : `${String(seconds)} seconds`;
  const minutes = Math.ceil(seconds / 60);
  return minutes === 1 ? 'about 1 minute' : `about ${String(minutes)} minutes`;
}

export const ORGANIZATION_STATUS_LABELS: Record<OrganizationStatus, string> = {
  pending: 'Pending',
  active: 'Active',
  suspended: 'Suspended',
};

export const ORGANIZATION_STATUSES: OrganizationStatus[] = ['pending', 'active', 'suspended'];

export const OPERATION_LABELS: Record<RateLimitOperation, string> = {
  submit: 'Message submissions',
  read: 'Message reads',
};

const count = new Intl.NumberFormat('en-PH', { maximumFractionDigits: 0 });

/** A whole number with thousands separators ("1,000"). */
export function formatCount(value: number): string {
  return count.format(value);
}

const day = new Intl.DateTimeFormat('en-PH', {
  timeZone: 'UTC',
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});
const month = new Intl.DateTimeFormat('en-PH', { timeZone: 'UTC', year: 'numeric', month: 'long' });

/** A calendar date (YYYY-MM-DD, already a Philippine date) as "Dec 10, 2026", or its month. */
export function formatDate(date: string, unit: 'day' | 'month' = 'day'): string {
  const parsed = new Date(`${date}T00:00:00Z`);
  if (Number.isNaN(parsed.getTime())) return date;
  return unit === 'day' ? day.format(parsed) : month.format(parsed);
}
