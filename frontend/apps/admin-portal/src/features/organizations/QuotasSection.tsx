import {
  Alert,
  Button,
  Card,
  DescriptionItem,
  DescriptionList,
  Skeleton,
  TextField,
} from '@sms/ui';
import { useState } from 'react';
import type { OrganizationQuotas, Quotas } from '../../lib/api/client';
import { formatCount, formatDate } from '../../lib/format';
import { problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { ReasonDialog } from '../step-up/ReasonDialog';
import { MAX_QUOTA, parseOptionalQuota } from './numbers';

type Load =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; quotas: OrganizationQuotas };

type QuotaKey = keyof Quotas;

const FIELDS: { key: QuotaKey; label: string; period: 'today' | 'this_month'; unit: string }[] = [
  { key: 'daily_messages', label: 'Messages per day', period: 'today', unit: 'messages' },
  { key: 'monthly_messages', label: 'Messages per month', period: 'this_month', unit: 'messages' },
  { key: 'daily_segments', label: 'Segments per day', period: 'today', unit: 'segments' },
  { key: 'monthly_segments', label: 'Segments per month', period: 'this_month', unit: 'segments' },
];

/** "1,000" or "No quota". */
function quotaText(value: number | undefined): string {
  return value === undefined ? 'No quota' : formatCount(value);
}

/**
 * The organization's usage quotas per Philippine day and month (quotas:read; G8-8, G7-8) with what it has
 * used in the current day and month. Changing them needs quotas:manage, fresh MFA and a reason; the four
 * quotas are replaced together and an empty field removes that quota.
 */
export function QuotasSection({
  organizationId,
  canManage,
}: {
  organizationId: string;
  canManage: boolean;
}) {
  const { api } = useSession();
  const [load, setLoad] = useState<Load>({ status: 'idle' });
  const [editing, setEditing] = useState(false);
  const [done, setDone] = useState<string | undefined>(undefined);

  function fetchQuotas() {
    setLoad({ status: 'loading' });
    api.getQuotas(organizationId).then(
      (quotas) => {
        setLoad({ status: 'ready', quotas });
      },
      (error: unknown) => {
        setLoad({
          status: 'error',
          message: problemMessage(error, 'The quotas could not be loaded.'),
        });
      },
    );
  }

  return (
    <Card
      heading="Quotas"
      description="Limits on accepted messages and segments per Philippine day and month. Viewing them is recorded in the platform audit."
      actions={
        canManage && load.status === 'ready' ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setDone(undefined);
              setEditing(true);
            }}
          >
            Change quotas
          </Button>
        ) : undefined
      }
    >
      {load.status === 'idle' && (
        <Button variant="secondary" onClick={fetchQuotas}>
          Show quotas
        </Button>
      )}
      {load.status === 'loading' && <Skeleton lines={3} label="Loading quotas…" />}
      {load.status === 'error' && (
        <Alert
          tone="error"
          title="Not loaded"
          action={
            <Button variant="secondary" size="sm" onClick={fetchQuotas}>
              Try again
            </Button>
          }
        >
          {load.message}
        </Alert>
      )}
      {load.status === 'ready' && (
        <div className="space-y-4">
          {done !== undefined && <Alert tone="success" title={done} />}
          <DescriptionList>
            {FIELDS.map((field) => {
              const used = load.quotas[field.period];
              const usedCount = field.unit === 'messages' ? used.messages : used.segments;
              const periodLabel =
                field.period === 'today'
                  ? formatDate(used.period_start)
                  : formatDate(used.period_start, 'month');
              return (
                <DescriptionItem key={field.key} term={field.label}>
                  <span className="tabular-nums">{quotaText(load.quotas.quotas[field.key])}</span>
                  <span className="block text-xs text-text-muted tabular-nums">
                    {formatCount(usedCount)} {field.unit} accepted in {periodLabel}
                  </span>
                </DescriptionItem>
              );
            })}
          </DescriptionList>
        </div>
      )}

      {load.status === 'ready' && (
        <QuotasDialog
          key={editing ? 'open' : 'closed'}
          open={editing}
          organizationId={organizationId}
          current={load.quotas.quotas}
          onClose={() => {
            setEditing(false);
          }}
          onDone={(changed) => {
            setEditing(false);
            setDone(
              changed ? 'The quotas are saved.' : 'Nothing changed: these quotas already applied.',
            );
            if (changed) fetchQuotas();
          }}
        />
      )}
    </Card>
  );
}

type Values = Record<QuotaKey, string>;
type Errors = Partial<Record<QuotaKey, string>>;

function QuotasDialog({
  open,
  organizationId,
  current,
  onClose,
  onDone,
}: {
  open: boolean;
  organizationId: string;
  current: Quotas;
  onClose: () => void;
  onDone: (changed: boolean) => void;
}) {
  const { api } = useSession();
  const [values, setValues] = useState<Values>(() => {
    const initial = {} as Values;
    for (const { key } of FIELDS) {
      const value = current[key];
      initial[key] = value === undefined ? '' : String(value);
    }
    return initial;
  });
  const [errors, setErrors] = useState<Errors>({});

  /** The parsed quotas, or undefined when a field is invalid (its error is shown). */
  function parse(): Quotas | undefined {
    const found: Errors = {};
    const quotas: Quotas = {};
    for (const { key } of FIELDS) {
      const parsed = parseOptionalQuota(values[key]);
      if ('error' in parsed) found[key] = parsed.error;
      else if (parsed.value !== undefined) quotas[key] = parsed.value;
    }
    setErrors(found);
    return Object.keys(found).length === 0 ? quotas : undefined;
  }

  return (
    <ReasonDialog
      open={open}
      onClose={onClose}
      title="Change the quotas"
      description="The four quotas replace the current ones. Leave a field empty for no quota. A message that would exceed a quota is refused; messages already accepted are not affected."
      confirmLabel="Save"
      validate={() => parse() !== undefined}
      run={async (reason) => {
        const quotas = parse();
        if (quotas === undefined) return;
        const change = await api.setQuotas(organizationId, quotas, reason);
        onDone(change.changed);
      }}
    >
      {FIELDS.map((field) => (
        <TextField
          key={field.key}
          label={field.label}
          name={field.key}
          inputMode="numeric"
          autoComplete="off"
          value={values[field.key]}
          onChange={(e) => {
            const value = e.target.value;
            setValues((v) => ({ ...v, [field.key]: value }));
          }}
          error={errors[field.key]}
          hint={`Empty for no quota, or 1 to ${formatCount(MAX_QUOTA)}.`}
        />
      ))}
    </ReasonDialog>
  );
}
