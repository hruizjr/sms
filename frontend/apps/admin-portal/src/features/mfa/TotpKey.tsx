import { CopyButton } from '@sms/ui';
import { QrCode } from './QrCode';

/** The key split into groups of four characters, which is easier to type. */
export function groupKey(secret: string): string {
  return secret.replace(/(.{4})(?=.)/g, '$1 ');
}

/**
 * A new authenticator key, shown once (G8-30, DG-9.5): the QR code of its otpauth:// URI and the key for
 * manual entry, with a copy button. The caller keeps the enrolment in component state only and drops it
 * when the step ends, so the key leaves the page.
 */
export function TotpKey({ secret, uri }: { secret: string; uri: string }) {
  return (
    <div className="flex flex-col items-center gap-4 sm:flex-row sm:items-start">
      <QrCode value={uri} label="QR code of your new authenticator key" />
      <div className="min-w-0 space-y-2 text-sm">
        <p className="text-text-muted">
          Scan the QR code with your authenticator application. If you cannot scan it, enter this
          key instead (time-based, 6 digits, every 30 seconds):
        </p>
        <p className="flex flex-wrap items-center gap-2">
          <code
            data-sensitive="totp-key"
            className="rounded-control bg-surface-subtle px-2 py-1 font-mono text-sm break-all text-text"
          >
            {groupKey(secret)}
          </code>
          <CopyButton value={secret} label="Copy the key" />
        </p>
        <p className="text-xs text-text-muted">
          The key is shown only now. It is never sent to you again.
        </p>
      </div>
    </div>
  );
}
