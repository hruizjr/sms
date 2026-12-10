import { Button, Dialog, Icon } from '@sms/ui';
import { useId, useRef, useState, type SyntheticEvent } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { TextField } from '../../components/form/Field';
import { ApiError, type WebhookEndpointWithSecret } from '../../lib/api/client';
import { useSession } from '../auth/session';
import { MAX_DESCRIPTION, MAX_URL, webhookErrorMessage } from './webhooks';

type Errors = { url?: string; description?: string; password?: string };

/**
 * The add form: the endpoint's https URL, an optional description and the owner's current password
 * (re-authentication; the server checks it and also refuses private or local hosts). The password is held in this
 * component's state only while the dialog is in use and is cleared after every attempt.
 */
export function AddEndpointDialog({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (created: WebhookEndpointWithSecret) => void;
}) {
  const { api } = useSession();
  const formId = useId();
  const [url, setUrl] = useState('');
  const [description, setDescription] = useState('');
  const [password, setPassword] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);

  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (open) {
      setUrl('');
      setDescription('');
      setPassword('');
      setErrors({});
      setFailure(undefined);
    }
  }

  function validate(): Errors {
    const found: Errors = {};
    const trimmed = url.trim();
    if (trimmed === '') found.url = 'Enter the endpoint’s URL.';
    else if (!trimmed.toLowerCase().startsWith('https://'))
      found.url = 'The URL must start with https://.';
    if (Array.from(description.trim()).length > MAX_DESCRIPTION)
      found.description = `Use at most ${String(MAX_DESCRIPTION)} characters.`;
    if (password === '') found.password = 'Enter your current password to confirm.';
    return found;
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    const found = validate();
    setErrors(found);
    setFailure(undefined);
    if (Object.keys(found).length > 0) return;
    inFlight.current = true;
    setSaving(true);
    try {
      const trimmed = description.trim();
      const result = await api.createWebhookEndpoint({
        url: url.trim(),
        description: trimmed === '' ? null : trimmed,
        current_password: password,
      });
      setPassword('');
      onCreated(result);
    } catch (error: unknown) {
      setPassword('');
      if (error instanceof ApiError && error.problemType === 'reauthentication-failed') {
        setErrors({
          password:
            'The password is incorrect, or your account is temporarily locked after too many attempts.',
        });
      } else if (error instanceof ApiError && error.problemType === 'validation-error') {
        const fromServer: Errors = {};
        for (const e of error.problem?.errors ?? []) {
          if (e.pointer === '/url') fromServer.url = e.detail;
          if (e.pointer === '/description') fromServer.description = e.detail;
          if (e.pointer === '/current_password') fromServer.password = e.detail;
        }
        setErrors(fromServer);
        setFailure('Check the highlighted fields.');
      } else if (!(error instanceof ApiError && error.status === 401)) {
        setFailure(webhookErrorMessage(error, 'The endpoint could not be added. Try again.'));
      }
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      dismissible={!saving}
      title="Add callback endpoint"
      description="We will send a signed POST to this URL each time one of your messages changes status. The signing secret is shown once, right after the endpoint is added."
      footer={
        <>
          <Button variant="secondary" disabled={saving} onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" form={formId} loading={saving}>
            {saving ? 'Adding…' : 'Add endpoint'}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-5">
        {failure !== undefined && <Alert tone="error" title={failure} />}
        <TextField
          label="Endpoint URL"
          name="url"
          type="url"
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          maxLength={MAX_URL}
          placeholder="https://hooks.example.com/sms-status"
          value={url}
          onChange={(e) => {
            setUrl(e.target.value);
            setErrors((current) => ({ ...current, url: undefined }));
          }}
          error={errors.url}
          hint="Must use https and a public host. Redirects are not followed."
          disabled={saving}
          data-autofocus
        />
        <TextField
          label="Description (optional)"
          name="description"
          autoComplete="off"
          maxLength={MAX_DESCRIPTION}
          placeholder="For example: Order system"
          value={description}
          onChange={(e) => {
            setDescription(e.target.value);
            setErrors((current) => ({ ...current, description: undefined }));
          }}
          error={errors.description}
          disabled={saving}
        />
        <div className="space-y-3 rounded-control border border-border bg-surface-subtle p-4">
          <p className="flex items-center gap-2 text-sm font-medium text-text">
            <Icon name="lock" className="text-text-muted" />
            Confirm it’s you
          </p>
          <TextField
            label="Your current password"
            type="password"
            name="current_password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value);
              setErrors((current) => ({ ...current, password: undefined }));
            }}
            error={errors.password}
            hint="Repeated wrong attempts lock your account for 15 minutes."
            disabled={saving}
            required
          />
        </div>
      </form>
    </Dialog>
  );
}
