import { Alert, Badge, Button, Card, Skeleton, TextField } from '@sms/ui';
import { useState } from 'react';
import type {
  OrganizationRateLimits,
  RateLimitOperation,
  RateLimitPolicy,
} from '../../lib/api/client';
import { OPERATION_LABELS, formatCount, formatDateTime } from '../../lib/format';
import { fieldError, problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { ReasonDialog } from '../step-up/ReasonDialog';
import { MAX_CAPACITY, MAX_REQUESTS_PER_SECOND, parseWholeNumber } from './numbers';

type Load =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; limits: OrganizationRateLimits };

/** Whose policy: the organization's, or one API key's. */
type Subject = { apiKeyId: string | undefined; name: string };

type Editing = { subject: Subject; policy: RateLimitPolicy; mode: 'set' | 'reset' };

/** "20 per second, bursts of 100". */
export function policyText(policy: RateLimitPolicy): string {
  return `${formatCount(policy.requests_per_second)} per second, bursts of ${formatCount(policy.capacity)}`;
}

/**
 * The organization's request-rate limits and its active API keys' (rate_limits:read; G8-8, G7-1): the
 * approved defaults unless an override is set. Changing or resetting a policy needs rate_limits:manage,
 * fresh MFA and a reason; the organization's audit log shows the change by a platform administrator.
 */
export function RateLimitsSection({
  organizationId,
  canManage,
}: {
  organizationId: string;
  canManage: boolean;
}) {
  const { api } = useSession();
  const [load, setLoad] = useState<Load>({ status: 'idle' });
  const [editing, setEditing] = useState<Editing | undefined>(undefined);
  const [done, setDone] = useState<string | undefined>(undefined);

  function fetchLimits() {
    setLoad({ status: 'loading' });
    api.getRateLimits(organizationId).then(
      (limits) => {
        setLoad({ status: 'ready', limits });
      },
      (error: unknown) => {
        setLoad({
          status: 'error',
          message: problemMessage(error, 'The rate limits could not be loaded.'),
        });
      },
    );
  }

  const organizationSubject: Subject = { apiKeyId: undefined, name: 'The organization' };

  return (
    <Card
      heading="Rate limits"
      description="Requests per second to the public API, shared by the organization and limited per API key. Viewing them is recorded in the platform audit."
      padding={load.status === 'ready' ? 'none' : 'md'}
    >
      {load.status === 'idle' && (
        <Button variant="secondary" onClick={fetchLimits}>
          Show rate limits
        </Button>
      )}
      {load.status === 'loading' && <Skeleton lines={3} label="Loading rate limits…" />}
      {load.status === 'error' && (
        <Alert
          tone="error"
          title="Not loaded"
          action={
            <Button variant="secondary" size="sm" onClick={fetchLimits}>
              Try again
            </Button>
          }
        >
          {load.message}
        </Alert>
      )}
      {load.status === 'ready' && (
        <div>
          {done !== undefined && (
            <div className="p-4 sm:px-5">
              <Alert tone="success" title={done} />
            </div>
          )}
          <PolicyGroup
            title="Organization"
            subtitle="Every API key and portal user of the organization together."
            subject={organizationSubject}
            policies={load.limits.organization}
            canManage={canManage}
            onEdit={(subject, policy, mode) => {
              setDone(undefined);
              setEditing({ subject, policy, mode });
            }}
          />
          {load.limits.api_keys.length === 0 ? (
            <p className="border-t border-border px-4 py-4 text-sm text-text-muted sm:px-5">
              The organization has no active API keys.
            </p>
          ) : (
            load.limits.api_keys.map((key) => (
              <PolicyGroup
                key={key.id}
                title={`API key “${key.label}”`}
                subtitle={`Created ${formatDateTime(key.created_at)} · ${
                  key.last_used_at !== undefined
                    ? `last used ${formatDateTime(key.last_used_at)}`
                    : 'never used'
                }`}
                subject={{ apiKeyId: key.id, name: `API key “${key.label}”` }}
                policies={key.policies}
                canManage={canManage}
                onEdit={(subject, policy, mode) => {
                  setDone(undefined);
                  setEditing({ subject, policy, mode });
                }}
              />
            ))
          )}
        </div>
      )}

      <RateLimitDialog
        key={
          editing === undefined
            ? 'closed'
            : `${editing.subject.apiKeyId ?? 'org'}-${editing.policy.operation}-${editing.mode}`
        }
        organizationId={organizationId}
        editing={editing}
        onClose={() => {
          setEditing(undefined);
        }}
        onDone={(changed, message) => {
          setEditing(undefined);
          setDone(message);
          if (changed) fetchLimits();
        }}
      />
    </Card>
  );
}

