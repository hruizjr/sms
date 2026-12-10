import { Alert, Button, Card } from '@sms/ui';
import { useEffect, useState, type SyntheticEvent } from 'react';
import type { Session, TotpEnrolment } from '../../lib/api/client';
import { isProblem, problemMessage } from '../../lib/problems';
import { CodeField, validateTotpCode } from '../mfa/CodeField';
import { RecoveryCodesPanel } from '../mfa/RecoveryCodesPanel';
import { TotpKey } from '../mfa/TotpKey';
import { useSession } from './session';

type Step =
  | { kind: 'intro' }
  | { kind: 'key'; enrolment: TotpEnrolment }
  | { kind: 'codes'; session: Session; codes: string[] };

/**
 * Authenticator enrolment inside a pre-MFA session, after a Super Admin reset this administrator's MFA
 * (G8-30, G8-32). The key is created only when the administrator asks for it, shown once, and confirmed
 * with a code; ten recovery codes follow, shown once, and the full session starts when they continue.
 */
export function EnrolmentPage({ email }: { email: string }) {
  const { api, adopt, signOut, expire } = useSession();
  const [step, setStep] = useState<Step>({ kind: 'intro' });
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    document.title = 'Admin · Set up your authenticator';
  }, []);

  function failed(e: unknown, fallback: string) {
    if (isProblem(e, 'unauthenticated')) {
      expire();
      return;
    }
    setFailure(
      isProblem(e, 'invalid-credentials')
        ? 'The code is not correct. Check the time on your device and wait for the next code.'
        : problemMessage(e, fallback),
    );
    setBusy(false);
  }

  async function start() {
    if (busy) return;
    setBusy(true);
    setFailure(undefined);
    try {
      setStep({ kind: 'key', enrolment: await api.startMfaEnrolment() });
      setBusy(false);
    } catch (e: unknown) {
      failed(e, 'The key could not be created. Try again.');
    }
  }

  async function confirm(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const invalid = validateTotpCode(code);
    setError(invalid);
    setFailure(undefined);
    if (invalid !== undefined) return;
    setBusy(true);
    try {
      const result = await api.confirmMfaEnrolment(code.trim());
      setCode('');
      // The key leaves the page here; the recovery codes are shown once.
      setStep({ kind: 'codes', session: result.session, codes: result.recovery_codes });
      setBusy(false);
    } catch (e: unknown) {
      setCode('');
      failed(e, 'The code could not be checked. Try again.');
    }
  }

  return (
    <Card>
      <div className="space-y-5 sm:p-2">
        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">Set up your authenticator</h1>
          <p className="text-sm break-words text-text-muted">
            Signing in as {email}. Your second factor was reset, so you need to add a new key to
            your authenticator application before you continue.
          </p>
        </div>
        {failure !== undefined && (
          <Alert tone="error" title="Not done">
            {failure}
          </Alert>
        )}
        {step.kind === 'intro' && (
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => void start()} loading={busy}>
              Show my new key
            </Button>
            <Button variant="secondary" onClick={() => void signOut()} disabled={busy}>
              Cancel
            </Button>
          </div>
        )}
        {step.kind === 'key' && (
          <form noValidate onSubmit={(e) => void confirm(e)} className="space-y-4">
            <TotpKey secret={step.enrolment.secret} uri={step.enrolment.otpauth_uri} />
            <CodeField value={code} onChange={setCode} error={error} />
            <Button type="submit" loading={busy} className="w-full">
              Confirm and sign in
            </Button>
          </form>
        )}
        {step.kind === 'codes' && (
          <RecoveryCodesPanel
            codes={step.codes}
            continueLabel="Continue to platform administration"
            onContinue={() => {
              const session = step.session;
              setStep({ kind: 'intro' });
              adopt(session);
            }}
          />
        )}
      </div>
    </Card>
  );
}
