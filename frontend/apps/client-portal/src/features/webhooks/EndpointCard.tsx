import { Badge, Button, Icon } from '@sms/ui';
import { useId, useRef, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { ApiError, type WebhookEndpoint } from '../../lib/api/client';
import { useSession } from '../auth/session';
import { formatDateTime } from '../messages/status';
import { DeliveryLog } from './DeliveryLog';
import { webhookErrorMessage } from './webhooks';

/**
 * One endpoint: its URL, state and dates, its actions (test, enable or disable, edit, replace secret, delete)
 * and, on request, its delivery log.
 */
export function EndpointCard({
  endpoint,
  callbacksAvailable,
  onChanged,
  onGone,
  onEdit,
  onRotate,
  onDelete,
}: {
  endpoint: WebhookEndpoint;
  callbacksAvailable: boolean;
  onChanged: (endpoint: WebhookEndpoint) => void;
  onGone: () => void;
  onEdit: () => void;
  onRotate: () => void;
  onDelete: () => void;
}) {
  const { api } = useSession();
  const logId = useId();
  const [showLog, setShowLog] = useState(false);
  const [logReload, setLogReload] = useState(0);
  const [busy, setBusy] = useState<'toggle' | 'test' | undefined>(undefined);
  const [result, setResult] = useState<{ tone: 'success' | 'error'; text: string } | undefined>(
    undefined,
  );
  const inFlight = useRef(false);

  async function run(kind: 'toggle' | 'test') {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(kind);
    setResult(undefined);
    try {
      if (kind === 'toggle') {
        const updated = await api.updateWebhookEndpoint(endpoint.id, {
          enabled: !endpoint.enabled,
        });
        onChanged(updated);
        setResult({
          tone: 'success',
          text: updated.enabled
            ? 'Endpoint enabled. New status changes will be sent to it.'
            : 'Endpoint disabled. Pending callbacks to it were stopped.',
        });
      } else {
        await api.sendWebhookTestEvent(endpoint.id);
        setResult({
          tone: 'success',
          text: 'Test event queued. It is sent within a few seconds and appears in the delivery log.',
        });
      }
      setLogReload((n) => n + 1);
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 404) {
        onGone();
      } else if (!(error instanceof ApiError && error.status === 401)) {
        setResult({
          tone: 'error',
          text: webhookErrorMessage(
            error,
            kind === 'test'
              ? 'The test event could not be sent. Try again.'
              : 'The endpoint could not be changed. Try again.',
          ),
        });
      }
    } finally {
      inFlight.current = false;
      setBusy(undefined);
    }
  }

  return (
    <article className="rounded-card border border-border bg-surface shadow-xs">
      <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-start sm:justify-between sm:p-5">
        <div className="min-w-0 space-y-1">
          <h3 className="font-mono text-sm font-medium break-all text-text">{endpoint.url}</h3>
          {endpoint.description !== null && (
            <p className="text-sm text-text-muted">{endpoint.description}</p>
          )}
          <p className="text-xs text-text-muted tabular-nums">
            Added {formatDateTime(endpoint.created_at, 'short')}
            {endpoint.secret_rotated_at !== null &&
              ` · Secret replaced ${formatDateTime(endpoint.secret_rotated_at, 'short')}`}
          </p>
        </div>
        <div className="shrink-0">
          {endpoint.enabled ? (
            <Badge tone="success" icon="check">
              Enabled
            </Badge>
          ) : (
            <Badge tone="neutral" icon="x">
              Disabled
            </Badge>
          )}
        </div>
      </div>

      {result !== undefined && (
        <div className="px-4 pb-3 sm:px-5">
          <Alert tone={result.tone} title={result.text} />
        </div>
      )}

      <div className="flex flex-wrap gap-2 border-t border-border px-4 py-3 sm:px-5">
        <Button
          variant="secondary"
          size="sm"
          disabled={!endpoint.enabled || !callbacksAvailable || busy !== undefined}
          loading={busy === 'test'}
          onClick={() => void run('test')}
          aria-label={`Send a test event to ${endpoint.url}`}
        >
          <Icon name="send" />
          Send test event
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={busy !== undefined}
          loading={busy === 'toggle'}
          onClick={() => void run('toggle')}
          aria-label={`${endpoint.enabled ? 'Disable' : 'Enable'} ${endpoint.url}`}
        >
          {endpoint.enabled ? 'Disable' : 'Enable'}
        </Button>
        <Button variant="secondary" size="sm" onClick={onEdit} disabled={busy !== undefined}>
          Edit description
        </Button>
        <Button
          variant="secondary"
          size="sm"
          onClick={onRotate}
          disabled={!callbacksAvailable || busy !== undefined}
        >
          <Icon name="refresh" />
          Replace secret
        </Button>
        <Button
          variant="danger-secondary"
          size="sm"
          onClick={onDelete}
          disabled={busy !== undefined}
          aria-label={`Delete ${endpoint.url}`}
        >
          Delete
        </Button>
        <Button
          variant="ghost"
          size="sm"
          aria-expanded={showLog}
          aria-controls={logId}
          onClick={() => {
            setShowLog((v) => !v);
          }}
          className="sm:ml-auto"
        >
          {showLog ? 'Hide delivery log' : 'Show delivery log'}
        </Button>
      </div>

      {showLog && (
        <div id={logId} className="border-t border-border px-4 py-4 sm:px-5">
          <DeliveryLog endpointId={endpoint.id} reload={logReload} />
        </div>
      )}
    </article>
  );
}
