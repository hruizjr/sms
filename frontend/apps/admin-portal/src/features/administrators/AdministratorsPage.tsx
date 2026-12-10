import {
  Alert,
  Badge,
  Button,
  Card,
  DescriptionItem,
  DescriptionList,
  Dialog,
  EmptyState,
  PageHeader,
  Skeleton,
  type BadgeTone,
} from '@sms/ui';
import { useCallback, useEffect, useState } from 'react';
import type { AdminStatus, AdminUser, SetupLink } from '../../lib/api/client';
import { ROLE_LABELS, STATUS_LABELS, formatDateTime, hasPermission } from '../../lib/format';
import { problemMessage } from '../../lib/problems';
import { useSession, useSignedInSession } from '../auth/session';
import { ActionDialog } from './ActionDialog';
import { ACTIONS, actionsFor, type ManageAction } from './actions';
import { InviteDialog } from './InviteDialog';
import { SetupLinkDialog } from './SetupLinkDialog';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; users: AdminUser[] };

const STATUS_TONES: Record<AdminStatus, BadgeTone> = {
  active: 'success',
  invited: 'info',
  disabled: 'neutral',
};

/**
 * Internal administrators (G8-13, G8-23; DG-9.4), for Super Admins only (admin_users:read to see them,
 * admin_users:manage to invite, change role, reset credentials or the authenticator, sign out
 * everywhere, disable and enable). Nobody acts on their own account here (the server refuses it as
 * well; their own account has its page). The two permissions are checked separately, so the page also
 * works for a role that may read but not manage.
 */
