import { Alert, Badge, Button, Card, EmptyState, PageHeader, Skeleton } from '@sms/ui';
import { Link } from '@sms/ui/router';
import { useEffect, useState } from 'react';
import type { SenderIdSharingAuthorization } from '../../lib/api/client';
import { formatDateTime, hasPermission } from '../../lib/format';
import { problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import { organizationPath } from '../organizations/OrganizationsPage';
import { statusLabel } from './senderIds';
import { operationLabel, operationStateLabel, sharingStateLabel } from './sharing';
import { AbandonSharingDialog, EndSharingDialog, SharingTermsDialog } from './SharingDialogs';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; authorizations: SenderIdSharingAuthorization[] };

type Acting =
  | { action: 'record' }
  | { action: 'renew' | 'end' | 'abandon'; authorization: SenderIdSharingAuthorization };

/**
 * Sender ID sharing authorizations (Phase 4 Group 8, pull request 8.5b; G8-69, G8-79, TD-3, TD-17). One
 * organization holds a sender ID by default; a Super Admin records a documented authorization, with the
 * carrier or partner approval, for several organizations to hold it. Every change runs as a registry
 * operation of single-organization steps; steps the request does not finish continue in the background, so
 * each authorization shows its operations' progress. Reading needs sender_ids:read; changes need
 * sender_ids:authorize_sharing (Super Admin), fresh MFA and a reason.
 */
