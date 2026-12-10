import { Alert, Button, Card, Dialog, Skeleton } from '@sms/ui';
import { useCallback, useEffect, useState } from 'react';
import { problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { RecoveryCodesPanel } from '../mfa/RecoveryCodesPanel';
import { ReasonDialog } from '../step-up/ReasonDialog';

type Count =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; remaining: number };

/**
 * How many recovery codes are left, and their replacement (G8-29): ten new codes, shown once in a
 * dialog that closes only after the administrator confirms storing them; the codes then leave the page.
 */
export function RecoveryCodesCard() {
  const { api, refresh } = useSession();
  const [count, setCount] = useState<Count>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [confirming, setConfirming] = useState(false);
  const [codes, setCodes] = useState<string[] | undefined>(undefined);

  const load = useCallback(() => {
    setCount({ status: 'loading' });
    setAttempt((n) => n + 1);
  }, []);

  useEffect(() => {
    let active = true;
    api.getRecoveryCodeCount().then(
      (remaining) => {
        if (active) setCount({ status: 'ready', remaining });
      },
      (error: unknown) => {
        if (active) {
          setCount({
            status: 'error',
            message: problemMessage(error, 'The count could not be loaded.'),
          });
        }
      },
    );
    return () => {
      active = false;
    };
  }, [api, attempt]);

  return (
    <Card
      heading="Recovery codes"
      description="Each code signs you in once if you lose your authenticator."
      actions={
        <Button
          variant="secondary"
          size="sm"
          onClick={() => {
            setConfirming(true);
          }}
        >
          Replace recovery codes
        </Button>
      }
    >
      {count.status === 'loading' && (
        <Skeleton lines={1} label="Loading your recovery codes…" bare />
      )}
      {count.status === 'error' && (
        <Alert
          tone="error"
          title="Not loaded"
          action={
            <Button variant="secondary" size="sm" onClick={load}>
              Try again
            </Button>
          }
        >
          {count.message}
        </Alert>
      )}
      {count.status === 'ready' && (
        <p className="text-sm">
          <span className="font-medium tabular-nums">{count.remaining}</span>{' '}
          {count.remaining === 1 ? 'recovery code is' : 'recovery codes are'} left.
        </p>
      )}

      <ReasonDialog
        open={confirming}
        onClose={() => {
          setConfirming(false);
        }}
        title="Replace your recovery codes"
        description="You get ten new codes, and every earlier code stops working at once."
        confirmLabel="Replace codes"
        run={async (reason) => {
          const fresh = await api.regenerateRecoveryCodes(reason);
          setConfirming(false);
          setCodes(fresh);
        }}
      />
      <Dialog
        open={codes !== undefined}
        onClose={() => undefined}
        dismissible={false}
        title="Your new recovery codes"
      >
        {codes !== undefined && (
          <RecoveryCodesPanel
            codes={codes}
            continueLabel="Done"
            onContinue={() => {
              setCodes(undefined);
              load();
              void refresh().catch(() => undefined); // the session's count, for the shell's notice
            }}
          />
        )}
      </Dialog>
    </Card>
  );
}
