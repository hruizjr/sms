import { Alert, Button, Dialog, TextAreaField, type ButtonVariant } from '@sms/ui';
import { useState, type ReactNode, type SyntheticEvent } from 'react';
import { fieldError, problemMessage } from '../../lib/problems';
import { FreshMfaCancelled, useFreshMfa } from './FreshMfa';
import { MAX_REASON, validateReason } from './reason';

export type ReasonDialogProps = {
  open: boolean;
  onClose: () => void;
  title: string;
  description: ReactNode;
  confirmLabel: string;
  confirmVariant?: ButtonVariant;
  /** Fields of the action itself, shown above the reason. */
  children?: ReactNode;
  /**
   * Checks the action's own fields before anything is sent; returns false to stop (the fields show
   * their errors).
   */
  validate?: () => boolean;
  /**
   * Sends the action with the reason (trimmed). Server field errors other than the reason can be read
   * from the thrown error by the caller (see onError).
   */
  run: (reason: string) => Promise<void>;
  /** Called with a failed action's error, so that the caller can show its own field errors. */
  onError?: (error: unknown) => void;
  /**
   * The reason field's label, hint and request field (default: "Reason", the audit hint and "reason").
   * A source-address reveal asks for its investigation justification instead (G8-76).
   */
  reasonLabel?: string;
  reasonHint?: string;
  reasonField?: string;
};

/**
 * The shared dialog of every sensitive administrative action (G8-15, G8-37; DG-9.4): the action's own
 * fields, the internal reason (10 to 500 characters), and fresh MFA when the server asks for it. The
 * dialog cannot be dismissed while the request is in flight, and a repeated click sends nothing more.
 */
export function ReasonDialog({
  open,
  onClose,
  title,
  description,
  confirmLabel,
  confirmVariant = 'primary',
  children,
  validate,
  run,
  onError,
  reasonLabel = 'Reason',
  reasonHint = 'Why you are doing this, for the platform administration audit (10 to 500 characters).',
  reasonField = 'reason',
}: ReasonDialogProps) {
  const withFreshMfa = useFreshMfa();
  const [reason, setReason] = useState('');
  const [reasonError, setReasonError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [submitting, setSubmitting] = useState(false);

  function close() {
    setReason('');
    setReasonError(undefined);
    setFailure(undefined);
    onClose();
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    const trimmed = reason.trim();
    const invalidReason = validateReason(trimmed);
    const fieldsValid = validate?.() ?? true;
    setReasonError(invalidReason);
    setFailure(undefined);
    if (invalidReason !== undefined || !fieldsValid) return;
    setSubmitting(true);
    try {
      await withFreshMfa(() => run(trimmed));
      setSubmitting(false);
      setReason('');
    } catch (error: unknown) {
      setSubmitting(false);
      if (error instanceof FreshMfaCancelled) {
        setFailure('Not done: the action needs a current authenticator code.');
        return;
      }
      setReasonError(fieldError(error, `/${reasonField}`));
      onError?.(error);
      setFailure(problemMessage(error, 'The action failed. Try again.'));
    }
  }

  const formId = `reason-form-${title.replace(/\W+/g, '-').toLowerCase()}`;
  return (
    <Dialog
      open={open}
      onClose={close}
      dismissible={!submitting}
      title={title}
      description={description}
      footer={
        <>
          <Button variant="secondary" disabled={submitting} onClick={close}>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant={confirmVariant} loading={submitting}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-4">
        {failure !== undefined && (
          <Alert tone="error" title="Not done">
            {failure}
          </Alert>
        )}
        {children}
        <TextAreaField
          label={reasonLabel}
          name={reasonField}
          rows={3}
          maxLength={MAX_REASON}
          value={reason}
          onChange={(e) => {
            // The reason is one line of text: line breaks and tabs become spaces.
            setReason(e.target.value.replace(/[\r\n\t]+/g, ' '));
          }}
          error={reasonError}
          hint={reasonHint}
          required
        />
      </form>
    </Dialog>
  );
}
