import { Alert, Button, Card, TextField } from '@sms/ui';
import { navigate } from '@sms/ui/router';
import { useEffect, useState, type SyntheticEvent } from 'react';
import type { SetupStart } from '../../lib/api/client';
import { ROLE_LABELS, formatDateTime } from '../../lib/format';
import { fieldError, isProblem, problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { CodeField, validateTotpCode } from '../mfa/CodeField';
import { RecoveryCodesPanel } from '../mfa/RecoveryCodesPanel';
import { TotpKey } from '../mfa/TotpKey';
import { validateConfirmation, validateNewPassword } from './password';

type Step =
  | { kind: 'intro' }
  | { kind: 'invalid' }
  | { kind: 'form'; start: SetupStart }
  | { kind: 'codes'; codes: string[] }
  | { kind: 'done' };

type Errors = { password?: string; confirmation?: string; code?: string };

/** The setup link's token: the URL fragment, which browsers never send to a server. */
function readToken(): string {
  return window.location.hash.replace(/^#/, '').trim();
}

/**
 * Account setup through a setup link (G8-40 to G8-42; DG-9.5): an invited administrator, or one whose
 * credentials were reset, chooses a password and adds the authenticator key, then stores ten recovery
 * codes. The token is read from the address and removed from it at once; the key is created only when
 * the administrator asks for it. Setup creates no session: the administrator signs in afterwards.
 */
export function SetupPage() {
  const { api } = useSession();
  const [token] = useState(readToken);
  const [step, setStep] = useState<Step>(token === '' ? { kind: 'invalid' } : { kind: 'intro' });
  const [password, setPassword] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [code, setCode] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    document.title = 'Admin · Set up your account';
    // The token leaves the address bar and the history entry (it stays in memory only).
    if (window.location.hash !== '') {
      window.history.replaceState(null, '', window.location.pathname);
    }
  }, []);

  function failed(e: unknown, fallback: string) {
    setBusy(false);
    if (isProblem(e, 'setup-link-invalid')) {
      setStep({ kind: 'invalid' });
      return;
    }
    setFailure(problemMessage(e, fallback));
  }

  async function start() {
    if (busy) return;
    setBusy(true);
    setFailure(undefined);
    try {
      setStep({ kind: 'form', start: await api.startSetup(token) });
      setBusy(false);
    } catch (e: unknown) {
      failed(e, 'The setup could not be started. Try again.');
    }
  }

  async function complete(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const found: Errors = {};
    const passwordError = validateNewPassword(password);
    const confirmationError = validateConfirmation(password, confirmation);
    const codeError = validateTotpCode(code);
    if (passwordError !== undefined) found.password = passwordError;
    if (confirmationError !== undefined) found.confirmation = confirmationError;
    if (codeError !== undefined) found.code = codeError;
    setErrors(found);
    setFailure(undefined);
    if (Object.keys(found).length > 0) return;
    setBusy(true);
    try {
      const codes = await api.completeSetup(token, password, code.trim());
      setPassword('');
      setConfirmation('');
      setCode('');
      setStep({ kind: 'codes', codes });
      setBusy(false);
    } catch (e: unknown) {
      setCode('');
      const passwordField = fieldError(e, '/password');
      if (passwordField !== undefined) {
        setBusy(false);
        setErrors({ password: passwordField });
        return;
      }
      if (isProblem(e, 'invalid-code')) {
        setBusy(false);
        setErrors({
          code: 'The code is not correct. Check the time on your device and wait for the next code.',
        });
        return;
      }
      failed(e, 'The account could not be set up. Try again.');
    }
  }

  return (
    <Card>
      <div className="space-y-5 sm:p-2">
        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">Set up your account</h1>
          <p className="text-sm text-text-muted">
            Platform administration. Choose a password and add a key to your authenticator
            application (for example on your phone).
          </p>
        </div>
        {failure !== undefined && (
          <Alert tone="error" title="Not done">
            {failure}
          </Alert>
        )}
        {step.kind === 'invalid' && (
          <Alert tone="error" title="This setup link cannot be used">
            It was already used, was revoked or has expired, or the address is incomplete. Ask a
            Super Admin for a new setup link.
          </Alert>
        )}
        {step.kind === 'intro' && (
          <Button onClick={() => void start()} loading={busy}>
            Start setup
          </Button>
        )}
        {step.kind === 'form' && (
          <form noValidate onSubmit={(e) => void complete(e)} className="space-y-4">
            <p className="text-sm break-words">
              Setting up <span className="font-medium">{step.start.email}</span> (
              {ROLE_LABELS[step.start.role]}). This link expires{' '}
              {formatDateTime(step.start.expires_at)}.
            </p>
            {/* A hidden username lets password managers store the new password with the email. */}
            <input
              type="email"
              name="username"
              autoComplete="username"
              value={step.start.email}
              readOnly
              hidden
            />
            <TextField
              label="New password"
              type="password"
              name="new_password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => {
                setPassword(e.target.value);
              }}
              error={errors.password}
              hint="At least 12 characters. A long passphrase is easiest to remember."
              required
            />
            <TextField
              label="Repeat the new password"
              type="password"
              name="confirm_password"
              autoComplete="new-password"
              value={confirmation}
              onChange={(e) => {
                setConfirmation(e.target.value);
              }}
              error={errors.confirmation}
              required
            />
            <TotpKey secret={step.start.enrolment.secret} uri={step.start.enrolment.otpauth_uri} />
            <CodeField value={code} onChange={setCode} error={errors.code} />
            <Button type="submit" loading={busy} className="w-full">
              Set up my account
            </Button>
          </form>
        )}
        {step.kind === 'codes' && (
          <RecoveryCodesPanel
            codes={step.codes}
            continueLabel="Continue"
            onContinue={() => {
              setStep({ kind: 'done' });
            }}
          />
        )}
        {step.kind === 'done' && (
          <div className="space-y-4">
            <Alert tone="success" title="Your account is ready">
              Sign in with your email address, your new password and a code from your authenticator.
            </Alert>
            <Button
              onClick={() => {
                navigate('/');
              }}
            >
              Go to sign-in
            </Button>
          </div>
        )}
      </div>
    </Card>
  );
}
