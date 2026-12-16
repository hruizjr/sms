import {
  Alert,
  Badge,
  Button,
  Card,
  Dialog,
  EmptyState,
  Icon,
  PageHeader,
  Skeleton,
} from '@sms/ui';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ApiError,
  NetworkError,
  type SenderIdRequest,
  type SenderIdStatus,
} from '../../lib/api/client';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { formatDateTime } from '../messages/status';
import { RequestSenderIdDialog } from './RequestSenderIdDialog';
import { requestStatus, senderIdErrorMessage, senderIdStatus } from './senderIds';

const PAGE_SIZE = 25;

type State =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | {
      status: 'loaded';
      senderIds: SenderIdStatus[];
      requests: SenderIdRequest[];
      nextCursor: string | undefined;
    };

function loadError(error: unknown): string {
  return error instanceof NetworkError
    ? 'The server could not be reached. Check your connection and try again.'
    : 'Sender IDs could not be loaded. Try again.';
}

/**
 * The organization's sender IDs and its requests for new ones (Phase 4 Group 8, pull request 8.5a; G8-63, G8-65,
 * G8-70). Every role sees them; owners request a sender ID and withdraw pending requests. A platform operator
 * approves, rejects, suspends, reinstates or revokes; the reason written for the customer is shown here, never the
 * operator's identity. A sender ID held under a sharing authorization is marked "Shared (authorized)" (pull request
 * 8.5b, TD-17); the other organizations are never named. Only approved sender IDs are offered when sending.
 */
