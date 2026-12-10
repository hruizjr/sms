import { Button, Icon } from '@sms/ui';
import { useEffect, useId, useRef, useState } from 'react';
import type { WebhookEndpointWithSecret } from '../../lib/api/client';

type CopyState = 'idle' | 'copied' | 'failed';

/**
 * The one-time display of an endpoint's signing secret, after it is created or its secret replaced. The value
 * exists only in this component's props; it disappears when the owner selects Done or leaves the page.
 */
export function NewSecretPanel({
  result,
  rotated,
  onDone,
}: {
  result: WebhookEndpointWithSecret;
  rotated: boolean;
  onDone: () => void;
}) {
  const headingId = useId();
  const fieldId = useId();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const [copy, setCopy] = useState<CopyState>('idle');

  useEffect(() => {
    headingRef.current?.focus();
  }, []);

  async function copySecret() {
    try {
      if (typeof navigator.clipboard === 'undefined') throw new Error('no clipboard');
      await navigator.clipboard.writeText(result.secret);
      setCopy('copied');
    } catch {
      field.current?.focus();
      field.current?.select();
      setCopy('failed');
    }
  }

  return (
    <section
      aria-labelledby={headingId}
      className="overflow-hidden rounded-card border border-success/40 bg-surface shadow-xs"
    >
      <div className="flex items-start gap-3 border-b border-success/30 bg-success-subtle px-4 py-3 sm:px-5">
        <Icon name="check" className="mt-0.5 size-5 text-success" />
        <div className="min-w-0">
          <h2
            id={headingId}
            ref={headingRef}
            tabIndex={-1}
            className="text-sm font-semibold text-text focus:outline-none"
          >
            {rotated ? 'Signing secret replaced' : 'Endpoint added'}
          </h2>
          <p className="text-sm break-all text-text">{result.webhook_endpoint.url}</p>
        </div>
      </div>

      <div className="space-y-5 p-4 sm:p-5">
        <div className="space-y-1.5">
          <label htmlFor={fieldId} className="block text-sm font-medium text-text">
            Signing secret
          </label>
          <div className="flex flex-col gap-2 sm:flex-row">
            <input
              id={fieldId}
              ref={field}
              readOnly
              value={result.secret}
              autoComplete="off"
              spellCheck={false}
              aria-describedby={`${fieldId}-warning`}
              onFocus={(e) => {
                e.currentTarget.select();
              }}
              className="min-w-0 flex-1 rounded-control border border-border-strong bg-surface-subtle px-3 py-2 font-mono text-xs text-text"
            />
            <Button variant="secondary" onClick={() => void copySecret()}>
              <Icon name={copy === 'copied' ? 'check' : 'copy'} />
              {copy === 'copied' ? 'Copied' : 'Copy secret'}
            </Button>
          </div>
          <p role="status" className="text-xs text-text-muted">
            {copy === 'copied' && 'The secret was copied to your clipboard.'}
            {copy === 'failed' &&
              'Copying is not available in this browser. The secret is selected: copy it with your keyboard.'}
          </p>
        </div>

        <div
          id={`${fieldId}-warning`}
          className="flex gap-3 rounded-control border border-warning/40 bg-warning-subtle p-3 text-sm text-text"
        >
          <Icon name="alert" className="mt-0.5 size-5 text-warning" />
          <p>
            <strong className="font-semibold">This is the only time the secret is shown.</strong>{' '}
            {rotated
              ? 'The previous secret no longer works: every callback from now on, retries included, is signed with this one.'
              : 'Store it with your application’s secrets. If you lose it, replace it.'}
          </p>
        </div>

        <div className="space-y-2">
          <h3 className="text-sm font-semibold text-text">Verify each callback</h3>
          <p className="text-sm text-text-muted">
            Each callback carries <code className="font-mono">webhook-id</code>,{' '}
            <code className="font-mono">webhook-timestamp</code> and{' '}
            <code className="font-mono">webhook-signature</code> headers. The signature is{' '}
            <code className="font-mono">v1,</code> followed by the Base64 HMAC-SHA256 of{' '}
            <code className="font-mono">id.timestamp.body</code>, keyed with the Base64-decoded part
            of the secret after <code className="font-mono">whsec_</code> (the Standard Webhooks
            convention). Refuse old timestamps, and ignore an event whose{' '}
            <code className="font-mono">webhook-id</code> you have already processed: callbacks can
            arrive more than once and out of order.
          </p>
        </div>

        <div className="flex justify-end border-t border-border pt-4">
          <Button onClick={onDone}>Done</Button>
        </div>
      </div>
    </section>
  );
}
