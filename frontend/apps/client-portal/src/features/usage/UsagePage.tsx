import { Badge, Button, Card, Icon } from '@sms/ui';
import { useCallback, useEffect, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { EmptyState } from '../../components/feedback/EmptyState';
import { Skeleton } from '../../components/feedback/Skeleton';
import { PageHeader } from '../../components/layout/PageHeader';
import {
  NetworkError,
  type UsagePeriod,
  type UsageQuota,
  type UsageSummary,
} from '../../lib/api/client';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import {
  QUOTA_NEAR_RATIO,
  formatCount,
  formatDay,
  formatMonth,
  quotaLabel,
  quotaResetText,
  quotaState,
} from './usage';

type State =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'loaded'; usage: UsageSummary };

/**
 * The organization's usage (all roles, usage:read): the messages and SMS segments the platform
 * accepted per Philippine Time day and month, the configured quotas and their use. Only numbers the
 * server metered are shown: no prices, balances, costs or delivery statistics. The server enforces
 * the permission and the organization.
 */
export function UsagePage() {
  const session = useSignedInSession();
  const { api } = useSession();
  const [state, setState] = useState<State>({ status: 'loading' });
  const [reload, setReload] = useState(0);

  useEffect(() => {
    document.title = 'Usage · Client Portal';
  }, []);

  useEffect(() => {
    let active = true;
    api.getUsage().then(
      (usage) => {
        if (active) setState({ status: 'loaded', usage });
      },
      (error: unknown) => {
        if (active) {
          setState({
            status: 'error',
            message:
              error instanceof NetworkError
                ? 'The server could not be reached. Check your connection and try again.'
                : 'Usage could not be loaded. Try again.',
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, reload]);

  const refresh = useCallback(() => {
    setState({ status: 'loading' });
    setReload((n) => n + 1);
  }, []);

  return (
    <div>
      <PageHeader
        title="Usage"
        description="Messages and SMS segments the platform accepted for your organization, by Philippine Time calendar day and month. Accepted means stored for sending, not delivered, and these numbers are not charges."
        actions={
          state.status !== 'loading' && hasPermission(session, 'usage:read') ? (
            <Button variant="secondary" size="sm" onClick={refresh}>
              <Icon name="refresh" className="size-4" />
              Refresh
            </Button>
          ) : undefined
        }
      />
      {!hasPermission(session, 'usage:read') ? (
        <Alert tone="info" title="You cannot view usage">
          Your role does not include access to your organization’s usage.
        </Alert>
      ) : state.status === 'loading' ? (
        <Skeleton lines={6} label="Loading usage…" />
      ) : state.status === 'error' ? (
        <Alert
          tone="error"
          title="Usage could not be loaded"
          action={
            <Button variant="secondary" size="sm" onClick={refresh}>
              Try again
            </Button>
          }
        >
          {state.message}
        </Alert>
      ) : (
        <Usage usage={state.usage} />
      )}
    </div>
  );
}

function Usage({ usage }: { usage: UsageSummary }) {
  const reached = usage.quotas.filter((q) => quotaState(q) === 'reached');
  return (
    <div className="space-y-6">
      {reached.length > 0 && (
        <Alert tone="warning" title="A usage quota is reached">
          New messages that would exceed{' '}
          {reached.length === 1 ? 'this quota are' : 'these quotas are'} refused until{' '}
          {reached.length === 1 ? 'it resets' : 'they reset'}:{' '}
          {reached.map((q) => `${quotaLabel(q)} (${quotaResetText(q)})`).join('; ')}. Messages
          already accepted are not affected.
        </Alert>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <PeriodCard
          heading="Today"
          period={usage.today}
          caption={formatDay(usage.today.period_start)}
        />
        <PeriodCard
          heading="This month"
          period={usage.this_month}
          caption={formatMonth(usage.this_month.period_start)}
        />
      </div>
      <Quotas quotas={usage.quotas} />
      <History usage={usage} />
    </div>
  );
}

function PeriodCard({
  heading,
  caption,
  period,
}: {
  heading: string;
  caption: string;
  period: UsagePeriod;
}) {
  return (
    <Card heading={heading} description={`${caption} · Philippine Time`}>
      <dl className="grid grid-cols-2 gap-4">
        <div>
          <dt className="text-xs font-medium text-text-muted">Accepted messages</dt>
          <dd className="mt-1 text-2xl font-semibold text-text tabular-nums">
            {formatCount(period.accepted_messages)}
          </dd>
        </div>
        <div>
          <dt className="text-xs font-medium text-text-muted">Accepted SMS segments</dt>
          <dd className="mt-1 text-2xl font-semibold text-text tabular-nums">
            {formatCount(period.accepted_segments)}
          </dd>
        </div>
      </dl>
    </Card>
  );
}

const QUOTA_BADGE = {
  reached: { label: 'Reached', tone: 'danger', icon: 'alert' },
  near: { label: 'Near limit', tone: 'warning', icon: 'clock' },
  ok: { label: 'Within limit', tone: 'success', icon: 'check' },
} as const;

function Quotas({ quotas }: { quotas: UsageQuota[] }) {
  return (
    <Card
      heading="Quotas"
      description="Limits on what your organization can send per Philippine Time day or month. A message that would exceed a quota is refused; nothing is charged or deducted."
    >
      {quotas.length === 0 ? (
        <p className="text-sm text-text-muted">
          No usage quotas are set for your organization. Accepted messages and segments are still
          counted above.
        </p>
      ) : (
        <ul className="divide-y divide-border">
          {quotas.map((q) => {
            const state = quotaState(q);
            const badge = QUOTA_BADGE[state];
            const ratio = Math.min(q.used / q.limit, 1);
            const remaining = Math.max(q.limit - q.used, 0);
            return (
              <li key={`${q.metric}-${q.period}`} className="py-4 first:pt-0 last:pb-0">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="text-sm font-medium text-text">{quotaLabel(q)}</h3>
                  <Badge tone={badge.tone}>
                    <Icon name={badge.icon} className="size-3.5" />
                    {badge.label}
                  </Badge>
                </div>
                <div
                  role="meter"
                  aria-label={quotaLabel(q)}
                  aria-valuemin={0}
                  aria-valuemax={q.limit}
                  aria-valuenow={Math.min(q.used, q.limit)}
                  aria-valuetext={`${formatCount(q.used)} of ${formatCount(q.limit)} used`}
                  className="mt-2 h-2 overflow-hidden rounded-full bg-surface-muted"
                >
                  <div
                    className={`h-full rounded-full ${
                      state === 'reached'
                        ? 'bg-danger'
                        : state === 'near'
                          ? 'bg-warning'
                          : 'bg-primary'
                    }`}
                    // eslint-disable-next-line no-restricted-syntax -- the meter's width is the computed share of the quota used (AGENTS.md §8.3)
                    style={{ width: `${String(Math.round(ratio * 1000) / 10)}%` }}
                  />
                </div>
                <p className="mt-2 flex flex-wrap justify-between gap-x-4 gap-y-1 text-xs text-text-muted">
                  <span className="tabular-nums">
                    <span className="font-medium text-text">{formatCount(q.used)}</span> of{' '}
                    {formatCount(q.limit)} used · {formatCount(remaining)} remaining
                  </span>
                  <span>{quotaResetText(q)}</span>
                </p>
              </li>
            );
          })}
        </ul>
      )}
      {quotas.length > 0 && (
        <p className="mt-4 text-xs text-text-muted">
          “Near limit” is shown from {String(Math.round(QUOTA_NEAR_RATIO * 100))}% of a quota.
        </p>
      )}
    </Card>
  );
}

type View = 'days' | 'months';

function History({ usage }: { usage: UsageSummary }) {
  const [view, setView] = useState<View>('days');
  const rows = [...(view === 'days' ? usage.days : usage.months)].reverse(); // newest first
  const empty =
    usage.days.every((d) => d.accepted_messages === 0) &&
    usage.months.every((m) => m.accepted_messages === 0);
  return (
    <Card
      heading="Usage history"
      description={
        view === 'days' ? 'The last 31 days, newest first.' : 'The last 12 months, newest first.'
      }
      padding="none"
      actions={
        <div
          role="group"
          aria-label="History period"
          className="inline-flex rounded-control border border-border bg-surface-subtle p-0.5"
        >
          {(['days', 'months'] as const).map((v) => (
            <button
              key={v}
              type="button"
              aria-pressed={view === v}
              onClick={() => {
                setView(v);
              }}
              className="min-h-8 rounded-control px-3 text-sm font-medium text-text-muted aria-pressed:bg-surface aria-pressed:text-text aria-pressed:shadow-xs"
            >
              {v === 'days' ? 'Daily' : 'Monthly'}
            </button>
          ))}
        </div>
      }
    >
      {empty ? (
        <EmptyState icon="chart" title="No messages accepted yet" bare>
          Messages your organization sends through the portal or the API are counted here once the
          platform accepts them.
        </EmptyState>
      ) : (
        <table className="w-full text-left text-sm">
          <caption className="sr-only">
            {view === 'days'
              ? 'Accepted messages and segments per day'
              : 'Accepted messages and segments per month'}
            , newest first, Philippine Time
          </caption>
          <thead className="border-b border-border bg-surface-subtle text-xs text-text-muted">
            <tr>
              <th scope="col" className="py-2.5 pr-4 pl-4 font-medium sm:pl-5">
                {view === 'days' ? 'Day' : 'Month'}
              </th>
              <th scope="col" className="px-4 py-2.5 text-right font-medium">
                Messages
              </th>
              <th scope="col" className="py-2.5 pr-4 pl-4 text-right font-medium sm:pr-5">
                Segments
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((p) => (
              <tr
                key={p.period_start}
                className="border-t border-border first:border-t-0 hover:bg-surface-subtle"
              >
                <th scope="row" className="py-2.5 pr-4 pl-4 font-normal text-text sm:pl-5">
                  {view === 'days' ? formatDay(p.period_start) : formatMonth(p.period_start)}
                </th>
                <td
                  className={`px-4 py-2.5 text-right tabular-nums ${p.accepted_messages === 0 ? 'text-text-muted' : 'text-text'}`}
                >
                  {formatCount(p.accepted_messages)}
                </td>
                <td
                  className={`py-2.5 pr-4 pl-4 text-right tabular-nums sm:pr-5 ${p.accepted_segments === 0 ? 'text-text-muted' : 'text-text'}`}
                >
                  {formatCount(p.accepted_segments)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}
