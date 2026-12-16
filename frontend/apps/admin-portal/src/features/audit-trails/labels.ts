import type { BadgeTone } from '@sms/ui';
import type {
  AuditAction,
  AuditEvent,
  AuditOutcome,
  SecurityEventAction,
  SecurityEventOutcome,
} from '../../lib/api/client';
import { ROLE_LABELS } from '../../lib/format';

/*
 * Labels of the platform security events and the platform administration audit. The server may add
 * actions later (the contracts say so), so an unknown action is shown as its code.
 */

export const SECURITY_EVENT_ACTIONS: SecurityEventAction[] = [
  'portal.sign_in',
  'portal.sign_in_rate_limited',
  'admin.sign_in',
  'admin.sign_in_throttled',
  'opt_out.platform_add',
  'opt_out.platform_remove',
];

export const SECURITY_EVENT_ACTION_LABELS: Record<SecurityEventAction, string> = {
  'portal.sign_in': 'Client portal sign-in',
  'portal.sign_in_rate_limited': 'Client portal sign-in rate limited',
  'admin.sign_in': 'Admin sign-in',
  'admin.sign_in_throttled': 'Admin sign-in throttled',
  'opt_out.platform_add': 'Platform opt-out added',
  'opt_out.platform_remove': 'Platform opt-out removed',
};

export const SECURITY_EVENT_OUTCOMES: SecurityEventOutcome[] = ['success', 'failure', 'denied'];

export const AUDIT_OUTCOMES: AuditOutcome[] = ['success', 'failure', 'denied', 'enforced'];

export const OUTCOME_LABELS: Record<AuditOutcome, string> = {
  success: 'Success',
  failure: 'Failure',
  denied: 'Denied',
  enforced: 'Enforced',
};

export const OUTCOME_TONES: Record<AuditOutcome, BadgeTone> = {
  success: 'success',
  failure: 'danger',
  denied: 'warning',
  enforced: 'info',
};

export const AUDIT_ACTION_LABELS: Record<AuditAction, string> = {
  'admin.bootstrap': 'First Super Admin created',
  'admin.invite': 'Administrator invited',
  'admin.invite_revoke': 'Invitation revoked',
  'admin.setup_complete': 'Account setup completed',
  'admin.credential_reset': 'Credentials reset',
  'admin.disable': 'Administrator disabled',
  'admin.enable': 'Administrator enabled',
  'admin.role_change': 'Role changed',
  'admin.mfa_reset': 'Authenticator reset',
  'admin.sessions_revoke': 'Sessions signed out',
  'admin.sign_in': 'Signed in',
  'admin.sign_out': 'Signed out',
  'admin.mfa_enrol': 'Authenticator set up',
  'admin.mfa_failure': 'Wrong authenticator code',
  'admin.recovery_code_use': 'Recovery code used',
  'admin.recovery_codes_regenerate': 'Recovery codes replaced',
  'admin.password_change': 'Password changed',
  'admin.throttled': 'Sign-in throttled',
  'admin.step_up': 'Authenticator code confirmed',
  'tenant.create': 'Organization created',
  'tenant.activate': 'Organization activated',
  'tenant.suspend': 'Organization suspended',
  'tenant.reactivate': 'Organization reactivated',
  'rate_limit.update': 'Rate limit changed',
  'rate_limit.reset': 'Rate limit reset',
  'quota.update': 'Quotas changed',
  'platform_audit.list': 'Platform audit read',
  'tenant_data.read': 'Organization data read',
  'security_events.list': 'Security events read',
  'security_events.reveal_source_ip': 'Security event address revealed',
  'platform_audit.reveal_source_ip': 'Audit record address revealed',
  'sender_id_requests.list': 'Sender ID review queue read',
  'sender_id.approve': 'Sender ID approved',
  'sender_id.reject': 'Sender ID request rejected',
  'sender_id.suspend': 'Sender ID suspended',
  'sender_id.reinstate': 'Sender ID reinstated',
  'sender_id.revoke': 'Sender ID revoked',
  'sender_id_sharing.record': 'Sharing authorization recorded',
  'sender_id_sharing.renew': 'Sharing terms renewed',
  'sender_id_sharing.end': 'Sharing authorization ended',
  'sender_id_sharing.abandon': 'Sharing operation abandoned',
  'sender_id_sharing.expire': 'Expired sharing suspended',
  'admin.production_enabled': 'Production enabled',
};

export const AUDIT_ACTIONS = Object.keys(AUDIT_ACTION_LABELS) as AuditAction[];

export function securityEventActionLabel(action: string): string {
  return (SECURITY_EVENT_ACTION_LABELS as Record<string, string | undefined>)[action] ?? action;
}

export function auditActionLabel(action: string): string {
  return (AUDIT_ACTION_LABELS as Record<string, string | undefined>)[action] ?? action;
}

const ACTOR_TYPE_LABELS: Record<AuditEvent['actor_type'], string> = {
  admin: 'Administrator',
  bootstrap: 'Bootstrap',
  anonymous: 'Not signed in',
  system: 'System',
};

/** Who did it: the administrator's email address and role, or the kind of actor. */
export function auditActor(event: AuditEvent): { name: string; role: string | undefined } {
  if (event.actor_type === 'admin' && event.actor_email !== undefined) {
    return {
      name: event.actor_email,
      role: event.actor_role === undefined ? undefined : ROLE_LABELS[event.actor_role],
    };
  }
  return { name: ACTOR_TYPE_LABELS[event.actor_type], role: undefined };
}

/**
 * The closed, non-secret details of a record as "key: value" lines, rendered as text only (strings
 * from the server are never interpreted as markup).
 */
export function detailLines(details: Record<string, unknown>): string[] {
  return Object.keys(details)
    .sort()
    .map((key) => {
      const value = details[key];
      return `${key}: ${typeof value === 'string' ? value : JSON.stringify(value)}`;
    });
}
