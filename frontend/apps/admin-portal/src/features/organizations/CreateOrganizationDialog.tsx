import { Alert, Button, Dialog, TextField } from '@sms/ui';
import { useState, type SyntheticEvent } from 'react';
import type { Organization } from '../../lib/api/client';
import { characterCount } from '../../lib/text';
import { fieldError, problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';

export const MAX_DISPLAY_NAME = 200;

// eslint-disable-next-line no-control-regex -- the rule is precisely "no control characters"
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;

export function validateDisplayName(name: string): string | undefined {
  const trimmed = name.trim();
  if (trimmed === '') return 'Enter the organization’s name.';
  if (characterCount(trimmed) > MAX_DISPLAY_NAME) {
    return `Use at most ${String(MAX_DISPLAY_NAME)} characters.`;
  }
  if (CONTROL.test(trimmed)) return 'Use one line of text, without line breaks or tabs.';
  return undefined;
}

/**
 * Creates an organization (tenants:create, G8-6). It starts pending: nobody can use it until it is
 * activated. Creation needs neither a reason nor fresh MFA (G8-37); it is recorded in the platform audit.
 * Its users and API keys are created outside this application (client user management is not part of
 * Group 8).
 */
export function CreateOrganizationDialog({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (organization: Organization) => void;
}) {
  const { api } = useSession();
  const [name, setName] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [submitting, setSubmitting] = useState(false);

  function close() {
    setName('');
    setError(undefined);
    setFailure(undefined);
    onClose();
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    const invalid = validateDisplayName(name);
    setError(invalid);
    setFailure(undefined);
    if (invalid !== undefined) return;
    setSubmitting(true);
    try {
      const created = await api.createOrganization(name.trim());
      setSubmitting(false);
      setName('');
      onCreated(created);
    } catch (e: unknown) {
      setSubmitting(false);
      setError(fieldError(e, '/display_name'));
      setFailure(problemMessage(e, 'The organization could not be created. Try again.'));
    }
  }

  return (
    <Dialog
      open={open}
      onClose={close}
      dismissible={!submitting}
      title="Create an organization"
      description="It starts as pending: its users cannot sign in and its API keys cannot send until you activate it."
      footer={
        <>
          <Button variant="secondary" disabled={submitting} onClick={close}>
            Cancel
          </Button>
          <Button type="submit" form="create-organization-form" loading={submitting}>
            Create
          </Button>
        </>
      }
    >
      <form
        id="create-organization-form"
        noValidate
        onSubmit={(e) => void onSubmit(e)}
        className="space-y-4"
      >
        {failure !== undefined && (
          <Alert tone="error" title="Not created">
            {failure}
          </Alert>
        )}
        <TextField
          label="Organization name"
          name="display_name"
          autoComplete="off"
          maxLength={MAX_DISPLAY_NAME}
          value={name}
          onChange={(e) => {
            setName(e.target.value);
          }}
          error={error}
          hint="The name shown to the platform team. Names need not be unique."
          required
        />
      </form>
    </Dialog>
  );
}
