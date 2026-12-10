import type { AdminUser, ReasonAction } from '../../lib/api/client';

/*
 * The actions a Super Admin can take on another administrator, and the statuses that allow them. These
 * mirror the server's rules (internal/admin, manage.go) so that impossible actions are not offered; the
 * server checks them again and answers invalid-state otherwise.
 */

export type ManageAction = ReasonAction | 'role-change' | 'credential-reset';

type ActionInfo = {
  label: string;
  /** What happens, shown in the confirmation. */
  description: string;
  confirmLabel: string;
  danger: boolean;
  allowed: (user: AdminUser) => boolean;
};

export const ACTIONS: Record<ManageAction, ActionInfo> = {
  'role-change': {
    label: 'Change role',
    description: 'Their sessions are signed out, and the new role applies at their next sign-in.',
    confirmLabel: 'Change role',
    danger: false,
    allowed: (u) => u.status !== 'disabled',
  },
  'credential-reset': {
    label: 'Reset password and authenticator',
    description:
      'Removes their password, authenticator and recovery codes and signs out their sessions. You get a new setup link to give them; until they use it, the account is invited again.',
    confirmLabel: 'Reset and create setup link',
    danger: true,
    allowed: (u) => u.status !== 'disabled',
  },
  'mfa-reset': {
    label: 'Reset authenticator',
    description:
      'Removes their authenticator and recovery codes and signs out their sessions. They set up a new authenticator at their next sign-in, with their password.',
    confirmLabel: 'Reset authenticator',
    danger: true,
    allowed: (u) => u.status === 'active',
  },
  'session-revocation': {
    label: 'Sign out everywhere',
    description: 'Ends every session of this administrator. They can sign in again.',
    confirmLabel: 'Sign out everywhere',
    danger: true,
    allowed: (u) => u.status === 'active',
  },
  'invitation-revocation': {
    label: 'Revoke invitation',
    description: 'Their setup link stops working and the account is disabled.',
    confirmLabel: 'Revoke invitation',
    danger: true,
    allowed: (u) => u.status === 'invited',
  },
  disable: {
    label: 'Disable',
    description: 'They can no longer sign in; their sessions and setup links end at once.',
    confirmLabel: 'Disable administrator',
    danger: true,
    allowed: (u) => u.status !== 'disabled',
  },
  enable: {
    label: 'Enable',
    description:
      'They can sign in again. An administrator who never completed setup needs a new setup link afterwards.',
    confirmLabel: 'Enable administrator',
    danger: false,
    allowed: (u) => u.status === 'disabled',
  },
};

const ORDER: ManageAction[] = [
  'role-change',
  'session-revocation',
  'mfa-reset',
  'credential-reset',
  'invitation-revocation',
  'enable',
  'disable',
];

/** The actions allowed for an administrator's current status, in display order. */
export function actionsFor(user: AdminUser): ManageAction[] {
  return ORDER.filter((action) => ACTIONS[action].allowed(user));
}
