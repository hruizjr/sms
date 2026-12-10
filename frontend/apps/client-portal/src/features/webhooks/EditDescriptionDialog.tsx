import { Button, Dialog } from '@sms/ui';
import { useId, useRef, useState, type SyntheticEvent } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { TextField } from '../../components/form/Field';
import { ApiError, type WebhookEndpoint } from '../../lib/api/client';
import { useSession } from '../auth/session';
import { MAX_DESCRIPTION, webhookErrorMessage } from './webhooks';

/** Changes an endpoint's description (empty removes it). */
export function EditDescriptionDialog({
  endpoint,
  onClose,
  onSaved,
  onGone,
}: {
  endpoint: WebhookEndpoint | undefined;
  onClose: () => void;
  onSaved: (endpoint: WebhookEndpoint) => void;
  onGone: () => void;
}) {
  const { api } = useSession();
  const formId = useId();
  const [description, setDescription] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const [shownFor, setShownFor] = useState<string | undefined>(undefined);
  if (shownFor !== endpoint?.id) {
    setShownFor(endpoint?.id);
    setDescription(endpoint?.description ?? '');
    setError(undefined);
    setFailure(undefined);
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>, target: WebhookEndpoint) {
    event.preventDefault();
    if (inFlight.current) return;
    setFailure(undefined);
    const trimmed = description.trim();
    if (Array.from(trimmed).length > MAX_DESCRIPTION) {
      setError(`Use at most ${String(MAX_DESCRIPTION)} characters.`);
      return;
    }
    inFlight.current = true;
    setSaving(true);
    try {
      onSaved(
        await api.updateWebhookEndpoint(target.id, {
          description: trimmed === '' ? null : trimmed,
        }),
      );
    } catch (e: unknown) {
      if (e instanceof ApiError && e.status === 404) {
        onGone();
      } else if (e instanceof ApiError && e.problemType === 'validation-error') {
        setError(
          e.problem?.errors?.find((x) => x.pointer === '/description')?.detail ??
            'The description is invalid.',
        );
      } else if (!(e instanceof ApiError && e.status === 401)) {
        setFailure(webhookErrorMessage(e, 'The description could not be saved. Try again.'));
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
      title="Edit description"
      footer={
        endpoint !== undefined && (
          <>
            <Button variant="secondary" disabled={saving} onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" form={formId} loading={saving}>
              {saving ? 'Saving…' : 'Save'}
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
          <TextField
            label="Description"
            name="description"
            autoComplete="off"
            maxLength={MAX_DESCRIPTION}
            value={description}
            onChange={(e) => {
              setDescription(e.target.value);
              setError(undefined);
            }}
            error={error}
            hint="Leave empty to remove it."
            disabled={saving}
            data-autofocus
          />
        </form>
      )}
    </Dialog>
  );
}