export function AdministratorsPage() {
  const { api } = useSession();
  const session = useSignedInSession();
  const canRead = hasPermission(session, 'admin_users:read');
  const canManage = hasPermission(session, 'admin_users:manage');
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [inviting, setInviting] = useState(false);
  const [managing, setManaging] = useState<AdminUser | undefined>(undefined);
  const [acting, setActing] = useState<{ user: AdminUser; action: ManageAction } | undefined>(
    undefined,
  );
  const [link, setLink] = useState<{ link: SetupLink; email: string } | undefined>(undefined);
  const [done, setDone] = useState<string | undefined>(undefined);

  const reload = useCallback(() => {
    setAttempt((n) => n + 1);
  }, []);

  useEffect(() => {
    document.title = 'Admin · Administrators';
  }, []);

  useEffect(() => {
    if (!canRead) return;
    let active = true;
    api.listAdminUsers().then(
      (users) => {
        if (active) setLoad({ status: 'ready', users });
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            message: problemMessage(error, 'The administrators could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, attempt, canRead]);

  if (!canRead) {
    return (
      <div className="space-y-6">
        <PageHeader title="Administrators" />
        <Alert tone="info" title="Not available for your role">
          Only Super Admins can see the platform’s administrators.
        </Alert>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Administrators"
        description="The platform team’s accounts. Times are Philippine time."
        actions={
          canManage ? (
            <Button
              onClick={() => {
                setDone(undefined);
                setInviting(true);
              }}
            >
              Invite administrator
            </Button>
          ) : undefined
        }
      />
      {done !== undefined && <Alert tone="success" title={done} />}

      <Card padding="none">
        {load.status === 'loading' && (
          <div className="p-5">
            <Skeleton variant="table" lines={3} label="Loading administrators…" bare />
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
                    reload();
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
        {load.status === 'ready' && load.users.length === 0 && (
          <EmptyState icon="users" title="No administrators" bare>
            No administrator accounts exist yet.
          </EmptyState>
        )}
        {load.status === 'ready' && load.users.length > 0 && (
          <AdministratorsTable
            users={load.users}
            ownId={session.admin_user_id}
            canManage={canManage}
            onManage={(user) => {
              setDone(undefined);
              setManaging(user);
            }}
          />
        )}
      </Card>

      <ManageDialog
        user={managing}
        onClose={() => {
          setManaging(undefined);
        }}
        onChoose={(action) => {
          if (managing === undefined) return;
          setActing({ user: managing, action });
          setManaging(undefined);
        }}
      />
      <ActionDialog
        target={acting}
        onClose={() => {
          setActing(undefined);
        }}
        onDone={(newLink) => {
          const current = acting;
          setActing(undefined);
          reload();
          if (current === undefined) return;
          if (newLink !== undefined) {
            setLink({ link: newLink, email: current.user.email });
          } else {
            setDone(
              `Done: ${ACTIONS[current.action].label.toLowerCase()} for ${current.user.email}.`,
            );
          }
        }}
      />
      <InviteDialog
        open={inviting}
        onClose={() => {
          setInviting(false);
        }}
        onInvited={(invitation) => {
          setInviting(false);
          reload();
          setLink({ link: invitation.setup_link, email: invitation.admin_user.email });
        }}
      />
      <SetupLinkDialog
        link={link?.link}
        email={link?.email ?? ''}
        onDone={() => {
          setLink(undefined);
        }}
      />
    </div>
  );
}

/**
 * Wide screens (1024 px and up): a table. Smaller screens: each row becomes a stacked card (CSS grid
 * order; the table order is unchanged for assistive technology).
 */
function AdministratorsTable({
  users,
  ownId,
  canManage,
  onManage,
}: {
  users: AdminUser[];
  ownId: string;
  canManage: boolean;
  onManage: (user: AdminUser) => void;
}) {
  return (
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Administrators</caption>
      <thead className="hidden border-b border-border bg-surface-subtle text-xs text-text-muted lg:table-header-group">
        <tr>
          <th scope="col" className="py-2.5 pr-4 pl-5 font-medium">
            Email address
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Role
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Status
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Last sign-in
          </th>
          <th scope="col" className="py-2.5 pr-5 pl-4 text-right font-medium">
            <span className="sr-only">Actions</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {users.map((user) => {
          const own = user.id === ownId;
          return (
            <tr
              key={user.id}
              className="grid grid-cols-2 gap-x-3 gap-y-2 border-t border-border px-4 py-4 first:border-t-0 sm:px-5 lg:table-row lg:p-0"
            >
              <td className="order-1 col-span-2 min-w-0 lg:py-3 lg:pr-4 lg:pl-5">
                <span className="font-medium break-words">{user.email}</span>
                {own && (
                  <Badge tone="neutral" className="ml-2">
                    You
                  </Badge>
                )}
              </td>
              <td className="order-2 lg:px-4 lg:py-3">{ROLE_LABELS[user.role]}</td>
              <td className="order-3 justify-self-end lg:px-4 lg:py-3">
                <div className="flex flex-wrap justify-end gap-1.5 lg:justify-start">
                  <Badge tone={STATUS_TONES[user.status]}>{STATUS_LABELS[user.status]}</Badge>
                  {user.status === 'active' && !user.mfa_enrolled && (
                    <Badge tone="warning">Authenticator not set up</Badge>
                  )}
                </div>
              </td>
              <td className="order-4 col-span-2 text-xs text-text-muted tabular-nums lg:px-4 lg:py-3 lg:text-sm lg:whitespace-nowrap">
                <span className="lg:sr-only">Last sign-in: </span>
                {user.last_sign_in_at !== undefined
                  ? formatDateTime(user.last_sign_in_at)
                  : 'Never'}
              </td>
              <td className="order-5 col-span-2 lg:py-3 lg:pr-5 lg:pl-4 lg:text-right">
                {canManage && !own && (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      onManage(user);
                    }}
                  >
                    Manage<span className="sr-only"> {user.email}</span>
                  </Button>
                )}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

/** An administrator's details and the actions their status allows. */
function ManageDialog({
  user,
  onClose,
  onChoose,
}: {
  user: AdminUser | undefined;
  onClose: () => void;
  onChoose: (action: ManageAction) => void;
}) {
  return (
    <Dialog
      open={user !== undefined}
      onClose={onClose}
      title={user?.email ?? 'Administrator'}
      footer={
        <Button variant="secondary" onClick={onClose}>
          Close
        </Button>
      }
    >
      {user !== undefined && (
        <div className="space-y-5">
          <DescriptionList>
            <DescriptionItem term="Role">{ROLE_LABELS[user.role]}</DescriptionItem>
            <DescriptionItem term="Status">{STATUS_LABELS[user.status]}</DescriptionItem>
            <DescriptionItem term="Authenticator">
              {user.mfa_enrolled ? 'Set up' : 'Not set up'}
            </DescriptionItem>
            <DescriptionItem term="Created">{formatDateTime(user.created_at)}</DescriptionItem>
            {user.activated_at !== undefined && (
              <DescriptionItem term="Setup completed">
                {formatDateTime(user.activated_at)}
              </DescriptionItem>
            )}
            {user.setup_link_expires_at !== undefined && (
              <DescriptionItem term="Setup link expires">
                {formatDateTime(user.setup_link_expires_at)}
              </DescriptionItem>
            )}
            {user.disabled_at !== undefined && (
              <DescriptionItem term="Disabled">{formatDateTime(user.disabled_at)}</DescriptionItem>
            )}
          </DescriptionList>
          <ul aria-label="Actions" className="space-y-2">
            {actionsFor(user).map((action) => (
              <li key={action}>
                <Button
                  variant={ACTIONS[action].danger ? 'danger-secondary' : 'secondary'}
                  className="w-full justify-start"
                  onClick={() => {
                    onChoose(action);
                  }}
                >
                  {ACTIONS[action].label}
                </Button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Dialog>
  );
}
