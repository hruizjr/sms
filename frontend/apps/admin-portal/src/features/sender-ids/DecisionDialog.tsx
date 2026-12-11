import { TextAreaField, TextField } from '@sms/ui';
import { useState } from 'react';
import { fieldError } from '../../lib/problems';
import { ReasonDialog } from '../step-up/ReasonDialog';
import {
  MAX_CUSTOMER_REASON,
  MAX_PROVISIONING_REFERENCE,
  validateCustomerReason,
  validateProvisioningReference,
} from './senderIds';

export type Decision = 'approve' | 'reject' | 'suspend' | 'reinstate' | 'revoke';

/** The fields a decision sends besides the internal reason. */
export type DecisionFields = { provisioningReference: string; customerReason: string | undefined };

type DecisionInfo = {
  title: (senderId: string) => string;
  description: string;
  confirmLabel: string;
  danger: boolean;
  /** Approvals record M360's provisioning reference (R7). */
  provisioning: boolean;
  /** Rejecting, suspending and revoking need a reason for the customer (G8-70). */
  customerReasonRequired: boolean;
  done: (senderId: string) => string;
};

export const DECISIONS: Record<Decision, DecisionInfo> = {
  approve: {
    title: (s) => `Approve ${s}?`,
    description:
      'The organization becomes the only holder of this sender ID and can send with it at once. Another organization holding the same sender ID makes the approval fail.',
    confirmLabel: 'Approve',
    danger: false,
    provisioning: true,
    customerReasonRequired: false,
    done: (s) => `${s} was approved.`,
  },
  reject: {
    title: (s) => `Reject the request for ${s}?`,
    description:
      'The customer sees the reason written for them in the client portal and in their audit log.',
    confirmLabel: 'Reject request',
    danger: true,
    provisioning: false,
    customerReasonRequired: true,
    done: (s) => `The request for ${s} was rejected.`,
  },
  suspend: {
    title: (s) => `Suspend ${s}?`,
    description:
      'New messages with it are refused. Queued messages wait, and expire if the suspension outlasts their maximum age. Messages already handed to the provider are not affected.',
    confirmLabel: 'Suspend',
    danger: true,
    provisioning: false,
    customerReasonRequired: true,
    done: (s) => `${s} was suspended.`,
  },
  reinstate: {
    title: (s) => `Reinstate ${s}?`,
    description: 'The organization can send with it again, and held messages continue.',
    confirmLabel: 'Reinstate',
    danger: false,
    provisioning: false,
    customerReasonRequired: false,
    done: (s) => `${s} was reinstated.`,
  },
  revoke: {
    title: (s) => `Revoke ${s}?`,
    description:
      'This cannot be undone: queued messages accepted with it are rejected, and the organization needs a new request and approval to hold it again. Messages already handed to the provider are not affected.',
    confirmLabel: 'Revoke',
    danger: true,
    provisioning: false,
    customerReasonRequired: true,
    done: (s) => `${s} was revoked.`,
  },
};

/**
 * One sender ID decision (sender_ids:approve): its own fields (M360's provisioning reference for an
 * approval; the reason for the customer, required to reject, suspend or revoke), the internal reason and
 * fresh MFA through the shared reason dialog. The customer reason is shown to the customer; the internal
 * reason and the provisioning reference never are.
 */
export function DecisionDialog({
  decision,
  senderId,
  onClose,
  send,
  onError,
}: {
  decision: Decision | undefined;
  senderId: string;
  onClose: () => void;
  send: (reason: string, fields: DecisionFields) => Promise<void>;
  onError?: (error: unknown) => void;
}) {
  const info = DECISIONS[decision ?? 'approve'];
  const [reference, setReference] = useState('');
  const [customerReason, setCustomerReason] = useState('');
  const [referenceError, setReferenceError] = useState<string | undefined>(undefined);
  const [customerReasonError, setCustomerReasonError] = useState<string | undefined>(undefined);

  function close() {
    setReference('');
    setCustomerReason('');
    setReferenceError(undefined);
    setCustomerReasonError(undefined);
    onClose();
  }

  return (
    <ReasonDialog
      open={decision !== undefined}
      onClose={close}
      title={info.title(senderId)}
      description={info.description}
      confirmLabel={info.confirmLabel}
      confirmVariant={info.danger ? 'danger' : 'primary'}
      validate={() => {
        const refError = info.provisioning
          ? validateProvisioningReference(reference.trim())
          : undefined;
        const reasonError = validateCustomerReason(
          customerReason.trim(),
          info.customerReasonRequired,
        );
        setReferenceError(refError);
        setCustomerReasonError(reasonError);
        return refError === undefined && reasonError === undefined;
      }}
      run={async (reason) => {
        const trimmed = customerReason.trim();
        await send(reason, {
          provisioningReference: reference.trim(),
          customerReason: trimmed === '' ? undefined : trimmed,
        });
        setReference('');
        setCustomerReason('');
      }}
      onError={(error) => {
        setReferenceError(fieldError(error, '/provisioning_reference'));
        setCustomerReasonError(fieldError(error, '/customer_reason'));
        onError?.(error);
      }}
    >
      {info.provisioning && (
        <TextField
          label="M360 provisioning reference"
          name="provisioning_reference"
          autoComplete="off"
          spellCheck={false}
          maxLength={MAX_PROVISIONING_REFERENCE}
          value={reference}
          onChange={(e) => {
            setReference(e.target.value);
            setReferenceError(undefined);
          }}
          error={referenceError}
          hint="Recorded in the platform audit and the sender ID’s history; never shown to the customer."
          required
        />
      )}
      <TextAreaField
        label={
          info.customerReasonRequired
            ? 'Reason for the customer'
            : 'Reason for the customer (optional)'
        }
        name="customer_reason"
        rows={2}
        maxLength={MAX_CUSTOMER_REASON}
        value={customerReason}
        onChange={(e) => {
          setCustomerReason(e.target.value.replace(/[\r\n\t]+/g, ' '));
          setCustomerReasonError(undefined);
        }}
        error={customerReasonError}
        hint="Shown to the organization in the client portal and its audit log (10 to 500 characters)."
        required={info.customerReasonRequired}
      />
    </ReasonDialog>
  );
}
