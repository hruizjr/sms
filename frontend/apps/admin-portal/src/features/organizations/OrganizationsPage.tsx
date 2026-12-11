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
import { Link, navigate } from '@sms/ui/router';
import { useEffect, useState, type SyntheticEvent } from 'react';
import type { Organization, OrganizationFilter, OrganizationStatus } from '../../lib/api/client';
import {
  ORGANIZATION_STATUSES,
  ORGANIZATION_STATUS_LABELS,
  formatDateTime,
  hasPermission,
} from '../../lib/format';
import { problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import { CreateOrganizationDialog, MAX_DISPLAY_NAME } from './CreateOrganizationDialog';
import { STATUS_TONES } from './status';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; organizations: Organization[]; next: string | undefined; more: boolean };

/** The path of an organization's details page. */
export function organizationPath(id: string): string {
  return `/organizations/${encodeURIComponent(id)}`;
}

/**
 * The organization registry (tenants:read; G8-6, DG-9.4): newest first, filtered by status and by a
 * part of the name, 50 at a time. Creating an organization needs tenants:create. Listing the registry is
 * not an audited read: it holds no organization's data, only names and statuses.
 */
export function OrganizationsPage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'tenants:read');
  const canCreate = hasPermission(session, 'tenants:create');
  const [status, setStatus] = useState<OrganizationStatus | ''>('');
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<OrganizationFilter>({});
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    document.title = 'Admin · Organizations';
  }, []);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.listOrganizations(filter).then(
      (page) => {
        if (!active) return;
        setLoad((previous) => ({
          status: 'ready',
          // A cursor continues the list; any other filter starts it again.
          organizations:
            filter.cursor !== undefined && previous.status === 'ready'
              ? [...previous.organizations, ...page.data]
              : page.data,
          next: page.next_cursor,
          more: false,
        }));
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            message: problemMessage(error, 'The organizations could not be loaded.'),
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
        <PageHeader title="Organizations" />
        <Alert tone="info" title="Not available for your role">
          Your role cannot see the organizations.
        </Alert>
      </div>
    );
  }

  function onSearch(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    setLoad({ status: 'loading' });
    const next: OrganizationFilter = {};
    if (status !== '') next.status = status;
    if (query.trim() !== '') next.q = query.trim();
    setFilter(next);
  }

  const filtered = filter.status !== undefined || filter.q !== undefined;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Organizations"
        description="The platform’s customer organizations, newest first. Times are Philippine time."
        actions={
          canCreate ? (
            <Button
              onClick={() => {
                setCreating(true);
              }}
            >
              Create organization
            </Button>
          ) : undefined
        }
      />

      <form
        role="search"
        aria-label="Filter organizations"
        noValidate
        onSubmit={onSearch}
        className="flex flex-col gap-3 sm:flex-row sm:items-end"
      >
        <div className="sm:w-48">
          <SelectField
            label="Status"
            name="status"
            value={status}
            onChange={(e) => {
              setStatus(e.target.value as OrganizationStatus | '');
            }}
          >
            <option value="">All statuses</option>
            {ORGANIZATION_STATUSES.map((s) => (
              <option key={s} value={s}>
                {ORGANIZATION_STATUS_LABELS[s]}
              </option>
            ))}
          </SelectField>
        </div>
        <div className="min-w-0 sm:flex-1">
          <TextField
            label="Name contains"
            name="q"
            type="search"
            autoComplete="off"
            maxLength={MAX_DISPLAY_NAME}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
            }}
          />
        </div>
        <Button type="submit" variant="secondary">
          Search
        </Button>
      </form>

      <Card padding="none">
        {load.status === 'loading' && (
          <div className="p-5">
            <Skeleton variant="table" lines={3} label="Loading organizations…" bare />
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
        {load.status === 'ready' && load.organizations.length === 0 && (
          <EmptyState
            icon="building"
            title={filtered ? 'No matching organizations' : 'No organizations'}
            bare
          >
            {filtered
              ? 'No organization matches these filters.'
              : 'No organization has been created yet.'}
          </EmptyState>
        )}
        {load.status === 'ready' && load.organizations.length > 0 && (
          <OrganizationsTable organizations={load.organizations} />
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

      <CreateOrganizationDialog
        open={creating}
        onClose={() => {
          setCreating(false);
        }}
        onCreated={(organization) => {
          setCreating(false);
          navigate(organizationPath(organization.id));
        }}
      />
    </div>
  );
}

/**
 * Wide screens (1024 px and up): a table. Smaller screens: each row becomes a stacked card (CSS grid
 * order; the table order is unchanged for assistive technology).
 */
function OrganizationsTable({ organizations }: { organizations: Organization[] }) {
  return (
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Organizations</caption>
      <thead className="hidden border-b border-border bg-surface-subtle text-xs text-text-muted lg:table-header-group">
        <tr>
          <th scope="col" className="py-2.5 pr-4 pl-5 font-medium">
            Name
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Status
          </th>
          <th scope="col" className="py-2.5 pr-5 pl-4 font-medium">
            Created
          </th>
        </tr>
      </thead>
      <tbody>
        {organizations.map((organization) => (
          <tr
            key={organization.id}
            className="grid grid-cols-2 gap-x-3 gap-y-2 border-t border-border px-4 py-4 first:border-t-0 sm:px-5 lg:table-row lg:p-0"
          >
            <td className="order-1 min-w-0 lg:py-3 lg:pr-4 lg:pl-5">
              <Link
                to={organizationPath(organization.id)}
                className="font-medium break-words text-primary hover:underline"
              >
                {organization.display_name}
              </Link>
            </td>
            <td className="order-2 justify-self-end lg:px-4 lg:py-3">
              <Badge tone={STATUS_TONES[organization.status]}>
                {ORGANIZATION_STATUS_LABELS[organization.status]}
              </Badge>
            </td>
            <td className="order-3 col-span-2 text-xs text-text-muted tabular-nums lg:py-3 lg:pr-5 lg:pl-4 lg:text-sm lg:whitespace-nowrap">
              <span className="lg:sr-only">Created: </span>
              {formatDateTime(organization.created_at)}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