export function SenderIdSharingPage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'sender_ids:read');
  const canManage = hasPermission(session, 'sender_ids:authorize_sharing');
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [acting, setActing] = useState<Acting | undefined>(undefined);
  const [done, setDone] = useState<string | undefined>(undefined);

  useEffect(() => {
    document.title = 'Admin · Sender ID sharing';
  }, []);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.listSenderIdSharing().then(
      (authorizations) => {
        if (active) setLoad({ status: 'ready', authorizations });
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            message: problemMessage(error, 'The sharing authorizations could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, attempt, canRead]);

  function reload() {
    setLoad({ status: 'loading' });
    setAttempt((n) => n + 1);
  }

  function finished(message: string) {
    setActing(undefined);
    setDone(message);
    reload();
  }

  if (!canRead) {
    return (
      <div className="space-y-6">
        <PageHeader title="Sender ID sharing" />
        <Alert tone="info" title="Not available for your role">
          Your role cannot see sender IDs.
        </Alert>
      </div>
    );
  }

  const authorization =
    acting !== undefined && acting.action !== 'record' ? acting.authorization : undefined;
  return (
    <div className="space-y-6">
      <PageHeader
        title="Sender ID sharing"
        description="Documented authorizations for several organizations to hold one sender ID, newest first."
        actions={
          <div className="flex flex-wrap gap-2">
            <Button
              variant="secondary"
              onClick={() => {
                setDone(undefined);
                reload();
              }}
            >
              Refresh
            </Button>
            {canManage && (
              <Button
                onClick={() => {
                  setDone(undefined);
                  setActing({ action: 'record' });
                }}
              >
                Record authorization
              </Button>
            )}
          </div>
        }
      />
      {done !== undefined && (
        <div aria-live="polite">
          <Alert tone="success" title={done} />
        </div>
      )}
      {load.status === 'loading' && <Skeleton lines={4} label="Loading sharing authorizations…" />}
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
      {load.status === 'ready' && load.authorizations.length === 0 && (
        <Card padding="none">
          <EmptyState icon="users" title="No sharing authorizations" bare>
            Every sender ID is held by one organization.
          </EmptyState>
        </Card>
      )}
      {load.status === 'ready' && load.authorizations.length > 0 && (
        <ul className="space-y-4" aria-label="Sharing authorizations">
          {load.authorizations.map((a) => (
            <li key={a.id}>
              <AuthorizationCard
                authorization={a}
                canManage={canManage}
                onAct={(action) => {
                  setDone(undefined);
                  setActing({ action, authorization: a });
                }}
              />
            </li>
          ))}
        </ul>
      )}

      {acting?.action === 'record' && (
        <SharingTermsDialog
          mode="record"
          open
          onClose={() => {
            setActing(undefined);
          }}
          onDone={finished}
        />
      )}
      {acting?.action === 'renew' && (
        <SharingTermsDialog
          key={acting.authorization.id}
          mode="renew"
          authorization={acting.authorization}
          open
          onClose={() => {
            setActing(undefined);
          }}
          onDone={finished}
        />
      )}
      <EndSharingDialog
        key={`end-${authorization?.id ?? 'none'}`}
        authorization={acting?.action === 'end' ? authorization : undefined}
        onClose={() => {
          setActing(undefined);
        }}
        onDone={finished}
      />
      <AbandonSharingDialog
        authorization={acting?.action === 'abandon' ? authorization : undefined}
        onClose={() => {
          setActing(undefined);
        }}
        onDone={finished}
      />
    </div>
  );
}

function AuthorizationCard({
  authorization: a,
  canManage,
  onAct,
}: {
  authorization: SenderIdSharingAuthorization;
  canManage: boolean;
  onAct: (action: 'renew' | 'end' | 'abandon') => void;
}) {
  const state = sharingStateLabel(a.state);
  const inProgress = a.operations.some((o) => o.state === 'in_progress');
  return (
    <Card>
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 space-y-1">
          <h2 className="font-mono text-lg font-semibold break-all text-text">
            {a.comparison_key}
          </h2>
          <p className="flex flex-wrap items-center gap-2 text-sm">
            <Badge tone={state.tone} icon={state.icon}>
              {state.label}
            </Badge>
            <span className="text-xs text-text-muted tabular-nums">
              Recorded {formatDateTime(a.created_at)}
              {a.terms.expires_at !== undefined && ` · ends ${formatDateTime(a.terms.expires_at)}`}
            </span>
          </p>
        </div>
        {canManage && (
          <div className="flex shrink-0 flex-wrap gap-2">
            {a.state === 'active' && !inProgress && (
              <>
                <Button
                  size="sm"
                  variant="secondary"
                  aria-label={`Renew the terms of ${a.comparison_key}`}
                  onClick={() => {
                    onAct('renew');
                  }}
                >
                  Renew terms
                </Button>
                <Button
                  size="sm"
                  variant="danger-secondary"
                  aria-label={`End the sharing of ${a.comparison_key}`}
                  onClick={() => {
                    onAct('end');
                  }}
                >
                  End
                </Button>
              </>
            )}
            {inProgress && (
              <Button
                size="sm"
                variant="danger-secondary"
                aria-label={`Abandon the operation of ${a.comparison_key}`}
                onClick={() => {
                  onAct('abandon');
                }}
              >
                Abandon operation
              </Button>
            )}
          </div>
        )}
      </div>
      <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-xs text-text-muted">Document</dt>
          <dd className="break-words text-text">
            {a.terms.document_reference} ({a.terms.document_date}): {a.terms.document_description}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-text-muted">Approval</dt>
          <dd className="break-words text-text">
            {a.terms.approval_party}, {a.terms.approval_reference} ({a.terms.approval_date})
          </dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-xs text-text-muted">Note for the organizations</dt>
          <dd className="break-words text-text">{a.terms.customer_note}</dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-xs text-text-muted">Members</dt>
          <dd>
            <ul className="flex flex-wrap gap-x-3 gap-y-1">
              {a.members.map((m) => (
                <li key={m.organization_id}>
                  <Link
                    to={organizationPath(m.organization_id)}
                    className="font-medium break-words text-primary hover:underline"
                  >
                    {m.organization_name}
                  </Link>
                </li>
              ))}
            </ul>
          </dd>
        </div>
      </dl>
      {a.holders.length > 0 && (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-md text-left text-sm">
            <caption className="sr-only">Holders of {a.comparison_key}</caption>
            <thead className="border-b border-border text-xs text-text-muted">
              <tr>
                <th scope="col" className="py-2 pr-3 font-medium">
                  Holder
                </th>
                <th scope="col" className="px-3 py-2 font-medium">
                  Status
                </th>
                <th scope="col" className="px-3 py-2 font-medium">
                  Holding
                </th>
                <th scope="col" className="py-2 pl-3 font-medium">
                  Until
                </th>
              </tr>
            </thead>
            <tbody>
              {a.holders.map((h) => {
                const st = statusLabel(h.status);
                return (
                  <tr key={h.organization_id} className="border-t border-border first:border-t-0">
                    <td className="py-2 pr-3 break-words text-text">
                      {h.organization_name}{' '}
                      <span className="font-mono text-text-muted">{h.sender_id}</span>
                    </td>
                    <td className="px-3 py-2">
                      <Badge tone={st.tone} icon={st.icon}>
                        {st.label}
                      </Badge>
                    </td>
                    <td className="px-3 py-2 text-text-muted">
                      {h.shared ? 'Shared' : 'Exclusive'}
                    </td>
                    <td className="py-2 pl-3 whitespace-nowrap text-text-muted tabular-nums">
                      {h.authorized_until === undefined ? '—' : formatDateTime(h.authorized_until)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {a.operations.length > 0 && (
        <div className="mt-4">
          <h3 className="text-xs font-medium text-text-muted">Operations</h3>
          <ul className="mt-1 space-y-1 text-sm">
            {a.operations.map((o) => (
              <li key={o.id} className="flex flex-wrap gap-x-2 text-text">
                <span className="font-medium">{operationLabel(o.kind)}</span>
                <span>
                  {operationStateLabel(o.state)} · {o.steps_completed} of {o.steps} steps
                </span>
                <span className="text-text-muted tabular-nums">
                  {o.actor_type === 'system' ? 'System' : 'Administrator'} ·{' '}
                  {formatDateTime(o.created_at)}
                </span>
              </li>
            ))}
          </ul>
          {inProgress && (
            <p className="mt-2 text-xs text-text-muted">
              Steps continue in the background; refresh to see progress. An operation without
              progress for an hour raises an alert.
            </p>
          )}
        </div>
      )}
    </Card>
  );
}
