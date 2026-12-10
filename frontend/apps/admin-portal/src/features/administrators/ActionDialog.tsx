import { SelectField } from '@sms/ui';
import { useState } from 'react';
import type { AdminRole, AdminUser, SetupLink } from '../../lib/api/client';
import { ROLES, ROLE_LABELS } from '../../lib/format';
import { fieldError } from '../../lib/problems';
import { useSession } from '../auth/session';
import { ReasonDialog } from '../step-up/ReasonDialog';
import { ACTIONS, type ManageAction } from './actions';

/**
 * The confirmation of one action on another administrator (G8-15, G8-16, G8-32, G8-39): what happens,
 * the role for a role change, the reason and fresh MFA.
 */
export function ActionDialog({
  target,
  onClose,
  onDone,
}: {
  target: { user: AdminUser; action: ManageAction } | undefined;
  onClose: () => void;
  /** After success; a credential reset passes its setup link, shown once. */
  onDone: (link?: SetupLink) => void;
}) {
  const { api } = useSession();
  const [role, setRole] = useState<AdminRole | ''>('');
  const [roleError, setRoleError] = useState<string | undefined>(undefined);
  const info = target === undefined ? undefined : ACTIONS[target.action];

  function clear() {
    setRole('');
    setRoleError(undefined);
  }

  return (
    <ReasonDialog
      open={target !== undefined}
      onClose={() => {
        clear();
        onClose();
      }}
      title={
        info === undefined || target === undefined
          ? 'Action'
          : `${info.label}: ${target.user.email}`
      }
      description={info?.description}
      confirmLabel={info?.confirmLabel ?? 'Confirm'}
      confirmVariant={info?.danger === true ? 'danger' : 'primary'}
      validate={() => {
        if (target?.action !== 'role-change') return true;
        const error =
          role === ''
            ? 'Choose a role.'
            : role === target.user.role
              ? 'Choose a role different from the current one.'
              : undefined;
        setRoleError(error);
        return error === undefined;
      }}
      run={async (reason) => {
        if (target === undefined) return;
        const { user, action } = target;
        if (action === 'role-change') {
          if (role === '') return;
          await api.changeAdminUserRole(user.id, role, reason);
          clear();
          onDone();
        } else if (action === 'credential-reset') {
          const link = await api.resetAdminUserCredentials(user.id, reason);
          clear();
          onDone(link);
        } else {
          await api.adminUserAction(user.id, action, reason);
          clear();
          onDone();
        }
      }}
      onError={(error) => {
        setRoleError(fieldError(error, '/role'));
      }}
    >
      {target?.action === 'role-change' && (
        <SelectField
          label="New role"
          name="role"
          value={role}
          onChange={(e) => {
            setRole(e.target.value as AdminRole | '');
          }}
          error={roleError}
          hint={`Current role: ${ROLE_LABELS[target.user.role]}.`}
          required
        >
          <option value="">Choose a role</option>
          {ROLES.filter((r) => r !== target.user.role).map((r) => (
            <option key={r} value={r}>
              {ROLE_LABELS[r]}
            </option>
          ))}
        </SelectField>
      )}
    </ReasonDialog>
  );
}
