import { TextField } from '@sms/ui';

/** A 6-digit TOTP code (RFC 6238), as the admin API accepts it. */
export const TOTP_CODE = /^\d{6}$/;

/** Returns an error message, or undefined when code is six digits. */
export function validateTotpCode(code: string): string | undefined {
  if (code.trim() === '') return 'Enter the 6-digit code from your authenticator application.';
  return TOTP_CODE.test(code.trim()) ? undefined : 'The code has exactly 6 digits.';
}

/** The authenticator code input: numeric keyboard, one-time-code autofill, six digits. */
export function CodeField({
  value,
  onChange,
  error,
  label = 'Authenticator code',
  autoFocus,
}: {
  value: string;
  onChange: (value: string) => void;
  error?: string | undefined;
  label?: string;
  autoFocus?: boolean;
}) {
  return (
    <TextField
      label={label}
      name="totp_code"
      inputMode="numeric"
      autoComplete="one-time-code"
      maxLength={6}
      value={value}
      onChange={(e) => {
        onChange(e.target.value.replace(/\s/g, ''));
      }}
      error={error}
      hint="The 6-digit code your authenticator application shows now."
      data-autofocus={autoFocus === true ? '' : undefined}
      required
      className="font-mono tracking-widest"
    />
  );
}
