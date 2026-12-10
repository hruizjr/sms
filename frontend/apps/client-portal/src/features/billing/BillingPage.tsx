import { Badge, Button, Card, Icon } from '@sms/ui';
import { useCallback, useEffect, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { EmptyState } from '../../components/feedback/EmptyState';
import { Skeleton } from '../../components/feedback/Skeleton';
import { PageHeader } from '../../components/layout/PageHeader';
import { NetworkError, type BillingEntry, type BillingSummary } from '../../lib/api/client';
import { formatPesos, isNegative, isZero } from '../../lib/money';
import { Link } from '../../lib/router';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { formatDateTime } from '../messages/status';
import { ENTRY_TYPE, availableEffect } from './billing';

type State =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | {
      status: 'loaded';
      summary: BillingSummary;
      entries: BillingEntry[];
      nextCursor: string | null;
    };

function loadError(error: unknown): string {
  return error instanceof NetworkError
    ? 'The server could not be reached. Check your connection and try again.'
    : 'Billing could not be loaded. Try again.';
}

/**
 * The organization's prepaid credit (owners only, billing:read; Phase 4 Group 13, G13-7): the available and
 * reserved balance, the current rate per SMS segment and the ledger history. Every amount is displayed as the server
 * sent it; nothing is calculated here. Rates and top-ups are entered by the platform, not in the portal.
 */
export function BillingPage() {
  const session = useSignedInSession();
  const { api } = useSession();
  const [state, setState] = useState<State>({ status: 'loading' });
  const [reload, setReload] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreError, setMoreError] = useState<string | undefined>(undefined);
  const allowed = hasPermission(session, 'billing:read');

  useEffect(() => {
    document.title = 'Billing · Client Portal';
  }, []);

  useEffect(() => {
    if (!allowed) return;
    let active = true;
    Promise.all([api.getBilling(), api.listBillingEntries({ limit: 25 })]).then(
      ([summary, page]) => {
        if (active) {
          setState({ status: 'loaded', summary, entries: page.data, nextCursor: page.next_cursor });
        }
      },
      (error: unknown) => {
        if (active) setState({ status: 'error', message: loadError(error) });
      },
    );
    return () => {
      active = false;
    };
  }, [api, reload, allowed]);

  const refresh = useCallback(() => {
    setState({ status: 'loading' });
    setMoreError(undefined);
    setReload((n) => n + 1);
  }, []);

  async function loadMore(cursor: string) {
    setLoadingMore(true);
    setMoreError(undefined);
    try {
      const page = await api.listBillingEntries({ limit: 25, cursor });
      setState((current) =>
        current.status === 'loaded'
          ? {
              ...current,
              entries: [...current.entries, ...page.data],
              nextCursor: page.next_cursor,
            }
          : current,
      );
    } catch (error: unknown) {
      setMoreError(loadError(error));
    } finally {
      setLoadingMore(false);
    }
  }

  return (
    <div>
      <PageHeader
        title="Billing"
        description="Your organization’s prepaid credit in Philippine pesos. Sending reserves each message’s price; it is charged when the provider accepts the message and released if the message is not sent."
        actions={
          allowed && state.status !== 'loading' ? (
            <Button variant="secondary" size="sm" onClick={refresh}>
              <Icon name="refresh" className="size-4" />
              Refresh
            </Button>
          ) : undefined
        }
      />
      {!allowed ? (
        <Alert tone="info" title="You cannot view billing">
          Only owners of your organization can see its balance and transactions.
        </Alert>
      ) : state.status === 'loading' ? (
        <Skeleton lines={6} label="Loading billing…" />
      ) : state.status === 'error' ? (
        <Alert
          tone="error"
          title="Billing could not be loaded"
          action={
            <Button variant="secondary" size="sm" onClick={refresh}>
              Try again
            </Button>
          }
        >
          {state.message}
        </Alert>
      ) : (
        <div className="space-y-6">
          <Balance summary={state.summary} />
          <History
            entries={state.entries}
            nextCursor={state.nextCursor}
            loadingMore={loadingMore}
            moreError={moreError}
            onLoadMore={(cursor) => {
              void loadMore(cursor);
            }}
          />
        </div>
      )}
    </div>
  );
}

function Balance({ summary }: { summary: BillingSummary }) {
  return (
    <>
      {summary.rate === null ? (
        <Alert tone="warning" title="No rate is set for your organization">
          Messages and blasts are refused until the platform sets your rate per SMS segment. Contact
          the platform to set it up.
        </Alert>
      ) : (
        isZero(summary.available_balance) && (
          <Alert tone="warning" title="Your available balance is used up">
            New messages and blasts are refused until credit is added. Contact the platform to top
            up. Messages already accepted are not affected.
          </Alert>
        )
      )}
      <div className="grid gap-4 sm:grid-cols-3">
        <Amount
          heading="Available balance"
          value={formatPesos(summary.available_balance)}
          caption="What new messages and blasts can use."
        />
        <Amount
          heading="Reserved"
          value={formatPesos(summary.reserved_balance)}
          caption="Set aside for accepted messages not yet charged or released."
        />
        <Amount
          heading="Rate per SMS segment"
          value={summary.rate === null ? 'Not set' : formatPesos(summary.rate.per_segment)}
          caption={
            summary.rate === null
              ? 'Nothing can be sent without a rate.'
              : `Since ${formatDateTime(summary.rate.since, 'short')}. A message costs this rate × its segments.`
          }
        />
      </div>
    </>
  );
}

