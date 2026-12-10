import { Button, Dialog } from '@sms/ui';
import { useId, useRef, useState, type SyntheticEvent } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { TextField } from '../../components/form/Field';
import {
  ApiError,
  type WebhookEndpoint,
  type WebhookEndpointWithSecret,
} from '../../lib/api/client';
import { useSession } from '../auth/session';
import { webhookErrorMessage } from './webhooks';

/** Confirmation, with the owner's current password, before replacing an endpoint's signing secret. */
export function RotateSecretDialog({
  endpoint,
  onClose,
  onRotated,
  onGone,
}: {
  endpoint: WebhookEndpoint | undefined;
  onClose: () => void;
  onRotated: (result: WebhookEndpointWithSecret) => void;
  onGone: () => void;
}) {
  const { api } = useSession();
  const formId = useId();
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const [shownFor, setShownFor] = useState<string | undefined>(undefined);
  if (shownFor !== endpoint?.id) {
    setShownFor(endpoint?.id);
    setPassword('');
    setError(undefined);
    setFailure(undefined);
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>, target: WebhookEndpoint) {
    event.preventDefault();
    if (inFlight.current) return;
    setFailure(undefined);
    if (password === '') {
      setError('Enter your current password to confirm.');
      return;
    }
    inFlight.current = true;
    setSaving(true);
    try {
      const result = await api.rotateWebhookEndpointSecret(target.id, password);
      setPassword('');
      onRotated(result);
    } catch (e: unknown) {
      setPassword('');
      if (e instanceof ApiError && e.status === 404) {
        onGone();
      } else if (e instanceof ApiError && e.problemType === 'reauthentication-failed') {
        setError(
          'The password is incorrect, or your account is temporarily locked after too many attempts.',
        );
      } else if (!(e instanceof ApiError && e.status === 401)) {
        setFailure(webhookErrorMessage(e, 'The secret could not be replaced. Try again.'));
      }
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
  }

  return (
    <Dialog
      open={endpoint !== undefined}
      onClose={onClose}
      dismissible={!saving}
      title="Replace signing secret?"
      description="The current secret stops working immediately: update your endpoint’s verification with the new secret, which is shown once."
      footer={
        endpoint !== undefined && (
          <>
            <Button variant="secondary" disabled={saving} onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" form={formId} loading={saving}>
              {saving ? 'Replacing…' : 'Replace secret'}
            </Button>
          </>
        )
      }
    >
      {endpoint !== undefined && (
        <form
          id={formId}
          noValidate
          onSubmit={(e) => void onSubmit(e, endpoint)}
          className="space-y-4"
        >
          {failure !== undefined && <Alert tone="error" title={failure} />}
          <p className="rounded-control border border-border bg-surface-subtle px-3 py-2 font-mono text-xs break-all text-text-muted">
            {endpoint.url}
          </p>
          <TextField
            label="Your current password"
            type="password"
            name="current_password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value);
              setError(undefined);
            }}
            error={error}
            disabled={saving}
            required
            data-autofocus
          />
        </form>
      )}
    </Dialog>
  );
}
