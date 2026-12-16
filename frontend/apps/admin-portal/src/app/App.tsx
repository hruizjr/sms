import { Alert, Button, PageHeader, Skeleton } from '@sms/ui';
import { Link, navigate, usePath } from '@sms/ui/router';
import { useEffect, type ReactNode } from 'react';
import { AdminShell } from '../components/layout/AdminShell';
import { AccountPage } from '../features/account/AccountPage';
import { AdministratorsPage } from '../features/administrators/AdministratorsPage';
import { PlatformAuditPage } from '../features/audit-trails/PlatformAuditPage';
import { SecurityEventsPage } from '../features/audit-trails/SecurityEventsPage';
import { EnrolmentPage } from '../features/auth/EnrolmentPage';
import { SecondFactorPage } from '../features/auth/SecondFactorPage';
import { SignInPage } from '../features/auth/SignInPage';
import { SessionProvider, useSession } from '../features/auth/session';
import { OrganizationPage } from '../features/organizations/OrganizationPage';
import { OrganizationsPage } from '../features/organizations/OrganizationsPage';
import { SenderIdQueuePage } from '../features/sender-ids/SenderIdQueuePage';
import { SenderIdSharingPage } from '../features/sender-ids/SenderIdSharingPage';
import { SetupPage } from '../features/setup/SetupPage';
import { FreshMfaProvider } from '../features/step-up/FreshMfa';
import { browserTransport, type Session, type Transport } from '../lib/api/client';
import { hasPermission } from '../lib/format';
import { AppErrorBoundary } from './AppErrorBoundary';

export type AppProps = {
  /** How API requests are sent: the browser's fetch, or a fake in tests. */
  transport?: Transport;
};

/**
 * The admin portal (Phase 4 Group 8, pull requests 8.2 to 8.5b; DG-9): internal administrators sign in
 * with a password and an authenticator against cmd/admin's /admin/v1. Routes:
 *
 *   /setup            account setup through a setup link (no session; the token is in the fragment)
 *   /organizations    the organization registry (tenants:read; created with tenants:create)
 *   /organizations/ID one organization: status changes, rate limits, quotas and sender IDs
 *   /sender-id-requests the sender ID review queue (sender_ids:read; decided with sender_ids:approve)
 *   /sender-id-sharing  sharing authorizations (sender_ids:read; changed with sender_ids:authorize_sharing)
 *   /security-events  platform security events (security_events:read), masked addresses and reveals
 *   /platform-audit   the platform administration audit (platform_audit:read), masked addresses and reveals
 *   /administrators   internal administrators (admin_users:read; managed with admin_users:manage)
 *   /account          the administrator's own account: password, recovery codes, sessions
 *   /                 the first page the administrator may use
 *
 * Without a full session every other route shows the sign-in page (or the second factor, or a new
 * authenticator's enrolment after an MFA reset). All access control is enforced by the server; hiding
 * a link or a control here is a convenience only.
 */
export function App({ transport = browserTransport }: AppProps) {
  return (
    <SessionProvider transport={transport}>
      <FreshMfaProvider>
        <AdminPortal />
      </FreshMfaProvider>
    </SessionProvider>
  );
}

function homeFor(session: Session): string {
  if (hasPermission(session, 'tenants:read')) return '/organizations';
  return hasPermission(session, 'admin_users:read') ? '/administrators' : '/account';
}

const ORGANIZATION_PATH = /^\/organizations\/([^/]+)$/;

function AdminPortal() {
  const { state, signOut, retry } = useSession();
  const path = usePath();

  useEffect(() => {
    if (path === '/' && state.status === 'signed-in') {
      navigate(homeFor(state.session), { replace: true });
    }
  }, [path, state]);

  if (path === '/setup') {
    return (
      <CentredPage>
        <SetupPage />
      </CentredPage>
    );
  }
  if (state.status === 'loading') {
    return (
      <CentredPage>
        <Skeleton lines={2} label="Checking your session…" />
      </CentredPage>
    );
  }
  if (state.status === 'unavailable') {
    return (
      <CentredPage>
        <Alert
          tone="error"
          title="Platform administration is not available"
          action={
            <Button variant="secondary" size="sm" onClick={retry}>
              Try again
            </Button>
          }
        >
          The server could not be reached. Check your connection and try again.
        </Alert>
      </CentredPage>
    );
  }
  if (state.status === 'signed-out') {
    return (
      <CentredPage>
        <SignInPage notice={state.notice} />
      </CentredPage>
    );
  }
  if (state.status === 'pre-mfa') {
    return (
      <CentredPage>
        {state.session.mfa_enrolled ? (
          <SecondFactorPage email={state.session.email} />
        ) : (
          <EnrolmentPage email={state.session.email} />
        )}
      </CentredPage>
    );
  }

  let page: ReactNode;
  let routeKey: string;
  if (path === '/') {
    page = <Skeleton lines={2} label="Opening…" />;
    routeKey = 'home';
  } else if (path === '/organizations') {
    page = <OrganizationsPage />;
    routeKey = 'organizations';
  } else if (ORGANIZATION_PATH.test(path)) {
    const id = decodeURIComponent(ORGANIZATION_PATH.exec(path)?.[1] ?? '');
    page = <OrganizationPage key={id} id={id} />;
    routeKey = `organization-${id}`;
  } else if (path === '/sender-id-requests') {
    page = <SenderIdQueuePage />;
    routeKey = 'sender-id-requests';
  } else if (path === '/sender-id-sharing') {
    page = <SenderIdSharingPage />;
    routeKey = 'sender-id-sharing';
  } else if (path === '/security-events') {
    page = <SecurityEventsPage />;
    routeKey = 'security-events';
  } else if (path === '/platform-audit') {
    page = <PlatformAuditPage />;
    routeKey = 'platform-audit';
  } else if (path === '/administrators') {
    page = <AdministratorsPage />;
    routeKey = 'administrators';
  } else if (path === '/account') {
    page = <AccountPage />;
    routeKey = 'account';
  } else {
    page = <NotFound home={homeFor(state.session)} />;
    routeKey = 'not-found';
  }

  return (
    <AdminShell session={state.session} path={path} onSignOut={signOut}>
      <AppErrorBoundary key={routeKey}>{page}</AppErrorBoundary>
    </AdminShell>
  );
}

function CentredPage({ children }: { children: ReactNode }) {
  return <AdminShell>{children}</AdminShell>;
}

function NotFound({ home }: { home: string }) {
  useEffect(() => {
    document.title = 'Admin · Page not found';
  }, []);
  return (
    <div>
      <PageHeader
        title="Page not found"
        description="The address does not match a page of platform administration."
      />
      <Link to={home} className="text-sm font-medium text-primary underline">
        Go to the start page
      </Link>
    </div>
  );
}