function Amount({ heading, value, caption }: { heading: string; value: string; caption: string }) {
  return (
    <Card heading={heading} description={caption}>
      <p className="text-2xl font-semibold text-text tabular-nums">{value}</p>
    </Card>
  );
}

const TYPE_TONE = {
  top_up: 'success',
  adjustment: 'info',
  reservation: 'neutral',
  charge: 'warning',
  release: 'success',
} as const;

function History({
  entries,
  nextCursor,
  loadingMore,
  moreError,
  onLoadMore,
}: {
  entries: BillingEntry[];
  nextCursor: string | null;
  loadingMore: boolean;
  moreError: string | undefined;
  onLoadMore: (cursor: string) => void;
}) {
  return (
    <Card
      heading="Transactions"
      description="Every change to your balance, newest first. Entries are never changed; corrections are new entries."
      padding="none"
      footer={
        entries.length > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p aria-live="polite">
              Showing <span className="font-medium text-text tabular-nums">{entries.length}</span>{' '}
              {entries.length === 1 ? 'entry' : 'entries'}
              {nextCursor !== null && ' · more available'}
              <span className="hidden sm:inline"> · times in Philippine Time (PHT)</span>
            </p>
            {nextCursor !== null && (
              <Button
                variant="secondary"
                size="sm"
                loading={loadingMore}
                onClick={() => {
                  onLoadMore(nextCursor);
                }}
              >
                Load more
              </Button>
            )}
          </div>
        ) : undefined
      }
    >
      {moreError !== undefined && (
        <div className="px-4 pt-4 sm:px-5">
          <Alert tone="error" title="More entries could not be loaded">
            {moreError}
          </Alert>
        </div>
      )}
      {entries.length === 0 ? (
        <EmptyState icon="chart" title="No transactions yet" bare>
          Top-ups and the reservations and charges of your messages appear here.
        </EmptyState>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-2xl text-left text-sm">
            <caption className="sr-only">
              Balance transactions, newest first, Philippine Time
            </caption>
            <thead className="border-b border-border bg-surface-subtle text-xs text-text-muted">
              <tr>
                <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pl-5">
                  When
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Type
                </th>
                <th scope="col" className="px-4 py-2.5 text-right font-medium">
                  Amount
                </th>
                <th scope="col" className="px-4 py-2.5 text-right font-medium">
                  Available after
                </th>
                <th scope="col" className="px-4 py-2.5 text-right font-medium">
                  Reserved after
                </th>
                <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pr-5">
                  Details
                </th>
              </tr>
            </thead>
            <tbody>
              {entries.map((e) => (
                <EntryRow key={e.id} entry={e} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

function EntryRow({ entry }: { entry: BillingEntry }) {
  const type = ENTRY_TYPE[entry.type];
  const effect = availableEffect(entry.type, entry.amount);
  const amount = formatPesos(entry.amount);
  return (
    <tr className="border-t border-border first:border-t-0 hover:bg-surface-subtle">
      <td className="py-2.5 pr-4 pl-4 whitespace-nowrap text-text-muted tabular-nums sm:pl-5">
        {formatDateTime(entry.created_at, 'short')}
      </td>
      <td className="px-4 py-2.5">
        <Badge tone={TYPE_TONE[entry.type]}>{type.label}</Badge>
        <span className="sr-only">: {type.description}</span>
      </td>
      <td className="px-4 py-2.5 text-right whitespace-nowrap text-text tabular-nums">
        {effect === 'in' && !isNegative(entry.amount) ? `+${amount}` : amount}
      </td>
      <td className="px-4 py-2.5 text-right whitespace-nowrap text-text-muted tabular-nums">
        {formatPesos(entry.available_after)}
      </td>
      <td className="px-4 py-2.5 text-right whitespace-nowrap text-text-muted tabular-nums">
        {formatPesos(entry.reserved_after)}
      </td>
      <td className="py-2.5 pr-4 pl-4 text-text sm:pr-5">
        <EntryDetails entry={entry} />
      </td>
    </tr>
  );
}

function EntryDetails({ entry }: { entry: BillingEntry }) {
  if (entry.message_id !== null) {
    return (
      <Link
        to={`/messages/${encodeURIComponent(entry.message_id)}`}
        className="font-mono text-xs text-primary underline"
      >
        {entry.message_id}
      </Link>
    );
  }
  if (entry.blast_id !== null) {
    return (
      <Link
        to={`/blasts/${encodeURIComponent(entry.blast_id)}`}
        className="font-mono text-xs text-primary underline"
      >
        {entry.blast_id}
      </Link>
    );
  }
  if (entry.reference !== null) return <span>Reference {entry.reference}</span>;
  if (entry.reason !== null) return <span>{entry.reason}</span>;
  return <span className="text-text-muted">—</span>;
}
