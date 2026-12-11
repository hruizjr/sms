import { Alert, Badge, Button, Card, EmptyState, PageHeader, Skeleton } from '@sms/ui';
import { Link } from '@sms/ui/router';
import { useEffect, useState } from 'react';
import type { SenderIdQueueEntry } from '../../lib/api/client';
import { ORGANIZATION_STATUS_LABELS, formatDateTime, hasPermission } from '../../lib/format';
import { isProblem, problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import { organizationPath } from '../organizations/OrganizationsPage';
import { STATUS_TONES } from '../organizations/status';
import { DECISIONS, DecisionDialog } from './DecisionDialog';
import { statusLabel } from './senderIds';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | {
      status: 'ready';
      entries: SenderIdQueueEntry[];
      next: string | undefined;
      more: boolean;
    };

type Deciding = { entry: SenderIdQueueEntry; decision: 'approve' | 'reject' };

/**
 * The sender ID review queue (sender_ids:read; G8-25, DG-10.5): pending requests of every organization,
 * oldest first, read with the read-only reviewer role. Each entry shows the conflict indicator (DG-10.7):
 * other organizations holding or requesting the same sender ID under the comparison rule. Approving or
 * rejecting needs sender_ids:approve, fresh MFA and a reason. Reading the queue is recorded in the
 * platform audit.
 */
export function SenderIdQueuePage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'sender_ids:read');
  const canDecide = hasPermission(session, 'sender_ids:approve');
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [attempt, setAttempt] = useState(0);
  const [deciding, setDeciding] = useState<Deciding | undefined>(undefined);
  const [done, setDone] = useState<string | undefined>(undefined);
  const [stale, setStale] = useState(false);

  useEffect(() => {
    document.title = 'Admin · Sender ID requests';
  }, []);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.listSenderIdQueue(cursor).then(
      (page) => {
        if (!active) return;
        setLoad((current) => ({
          status: 'ready',
          entries:
            cursor !== undefined && current.status === 'ready'
              ? [...current.entries, ...page.data]
              : page.data,
          next: page.next_cursor,
          more: false,
        }));
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            message: problemMessage(error, 'The review queue could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, cursor, attempt, canRead]);

  function reload() {
    setLoad({ status: 'loading' });
    setCursor(undefined);
    setAttempt((n) => n + 1);
  }

  if (!canRead) {
    return (
      <div className="space-y-6">
        <PageHeader title="Sender ID requests" />
        <Alert tone="info" title="Not available for your role">
          Your role cannot see sender IDs.
        </Alert>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Sender ID requests"
        description="Pending requests of every organization, oldest first. Reading this queue is recorded in the platform audit."
        actions={
          <Button
            variant="secondary"
            onClick={() => {
              setDone(undefined);
              setStale(false);
              reload();
            }}
          >
            Refresh
          </Button>
        }
      />
      {done !== undefined && (
        <div aria-live="polite">
          <Alert tone="success" title={done} />
        </div>
      )}
      {stale && (
        <Alert tone="warning" title="The request changed meanwhile">
          It is no longer pending: the customer withdrew it or another administrator decided it. The
          queue was reloaded.
        </Alert>
      )}

      {load.status === 'loading' && <Skeleton lines={4} label="Loading the review queue…" />}
      {load.status === 'error' && (
        <Alert
          tone="error"
          title="Not loaded"
          action={
            <Button variant="secondary" size="sm" onClick={reload}>
              Try again
            </Button>
          }
        >
          {load.message}
        </Alert>
      )}
      {load.status === 'ready' && load.entries.length === 0 && (
        <Card padding="none">
          <EmptyState icon="check" title="No pending requests" bare>
            Every sender ID request has been decided.
          </EmptyState>
        </Card>
      )}
      {load.status === 'ready' && load.entries.length > 0 && (
        <ul className="space-y-4" aria-label="Pending sender ID requests">
          {load.entries.map((entry) => (
            <li key={entry.request_id}>
              <QueueEntry
                entry={entry}
                canDecide={canDecide}
                onDecide={(decision) => {
                  setDone(undefined);
                  setStale(false);
                  setDeciding({ entry, decision });
                }}
              />
            </li>
          ))}
        </ul>
      )}
      {load.status === 'ready' && load.next !== undefined && (
        <div className="text-center">
          <Button
            variant="secondary"
            loading={load.more}
            onClick={() => {
              setLoad({ ...load, more: true });
              setCursor(load.next);
            }}
          >
            Show more
          </Button>
        </div>
      )}

      <DecisionDialog
        key={deciding === undefined ? 'none' : `${deciding.entry.request_id}-${deciding.decision}`}
        decision={deciding?.decision}
        senderId={deciding?.entry.sender_id ?? ''}
        onClose={() => {
          setDeciding(undefined);
        }}
        send={async (reason, fields) => {
          if (deciding === undefined) return;
          const { entry, decision } = deciding;
          await api.decideSenderIdRequest(
            entry.organization_id,
            entry.request_id,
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
          setDeciding(undefined);
          setDone(DECISIONS[decision].done(entry.sender_id));
          setLoad((current) =>
            current.status === 'ready'
              ? {
                  ...current,
                  entries: current.entries.filter((e) => e.request_id !== entry.request_id),
                }
              : current,
          );
        }}
        onError={(error) => {
          if (isProblem(error, 'invalid-state') || isProblem(error, 'not-found')) {
            setDeciding(undefined);
            setStale(true);
            reload();
          }
        }}
      />
    </div>
  );
}

function QueueEntry({
  entry,
  canDecide,
  onDecide,
}: {
  entry: SenderIdQueueEntry;
  canDecide: boolean;
  onDecide: (decision: 'approve' | 'reject') => void;
}) {
  const current =
    entry.current_status === undefined ? undefined : statusLabel(entry.current_status);
  return (
    <Card>
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 space-y-1">
          <h2 className="font-mono text-lg font-semibold break-all text-text">{entry.sender_id}</h2>
          <p className="text-sm">
            <Link
              to={organizationPath(entry.organization_id)}
              className="font-medium break-words text-primary hover:underline"
            >
              {entry.organization_name}
            </Link>{' '}
            <Badge tone={STATUS_TONES[entry.organization_status]}>
              <span className="sr-only">Organization status: </span>
              {ORGANIZATION_STATUS_LABELS[entry.organization_status]}
            </Badge>
          </p>
          <p className="text-xs text-text-muted tabular-nums">
            Requested {formatDateTime(entry.requested_at)}
          </p>
        </div>
        {canDecide && (
          <div className="flex shrink-0 gap-2">
            <Button
              size="sm"
              aria-label={`Approve ${entry.sender_id} for ${entry.organization_name}`}
              onClick={() => {
                onDecide('approve');
              }}
            >
              Approve
            </Button>
            <Button
              size="sm"
              variant="danger-secondary"
              aria-label={`Reject ${entry.sender_id} for ${entry.organization_name}`}
              onClick={() => {
                onDecide('reject');
              }}
            >
              Reject
            </Button>
          </div>
        )}
      </div>
      <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
        <div className="sm:col-span-2">
          <dt className="text-xs text-text-muted">Purpose (from the customer)</dt>
          <dd className="break-words text-text">{entry.purpose}</dd>
        </div>
        {entry.customer_reference !== undefined && (
          <div>
            <dt className="text-xs text-text-muted">Customer’s reference</dt>
            <dd className="break-words text-text">{entry.customer_reference}</dd>
          </div>
        )}
        {current !== undefined && (
          <div>
            <dt className="text-xs text-text-muted">This organization’s current status</dt>
            <dd>
              <Badge tone={current.tone} icon={current.icon}>
                {current.label}
              </Badge>
            </dd>
          </div>
        )}
      </dl>
      {entry.conflicts.length > 0 && (
        <div className="mt-4">
          <Alert tone="warning" title="Other organizations use this sender ID">
            <ul className="mt-1 space-y-1">
              {entry.conflicts.map((c) => (
                <li key={`${c.organization_id}-${c.sender_id}`} className="break-words">
                  <Link
                    to={organizationPath(c.organization_id)}
                    className="font-medium text-primary hover:underline"
                  >
                    {c.organization_name}
                  </Link>
                  : <span className="font-mono">{c.sender_id}</span>, {statusLabel(c.status).label}
                </li>
              ))}
            </ul>
            <p className="mt-2">
              Only one organization may hold a sender ID: approving fails while another organization
              holds it.
            </p>
          </Alert>
        </div>
      )}
    </Card>
  );
}
