import { Alert, Button, CopyButton } from '@sms/ui';
import { useId, useState } from 'react';

/**
 * Ten new recovery codes, shown once (G8-29, DG-9.5). The administrator confirms that they stored them
 * before continuing; the caller then drops the codes, so they leave the page.
 */
export function RecoveryCodesPanel({
  codes,
  continueLabel,
  onContinue,
}: {
  codes: string[];
  continueLabel: string;
  onContinue: () => void;
}) {
  const [stored, setStored] = useState(false);
  const checkboxId = useId();
  return (
    <div className="space-y-4">
      <Alert tone="warning" title="Store these recovery codes now">
        Each code signs you in once if you lose your authenticator. They are shown only now and
        never again. Keep them somewhere safe and separate from your password.
      </Alert>
      <ol
        aria-label="Recovery codes"
        data-sensitive="recovery-codes"
        className="grid gap-2 rounded-card border border-border bg-surface-subtle p-4 font-mono text-sm sm:grid-cols-2"
      >
        {codes.map((code) => (
          <li key={code} className="break-all text-text">
            {code}
          </li>
        ))}
      </ol>
      <div className="flex items-center gap-2 text-sm">
        <CopyButton value={codes.join('\n')} label="Copy all recovery codes" />
        <span className="text-text-muted">Copy all codes</span>
      </div>
      <div className="flex items-start gap-2">
        <input
          id={checkboxId}
          type="checkbox"
          checked={stored}
          onChange={(e) => {
            setStored(e.target.checked);
          }}
          className="mt-0.5 size-4 accent-primary"
        />
        <label htmlFor={checkboxId} className="text-sm text-text">
          I have stored these recovery codes in a safe place.
        </label>
      </div>
      <Button onClick={onContinue} disabled={!stored}>
        {continueLabel}
      </Button>
    </div>
  );
}
