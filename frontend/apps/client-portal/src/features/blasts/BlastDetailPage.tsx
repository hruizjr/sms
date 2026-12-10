import { Button, Card, Icon } from '@sms/ui';
import { useCallback, useEffect, useId, useState } from 'react';
import { CopyButton } from '../../components/actions/CopyButton';
import { DescriptionItem, DescriptionList } from '../../components/data/DescriptionList';
import { Alert } from '../../components/feedback/Alert';
import { EmptyState } from '../../components/feedback/EmptyState';
import { Skeleton } from '../../components/feedback/Skeleton';
import { PageHeader } from '../../components/layout/PageHeader';
import {
  ApiError,
  NetworkError,
  blastReportUrl,
  type Blast,
  type BlastRecipient,
  type MessageStatus,
} from '../../lib/api/client';
import { Link } from '../../lib/router';
import { useSession } from '../auth/session';
import { StatusBadge } from '../messages/StatusBadge';
import { STATUS_INFO, encodingLabel, formatDateTime } from '../messages/status';
import { BlastStatusBadge } from './BlastsPage';

/** While a blast is processing, its counts are refreshed at this interval. */
export const BLAST_REFRESH_INTERVAL_MS = 5000;
const PAGE_SIZE = 50;

type DetailState =
  | { status: 'loading' }
  | { status: 'not-found' }
  | { status: 'error'; message: string }
  | { status: 'loaded'; blast: Blast };

