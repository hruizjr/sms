import { SelectField, TextField } from '@sms/ui';
import { useState } from 'react';
import type { AdminRole, Invitation } from '../../lib/api/client';
import { ROLES, ROLE_LABELS } from '../../lib/format';
import { fieldError, isProblem } from '../../lib/problems';
import { useSession } from '../auth/session';
import { ReasonDialog } from '../step-up/ReasonDialog';

type Errors = { email?: string; role?: string };

/** Invites a new internal administrator (G8-13, G8-23): email, role, reason and fresh MFA. */
export function InviteDialog({
  open,
  onClose,
  onInvited,
}: {
  open: boolean;
  onClose: () => void;
  onInvited: (invitation: Invitation) => void;
}) {
  const { api } = useSession();
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<AdminRole | ''>('');
  const [errors, setErrors] = useState<Errors>({});

  function clear() {
    setEmail('');
    setRole('');
    setErrors({});
  }

  return (
    <ReasonDialog
      open={open}
      onClose={() => {
        clear();
        onClose();
      }}
      title="Invite an administrator"
      description="You get a setup link, shown once, to give to the new administrator. They choose a password and set up an authenticator with it."
      confirmLabel="Invite"
      validate={() => {
        const found: Errors = {};
        const trimmed = email.trim();
        if (trimmed === '') found.email = 'Enter an email address.';
        else if (!/^[^\s@]+@[^\s@]+$/.test(trimmed) || trimmed.length > 254) {
          found.email = 'Enter a valid email address.';
        }
        if (role === '') found.role = 'Choose a role.';
        setErrors(found);
        return Object.keys(found).length === 0;
      }}
      run={async (reason) => {
        if (role === '') return;
        const invitation = await api.inviteAdminUser(email.trim(), role, reason);
        clear();
        onInvited(invitation);
      }}
      onError={(error) => {
        if (isProblem(error, 'email-in-use')) {
          setErrors({ email: 'This email address is already used by an administrator, or was.' });
          return;
        }
        const found: Errors = {};
        const emailError = fieldError(error, '/email');
        const roleError = fieldError(error, '/role');
        if (emailError !== undefined) found.email = emailError;
        if (roleError !== undefined) found.role = roleError;
        setErrors(found);
      }}
    >
      <TextField
        label="Email address"
        type="email"
        name="email"
        autoComplete="off"
        value={email}
        onChange={(e) => {
          setEmail(e.target.value);
        }}
        error={errors.email}
        hint="Their work address. An address can never be used for a second administrator."
        required
      />
      <SelectField
        label="Role"
        name="role"
        value={role}
        onChange={(e) => {
          setRole(e.target.value as AdminRole | '');
        }}
        error={errors.role}
        required
      >
        <option value="">Choose a role</option>
        {ROLES.map((r) => (
          <option key={r} value={r}>
            {ROLE_LABELS[r]}
          </option>
        ))}
      </SelectField>
    </ReasonDialog>
  );
}
