import { TextField } from '@sms/ui';
import { useState } from 'react';
import { fieldError, isProblem } from '../../lib/problems';
import { useSession } from '../auth/session';
import { validateConfirmation, validateNewPassword } from '../setup/password';
import { ReasonDialog } from '../step-up/ReasonDialog';

type Errors = { current?: string; next?: string; confirmation?: string };

/**
 * Changes the administrator's own password (G8-39): the current password, the new one twice, a reason
 * and fresh MFA. The server signs out every other session of the administrator.
 */
export function ChangePasswordDialog({
  open,
  onClose,
  onChanged,
}: {
  open: boolean;
  onClose: () => void;
  onChanged: () => void;
}) {
  const { api } = useSession();
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [errors, setErrors] = useState<Errors>({});

  function clear() {
    setCurrent('');
    setNext('');
    setConfirmation('');
    setErrors({});
  }

  return (
    <ReasonDialog
      open={open}
      onClose={() => {
        clear();
        onClose();
      }}
      title="Change your password"
      description="Your other sessions will be signed out."
      confirmLabel="Change password"
      validate={() => {
        const found: Errors = {};
        if (current === '') found.current = 'Enter your current password.';
        const nextError = validateNewPassword(next);
        if (nextError !== undefined) found.next = nextError;
        else if (next === current) found.next = 'Choose a password different from the current one.';
        const confirmationError = validateConfirmation(next, confirmation);
        if (confirmationError !== undefined) found.confirmation = confirmationError;
        setErrors(found);
        return Object.keys(found).length === 0;
      }}
      run={async (reason) => {
        await api.changeOwnPassword(current, next, reason);
        clear();
        onChanged();
      }}
      onError={(error) => {
        if (isProblem(error, 'invalid-credentials')) {
          setCurrent('');
          setErrors({ current: 'The current password is not correct.' });
          return;
        }
        const nextError = fieldError(error, '/new_password');
        if (nextError !== undefined) setErrors({ next: nextError });
      }}
    >
      <TextField
        label="Current password"
        type="password"
        name="current_password"
        autoComplete="current-password"
        value={current}
        onChange={(e) => {
          setCurrent(e.target.value);
        }}
        error={errors.current}
        required
      />
      <TextField
        label="New password"
        type="password"
        name="new_password"
        autoComplete="new-password"
        value={next}
        onChange={(e) => {
          setNext(e.target.value);
        }}
        error={errors.next}
        hint="At least 12 characters."
        required
      />
      <TextField
        label="Repeat the new password"
        type="password"
        name="confirm_password"
        autoComplete="new-password"
        value={confirmation}
        onChange={(e) => {
          setConfirmation(e.target.value);
        }}
        error={errors.confirmation}
        required
      />
    </ReasonDialog>
  );
}
