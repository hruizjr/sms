import { Alert, Button, Card, TextField } from '@sms/ui';
import { useEffect, useState, type SyntheticEvent } from 'react';
import { problemMessage } from '../../lib/problems';
import { useSession } from './session';

type Errors = { email?: string; password?: string };

function validate(email: string, password: string): Errors {
  const errors: Errors = {};
  const trimmed = email.trim();
  if (trimmed === '') {
    errors.email = 'Enter your email address.';
  } else if (!/^[^\s@]+@[^\s@]+$/.test(trimmed)) {
    errors.email = 'Enter a valid email address.';
  }
  if (password === '') {
    errors.password = 'Enter your password.';
  }
  return errors;
}

/**
 * Step 1 of the sign-in (G8-34): email and password. A correct password starts a pre-MFA session; the
 * second factor follows. Every refusal reads the same (the server does not say which part was wrong).
 */
export function SignInPage({ notice }: { notice?: string | undefined }) {
  const { signIn } = useSession();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    document.title = 'Admin · Sign in';
  }, []);

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    const found = validate(email, password);
    setErrors(found);
    setFailure(undefined);
    if (Object.keys(found).length > 0) return;
    setSubmitting(true);
    try {
      await signIn(email.trim(), password);
    } catch (error: unknown) {
      setFailure(
        problemMessage(error, 'Sign-in failed. Try again.').replace(
          'The password or code is not correct.',
          'The email address or password is not correct.',
        ),
      );
      setPassword('');
      setSubmitting(false);
    }
  }

  return (
    <Card>
      <div className="space-y-5 sm:p-2">
        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">Sign in</h1>
          <p className="text-sm text-text-muted">
            Platform administration, for the platform team only. Sign-in needs your password and
            your authenticator.
          </p>
        </div>
        {notice !== undefined && <Alert tone="info" title={notice} />}
        {failure !== undefined && (
          <Alert tone="error" title="Sign-in failed">
            {failure}
          </Alert>
        )}
        <form noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-4">
          <TextField
            label="Email address"
            type="email"
            name="email"
            autoComplete="username"
            value={email}
            onChange={(e) => {
              setEmail(e.target.value);
            }}
            error={errors.email}
            required
          />
          <TextField
            label="Password"
            type="password"
            name="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value);
            }}
            error={errors.password}
            required
          />
          <Button type="submit" loading={submitting} className="w-full">
            {submitting ? 'Checking…' : 'Continue'}
          </Button>
        </form>
      </div>
    </Card>
  );
}
