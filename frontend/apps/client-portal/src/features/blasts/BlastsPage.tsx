import { Badge, Button, Card, Icon } from '@sms/ui';
import { useCallback, useEffect, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { EmptyState } from '../../components/feedback/EmptyState';
import { Skeleton } from '../../components/feedback/Skeleton';
import { PageHeader } from '../../components/layout/PageHeader';
import { ButtonLink } from '../../components/navigation/ButtonLink';
import { NetworkError, type BlastSummary } from '../../lib/api/client';
import { Link } from '../../lib/router';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { formatDateTime } from '../messages/status';

const PAGE_SIZE = 25;

type ListState =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'loaded'; blasts: BlastSummary[]; nextCursor: string | null };

function loadError(error: unknown): string {
  return error instanceof NetworkError
    ? 'The server could not be reached. Check your connection and try again.'
    : 'Your blasts could not be loaded. Try again.';
}

/** A blast's progress as icon and text (never colour alone). */
export function BlastStatusBadge({ status }: { status: string }) {
  return status === 'completed' ? (
    <Badge tone="success" icon="check">
      Completed
    </Badge>
  ) : (
    <Badge tone="info" icon="clock">
      Processing
    </Badge>
  );
}

/** The organization's blasts, newest first. */
export function BlastsPage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canSend = hasPermission(session, 'messages:send');
  const [state, setState] = useState<ListState>({ status: 'loading' });
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreError, setMoreError] = useState<string | undefined>(undefined);
  const [reload, setReload] = useState(0);

  useEffect(() => {
    document.title = 'Blasts · Client Portal';
  }, []);

  useEffect(() => {
    let active = true;
    api.listBlasts({ limit: PAGE_SIZE }).then(
      (page) => {
        if (active) setState({ status: 'loaded', blasts: page.data, nextCursor: page.next_cursor });
      },
      (error: unknown) => {
        if (active) setState({ status: 'error', message: loadError(error) });
      },
    );
    return () => {
      active = false;
    };
  }, [api, reload]);

  const refresh = useCallback(() => {
    setState({ status: 'loading' });
    setMoreError(undefined);
    setReload((n) => n + 1);
  }, []);

  async function loadMore(cursor: string) {
    setLoadingMore(true);
    setMoreError(undefined);
    try {
      const page = await api.listBlasts({ limit: PAGE_SIZE, cursor });
      setState((current) =>
        current.status === 'loaded'
          ? {
              status: 'loaded',
              blasts: [...current.blasts, ...page.data],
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

  const loaded = state.status === 'loaded' ? state : undefined;
  return (
    <div>
      <PageHeader
        title="Blasts"
        description="One message to many recipients, from this portal and through the API, newest first."
        actions={
          canSend ? (
            <ButtonLink to="/blasts/new" icon="plus">
              New blast
            </ButtonLink>
          ) : undefined
        }
      />
      <Card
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
        <div className="flex items-center justify-end border-b border-border px-4 py-3 sm:px-5">
          <Button
            variant="secondary"
            size="sm"
            onClick={refresh}
            disabled={state.status === 'loading'}
            aria-label="Refresh blasts"
          >
            <Icon name="refresh" />
            <span className="hidden sm:inline">Refresh</span>
          </Button>
        </div>
        {state.status === 'loading' && (
          <Skeleton variant="table" bare lines={5} label="Loading blasts…" />
        )}
        {state.status === 'error' && (
          <div className="p-4 sm:p-5">
            <Alert
              tone="error"
              title="Could not load blasts"
              action={
                <Button variant="secondary" size="sm" onClick={refresh}>
                  Try again
                </Button>
              }
            >
              {state.message}
            </Alert>
          </div>
        )}
        {loaded?.blasts.length === 0 && (
          <EmptyState
            bare
            icon="send"
            title="No blasts yet"
            action={
              canSend ? (
                <ButtonLink to="/blasts/new" icon="plus">
                  Send your first blast
                </ButtonLink>
              ) : undefined
            }
          >
            Blasts your organization sends, from this portal or through the API, appear here.
          </EmptyState>
        )}
        {loaded !== undefined && loaded.blasts.length > 0 && (
          <>
            <BlastTable blasts={loaded.blasts} />
            {moreError !== undefined && (
              <div className="border-t border-border p-4 sm:px-5">
                <Alert tone="error" title={moreError} />
              </div>
            )}
          </>
        )}
      </Card>
    </div>
  );
}

const th = 'px-4 py-2.5 text-xs font-medium text-text-muted first:pl-5 last:pr-5';
const td = 'md:px-4 md:py-3 md:first:pl-5 md:last:pr-5';

/** A table from 768 px, compact cards below (AGENTS.md §8.8). The blast ID links the whole row. */
function BlastTable({ blasts }: { blasts: BlastSummary[] }) {
  return (
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Blasts, newest first</caption>
      <thead className="hidden border-b border-border bg-surface-subtle md:table-header-group">
        <tr>
          <th scope="col" className={th}>
            Blast
          </th>
          <th scope="col" className={th}>
            Status
          </th>
          <th scope="col" className={`${th} text-right`}>
            Recipients
          </th>
          <th scope="col" className={`${th} hidden xl:table-cell`}>
            Source
          </th>
          <th scope="col" className={th}>
            Submitted
          </th>
        </tr>
      </thead>
      <tbody>
        {blasts.map((b) => (
          <tr
            key={b.id}
            className="relative grid grid-cols-2 gap-x-3 gap-y-1 border-t border-border px-4 py-3 transition-colors first:border-t-0 hover:bg-surface-subtle md:table-row md:p-0"
          >
            <td className={`min-w-0 ${td}`}>
              <p className="font-medium text-text">{b.sender_id}</p>
              <Link
                to={`/blasts/${b.id}`}
                className="block truncate font-mono text-xs text-text-muted after:absolute after:inset-0 hover:text-primary hover:underline md:max-w-56"
              >
                {b.id}
              </Link>
            </td>
            <td className={`self-start justify-self-end ${td}`}>
              <BlastStatusBadge status={b.status} />
            </td>
            <td className={`text-text-muted tabular-nums md:text-right md:text-text ${td}`}>
              <span className="sr-only md:hidden">Recipients </span>
              {b.recipient_count.toLocaleString('en-PH')}
            </td>
            <td className={`hidden text-text-muted xl:table-cell ${td}`}>
              {b.channel === 'api' ? 'API' : 'Portal'}
            </td>
            <td
              className={`justify-self-end text-xs whitespace-nowrap text-text-muted tabular-nums md:text-sm ${td}`}
            >
              {formatDateTime(b.accepted_at, 'short')}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
