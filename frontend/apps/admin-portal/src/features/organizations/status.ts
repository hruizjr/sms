import type { BadgeTone } from '@sms/ui';
import type { OrganizationAction, OrganizationStatus } from '../../lib/api/client';

/*
 * Organization statuses and the changes each allows (G8-6): pending → active (activate),
 * active → suspended (suspend), suspended → active (reactivate). The server enforces the same rule.
 */

export const STATUS_TONES: Record<OrganizationStatus, BadgeTone> = {
  pending: 'info',
  active: 'success',
  suspended: 'warning',
};

type ActionInfo = {
  label: string;
  title: string;
  description: string;
  confirmLabel: string;
  danger: boolean;
  /** What the organization's users are told, shown after the change. */
  done: string;
};

export const STATUS_ACTIONS: Record<OrganizationAction, ActionInfo> = {
  activate: {
    label: 'Activate',
    title: 'Activate the organization',
    description:
      'Its portal users can sign in and its API keys can send messages. Do this once the organization has been approved.',
    confirmLabel: 'Activate',
    danger: false,
    done: 'The organization is active.',
  },
  suspend: {
    label: 'Suspend',
    title: 'Suspend the organization',
    description:
      'Its portal users and API keys are refused until it is reactivated, and its queued messages wait instead of being sent. The organization’s audit log shows that a platform administrator suspended it, without your name or reason.',
    confirmLabel: 'Suspend',
    danger: true,
    done: 'The organization is suspended.',
  },
  reactivate: {
    label: 'Reactivate',
    title: 'Reactivate the organization',
    description:
      'Its portal users and API keys can be used again, and its queued messages are sent.',
    confirmLabel: 'Reactivate',
    danger: false,
    done: 'The organization is active again.',
  },
};

/** The status change an organization's current status allows, if any. */
export function actionFor(status: OrganizationStatus): OrganizationAction {
  switch (status) {
    case 'pending':
      return 'activate';
    case 'active':
      return 'suspend';
    case 'suspended':
      return 'reactivate';
  }
}
