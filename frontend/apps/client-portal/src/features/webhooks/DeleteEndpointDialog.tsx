import { Button, Dialog } from '@sms/ui';
import { useRef, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { ApiError, type WebhookEndpoint } from '../../lib/api/client';
import { useSession } from '../auth/session';
import { webhookErrorMessage } from './webhooks';

/** Confirmation before deleting an endpoint (with its pending callbacks and delivery log). */
export function DeleteEndpointDialog({
  endpoint,
  onClose,
  onDeleted,
}: {
  endpoint: WebhookEndpoint | undefined;
  onClose: () => void;
  /** Also called when the endpoint was already gone. */
  onDeleted: (endpoint: WebhookEndpoint) => void;
}) {
  const { api } = useSession();
  const [deleting, setDeleting] = useState(false);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const inFlight = useRef(false);
  const [shownFor, setShownFor] = useState<string | undefined>(undefined);
  if (shownFor !== endpoint?.id) {
    setShownFor(endpoint?.id);
    setFailure(undefined);
  }

  async function remove(target: WebhookEndpoint) {
    if (inFlight.current) return;
    inFlight.current = true;
    setDeleting(true);
    setFailure(undefined);
    try {
      await api.deleteWebhookEndpoint(target.id);
      onDeleted(target);
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 404) {
        onDeleted(target);
      } else if (!(error instanceof ApiError && error.status === 401)) {
        setFailure(webhookErrorMessage(error, 'The endpoint could not be deleted. Try again.'));
      }
    } finally {
      inFlight.current = false;
      setDeleting(false);
    }
  }

  return (
    <Dialog
      open={endpoint !== undefined}
      onClose={onClose}
      dismissible={!deleting}
      title="Delete callback endpoint?"
      description="Callbacks stop at once, including retries that are still pending, and the endpoint’s delivery log is deleted. This cannot be undone."
      footer={
        endpoint !== undefined && (
          <>
            <Button variant="secondary" disabled={deleting} onClick={onClose}>
              Cancel
            </Button>
            <Button variant="danger" loading={deleting} onClick={() => void remove(endpoint)}>
              {deleting ? 'Deleting…' : 'Delete endpoint'}
            </Button>
          </>
        )
      }
    >
      {endpoint !== undefined && (
        <div className="space-y-3">
          {failure !== undefined && <Alert tone="error" title={failure} />}
          <p className="rounded-control border border-border bg-surface-subtle px-3 py-2 font-mono text-xs break-all text-text-muted">
            {endpoint.url}
          </p>
        </div>
      )}
    </Dialog>
  );
}