export function SenderIdsPage() {
  const session = useSignedInSession();
  const { api } = useSession();
  const [state, setState] = useState<State>({ status: 'loading' });
  const [reload, setReload] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreError, setMoreError] = useState<string | undefined>(undefined);
  const [requesting, setRequesting] = useState(false);
  const [withdrawing, setWithdrawing] = useState<SenderIdRequest | undefined>(undefined);
  const [notice, setNotice] = useState<string | undefined>(undefined);
  const canRequest = hasPermission(session, 'sender_ids:request');

  useEffect(() => {
    document.title = 'Sender IDs · Client Portal';
  }, []);

  useEffect(() => {
    let active = true;
    Promise.all([api.listSenderIdStatuses(), api.listSenderIdRequests({ limit: PAGE_SIZE })]).then(
      ([senderIds, page]) => {
        if (active) {
          setState({
            status: 'loaded',
            senderIds,
            requests: page.data,
            nextCursor: page.next_cursor,
          });
        }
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
      const page = await api.listSenderIdRequests({ limit: PAGE_SIZE, cursor });
      setState((current) =>
        current.status === 'loaded'
          ? {
              ...current,
              requests: [...current.requests, ...page.data],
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
        title="Sender IDs"
        description="The names your recipients see as the sender of your messages. Each one is reviewed by the platform before you can send with it."
        actions={
          state.status !== 'loading' ? (
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" size="sm" onClick={refresh}>
                <Icon name="refresh" className="size-4" />
                Refresh
              </Button>
              {canRequest && (
                <Button
                  size="sm"
                  onClick={() => {
                    setNotice(undefined);
                    setRequesting(true);
                  }}
                >
                  <Icon name="plus" className="size-4" />
                  Request a sender ID
                </Button>
              )}
            </div>
          ) : undefined
        }
      />
      {notice !== undefined && (
        <div className="mb-6" aria-live="polite">
          <Alert tone="success" title={notice} />
        </div>
      )}
      {state.status === 'loading' ? (
        <Skeleton lines={6} label="Loading sender IDs…" />
      ) : state.status === 'error' ? (
        <Alert
          tone="error"
          title="Sender IDs could not be loaded"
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
          <SenderIdTable senderIds={state.senderIds} />
          <RequestTable
            requests={state.requests}
            nextCursor={state.nextCursor}
            loadingMore={loadingMore}
            moreError={moreError}
            canWithdraw={canRequest}
            onWithdraw={setWithdrawing}
            onLoadMore={(cursor) => {
              void loadMore(cursor);
            }}
          />
          {!canRequest && (
            <p className="text-sm text-text-muted">
              Only owners of your organization can request sender IDs.
            </p>
          )}
        </div>
      )}
      <RequestSenderIdDialog
        open={requesting}
        onClose={() => {
          setRequesting(false);
        }}
        onRequested={(created) => {
          setRequesting(false);
          setNotice(`Your request for ${created.sender_id} was sent for review.`);
          refresh();
        }}
      />
      <WithdrawDialog
        request={withdrawing}
        onClose={() => {
          setWithdrawing(undefined);
        }}
        onWithdrawn={(withdrawn) => {
          setWithdrawing(undefined);
          setNotice(`Your request for ${withdrawn.sender_id} was withdrawn.`);
          refresh();
        }}
      />
    </div>
  );
}

function SenderIdTable({ senderIds }: { senderIds: SenderIdStatus[] }) {
  return (
    <Card
      heading="Your sender IDs"
      description="Approved sender IDs can be chosen when you send a message or a blast."
      padding="none"
    >
      {senderIds.length === 0 ? (
        <EmptyState icon="user" title="No sender IDs yet" bare>
          Approved sender IDs appear here.
        </EmptyState>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-xl text-left text-sm">
            <caption className="sr-only">Your organization’s sender IDs</caption>
            <thead className="border-b border-border bg-surface-subtle text-xs text-text-muted">
              <tr>
                <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pl-5">
                  Sender ID
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Status
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Since
                </th>
                <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pr-5">
                  Note from the platform
                </th>
              </tr>
            </thead>
            <tbody>
              {senderIds.map((s) => {
                const status = senderIdStatus(s.status);
                return (
                  <tr key={s.sender_id} className="border-t border-border first:border-t-0">
                    <td className="py-2.5 pr-4 pl-4 font-mono text-text sm:pl-5">{s.sender_id}</td>
                    <td className="px-4 py-2.5">
                      <Badge tone={status.tone} icon={status.icon}>
                        {status.label}
                      </Badge>
                      {status.description !== '' && (
                        <span className="sr-only">: {status.description}</span>
                      )}
                      {s.shared && (
                        <div className="mt-1 text-xs text-text-muted">
                          <Badge tone="neutral" icon="user">
                            Shared (authorized)
                          </Badge>
                          <span className="mt-1 block">
                            {s.authorized_until !== undefined
                              ? `Used under a sharing authorization until ${formatDateTime(s.authorized_until, 'short')}.`
                              : 'Used under a sharing authorization.'}
                          </span>
                        </div>
                      )}
                      {s.status === 'approved' && !s.dispatchable && (
                        <p className="mt-1 text-xs text-text-muted">
                          Not usable now: its authorization has ended.
                        </p>
                      )}
                    </td>
                    <td className="px-4 py-2.5 whitespace-nowrap text-text-muted tabular-nums">
                      {formatDateTime(s.status_changed_at, 'short')}
                    </td>
                    <td className="py-2.5 pr-4 pl-4 text-text sm:pr-5">
                      {s.customer_reason ?? <span className="text-text-muted">—</span>}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

function RequestTable({
  requests,
  nextCursor,
  loadingMore,
  moreError,
  canWithdraw,
  onWithdraw,
  onLoadMore,
}: {
  requests: SenderIdRequest[];
  nextCursor: string | undefined;
  loadingMore: boolean;
  moreError: string | undefined;
  canWithdraw: boolean;
  onWithdraw: (request: SenderIdRequest) => void;
  onLoadMore: (cursor: string) => void;
}) {
  return (
    <Card
      heading="Requests"
      description="Your organization’s requests, newest first. At most 10 can be pending at a time."
      padding="none"
      footer={
        requests.length > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p aria-live="polite">
              Showing <span className="font-medium text-text tabular-nums">{requests.length}</span>{' '}
              {requests.length === 1 ? 'request' : 'requests'}
              {nextCursor !== undefined && ' · more available'}
              <span className="hidden sm:inline"> · times in Philippine Time (PHT)</span>
            </p>
            {nextCursor !== undefined && (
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
          <Alert tone="error" title="More requests could not be loaded">
            {moreError}
          </Alert>
        </div>
      )}
      {requests.length === 0 ? (
        <EmptyState icon="user" title="No requests yet" bare>
          Requests for new sender IDs and the platform’s decisions appear here.
        </EmptyState>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-2xl text-left text-sm">
            <caption className="sr-only">Sender ID requests, newest first, Philippine Time</caption>
            <thead className="border-b border-border bg-surface-subtle text-xs text-text-muted">
              <tr>
                <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pl-5">
                  Requested
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Sender ID
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Purpose
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Status
                </th>
                <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pr-5">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {requests.map((q) => {
                const status = requestStatus(q.status);
                return (
                  <tr key={q.id} className="border-t border-border align-top first:border-t-0">
                    <td className="py-2.5 pr-4 pl-4 whitespace-nowrap text-text-muted tabular-nums sm:pl-5">
                      {formatDateTime(q.created_at, 'short')}
                    </td>
                    <td className="px-4 py-2.5 font-mono text-text">{q.sender_id}</td>
                    <td className="px-4 py-2.5 text-text">
                      <p className="break-words">{q.purpose}</p>
                      {q.customer_reference !== undefined && (
                        <p className="mt-1 text-xs text-text-muted">
                          Your reference: {q.customer_reference}
                        </p>
                      )}
                    </td>
                    <td className="px-4 py-2.5">
                      <Badge tone={status.tone}>{status.label}</Badge>
                      {q.decided_at !== undefined && (
                        <p className="mt-1 text-xs whitespace-nowrap text-text-muted tabular-nums">
                          {formatDateTime(q.decided_at, 'short')}
                        </p>
                      )}
                      {q.customer_reason !== undefined && (
                        <p className="mt-1 text-xs text-text">{q.customer_reason}</p>
                      )}
                    </td>
                    <td className="py-2.5 pr-4 pl-4 text-right sm:pr-5">
                      {canWithdraw && q.status === 'pending' && (
                        <Button
                          variant="secondary"
                          size="sm"
                          aria-label={`Withdraw the request for ${q.sender_id}`}
                          onClick={() => {
                            onWithdraw(q);
                          }}
                        >
                          Withdraw
                        </Button>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

/** Confirmation before withdrawing a pending request. */
function WithdrawDialog({
  request,
  onClose,
  onWithdrawn,
}: {
  request: SenderIdRequest | undefined;
  onClose: () => void;
  onWithdrawn: (request: SenderIdRequest) => void;
}) {
  const { api } = useSession();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const inFlight = useRef(false);
  const [shownFor, setShownFor] = useState<string | undefined>(undefined);
  if (shownFor !== request?.id) {
    setShownFor(request?.id);
    setFailure(undefined);
  }

  async function withdraw(target: SenderIdRequest) {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setFailure(undefined);
    try {
      await api.withdrawSenderIdRequest(target.id);
      onWithdrawn(target);
    } catch (error: unknown) {
      if (!(error instanceof ApiError && error.status === 401)) {
        setFailure(senderIdErrorMessage(error, 'The request could not be withdrawn. Try again.'));
      }
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog
      open={request !== undefined}
      onClose={onClose}
      dismissible={!busy}
      title="Withdraw this request?"
      description="The platform will no longer review it. You can request the sender ID again later."
      footer={
        request !== undefined && (
          <>
            <Button variant="secondary" disabled={busy} onClick={onClose}>
              Cancel
            </Button>
            <Button variant="danger" loading={busy} onClick={() => void withdraw(request)}>
              {busy ? 'Withdrawing…' : 'Withdraw request'}
            </Button>
          </>
        )
      }
    >
      {request !== undefined && (
        <div className="space-y-3">
          {failure !== undefined && <Alert tone="error" title={failure} />}
          <p className="rounded-control border border-border bg-surface-subtle px-3 py-2 font-mono text-sm text-text">
            {request.sender_id}
          </p>
        </div>
      )}
    </Dialog>
  );
}
