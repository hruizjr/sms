import { Alert, Button, Dialog, TextAreaField, TextField } from '@sms/ui';
import { useId, useRef, useState, type SyntheticEvent } from 'react';
import { ApiError, type SenderIdRequest } from '../../lib/api/client';
import { useSession } from '../auth/session';
import {
  MAX_PURPOSE,
  MAX_REFERENCE,
  MAX_SENDER_ID,
  MIN_PURPOSE,
  characters,
  senderIdErrorMessage,
} from './senderIds';

type Errors = { senderId?: string; purpose?: string; reference?: string };

// Control characters (C0 and DEL), refused by the server in every field.
// eslint-disable-next-line no-control-regex
const CONTROL = /[\u0000-\u001f\u007f]/;

/**
 * The request form (owners only, sender_ids:request): the sender ID, what it will be used for and an optional
 * reference of the organization's own. No documents are uploaded. A platform operator approves or rejects the
 * request; the server is the authority on every rule checked here.
 */
export function RequestSenderIdDialog({
  open,
  onClose,
  onRequested,
}: {
  open: boolean;
  onClose: () => void;
  onRequested: (request: SenderIdRequest) => void;
}) {
  const { api } = useSession();
  const formId = useId();
  const [senderId, setSenderId] = useState('');
  const [purpose, setPurpose] = useState('');
  const [reference, setReference] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);

  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (open) {
      setSenderId('');
      setPurpose('');
      setReference('');
      setErrors({});
      setFailure(undefined);
    }
  }

  function validate(): Errors {
    const found: Errors = {};
    const length = characters(senderId);
    if (length === 0) found.senderId = 'Enter the sender ID.';
    else if (length > MAX_SENDER_ID || CONTROL.test(senderId))
      found.senderId = `Use 1 to ${String(MAX_SENDER_ID)} characters.`;
    else if (senderId.trim() !== senderId)
      found.senderId = 'Remove the spaces at the start or end.';
    const purposeLength = characters(purpose.trim());
    if (purposeLength < MIN_PURPOSE || purposeLength > MAX_PURPOSE || CONTROL.test(purpose))
      found.purpose = `Describe what it will be used for in ${String(MIN_PURPOSE)} to ${String(MAX_PURPOSE)} characters, on one line.`;
    if (characters(reference.trim()) > MAX_REFERENCE || CONTROL.test(reference))
      found.reference = `Use at most ${String(MAX_REFERENCE)} characters.`;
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
      const trimmedReference = reference.trim();
      const created = await api.createSenderIdRequest({
        sender_id: senderId,
        purpose: purpose.trim(),
        ...(trimmedReference === '' ? {} : { customer_reference: trimmedReference }),
      });
      onRequested(created);
    } catch (error: unknown) {
      if (error instanceof ApiError && error.problemType === 'validation-error') {
        const fromServer: Errors = {};
        for (const e of error.problem?.errors ?? []) {
          if (e.pointer === '/sender_id') fromServer.senderId = e.detail;
          if (e.pointer === '/purpose') fromServer.purpose = e.detail;
          if (e.pointer === '/customer_reference') fromServer.reference = e.detail;
        }
        setErrors(fromServer);
        setFailure('Check the highlighted fields.');
      } else if (!(error instanceof ApiError && error.status === 401)) {
        setFailure(senderIdErrorMessage(error, 'The request could not be sent. Try again.'));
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
      title="Request a sender ID"
      description="The name your recipients see as the sender. The platform reviews each request; you can send with it once it is approved."
      footer={
        <>
          <Button variant="secondary" disabled={saving} onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" form={formId} loading={saving}>
            {saving ? 'Sending…' : 'Send request'}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-5">
        {failure !== undefined && <Alert tone="error" title={failure} />}
        <TextField
          label="Sender ID"
          name="sender_id"
          autoComplete="off"
          spellCheck={false}
          maxLength={MAX_SENDER_ID}
          placeholder="For example: EXAMPLECO"
          value={senderId}
          onChange={(e) => {
            setSenderId(e.target.value);
            setErrors((current) => ({ ...current, senderId: undefined }));
          }}
          error={errors.senderId}
          hint={`1 to ${String(MAX_SENDER_ID)} characters. Upper and lower case count as the same sender ID.`}
          disabled={saving}
          required
          data-autofocus
        />
        <TextAreaField
          label="Purpose"
          name="purpose"
          rows={3}
          maxLength={MAX_PURPOSE}
          placeholder="For example: order confirmations and delivery updates"
          value={purpose}
          onChange={(e) => {
            setPurpose(e.target.value);
            setErrors((current) => ({ ...current, purpose: undefined }));
          }}
          error={errors.purpose}
          hint={`What your organization will send with it, ${String(MIN_PURPOSE)} to ${String(MAX_PURPOSE)} characters.`}
          disabled={saving}
          required
        />
        <TextField
          label="Your reference (optional)"
          name="customer_reference"
          autoComplete="off"
          maxLength={MAX_REFERENCE}
          value={reference}
          onChange={(e) => {
            setReference(e.target.value);
            setErrors((current) => ({ ...current, reference: undefined }));
          }}
          error={errors.reference}
          hint="For example, your internal ticket number."
          disabled={saving}
        />
      </form>
    </Dialog>
  );
}
