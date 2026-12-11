import { Link, navigate, usePath } from '@sms/ui/router';
import { Button, Alert, Skeleton, PageHeader } from '@sms/ui';
import { useEffect } from 'react';
import { AppShell } from '../components/layout/AppShell';
import { ApiKeysPage } from '../features/api-keys/ApiKeysPage';
import { AuditLogPage } from '../features/audit-log/AuditLogPage';
import { BillingPage } from '../features/billing/BillingPage';
import { BlastDetailPage } from '../features/blasts/BlastDetailPage';
import { BlastsPage } from '../features/blasts/BlastsPage';
import { NewBlastPage } from '../features/blasts/NewBlastPage';
import { SignInPage } from '../features/auth/SignInPage';
import { SessionProvider, useSession } from '../features/auth/session';
import { ComposePage } from '../features/messages/ComposePage';
import { MessageDetailPage } from '../features/messages/MessageDetailPage';
import { MessagesPage } from '../features/messages/MessagesPage';
import { OptOutsPage } from '../features/opt-outs/OptOutsPage';
import { SenderIdsPage } from '../features/sender-ids/SenderIdsPage';
import { UsagePage } from '../features/usage/UsagePage';
import { WebhooksPage } from '../features/webhooks/WebhooksPage';
import { browserTransport, type Transport } from '../lib/api/client';
import { AppErrorBoundary } from './AppErrorBoundary';

export type AppProps = {
  /** How API requests are sent: the browser's fetch, or a fake in tests. */
  transport?: Transport;
  /** Generates idempotency keys for message submission (tests make it deterministic). */
  newIdempotencyKey?: () => string;
};

/**
 * The client portal (Phase 4 Groups 3 to 7 and 10 to 13, and Group 8's sender IDs): sign-in, the organization's messages, message
 * details, single-SMS composition, SMS blasts, the opt-out list, API key management, status callbacks, the security audit log and the
 * organization's prepaid credit, against
 * the session-authenticated portal API.
 * Routes:
 *
 *   /messages        message list (also the start page, "/")
 *   /messages/new    compose and send one SMS
 *   /messages/{id}   message details and status history
 *   /blasts          SMS blasts (one message to many recipients)
 *   /blasts/new      compose, review and send a blast
 *   /blasts/{id}     a blast's progress, statuses, recipients and CSV report
 *   /opt-outs        the organization's opt-out list (all roles read; owners and senders add; owners remove)
 *   /api-keys        API keys of the public API (owners)
 *   /webhooks        status callback endpoints and their delivery logs (owners)
 *   /audit-log       the organization's security audit log (owners)
 *   /usage           the organization's accepted-message usage and quotas (all roles)
 *   /billing         the organization's prepaid credit: balance, rate and transactions (owners)
 *   /sender-ids      the organization's sender IDs and requests (all roles read; owners request and withdraw)
 *
 * Without a valid session every route shows the sign-in page. All access control is enforced by the
 * server; hiding a link here is a convenience only.
 */
export function App({ transport = browserTransport, newIdempotencyKey }: AppProps) {
  return (
    <SessionProvider transport={transport}>
      <Portal newIdempotencyKey={newIdempotencyKey} />
    </SessionProvider>
  );
}

const MESSAGE_PATH = /^\/messages\/([A-Za-z0-9_-]{1,64})$/;
const BLAST_PATH = /^\/blasts\/([A-Za-z0-9_-]{1,64})$/;

function Portal({ newIdempotencyKey }: { newIdempotencyKey: (() => string) | undefined }) {
  const { state, signOut, retry } = useSession();
  const path = usePath();

  useEffect(() => {
    if (path === '/' && state.status === 'signed-in') navigate('/messages', { replace: true });
  }, [path, state.status]);

  if (state.status === 'loading') {
    return (
      <AppShell>
        <Skeleton lines={2} label="Checking your session…" />
      </AppShell>
    );
  }
  if (state.status === 'unavailable') {
    return (
      <AppShell>
        <Alert
          tone="error"
          title="The portal is not available"
          action={
            <Button variant="secondary" size="sm" onClick={retry}>
              Try again
            </Button>
          }
        >
          The server could not be reached. Check your connection and try again.
        </Alert>
      </AppShell>
    );
  }
  if (state.status === 'signed-out') {
    return (
      <AppShell>
        <SignInPage notice={state.notice} />
      </AppShell>
    );
  }

  // The route key identifies the page ("/" and "/messages" are the same page), so a redirect does
  // not remount it, while moving to another page resets the error boundary.
  let page;
  let routeKey;
  const detail = MESSAGE_PATH.exec(path);
  const blast = BLAST_PATH.exec(path);
  if (path === '/' || path === '/messages') {
    page = <MessagesPage />;
    routeKey = 'messages';
  } else if (path === '/messages/new') {
    page = <ComposePage {...(newIdempotencyKey ? { newIdempotencyKey } : {})} />;
    routeKey = 'compose';
  } else if (path === '/blasts') {
    page = <BlastsPage />;
    routeKey = 'blasts';
  } else if (path === '/blasts/new') {
    page = <NewBlastPage {...(newIdempotencyKey ? { newIdempotencyKey } : {})} />;
    routeKey = 'new-blast';
  } else if (blast?.[1] !== undefined) {
    const justSent = new URLSearchParams(window.location.search).has('sent');
    page = <BlastDetailPage id={blast[1]} justSent={justSent} />;
    routeKey = `blast:${blast[1]}`;
  } else if (path === '/opt-outs') {
    page = <OptOutsPage />;
    routeKey = 'opt-outs';
  } else if (path === '/api-keys') {
    page = <ApiKeysPage />;
    routeKey = 'api-keys';
  } else if (path === '/webhooks') {
    page = <WebhooksPage />;
    routeKey = 'webhooks';
  } else if (path === '/audit-log') {
    page = <AuditLogPage />;
    routeKey = 'audit-log';
  } else if (path === '/usage') {
    page = <UsagePage />;
    routeKey = 'usage';
  } else if (path === '/billing') {
    page = <BillingPage />;
    routeKey = 'billing';
  } else if (path === '/sender-ids') {
    page = <SenderIdsPage />;
    routeKey = 'sender-ids';
  } else if (detail?.[1] !== undefined) {
    const justSent = new URLSearchParams(window.location.search).has('sent');
    page = <MessageDetailPage id={detail[1]} justSent={justSent} />;
    routeKey = `message:${detail[1]}`;
  } else {
    page = <NotFound />;
    routeKey = 'not-found';
  }

  return (
    <AppShell session={state.session} path={path} onSignOut={signOut}>
      <AppErrorBoundary key={routeKey}>{page}</AppErrorBoundary>
    </AppShell>
  );
}

function NotFound() {
  return (
    <div>
      <PageHeader
        title="Page not found"
        description="The address does not match a page of the portal."
      />
      <Link to="/messages" className="text-sm font-medium text-primary underline">
        Go to your messages
      </Link>
    </div>
  );
}
