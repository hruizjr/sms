import { Alert, Badge, Button, Card, EmptyState, PageHeader, SelectField, Skeleton } from '@sms/ui';
import { useEffect, useState, type SyntheticEvent } from 'react';
import type { AuditAction, AuditEvent, AuditFilter, AuditOutcome } from '../../lib/api/client';
import { formatDateTime, hasPermission } from '../../lib/format';
import { problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import {
  AUDIT_ACTIONS,
  AUDIT_ACTION_LABELS,
  AUDIT_OUTCOMES,
  OUTCOME_LABELS,
  OUTCOME_TONES,
  auditActionLabel,
  auditActor,
  detailLines,
} from './labels';
import { PERIODS, PERIOD_LABELS, periodRange, type Period } from './period';
import { RevealSourceAddress, SourceAddressCell, type RevealTarget } from './SourceAddress';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; events: AuditEvent[]; next: string | undefined; more: boolean };

/**
 * The platform administration audit (platform_audit:read: Super Admin; G8-51 to G8-56, DG-4): every
 * administrative action, sign-in and audited read, newest first. Source addresses are masked; a full
 * address needs platform_audit:reveal_source_ip (Super Admin), a justification and fresh MFA (TD-14).
 * Reading the audit is itself recorded, and the server refuses the list if it cannot record it.
 */
export function PlatformAuditPage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'platform_audit:read');
  const canReveal = hasPermission(session, 'platform_audit:reveal_source_ip');
  const [period, setPeriod] = useState<Period | ''>('');
  const [action, setAction] = useState<AuditAction | ''>('');
  const [outcome, setOutcome] = useState<AuditOutcome | ''>('');
  const [filter, setFilter] = useState<AuditFilter>({});
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [revealing, setRevealing] = useState<RevealTarget | undefined>(undefined);

  useEffect(() => {
    document.title = 'Admin · Platform audit';
  }, []);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.listAuditEvents(filter).then(
      (page) => {
        if (!active) return;
        setLoad((previous) => ({
          status: 'ready',
          events:
            filter.cursor !== undefined && previous.status === 'ready'
              ? [...previous.events, ...page.data]
              : page.data,
          next: page.next_cursor,
          more: false,
        }));
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            message: problemMessage(error, 'The platform audit could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, filter, attempt, canRead]);

  if (!canRead) {
    return (
      <div className="space-y-6">
        <PageHeader title="Platform audit" />
        <Alert tone="info" title="Not available for your role">
          Your role cannot see the platform administration audit.
        </Alert>
      </div>
    );
  }

  function onSearch(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    setLoad({ status: 'loading' });
    const next: AuditFilter = period === '' ? {} : periodRange(period);
    if (action !== '') next.action = action;
    if (outcome !== '') next.outcome = outcome;
    setFilter(next);
  }

  const filtered =
    filter.action !== undefined || filter.outcome !== undefined || filter.from !== undefined;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Platform audit"
        description="Every administrative action, sign-in and audited read, newest first. Source addresses are masked. Reading this audit is recorded in it. Times are Philippine time."
      />

      <form
        role="search"
        aria-label="Filter the platform audit"
        noValidate
        onSubmit={onSearch}
        className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 lg:items-end"
      >
        <SelectField
          label="Period"
          name="period"
          value={period}
          onChange={(e) => {
            setPeriod(e.target.value as Period | '');
          }}
        >
          <option value="">Any time</option>
          {PERIODS.map((p) => (
            <option key={p} value={p}>
              {PERIOD_LABELS[p]}
            </option>
          ))}
        </SelectField>
        <SelectField
          label="Action"
          name="action"
          value={action}
          onChange={(e) => {
            setAction(e.target.value as AuditAction | '');
          }}
        >
          <option value="">All actions</option>
          {AUDIT_ACTIONS.map((a) => (
            <option key={a} value={a}>
              {AUDIT_ACTION_LABELS[a]}
            </option>
          ))}
        </SelectField>
        <SelectField
          label="Outcome"
          name="outcome"
          value={outcome}
          onChange={(e) => {
            setOutcome(e.target.value as AuditOutcome | '');
          }}
        >
          <option value="">All outcomes</option>
          {AUDIT_OUTCOMES.map((o) => (
            <option key={o} value={o}>
              {OUTCOME_LABELS[o]}
            </option>
          ))}
        </SelectField>
        <div>
          <Button type="submit" variant="secondary">
            Search
          </Button>
        </div>
      </form>

      <Card padding="none">
        {load.status === 'loading' && (
          <div className="p-5">
            <Skeleton variant="table" lines={3} label="Loading the platform audit…" bare />
          </div>
        )}
        {load.status === 'error' && (
          <div className="p-5">
            <Alert
              tone="error"
              title="Not loaded"
              action={
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    setLoad({ status: 'loading' });
                    setFilter((f) => ({ ...f, cursor: undefined }));
                    setAttempt((n) => n + 1);
                  }}
                >
                  Try again
                </Button>
              }
            >
              {load.message}
            </Alert>
          </div>
        )}
        {load.status === 'ready' && load.events.length === 0 && (
          <EmptyState icon="clock" title={filtered ? 'No matching records' : 'No records'} bare>
            {filtered
              ? 'No audit record matches these filters.'
              : 'The platform administration audit is empty.'}
          </EmptyState>
        )}
        {load.status === 'ready' && load.events.length > 0 && (
          <AuditTable events={load.events} canReveal={canReveal} onReveal={setRevealing} />
        )}
        {load.status === 'ready' && load.next !== undefined && (
          <div className="border-t border-border p-4 text-center">
            <Button
              variant="secondary"
              loading={load.more}
              onClick={() => {
                const cursor = load.next;
                setLoad({ ...load, more: true });
                setFilter((f) => ({ ...f, cursor }));
              }}
            >
              Show more
            </Button>
          </div>
        )}
      </Card>

      <RevealSourceAddress
        target={revealing}
        onClose={() => {
          setRevealing(undefined);
        }}
        reveal={(id, justification) => api.revealAuditSourceIp(id, justification)}
      />
    </div>
  );
}

