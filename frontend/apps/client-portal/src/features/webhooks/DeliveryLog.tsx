import { Badge, Button, type BadgeTone } from '@sms/ui';
import { useCallback, useEffect, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { Skeleton } from '../../components/feedback/Skeleton';
import { Link } from '../../lib/router';
import type { WebhookDelivery, WebhookDeliveryList } from '../../lib/api/client';
import { useSession } from '../auth/session';
import { formatDateTime } from '../messages/status';
import { deliveryErrorLabel, deliveryEventLabel, webhookErrorMessage } from './webhooks';

const PAGE_SIZE = 25;

const STATE: Record<WebhookDelivery['state'], { label: string; tone: BadgeTone }> = {
  pending: { label: 'Pending', tone: 'info' },
  delivered: { label: 'Delivered', tone: 'success' },
  failed: { label: 'Failed', tone: 'danger' },
};

type State =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'loaded'; deliveries: WebhookDelivery[]; next: string | null; more: boolean };

/** An endpoint's delivery log, most recent first, 25 at a time. reload changes to refresh it. */
export function DeliveryLog({ endpointId, reload }: { endpointId: string; reload: number }) {
  const { api } = useSession();
  const [state, setState] = useState<State>({ status: 'loading' });
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    // A reload keeps the current rows on screen until the new page arrives.
    let active = true;
    api.listWebhookDeliveries(endpointId, { limit: PAGE_SIZE }).then(
      (page) => {
        if (active)
          setState({
            status: 'loaded',
            deliveries: page.data,
            next: page.next_cursor,
            more: false,
          });
      },
      (error: unknown) => {
        if (active)
          setState({
            status: 'error',
            message: webhookErrorMessage(error, 'The delivery log could not be loaded. Try again.'),
          });
      },
    );
    return () => {
      active = false;
    };
  }, [api, endpointId, reload, retry]);

  const loadMore = useCallback(
    (cursor: string) => {
      setState((s) => (s.status === 'loaded' ? { ...s, more: true } : s));
      api.listWebhookDeliveries(endpointId, { limit: PAGE_SIZE, cursor }).then(
        (page: WebhookDeliveryList) => {
          setState((s) =>
            s.status === 'loaded'
              ? {
                  status: 'loaded',
                  deliveries: [...s.deliveries, ...page.data],
                  next: page.next_cursor,
                  more: false,
                }
              : s,
          );
        },
        (error: unknown) => {
          setState({
            status: 'error',
            message: webhookErrorMessage(error, 'The delivery log could not be loaded. Try again.'),
          });
        },
      );
    },
    [api, endpointId],
  );

  if (state.status === 'loading') {
    return <Skeleton variant="table" lines={3} label="Loading the delivery log…" />;
  }
  if (state.status === 'error') {
    return (
      <Alert
        tone="error"
        title="Could not load the delivery log"
        action={
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setState({ status: 'loading' });
              setRetry((n) => n + 1);
            }}
          >
            Try again
          </Button>
        }
      >
        {state.message}
      </Alert>
    );
  }
  if (state.deliveries.length === 0) {
    return (
      <p className="text-sm text-text-muted">
        No callbacks yet. Send a test event, or send a message.
      </p>
    );
  }
  return (
    <div className="space-y-3">
      <table className="w-full text-left text-sm">
        <caption className="sr-only">Delivery log, most recent first</caption>
        <thead className="hidden border-b border-border text-xs text-text-muted lg:table-header-group">
          <tr>
            <th scope="col" className="py-2 pr-4 font-medium">
              Event
            </th>
            <th scope="col" className="px-4 py-2 font-medium">
              Result
            </th>
            <th scope="col" className="px-4 py-2 font-medium">
              Attempts
            </th>
            <th scope="col" className="py-2 pl-4 font-medium">
              Last attempt
            </th>
          </tr>
        </thead>
        <tbody>
          {state.deliveries.map((d) => {
            const error = deliveryErrorLabel(d);
            return (
              <tr
                key={d.id}
                className="grid grid-cols-2 gap-x-3 gap-y-1 border-t border-border py-3 first:border-t-0 lg:table-row"
              >
                <td className="col-span-2 min-w-0 lg:py-2.5 lg:pr-4">
                  <p className="font-medium text-text">{deliveryEventLabel(d)}</p>
                  <p className="truncate font-mono text-xs text-text-muted">
                    {d.message_id !== null ? (
                      <Link
                        to={`/messages/${d.message_id}`}
                        className="text-primary hover:underline"
                      >
                        {d.message_id}
                      </Link>
                    ) : (
                      d.event_id
                    )}
                  </p>
                </td>
                <td className="lg:px-4 lg:py-2.5">
                  <Badge tone={STATE[d.state].tone}>{STATE[d.state].label}</Badge>
                  {error !== undefined && <p className="mt-1 text-xs text-text-muted">{error}</p>}
                  {d.state === 'pending' && d.next_attempt_at !== null && d.attempt_count > 0 && (
                    <p className="mt-1 text-xs text-text-muted">
                      Next attempt {formatDateTime(d.next_attempt_at, 'short')}
                    </p>
                  )}
                </td>
                <td className="text-xs text-text-muted tabular-nums lg:px-4 lg:py-2.5 lg:text-sm">
                  <span className="lg:hidden">Attempts: </span>
                  {d.attempt_count}
                </td>
                <td className="col-span-2 text-xs text-text-muted tabular-nums lg:py-2.5 lg:pl-4 lg:text-sm lg:whitespace-nowrap">
                  {d.last_attempt_at === null ? (
                    'Not attempted yet'
                  ) : (
                    <>
                      <span className="lg:hidden">Last attempt </span>
                      {formatDateTime(d.last_attempt_at, 'short')}
                    </>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {state.next !== null && (
        <Button
          variant="secondary"
          size="sm"
          loading={state.more}
          onClick={() => {
            if (state.next !== null) loadMore(state.next);
          }}
        >
          Load more
        </Button>
      )}
    </div>
  );
}