export function BlastDetailPage({ id, justSent = false }: { id: string; justSent?: boolean }) {
  const { api } = useSession();
  const [state, setState] = useState<DetailState>({ status: 'loading' });
  const [reload, setReload] = useState(0);

  useEffect(() => {
    document.title = `Blast ${id} · Client Portal`;
  }, [id]);

  useEffect(() => {
    let active = true;
    api.getBlast(id).then(
      (blast) => {
        if (active) setState({ status: 'loaded', blast });
      },
      (error: unknown) => {
        if (!active) return;
        if (error instanceof ApiError && (error.status === 404 || error.status === 400)) {
          setState({ status: 'not-found' });
        } else {
          setState((current) =>
            // A failed background refresh keeps the counts already shown.
            current.status === 'loaded'
              ? current
              : {
                  status: 'error',
                  message:
                    error instanceof NetworkError
                      ? 'The server could not be reached. Check your connection and try again.'
                      : 'The blast could not be loaded. Try again.',
                },
          );
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, id, reload]);

  const processing = state.status === 'loaded' && state.blast.status === 'processing';
  useEffect(() => {
    if (!processing) return;
    const timer = window.setTimeout(() => {
      setReload((n) => n + 1);
    }, BLAST_REFRESH_INTERVAL_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [processing, reload]);

  const retry = useCallback(() => {
    setState({ status: 'loading' });
    setReload((n) => n + 1);
  }, []);

  return (
    <div>
      <PageHeader
        breadcrumbs={[{ to: '/blasts', label: 'Blasts' }]}
        title="Blast details"
        meta={
          state.status === 'loaded' ? <BlastStatusBadge status={state.blast.status} /> : undefined
        }
        description={
          <span className="flex min-w-0 flex-wrap items-center gap-x-1 font-mono text-xs break-all">
            {id}
            {state.status === 'loaded' && <CopyButton value={id} label="Copy blast ID" />}
          </span>
        }
        actions={
          state.status === 'loaded' ? (
            <a
              href={blastReportUrl(id)}
              download={`${id}.csv`}
              className="inline-flex min-h-9 items-center gap-2 rounded-control border border-border-strong bg-surface px-3 text-sm font-medium text-text shadow-xs transition-colors hover:bg-surface-subtle"
            >
              <Icon name="chart" />
              Download report (CSV)
            </a>
          ) : undefined
        }
      />
      <div className="space-y-6">
        {justSent && state.status === 'loaded' && (
          <Alert tone="success" title="Blast accepted">
            The platform accepted your blast and is creating and sending its messages. The counts
            below update automatically.
          </Alert>
        )}
        {state.status === 'loading' && <Skeleton lines={6} label="Loading blast…" />}
        {state.status === 'not-found' && (
          <Alert tone="error" title="Blast not found">
            No blast with this ID exists in your organization.
          </Alert>
        )}
        {state.status === 'error' && (
          <Alert
            tone="error"
            title="Could not load the blast"
            action={
              <Button variant="secondary" size="sm" onClick={retry}>
                Try again
              </Button>
            }
          >
            {state.message}
          </Alert>
        )}
        {state.status === 'loaded' && (
          <>
            <Summary blast={state.blast} />
            <Recipients id={id} />
          </>
        )}
      </div>
    </div>
  );
}

function Summary({ blast }: { blast: Blast }) {
  const counts = blast.status_counts.filter((c) => c.count > 0);
  const waiting = blast.status_counts.find((c) => c.status === 'accepted')?.count ?? 0;
  const handedOver = blast.recipient_count - waiting;
  const percent =
    blast.recipient_count === 0 ? 100 : Math.floor((handedOver * 100) / blast.recipient_count);
  return (
    <div className="grid items-start gap-6 lg:grid-cols-3">
      <Card
        heading="Summary"
        className="lg:col-span-2"
        footer="The message text is not shown: the platform does not display message content after submission."
      >
        <div className="mb-5 space-y-2">
          <div className="flex flex-wrap justify-between gap-2 text-sm">
            <span className="font-medium text-text">Handed to the provider</span>
            <span className="text-text-muted tabular-nums">
              {handedOver.toLocaleString('en-PH')} of{' '}
              {blast.recipient_count.toLocaleString('en-PH')} ({percent}%)
            </span>
          </div>
          <div
            role="progressbar"
            aria-label="Messages handed to the provider"
            aria-valuemin={0}
            aria-valuemax={blast.recipient_count}
            aria-valuenow={handedOver}
            className="h-2 overflow-hidden rounded-full bg-surface-subtle"
          >
            <div
              className="h-full rounded-full bg-primary"
              // eslint-disable-next-line no-restricted-syntax -- the bar's width is the computed share of messages handed over (AGENTS.md §8.3)
              style={{ width: `${String(percent)}%` }}
            />
          </div>
          {blast.status === 'processing' && (
            <p className="flex items-center gap-1.5 text-xs text-text-muted">
              <span aria-hidden="true" className="size-2 animate-pulse rounded-full bg-info" />
              Updating automatically…
            </p>
          )}
        </div>
        <DescriptionList>
          <DescriptionItem term="Sender ID">{blast.sender_id}</DescriptionItem>
          <DescriptionItem term="Recipients">
            <span className="tabular-nums">{blast.recipient_count.toLocaleString('en-PH')}</span>
            {blast.duplicate_count > 0 && (
              <span className="text-text-muted tabular-nums">
                {' '}
                ({blast.duplicate_count.toLocaleString('en-PH')} duplicates removed)
              </span>
            )}
            {blast.opted_out_count > 0 && (
              <span className="text-text-muted tabular-nums">
                {' '}
                ({blast.opted_out_count.toLocaleString('en-PH')} skipped: opted out)
              </span>
            )}
          </DescriptionItem>
          <DescriptionItem term="Messages created">
            <span className="tabular-nums">{blast.messages_created.toLocaleString('en-PH')}</span>
          </DescriptionItem>
          <DescriptionItem term="Segments per message">
            <span className="tabular-nums">{blast.segment_count}</span> ·{' '}
            {encodingLabel(blast.encoding)}
          </DescriptionItem>
          <DescriptionItem term="Source">
            {blast.channel === 'api' ? 'API' : 'Portal'}
          </DescriptionItem>
          <DescriptionItem term="Submitted">
            <span className="tabular-nums">{formatDateTime(blast.accepted_at)}</span>
          </DescriptionItem>
        </DescriptionList>
      </Card>
      <Card heading="Statuses" description="Every recipient has exactly one status">
        <ul className="space-y-2.5">
          {counts.map((c) => (
            <li key={c.status} className="flex items-center justify-between gap-3">
              <StatusBadge status={c.status} />
              <span className="text-sm font-medium text-text tabular-nums">
                {c.count.toLocaleString('en-PH')}
              </span>
            </li>
          ))}
        </ul>
        <p className="mt-4 text-xs text-text-muted">
          “Uncertain” and “Unknown” are not proof of non-delivery; a late report can still change
          them.
        </p>
      </Card>
    </div>
  );
}

type RecipientsState =
  | { status: 'loading' }
  | { status: 'error' }
  | { status: 'loaded'; recipients: BlastRecipient[]; nextCursor: string | null };

const STATUS_FILTERS = Object.keys(STATUS_INFO) as MessageStatus[];

function Recipients({ id }: { id: string }) {
  const { api } = useSession();
  const filterId = useId();
  const [filter, setFilter] = useState<MessageStatus | ''>('');
  const [state, setState] = useState<RecipientsState>({ status: 'loading' });
  const [reload, setReload] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    let active = true;
    const params = filter === '' ? { limit: PAGE_SIZE } : { limit: PAGE_SIZE, status: filter };
    api.listBlastRecipients(id, params).then(
      (page) => {
        if (active) {
          setState({ status: 'loaded', recipients: page.data, nextCursor: page.next_cursor });
        }
      },
      () => {
        if (active) setState({ status: 'error' });
      },
    );
    return () => {
      active = false;
    };
  }, [api, id, filter, reload]);

  async function loadMore(cursor: string) {
    setLoadingMore(true);
    try {
      const page = await api.listBlastRecipients(id, {
        limit: PAGE_SIZE,
        cursor,
        ...(filter === '' ? {} : { status: filter }),
      });
      setState((current) =>
        current.status === 'loaded'
          ? {
              status: 'loaded',
              recipients: [...current.recipients, ...page.data],
              nextCursor: page.next_cursor,
            }
          : current,
      );
    } catch {
      setState({ status: 'error' });
    } finally {
      setLoadingMore(false);
    }
  }

  const loaded = state.status === 'loaded' ? state : undefined;
  return (
    <Card
      heading="Recipients"
      description="In the order they were submitted"
      padding="none"
      footer={
        loaded !== undefined && loaded.nextCursor !== null ? (
          <div className="flex justify-end">
            <Button
              variant="secondary"
              size="sm"
              loading={loadingMore}
              onClick={() => {
                if (loaded.nextCursor !== null) void loadMore(loaded.nextCursor);
              }}
            >
              Load more
            </Button>
          </div>
        ) : undefined
      }
    >
      <div className="flex items-center justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
        <div className="flex min-w-0 items-center gap-2.5">
          <label htmlFor={filterId} className="text-sm font-medium text-text">
            Status
          </label>
          <select
            id={filterId}
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value as MessageStatus | '');
              setState({ status: 'loading' });
            }}
            className="min-h-8 min-w-0 rounded-control border border-border-strong bg-surface px-2.5 text-sm text-text shadow-xs hover:border-text-muted"
          >
            <option value="">All statuses</option>
            {STATUS_FILTERS.map((s) => (
              <option key={s} value={s}>
                {STATUS_INFO[s].label}
              </option>
            ))}
          </select>
        </div>
        <Button
          variant="secondary"
          size="sm"
          aria-label="Refresh recipients"
          disabled={state.status === 'loading'}
          onClick={() => {
            setState({ status: 'loading' });
            setReload((n) => n + 1);
          }}
        >
          <Icon name="refresh" />
          <span className="hidden sm:inline">Refresh</span>
        </Button>
      </div>
      {state.status === 'loading' && (
        <Skeleton variant="table" bare lines={5} label="Loading recipients…" />
      )}
      {state.status === 'error' && (
        <div className="p-4 sm:p-5">
          <Alert
            tone="error"
            title="Could not load the recipients"
            action={
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  setState({ status: 'loading' });
                  setReload((n) => n + 1);
                }}
              >
                Try again
              </Button>
            }
          />
        </div>
      )}
      {loaded?.recipients.length === 0 && (
        <EmptyState bare icon="messages" title="No recipients with this status">
          No recipient of this blast currently has this status.
        </EmptyState>
      )}
      {loaded !== undefined && loaded.recipients.length > 0 && (
        <table className="w-full text-left text-sm">
          <caption className="sr-only">Recipients of the blast</caption>
          <thead className="hidden border-b border-border bg-surface-subtle md:table-header-group">
            <tr>
              <th scope="col" className={th}>
                #
              </th>
              <th scope="col" className={th}>
                Recipient
              </th>
              <th scope="col" className={th}>
                Status
              </th>
              <th scope="col" className={`${th} hidden xl:table-cell`}>
                Last update
              </th>
            </tr>
          </thead>
          <tbody>
            {loaded.recipients.map((r) => (
              <tr
                key={r.position}
                className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-border px-4 py-3 first:border-t-0 md:table-row md:p-0"
              >
                <td className={`text-xs text-text-muted tabular-nums ${td}`}>{r.position}</td>
                <td className={`min-w-0 ${td}`}>
                  {r.message_id === null ? (
                    <span className="font-medium text-text tabular-nums">{r.to}</span>
                  ) : (
                    <Link
                      to={`/messages/${r.message_id}`}
                      className="font-medium text-text tabular-nums hover:text-primary hover:underline"
                    >
                      {r.to}
                    </Link>
                  )}
                  {r.status_reason !== null && (
                    <span className="block text-xs text-text-muted">
                      {r.status_reason.description}
                    </span>
                  )}
                </td>
                <td className={td}>
                  <StatusBadge status={r.status} />
                </td>
                <td
                  className={`hidden text-sm whitespace-nowrap text-text-muted tabular-nums xl:table-cell ${td}`}
                >
                  {r.status_updated_at === null
                    ? '—'
                    : formatDateTime(r.status_updated_at, 'short')}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}

const th = 'px-4 py-2.5 text-xs font-medium text-text-muted first:pl-5 last:pr-5';
const td = 'md:px-4 md:py-3 md:first:pl-5 md:last:pr-5';
