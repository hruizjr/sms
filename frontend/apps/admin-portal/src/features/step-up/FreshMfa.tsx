import { Alert, Button, Dialog } from '@sms/ui';
import {
  createContext,
  useCallback,
  useContext,
  useRef,
  useState,
  type ReactNode,
  type SyntheticEvent,
} from 'react';
import { isProblem, problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { CodeField, validateTotpCode } from '../mfa/CodeField';

/*
 * Fresh MFA (G8-34, G8-37; DG-9.4). Sensitive actions need a TOTP code entered in the last 5 minutes of
 * this session. The application does not guess: it sends the action, and when the server answers
 * 403 step-up-required this provider asks for a code, opens the window (POST /session/step-up) and sends
 * the action once more. A recovery code never opens the window.
 */

/** The administrator closed the fresh-MFA dialog without entering a code. */
export class FreshMfaCancelled extends Error {
  constructor() {
    super('Fresh MFA was cancelled.');
    this.name = 'FreshMfaCancelled';
  }
}

type WithFreshMfa = <T>(action: () => Promise<T>) => Promise<T>;

const FreshMfaContext = createContext<WithFreshMfa | null>(null);

type Pending = { resolve: () => void; reject: (error: Error) => void };

export function FreshMfaProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const pending = useRef<Pending | null>(null);

  const askForCode = useCallback(
    () =>
      new Promise<void>((resolve, reject) => {
        pending.current = { resolve, reject };
        setOpen(true);
      }),
    [],
  );

  const withFreshMfa = useCallback<WithFreshMfa>(
    async (action) => {
      try {
        return await action();
      } catch (error: unknown) {
        if (!isProblem(error, 'step-up-required')) throw error;
      }
      await askForCode();
      return action(); // once only: a second step-up-required is reported to the caller
    },
    [askForCode],
  );

  function finish(outcome: 'done' | 'cancelled') {
    const current = pending.current;
    pending.current = null;
    setOpen(false);
    if (outcome === 'done') current?.resolve();
    else current?.reject(new FreshMfaCancelled());
  }

  return (
    <FreshMfaContext.Provider value={withFreshMfa}>
      {children}
      <FreshMfaDialog
        open={open}
        onDone={() => {
          finish('done');
        }}
        onCancel={() => {
          finish('cancelled');
        }}
      />
    </FreshMfaContext.Provider>
  );
}

/** Runs an action; if the server asks for fresh MFA, asks for a code and runs it once more. */
export function useFreshMfa(): WithFreshMfa {
  const value = useContext(FreshMfaContext);
  if (value === null) throw new Error('useFreshMfa must be used inside <FreshMfaProvider>');
  return value;
}

function FreshMfaDialog({
  open,
  onDone,
  onCancel,
}: {
  open: boolean;
  onDone: () => void;
  onCancel: () => void;
}) {
  const { api, refresh } = useSession();
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [submitting, setSubmitting] = useState(false);

  function reset() {
    setCode('');
    setError(undefined);
    setFailure(undefined);
    setSubmitting(false);
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    const invalid = validateTotpCode(code);
    setError(invalid);
    setFailure(undefined);
    if (invalid !== undefined) return;
    setSubmitting(true);
    try {
      await api.stepUp(code.trim());
      // The session's fresh_mfa_until is read again; a failure here does not undo the window.
      await refresh().catch(() => undefined);
      reset();
      onDone();
    } catch (e: unknown) {
      setFailure(problemMessage(e, 'The code could not be checked. Try again.'));
      setCode('');
      setSubmitting(false);
    }
  }

  return (
    <Dialog
      open={open}
      onClose={() => {
        reset();
        onCancel();
      }}
      dismissible={!submitting}
      title="Confirm with your authenticator"
      description="This action needs a current code from your authenticator application. A code already used (for example at sign-in) is refused: wait for the next one. Recovery codes are not accepted here."
      footer={
        <>
          <Button
            variant="secondary"
            disabled={submitting}
            onClick={() => {
              reset();
              onCancel();
            }}
          >
            Cancel
          </Button>
          <Button type="submit" form="fresh-mfa-form" loading={submitting}>
            Confirm
          </Button>
        </>
      }
    >
      <form id="fresh-mfa-form" noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-4">
        {failure !== undefined && (
          <Alert tone="error" title="Not confirmed">
            {failure}
          </Alert>
        )}
        <CodeField value={code} onChange={setCode} error={error} autoFocus />
      </form>
    </Dialog>
  );
}
