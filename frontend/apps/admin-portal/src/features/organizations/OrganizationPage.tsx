import {
  Alert,
  Badge,
  Button,
  Card,
  DescriptionItem,
  DescriptionList,
  PageHeader,
  Skeleton,
} from '@sms/ui';
import { useEffect, useState } from 'react';
import type { Organization } from '../../lib/api/client';
import { ORGANIZATION_STATUS_LABELS, formatDateTime, hasPermission } from '../../lib/format';
import { isProblem, problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import { OrganizationSenderIdsSection } from '../sender-ids/OrganizationSenderIdsSection';
import { ReasonDialog } from '../step-up/ReasonDialog';
import { QuotasSection } from './QuotasSection';
import { RateLimitsSection } from './RateLimitsSection';
import { STATUS_ACTIONS, STATUS_TONES, actionFor } from './status';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string; notFound: boolean }
  | { status: 'ready'; organization: Organization };

const BREADCRUMBS = [{ label: 'Organizations', to: '/organizations' }];

/**
 * One organization (DG-9.4): its registry entry and status change (tenants:change_status, fresh MFA and
 * a reason; G8-6, G8-37), its rate limits (rate_limits:*) and its quotas (quotas:*; G8-8). Opening the
 * rate limits or quotas reads the organization's data and is recorded in the platform audit, so they
 * load only when asked for. Its sender IDs (sender_ids:*; G8-62 to G8-71) load the same way.
 */
export function OrganizationPage({ id }: { id: string }) {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'tenants:read');
  const canChangeStatus = hasPermission(session, 'tenants:change_status');
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [changing, setChanging] = useState(false);
  const [done, setDone] = useState<string | undefined>(undefined);
  const [stale, setStale] = useState(false);

  useEffect(() => {
    document.title =
      load.status === 'ready'
        ? `Admin · ${load.organization.display_name}`
        : 'Admin · Organization';
  }, [load]);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.getOrganization(id).then(
      (organization) => {
        if (active) setLoad({ status: 'ready', organization });
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            notFound: isProblem(error, 'not-found'),
            message: problemMessage(error, 'The organization could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, id, attempt, canRead]);

  if (!canRead) {
    return (
      <div className="space-y-6">
        <PageHeader title="Organization" breadcrumbs={BREADCRUMBS} />
        <Alert tone="info" title="Not available for your role">
          Your role cannot see the organizations.
        </Alert>
      </div>
    );
  }
  if (load.status === 'loading') {
    return (
      <div className="space-y-6">
        <PageHeader title="Organization" breadcrumbs={BREADCRUMBS} />
        <Skeleton lines={3} label="Loading the organization…" />
      </div>
    );
  }
  if (load.status === 'error') {
    return (
      <div className="space-y-6">
        <PageHeader title="Organization" breadcrumbs={BREADCRUMBS} />
        {load.notFound ? (
          <Alert tone="info" title="Organization not found">
            No organization has this address. Go back to the list of organizations.
          </Alert>
        ) : (
          <Alert
            tone="error"
            title="Not loaded"
            action={
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  setLoad({ status: 'loading' });
                  setAttempt((n) => n + 1);
                }}
              >
                Try again
              </Button>
            }
          >
            {load.message}
          </Alert>
        )}
      </div>
    );
  }

  const { organization } = load;
  const action = actionFor(organization.status);
  const info = STATUS_ACTIONS[action];

  return (
    <div className="space-y-6">
      <PageHeader
        title={organization.display_name}
        breadcrumbs={BREADCRUMBS}
        meta={
          <Badge tone={STATUS_TONES[organization.status]}>
            <span className="sr-only">Status: </span>
            {ORGANIZATION_STATUS_LABELS[organization.status]}
          </Badge>
        }
        actions={
          canChangeStatus ? (
            <Button
              variant={info.danger ? 'danger-secondary' : 'primary'}
              onClick={() => {
                setDone(undefined);
                setStale(false);
                setChanging(true);
              }}
            >
              {info.label}
            </Button>
          ) : undefined
        }
      />
      {done !== undefined && <Alert tone="success" title={done} />}
      {stale && (
        <Alert tone="warning" title="The status changed meanwhile">
          Another administrator changed this organization’s status. Its current status is shown; try
          again if a change is still needed.
        </Alert>
      )}
      {organization.status === 'pending' && (
        <Alert tone="info" title="Not active yet">
          Its users cannot sign in and its API keys cannot send messages until it is activated.
        </Alert>
      )}
      {organization.status === 'suspended' && (
        <Alert tone="warning" title="Suspended">
          Its users and API keys are refused, and its queued messages wait, until it is reactivated.
        </Alert>
      )}

      <Card heading="Details">
        <DescriptionList>
          <DescriptionItem term="Organization ID">
            <span className="font-mono text-xs break-all">{organization.id}</span>
          </DescriptionItem>
          <DescriptionItem term="Status">
            {ORGANIZATION_STATUS_LABELS[organization.status]}
          </DescriptionItem>
          <DescriptionItem term="Created">
            {formatDateTime(organization.created_at)}
          </DescriptionItem>
          <DescriptionItem term="Last changed">
            {formatDateTime(organization.updated_at)}
          </DescriptionItem>
        </DescriptionList>
      </Card>

      {hasPermission(session, 'rate_limits:read') && (
        <RateLimitsSection
          organizationId={organization.id}
          canManage={hasPermission(session, 'rate_limits:manage')}
        />
      )}
      {hasPermission(session, 'quotas:read') && (
        <QuotasSection
          organizationId={organization.id}
          canManage={hasPermission(session, 'quotas:manage')}
        />
      )}

      {hasPermission(session, 'sender_ids:read') && (
        <OrganizationSenderIdsSection
          organizationId={organization.id}
          canDecide={hasPermission(session, 'sender_ids:approve')}
        />
      )}

      <ReasonDialog
        key={action}
        open={changing}
        onClose={() => {
          setChanging(false);
        }}
        title={info.title}
        description={info.description}
        confirmLabel={info.confirmLabel}
        confirmVariant={info.danger ? 'danger' : 'primary'}
        run={async (reason) => {
          const changed = await api.changeOrganizationStatus(organization.id, action, reason);
          setChanging(false);
          setLoad({ status: 'ready', organization: changed });
          setDone(info.done);
        }}
        onError={(error) => {
          // Someone else changed the status meanwhile: close the dialog and show the current status.
          if (isProblem(error, 'invalid-state')) {
            setChanging(false);
            setStale(true);
            setAttempt((n) => n + 1);
          }
        }}
      />
    </div>
  );
}
