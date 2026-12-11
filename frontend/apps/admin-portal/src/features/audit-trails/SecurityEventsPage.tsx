import {
  Alert,
  Badge,
  Button,
  Card,
  EmptyState,
  PageHeader,
  SelectField,
  Skeleton,
  TextField,
} from '@sms/ui';
import { useEffect, useState, type SyntheticEvent } from 'react';
import type {
  SecurityEvent,
  SecurityEventAction,
  SecurityEventFilter,
  SecurityEventOutcome,
} from '../../lib/api/client';
import { formatDateTime, hasPermission } from '../../lib/format';
import { parameterError, problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import {
  OUTCOME_LABELS,
  OUTCOME_TONES,
  SECURITY_EVENT_ACTIONS,
  SECURITY_EVENT_ACTION_LABELS,
  SECURITY_EVENT_OUTCOMES,
  detailLines,
  securityEventActionLabel,
} from './labels';
import { PERIODS, PERIOD_LABELS, periodRange, type Period } from './period';
import { RevealSourceAddress, SourceAddressCell, type RevealTarget } from './SourceAddress';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; events: SecurityEvent[]; next: string | undefined; more: boolean };

const MAX_PREFIX = 64;

/**
 * The platform security events (security_events:read: Super Admin and Operations; G8-57, DG-5): sign-ins
 * to both portals, their rate limits and the platform opt-out list, newest first, within a period of at
 * most 31 days. Source addresses are masked; a full address needs security_events:reveal_source_ip,
 * a justification and fresh MFA (G8-76). Every list read is recorded in the platform administration
 * audit, and the server refuses the list if it cannot record it. There is no export (DG-5).
 */
export function SecurityEventsPage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'security_events:read');
  const canReveal = hasPermission(session, 'security_events:reveal_source_ip');
  const [period, setPeriod] = useState<Period>('24h');
  const [action, setAction] = useState<SecurityEventAction | ''>('');
  const [outcome, setOutcome] = useState<SecurityEventOutcome | ''>('');
  const [prefix, setPrefix] = useState('');
  const [prefixError, setPrefixError] = useState<string | undefined>(undefined);
  const [filter, setFilter] = useState<SecurityEventFilter>(() => periodRange('24h'));
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [revealing, setRevealing] = useState<RevealTarget | undefined>(undefined);

  useEffect(() => {
    document.title = 'Admin · Security events';
  }, []);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.listSecurityEvents(filter).then(
      (page) => {
        if (!active) return;
        setLoad((previous) => ({
          status: 'ready',
          // A cursor continues the list; any other filter starts it again.
          events:
            filter.cursor !== undefined && previous.status === 'ready'
              ? [...previous.events, ...page.data]
              : page.data,
          next: page.next_cursor,
          more: false,
        }));
      },
      (error: unknown) => {
        if (!active) return;
        const invalidPrefix = parameterError(error, 'source_prefix');
        if (invalidPrefix !== undefined) setPrefixError(invalidPrefix);
        setLoad({
          status: 'error',
          message: problemMessage(error, 'The security events could not be loaded.'),
        });
      },
    );
    return () => {
      active = false;
    };
  }, [api, filter, attempt, canRead]);

  if (!canRead) {
    return (
      <div className="space-y-6">
        <PageHeader title="Security events" />
        <Alert tone="info" title="Not available for your role">
          Your role cannot see the platform security events.
        </Alert>
      </div>
    );
  }

  function onSearch(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = prefix.trim();
    if (trimmed !== '' && !trimmed.includes('/')) {
      setPrefixError('Enter a network such as 203.0.113.0/24 or 2001:db8:1::/48.');
      return;
    }
    setPrefixError(undefined);
    setLoad({ status: 'loading' });
    const next: SecurityEventFilter = periodRange(period);
    if (action !== '') next.action = action;
    if (outcome !== '') next.outcome = outcome;
    if (trimmed !== '') next.sourcePrefix = trimmed;
    setFilter(next);
  }

  const filtered =
    filter.action !== undefined ||
    filter.outcome !== undefined ||
    filter.sourcePrefix !== undefined;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Security events"
        description="Sign-ins to both portals, their rate limits and the platform opt-out list, newest first. Source addresses are masked. Each search is recorded in the platform administration audit. Times are Philippine time."
      />

      <form
        role="search"
        aria-label="Filter security events"
        noValidate
        onSubmit={onSearch}
        className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5 lg:items-start"
      >
        <SelectField
          label="Period"
          name="period"
          value={period}
          onChange={(e) => {
            setPeriod(e.target.value as Period);
          }}
        >
          {PERIODS.map((p) => (
            <option key={p} value={p}>
              {PERIOD_LABELS[p]}
            </option>
          ))}
        </SelectField>
        <SelectField
          label="Event"
          name="action"
          value={action}
          onChange={(e) => {
            setAction(e.target.value as SecurityEventAction | '');
          }}
        >
          <option value="">All events</option>
          {SECURITY_EVENT_ACTIONS.map((a) => (
            <option key={a} value={a}>
              {SECURITY_EVENT_ACTION_LABELS[a]}
            </option>
          ))}
        </SelectField>
        <SelectField
          label="Outcome"
          name="outcome"
          value={outcome}
          onChange={(e) => {
            setOutcome(e.target.value as SecurityEventOutcome | '');
          }}
        >
          <option value="">All outcomes</option>
          {SECURITY_EVENT_OUTCOMES.map((o) => (
            <option key={o} value={o}>
              {OUTCOME_LABELS[o]}
            </option>
          ))}
        </SelectField>
        <TextField
          label="Source network"
          name="source_prefix"
          autoComplete="off"
          spellCheck={false}
          maxLength={MAX_PREFIX}
          placeholder="203.0.113.0/24"
          hint="A masked network (IPv4 /24 or wider, IPv6 /48 or wider)."
          value={prefix}
          error={prefixError}
          onChange={(e) => {
            setPrefix(e.target.value);
          }}
        />
        <div className="lg:pt-6">
          <Button type="submit" variant="secondary">
            Search
          </Button>
        </div>
      </form>

      <Card padding="none">
        {load.status === 'loading' && (
          <div className="p-5">
            <Skeleton variant="table" lines={3} label="Loading security events…" bare />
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
          <EmptyState
            icon="shield"
            title={filtered ? 'No matching security events' : 'No security events'}
            bare
          >
            {filtered
              ? 'No security event in this period matches these filters.'
              : 'No security event was recorded in this period.'}
          </EmptyState>
        )}
        {load.status === 'ready' && load.events.length > 0 && (
          <SecurityEventsTable events={load.events} canReveal={canReveal} onReveal={setRevealing} />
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
        reveal={(id, justification) => api.revealSecurityEventSourceIp(id, justification)}
      />
    </div>
  );
}

