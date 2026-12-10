import { Alert, Badge, Button, Card, Dialog, EmptyState, Skeleton } from '@sms/ui';
import { useEffect, useState } from 'react';
import type { OwnSession } from '../../lib/api/client';
import { formatDateTime } from '../../lib/format';
import { problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';

type Load =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; sessions: OwnSession[] };

/**
 * The administrator's own usable sessions (G8-39): when and where each was used, with the source address
 * masked by the server. Any session other than this one can be signed out here.
 */
export function OwnSessions({ version }: { version: number }) {
  const { api } = useSession();
  const [load, setLoad] = useState<Load>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [revoking, setRevoking] = useState<OwnSession | undefined>(undefined);

  useEffect(() => {
    let active = true;
    api.listOwnSessions().then(
      (sessions) => {
        if (active) setLoad({ status: 'ready', sessions });
      },
      (error: unknown) => {
        if (active) {
          setLoad({
            status: 'error',
            message: problemMessage(error, 'Your sessions could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, attempt, version]);

  return (
    <Card
      heading="Your sessions"
      description="Where you are signed in. Times are Philippine time."
      padding="none"
    >
      {load.status === 'loading' && (
        <div className="p-5">
          <Skeleton lines={2} label="Loading your sessions…" bare />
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
      {load.status === 'ready' && load.sessions.length === 0 && (
        <EmptyState icon="lock" title="No other sessions" bare>
          You are signed in only here.
        </EmptyState>
      )}
      {load.status === 'ready' && load.sessions.length > 0 && (
        <ul className="divide-y divide-border">
          {load.sessions.map((s) => (
            <li
              key={s.id}
              className="flex flex-col gap-3 px-5 py-4 sm:flex-row sm:items-start sm:justify-between"
            >
              <div className="min-w-0 space-y-1 text-sm">
                <p className="flex flex-wrap items-center gap-2 font-medium">
                  <span className="break-words">{s.user_agent ?? 'Unknown browser'}</span>
                  {s.current && <Badge tone="success">This session</Badge>}
                </p>
                <p className="text-text-muted">
                  Signed in {formatDateTime(s.created_at)} · last used{' '}
                  {formatDateTime(s.last_seen_at)}
                  {s.source_ip !== undefined && <> · from {s.source_ip}</>}
                </p>
              </div>
              {!s.current && (
                <Button
                  variant="danger-secondary"
                  size="sm"
                  onClick={() => {
                    setRevoking(s);
                  }}
                >
                  Sign out
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      <RevokeSessionDialog
        session={revoking}
        onClose={() => {
          setRevoking(undefined);
        }}
        onRevoked={() => {
          setRevoking(undefined);
          setAttempt((n) => n + 1);
        }}
      />
    </Card>
  );
}

function RevokeSessionDialog({
  session,
  onClose,
  onRevoked,
}: {
  session: OwnSession | undefined;
  onClose: () => void;
  onRevoked: () => void;
}) {
  const { api } = useSession();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | undefined>(undefined);

  async function revoke() {
    if (session === undefined || busy) return;
    setBusy(true);
    setFailure(undefined);
    try {
      await api.revokeOwnSession(session.id);
      setBusy(false);
      onRevoked();
    } catch (e: unknown) {
      setBusy(false);
      setFailure(problemMessage(e, 'The session could not be signed out. Try again.'));
    }
  }

  return (
    <Dialog
      open={session !== undefined}
      onClose={() => {
        setFailure(undefined);
        onClose();
      }}
      dismissible={!busy}
      title="Sign out this session?"
      description="The browser using it will need to sign in again."
      footer={
        <>
          <Button variant="secondary" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
          <Button variant="danger" loading={busy} onClick={() => void revoke()}>
            Sign out session
          </Button>
        </>
      }
    >
      {failure !== undefined && (
        <Alert tone="error" title="Not done">
          {failure}
        </Alert>
      )}
    </Dialog>
  );
}
