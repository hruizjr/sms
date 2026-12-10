import { Alert, Button, Card, TextField } from '@sms/ui';
import { useEffect, useState, type SyntheticEvent } from 'react';
import { isProblem, problemMessage } from '../../lib/problems';
import { CodeField, validateTotpCode } from '../mfa/CodeField';
import { useSession } from './session';

/**
 * Step 2 of the sign-in (G8-34, G8-28, G8-29): a TOTP code, or one single-use recovery code. A code is
 * accepted once. Success replaces the pre-MFA session with a full session.
 */
export function SecondFactorPage({ email }: { email: string }) {
  const { completeSignIn, signOut, expire } = useSession();
  const [method, setMethod] = useState<'totp' | 'recovery'>('totp');
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    document.title = 'Admin · Authenticator code';
  }, []);

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    const value = code.trim();
    const invalid =
      method === 'totp'
        ? validateTotpCode(value)
        : value === ''
          ? 'Enter one of your recovery codes.'
          : undefined;
    setError(invalid);
    setFailure(undefined);
    if (invalid !== undefined) return;
    setSubmitting(true);
    try {
      await completeSignIn(method === 'totp' ? { totpCode: value } : { recoveryCode: value });
    } catch (e: unknown) {
      if (isProblem(e, 'unauthenticated')) {
        expire(); // the 5-minute pre-MFA session ended
        return;
      }
      setFailure(
        isProblem(e, 'invalid-credentials')
          ? method === 'totp'
            ? 'The code is not correct, or it was already used. Wait for the next code and try again.'
            : 'The recovery code is not correct, or it was already used.'
          : problemMessage(e, 'The code could not be checked. Try again.'),
      );
      setCode('');
      setSubmitting(false);
    }
  }

  return (
    <Card>
      <div className="space-y-5 sm:p-2">
        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">
            {method === 'totp' ? 'Enter your authenticator code' : 'Use a recovery code'}
          </h1>
          <p className="text-sm break-words text-text-muted">Signing in as {email}.</p>
        </div>
        {failure !== undefined && (
          <Alert tone="error" title="Not signed in">
            {failure}
          </Alert>
        )}
        <form noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-4">
          {method === 'totp' ? (
            <CodeField value={code} onChange={setCode} error={error} />
          ) : (
            <TextField
              label="Recovery code"
              name="recovery_code"
              autoComplete="off"
              spellCheck={false}
              maxLength={64}
              value={code}
              onChange={(e) => {
                setCode(e.target.value);
              }}
              error={error}
              hint="Each recovery code works once. Replace your codes on your account page afterwards."
              required
              className="font-mono"
            />
          )}
          <Button type="submit" loading={submitting} className="w-full">
            {submitting ? 'Signing in…' : 'Sign in'}
          </Button>
        </form>
        <div className="flex flex-wrap justify-between gap-2 text-sm">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setMethod(method === 'totp' ? 'recovery' : 'totp');
              setCode('');
              setError(undefined);
              setFailure(undefined);
            }}
          >
            {method === 'totp' ? 'Use a recovery code instead' : 'Use my authenticator instead'}
          </Button>
          <Button variant="ghost" size="sm" onClick={() => void signOut()}>
            Cancel
          </Button>
        </div>
      </div>
    </Card>
  );
}