/** Wide screens: a table; smaller screens: stacked cards. Server strings are rendered as text only. */
function AuditTable({
  events,
  canReveal,
  onReveal,
}: {
  events: AuditEvent[];
  canReveal: boolean;
  onReveal: (target: RevealTarget) => void;
}) {
  return (
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Platform administration audit</caption>
      <thead className="hidden border-b border-border bg-surface-subtle text-xs text-text-muted lg:table-header-group">
        <tr>
          <th scope="col" className="py-2.5 pr-4 pl-5 font-medium">
            Time
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Administrator
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Action
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Reason and details
          </th>
          <th scope="col" className="py-2.5 pr-5 pl-4 font-medium">
            Source
          </th>
        </tr>
      </thead>
      <tbody>
        {events.map((event) => {
          const time = formatDateTime(event.occurred_at);
          const label = auditActionLabel(event.action);
          const actor = auditActor(event);
          const details = detailLines(event.details);
          return (
            <tr
              key={event.id}
              className="grid grid-cols-1 gap-y-2 border-t border-border px-4 py-4 first:border-t-0 sm:px-5 lg:table-row lg:p-0"
            >
              <td className="text-xs text-text-muted tabular-nums lg:py-3 lg:pr-4 lg:pl-5 lg:align-top lg:text-sm lg:whitespace-nowrap">
                {time}
              </td>
              <td className="min-w-0 lg:px-4 lg:py-3 lg:align-top">
                <span className="block break-all">{actor.name}</span>
                {actor.role !== undefined && (
                  <span className="block text-xs text-text-muted">{actor.role}</span>
                )}
              </td>
              <td className="min-w-0 lg:px-4 lg:py-3 lg:align-top">
                <span className="flex flex-wrap items-center gap-2">
                  <span className="font-medium break-words">{label}</span>
                  <Badge tone={OUTCOME_TONES[event.outcome]}>{OUTCOME_LABELS[event.outcome]}</Badge>
                  {event.fresh_mfa && (
                    <Badge tone="neutral" icon="lock">
                      Fresh MFA
                    </Badge>
                  )}
                </span>
                {event.target_type !== undefined && (
                  <span className="mt-1 block text-xs break-all text-text-muted">
                    {event.target_type}
                    {event.target_id !== undefined && `: ${event.target_id}`}
                  </span>
                )}
              </td>
              <td className="min-w-0 text-xs lg:px-4 lg:py-3 lg:align-top">
                {event.reason !== undefined && (
                  <p className="break-words">
                    <span className="font-medium">Reason: </span>
                    {event.reason}
                  </p>
                )}
                {details.length > 0 && (
                  <ul className="mt-1 space-y-0.5 break-all text-text-muted">
                    {details.map((line) => (
                      <li key={line}>{line}</li>
                    ))}
                  </ul>
                )}
                {event.user_agent !== undefined && (
                  <p className="mt-1 font-mono break-all text-text-muted">
                    <span className="sr-only">User agent: </span>
                    {event.user_agent}
                    {event.user_agent_truncated === true && <span> (shortened)</span>}
                  </p>
                )}
              </td>
              <td className="lg:py-3 lg:pr-5 lg:pl-4 lg:align-top">
                <span className="lg:sr-only">Source: </span>
                <SourceAddressCell
                  masked={event.source_ip}
                  canReveal={canReveal}
                  context={`the record ${label} at ${time}`}
                  onReveal={() => {
                    if (event.source_ip === undefined) return;
                    onReveal({
                      id: event.id,
                      masked: event.source_ip,
                      description: `the record “${label}” at ${time}`,
                    });
                  }}
                />
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