function PolicyGroup({
  title,
  subtitle,
  subject,
  policies,
  canManage,
  onEdit,
}: {
  title: string;
  subtitle: string;
  subject: Subject;
  policies: RateLimitPolicy[];
  canManage: boolean;
  onEdit: (subject: Subject, policy: RateLimitPolicy, mode: 'set' | 'reset') => void;
}) {
  return (
    <section className="border-t border-border first:border-t-0" aria-label={title}>
      <div className="px-4 pt-4 sm:px-5">
        <h3 className="text-sm font-semibold break-words text-text">{title}</h3>
        <p className="text-xs text-text-muted">{subtitle}</p>
      </div>
      <ul className="divide-y divide-border">
        {policies.map((policy) => (
          <li
            key={policy.operation}
            className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5"
          >
            <div className="min-w-0 text-sm">
              <p className="font-medium text-text">{OPERATION_LABELS[policy.operation]}</p>
              <p className="flex flex-wrap items-center gap-2 text-text-muted tabular-nums">
                {policyText(policy)}
                <Badge tone={policy.is_default ? 'neutral' : 'info'}>
                  {policy.is_default ? 'Default' : 'Override'}
                </Badge>
              </p>
            </div>
            {canManage && (
              <div className="flex shrink-0 gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    onEdit(subject, policy, 'set');
                  }}
                >
                  Change{' '}
                  <span className="sr-only">
                    {OPERATION_LABELS[policy.operation].toLowerCase()} limit of {subject.name}
                  </span>
                </Button>
                {!policy.is_default && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      onEdit(subject, policy, 'reset');
                    }}
                  >
                    Reset to default{' '}
                    <span className="sr-only">
                      {OPERATION_LABELS[policy.operation].toLowerCase()} limit of {subject.name}
                    </span>
                  </Button>
                )}
              </div>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

type Errors = { rate?: string; capacity?: string };

function RateLimitDialog({
  organizationId,
  editing,
  onClose,
  onDone,
}: {
  organizationId: string;
  editing: Editing | undefined;
  onClose: () => void;
  onDone: (changed: boolean, message: string) => void;
}) {
  const { api } = useSession();
  const [rate, setRate] = useState(
    editing === undefined ? '' : String(editing.policy.requests_per_second),
  );
  const [capacity, setCapacity] = useState(
    editing === undefined ? '' : String(editing.policy.capacity),
  );
  const [errors, setErrors] = useState<Errors>({});
  const operation: RateLimitOperation = editing?.policy.operation ?? 'submit';
  const what =
    editing === undefined
      ? ''
      : `${OPERATION_LABELS[operation].toLowerCase()} of ${editing.subject.name.replace(/^The /, 'the ')}`;

  if (editing?.mode === 'reset') {
    return (
      <ReasonDialog
        open
        onClose={onClose}
        title="Reset to the default"
        description={`The approved default limit applies again to the ${what}. It is now ${policyText(editing.policy)}.`}
        confirmLabel="Reset"
        run={async (reason) => {
          const change = await api.resetRateLimit(
            organizationId,
            editing.subject.apiKeyId,
            operation,
            reason,
          );
          onDone(
            change.changed,
            change.changed
              ? `The default applies again: ${policyText(change.current)}.`
              : 'Nothing changed: the default already applied.',
          );
        }}
      />
    );
  }

  return (
    <ReasonDialog
      open={editing !== undefined}
      onClose={onClose}
      title="Change the rate limit"
      description={`The limit on the ${what}. A request over the limit is refused with 429 Too Many Requests.`}
      confirmLabel="Save"
      validate={() => {
        const found: Errors = {};
        const r = parseWholeNumber(rate, 1, MAX_REQUESTS_PER_SECOND);
        const c = parseWholeNumber(capacity, 1, MAX_CAPACITY);
        if ('error' in r) found.rate = r.error;
        if ('error' in c) found.capacity = c.error;
        setErrors(found);
        return Object.keys(found).length === 0;
      }}
      run={async (reason) => {
        if (editing === undefined) return;
        const r = parseWholeNumber(rate, 1, MAX_REQUESTS_PER_SECOND);
        const c = parseWholeNumber(capacity, 1, MAX_CAPACITY);
        if ('error' in r || 'error' in c) return;
        const change = await api.setRateLimit(
          organizationId,
          editing.subject.apiKeyId,
          operation,
          { requests_per_second: r.value, capacity: c.value },
          reason,
        );
        onDone(
          change.changed,
          change.changed
            ? `Saved: ${policyText(change.current)}.`
            : 'Nothing changed: this limit already applied.',
        );
      }}
      onError={(error) => {
        const found: Errors = {};
        const rateError = fieldError(error, '/requests_per_second');
        const capacityError = fieldError(error, '/capacity');
        if (rateError !== undefined) found.rate = rateError;
        if (capacityError !== undefined) found.capacity = capacityError;
        setErrors(found);
      }}
    >
      <TextField
        label="Requests per second"
        name="requests_per_second"
        inputMode="numeric"
        autoComplete="off"
        value={rate}
        onChange={(e) => {
          setRate(e.target.value);
        }}
        error={errors.rate}
        hint={`The sustained rate, 1 to ${formatCount(MAX_REQUESTS_PER_SECOND)}.`}
        required
      />
      <TextField
        label="Burst size"
        name="capacity"
        inputMode="numeric"
        autoComplete="off"
        value={capacity}
        onChange={(e) => {
          setCapacity(e.target.value);
        }}
        error={errors.capacity}
        hint={`How many requests may arrive at once, 1 to ${formatCount(MAX_CAPACITY)}.`}
        required
      />
    </ReasonDialog>
  );
}
