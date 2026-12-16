import { Alert, Badge, Button, Card, Skeleton } from '@sms/ui';
import { useState } from 'react';
import type {
  OrganizationSenderId,
  OrganizationSenderIdRequest,
  OrganizationSenderIds,
  SenderIdLifecycleEvent,
} from '../../lib/api/client';
import { formatDateTime } from '../../lib/format';
import { isProblem, problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { DECISIONS, DecisionDialog, type Decision } from './DecisionDialog';
import { actorText, eventLabel, requestStatusLabel, statusActions, statusLabel } from './senderIds';

type Load =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; data: OrganizationSenderIds };

type Deciding = { decision: Decision; senderId: string; requestId?: string };

const ACTION_LABELS: Record<'suspend' | 'reinstate' | 'revoke', string> = {
  suspend: 'Suspend',
  reinstate: 'Reinstate',
  revoke: 'Revoke',
};

/**
 * One organization's sender IDs (sender_ids:read; G8-62 to G8-71): what it holds, its latest requests and
 * the lifecycle history, which names no administrator (that is in the platform audit). Reading them is
 * recorded in the platform audit, so they load only when asked for. With sender_ids:approve an
 * administrator decides pending requests and suspends, reinstates or revokes held sender IDs, each with
 * fresh MFA and a reason.
 */
export function OrganizationSenderIdsSection({
  organizationId,
  canDecide,
}: {
  organizationId: string;
  canDecide: boolean;
}) {
  const { api } = useSession();
  const [load, setLoad] = useState<Load>({ status: 'idle' });
  const [deciding, setDeciding] = useState<Deciding | undefined>(undefined);
  const [done, setDone] = useState<string | undefined>(undefined);
  const [stale, setStale] = useState(false);

  function fetchSenderIds() {
    setLoad({ status: 'loading' });
    api.getOrganizationSenderIds(organizationId).then(
      (data) => {
        setLoad({ status: 'ready', data });
      },
      (error: unknown) => {
        setLoad({
          status: 'error',
          message: problemMessage(error, 'The sender IDs could not be loaded.'),
        });
      },
    );
  }

  function decide(next: Deciding) {
    setDone(undefined);
    setStale(false);
    setDeciding(next);
  }

  return (
    <Card
      heading="Sender IDs"
      description="Held sender IDs, the latest requests and the history. Viewing them is recorded in the platform audit."
      actions={
        load.status === 'ready' ? (
          <Button variant="secondary" size="sm" onClick={fetchSenderIds}>
            Refresh
          </Button>
        ) : undefined
      }
    >
      {load.status === 'idle' && (
        <Button variant="secondary" onClick={fetchSenderIds}>
          Show sender IDs
        </Button>
      )}
      {load.status === 'loading' && <Skeleton lines={3} label="Loading sender IDs…" />}
      {load.status === 'error' && (
        <Alert
          tone="error"
          title="Not loaded"
          action={
            <Button variant="secondary" size="sm" onClick={fetchSenderIds}>
              Try again
            </Button>
          }
        >
          {load.message}
        </Alert>
      )}
      {load.status === 'ready' && (
        <div className="space-y-6">
          {done !== undefined && (
            <div aria-live="polite">
              <Alert tone="success" title={done} />
            </div>
          )}
          {stale && (
            <Alert tone="warning" title="It changed meanwhile">
              The status no longer allows this action. The current state is shown; try again if a
              change is still needed.
            </Alert>
          )}
          <HeldSenderIds
            senderIds={load.data.sender_ids}
            canDecide={canDecide}
            onDecide={(decision, senderId) => {
              decide({ decision, senderId });
            }}
          />
          <Requests
            requests={load.data.requests}
            canDecide={canDecide}
            onDecide={(decision, request) => {
              decide({ decision, senderId: request.sender_id, requestId: request.id });
            }}
          />
          <History events={load.data.history} />
        </div>
      )}

      <DecisionDialog
        key={
          deciding === undefined
            ? 'none'
            : `${deciding.decision}-${deciding.requestId ?? deciding.senderId}`
        }
        decision={deciding?.decision}
        senderId={deciding?.senderId ?? ''}
        onClose={() => {
          setDeciding(undefined);
        }}
        send={async (reason, fields) => {
          if (deciding === undefined) return;
          const { decision, senderId, requestId } = deciding;
          if (decision === 'approve' || decision === 'reject') {
            await api.decideSenderIdRequest(
              organizationId,
              requestId ?? '',
              decision === 'approve'
                ? {
                    action: 'approve',
                    reason,
                    provisioningReference: fields.provisioningReference,
                    ...(fields.customerReason === undefined
                      ? {}
                      : { customerReason: fields.customerReason }),
                  }
                : { action: 'reject', reason, customerReason: fields.customerReason ?? '' },
            );
          } else {
            await api.changeSenderIdStatus(
              organizationId,
              decision,
              senderId,
              reason,
              fields.customerReason,
            );
          }
          setDeciding(undefined);
          setDone(DECISIONS[decision].done(senderId));
          fetchSenderIds();
        }}
        onError={(error) => {
          if (isProblem(error, 'invalid-state') || isProblem(error, 'not-found')) {
            setDeciding(undefined);
            setStale(true);
            fetchSenderIds();
          }
        }}
      />
    </Card>
  );
}