/**
 * Wide screens (1024 px and up): a table. Smaller screens: each row becomes a stacked card. The user
 * agent and the details are server display strings (TD-13) rendered as text only.
 */
function SecurityEventsTable({
  events,
  canReveal,
  onReveal,
}: {
  events: SecurityEvent[];
  canReveal: boolean;
  onReveal: (target: RevealTarget) => void;
}) {
  return (
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Security events</caption>
      <thead className="hidden border-b border-border bg-surface-subtle text-xs text-text-muted lg:table-header-group">
        <tr>
          <th scope="col" className="py-2.5 pr-4 pl-5 font-medium">
            Time
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Event
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Source
          </th>
          <th scope="col" className="py-2.5 pr-5 pl-4 font-medium">
            Client and details
          </th>
        </tr>
      </thead>
      <tbody>
        {events.map((event) => {
          const time = formatDateTime(event.occurred_at);
          const label = securityEventActionLabel(event.action);
          const details = detailLines(event.details);
          return (
            <tr
              key={event.id}
              className="grid grid-cols-1 gap-y-2 border-t border-border px-4 py-4 align-top first:border-t-0 sm:px-5 lg:table-row lg:p-0"
            >
              <td className="text-xs text-text-muted tabular-nums lg:py-3 lg:pr-4 lg:pl-5 lg:align-top lg:text-sm lg:whitespace-nowrap">
                {time}
              </td>
              <td className="min-w-0 lg:px-4 lg:py-3 lg:align-top">
                <span className="flex flex-wrap items-center gap-2">
                  <span className="font-medium break-words">{label}</span>
                  <Badge tone={OUTCOME_TONES[event.outcome]}>{OUTCOME_LABELS[event.outcome]}</Badge>
                </span>
              </td>
              <td className="lg:px-4 lg:py-3 lg:align-top">
                <span className="lg:sr-only">Source: </span>
                <SourceAddressCell
                  masked={event.source_ip_masked}
                  canReveal={canReveal}
                  context={`the event ${label} at ${time}`}
                  onReveal={() => {
                    if (event.source_ip_masked === undefined) return;
                    onReveal({
                      id: event.id,
                      masked: event.source_ip_masked,
                      description: `the event “${label}” at ${time}`,
                    });
                  }}
                />
              </td>
              <td className="min-w-0 text-xs text-text-muted lg:py-3 lg:pr-5 lg:pl-4 lg:align-top">
                {event.user_agent !== undefined && (
                  <p className="font-mono break-all">
                    <span className="sr-only">User agent: </span>
                    {event.user_agent}
                    {event.user_agent_truncated && <span> (shortened)</span>}
                  </p>
                )}
                {details.length > 0 && (
                  <ul className="mt-1 space-y-0.5 break-all">
                    {details.map((line) => (
                      <li key={line}>{line}</li>
                    ))}
                  </ul>
                )}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