function HeldSenderIds({
  senderIds,
  canDecide,
  onDecide,
}: {
  senderIds: OrganizationSenderId[];
  canDecide: boolean;
  onDecide: (decision: 'suspend' | 'reinstate' | 'revoke', senderId: string) => void;
}) {
  return (
    <section aria-labelledby="held-sender-ids">
      <h3 id="held-sender-ids" className="mb-2 text-sm font-semibold text-text">
        Held sender IDs
      </h3>
      {senderIds.length === 0 ? (
        <p className="text-sm text-text-muted">This organization holds no sender ID.</p>
      ) : (
        <div className="overflow-x-auto rounded-control border border-border">
          <table className="w-full min-w-xl text-left text-sm">
            <caption className="sr-only">Held sender IDs</caption>
            <thead className="border-b border-border bg-surface-subtle text-xs text-text-muted">
              <tr>
                <th scope="col" className="py-2 pr-3 pl-4 font-medium">
                  Sender ID
                </th>
                <th scope="col" className="px-3 py-2 font-medium">
                  Status
                </th>
                <th scope="col" className="px-3 py-2 font-medium">
                  Generation
                </th>
                <th scope="col" className="px-3 py-2 font-medium">
                  Since
                </th>
                <th scope="col" className="py-2 pr-4 pl-3 font-medium">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {senderIds.map((s) => {
                const status = statusLabel(s.status);
                return (
                  <tr key={s.sender_id} className="border-t border-border first:border-t-0">
                    <td className="py-2 pr-3 pl-4 font-mono break-all text-text">{s.sender_id}</td>
                    <td className="px-3 py-2">
                      <Badge tone={status.tone} icon={status.icon}>
                        {status.label}
                      </Badge>
                      {s.shared && (
                        <p className="mt-1 text-xs text-text-muted">
                          Shared
                          {s.authorized_until !== undefined &&
                            ` until ${formatDateTime(s.authorized_until)}`}
                        </p>
                      )}
                      {s.status === 'approved' && !s.dispatchable && (
                        <p className="mt-1 text-xs text-text-muted">Not usable now</p>
                      )}
                    </td>
                    <td className="px-3 py-2 text-text-muted tabular-nums">
                      {s.approval_generation}
                    </td>
                    <td className="px-3 py-2 whitespace-nowrap text-text-muted tabular-nums">
                      {formatDateTime(s.status_changed_at)}
                    </td>
                    <td className="py-2 pr-4 pl-3 text-right">
                      {canDecide && (
                        <div className="flex justify-end gap-2">
                          {statusActions(s.status).map((action) => (
                            <Button
                              key={action}
                              size="sm"
                              variant={action === 'reinstate' ? 'secondary' : 'danger-secondary'}
                              aria-label={`${ACTION_LABELS[action]} ${s.sender_id}`}
                              onClick={() => {
                                onDecide(action, s.sender_id);
                              }}
                            >
                              {ACTION_LABELS[action]}
                            </Button>
                          ))}
                        </div>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function Requests({
  requests,
  canDecide,
  onDecide,
}: {
  requests: OrganizationSenderIdRequest[];
  canDecide: boolean;
  onDecide: (decision: 'approve' | 'reject', request: OrganizationSenderIdRequest) => void;
}) {
  return (
    <section aria-labelledby="sender-id-requests">
      <h3 id="sender-id-requests" className="mb-2 text-sm font-semibold text-text">
        Requests (latest 100, newest first)
      </h3>
      {requests.length === 0 ? (
        <p className="text-sm text-text-muted">No requests.</p>
      ) : (
        <ul className="divide-y divide-border rounded-control border border-border">
          {requests.map((q) => {
            const status = requestStatusLabel(q.status);
            return (
              <li
                key={q.id}
                className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-start sm:justify-between"
              >
                <div className="min-w-0 space-y-1 text-sm">
                  <p>
                    <span className="font-mono break-all text-text">{q.sender_id}</span>{' '}
                    <Badge tone={status.tone}>{status.label}</Badge>
                    {q.source === 'fixture' && (
                      <span className="ml-2 text-xs text-text-muted">development fixture</span>
                    )}
                  </p>
                  <p className="break-words text-text">{q.purpose}</p>
                  {q.customer_reference !== undefined && (
                    <p className="text-xs break-words text-text-muted">
                      Customer’s reference: {q.customer_reference}
                    </p>
                  )}
                  {q.customer_reason !== undefined && (
                    <p className="text-xs break-words text-text-muted">
                      Reason given to the customer: {q.customer_reason}
                    </p>
                  )}
                  <p className="text-xs text-text-muted tabular-nums">
                    Requested {formatDateTime(q.created_at)}
                    {q.decided_at !== undefined && ` · decided ${formatDateTime(q.decided_at)}`}
                  </p>
                </div>
                {canDecide && q.status === 'pending' && (
                  <div className="flex shrink-0 gap-2">
                    <Button
                      size="sm"
                      aria-label={`Approve ${q.sender_id}`}
                      onClick={() => {
                        onDecide('approve', q);
                      }}
                    >
                      Approve
                    </Button>
                    <Button
                      size="sm"
                      variant="danger-secondary"
                      aria-label={`Reject ${q.sender_id}`}
                      onClick={() => {
                        onDecide('reject', q);
                      }}
                    >
                      Reject
                    </Button>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

function History({ events }: { events: SenderIdLifecycleEvent[] }) {
  return (
    <section aria-labelledby="sender-id-history">
      <h3 id="sender-id-history" className="mb-2 text-sm font-semibold text-text">
        History (latest 200, newest first)
      </h3>
      {events.length === 0 ? (
        <p className="text-sm text-text-muted">No history.</p>
      ) : (
        <ol className="divide-y divide-border rounded-control border border-border">
          {events.map((e) => (
            <li key={e.id} className="space-y-1 px-4 py-3 text-sm">
              <p className="text-text">
                <span className="font-medium">{eventLabel(e.event)}</span>{' '}
                <span className="font-mono break-all">{e.sender_id}</span>
                {e.approval_generation !== undefined && (
                  <span className="text-text-muted"> · generation {e.approval_generation}</span>
                )}
              </p>
              <p className="text-xs text-text-muted tabular-nums">
                {formatDateTime(e.occurred_at)} · {actorText(e.actor_type, e.source)}
              </p>
              {e.customer_reason !== undefined && (
                <p className="text-xs break-words text-text-muted">
                  Reason given to the customer: {e.customer_reason}
                </p>
              )}
              {e.provisioning_reference !== undefined && (
                <p className="text-xs break-words text-text-muted">
                  M360 provisioning reference:{' '}
                  <span className="font-mono">{e.provisioning_reference}</span>
                </p>
              )}
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
