import { Badge, Button, SelectField, TextAreaField, TextField } from '@sms/ui';
import { useState } from 'react';
import type {
  Organization,
  SenderIdSharingAuthorization,
  SenderIdSharingOperationResult,
} from '../../lib/api/client';
import { fieldError, problemMessage } from '../../lib/problems';
import { useSession } from '../auth/session';
import { ReasonDialog } from '../step-up/ReasonDialog';
import {
  MAX_CUSTOMER_REASON,
  MAX_PROVISIONING_REFERENCE,
  validateCustomerReason,
  validateProvisioningReference,
} from './senderIds';
import {
  EMPTY_TERMS,
  MAX_MEMBERS,
  TERMS_FIELDS,
  termsBody,
  termsDraft,
  termsValid,
  validateMembers,
  validateTerms,
  type TermsDraft,
  type TermsErrors,
} from './sharing';

/*
 * The dialogs of sender ID sharing authorizations (Phase 4 Group 8, pull request 8.5b; G8-69, TD-3): record
 * and renew (documented terms and member organizations), end (the holder kept, the reason for the customers
 * whose sender ID is revoked) and abandon. Each goes through the shared reason dialog with fresh MFA; only
 * Super Admins have the permission, and the server decides.
 */

export type Member = { id: string; name: string };

/** Picks the member organizations by searching the organization registry. */
function MemberPicker({
  members,
  onChange,
  error,
}: {
  members: Member[];
  onChange: (members: Member[]) => void;
  error: string | undefined;
}) {
  const { api } = useSession();
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<Organization[] | undefined>(undefined);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState<string | undefined>(undefined);

  async function search() {
    setSearching(true);
    setSearchError(undefined);
    try {
      const page = await api.listOrganizations({ q: query.trim() });
      setResults(page.data);
    } catch (e: unknown) {
      setSearchError(problemMessage(e, 'Organizations could not be searched.'));
    } finally {
      setSearching(false);
    }
  }

  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium text-text">Member organizations</legend>
      <p className="text-xs text-text-muted">
        2 to {MAX_MEMBERS} organizations, including every organization that holds the sender ID now.
      </p>
      {members.length > 0 && (
        <ul className="flex flex-wrap gap-2" aria-label="Chosen organizations">
          {members.map((m) => (
            <li key={m.id} className="flex items-center gap-1">
              <Badge tone="info">{m.name}</Badge>
              <Button
                variant="ghost"
                size="sm"
                aria-label={`Remove ${m.name}`}
                onClick={() => {
                  onChange(members.filter((x) => x.id !== m.id));
                }}
              >
                Remove
              </Button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex items-end gap-2">
        <div className="min-w-0 flex-1">
          <TextField
            label="Find an organization"
            name="organization_search"
            autoComplete="off"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                void search();
              }
            }}
            error={searchError}
          />
        </div>
        <Button
          variant="secondary"
          loading={searching}
          onClick={() => {
            void search();
          }}
        >
          Search
        </Button>
      </div>
      {results !== undefined && (
        <ul className="max-h-40 space-y-1 overflow-y-auto" aria-label="Organizations found">
          {results.length === 0 && (
            <li className="text-sm text-text-muted">No organization found.</li>
          )}
          {results.map((o) => {
            const chosen = members.some((m) => m.id === o.id);
            return (
              <li key={o.id} className="flex items-center justify-between gap-2 text-sm">
                <span className="min-w-0 break-words text-text">{o.display_name}</span>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={chosen}
                  aria-label={`Add ${o.display_name}`}
                  onClick={() => {
                    onChange([...members, { id: o.id, name: o.display_name }]);
                  }}
                >
                  {chosen ? 'Added' : 'Add'}
                </Button>
              </li>
            );
          })}
        </ul>
      )}
      {error !== undefined && <p className="text-xs font-medium text-danger">{error}</p>}
    </fieldset>
  );
}

function TermsFields({
  draft,
  errors,
  onChange,
}: {
  draft: TermsDraft;
  errors: TermsErrors;
  onChange: (draft: TermsDraft, field: keyof TermsDraft) => void;
}) {
  const set = (field: keyof TermsDraft) => (value: string) => {
    onChange({ ...draft, [field]: value.replace(/[\r\n\t]+/g, ' ') }, field);
  };
  return (
    <fieldset className="space-y-3">
      <legend className="text-sm font-medium text-text">Documented authorization</legend>
      <TextField
        label="Document reference"
        name="document_reference"
        autoComplete="off"
        maxLength={128}
        value={draft.documentReference}
        onChange={(e) => {
          set('documentReference')(e.target.value);
        }}
        error={errors.documentReference}
        hint="No file is uploaded: identify the document kept outside the platform."
        required
      />
      <TextAreaField
        label="Document description"
        name="document_description"
        rows={2}
        maxLength={500}
        value={draft.documentDescription}
        onChange={(e) => {
          set('documentDescription')(e.target.value);
        }}
        error={errors.documentDescription}
        required
      />
      <TextField
        label="Document date"
        name="document_date"
        type="date"
        value={draft.documentDate}
        onChange={(e) => {
          set('documentDate')(e.target.value);
        }}
        error={errors.documentDate}
        required
      />
      <TextField
        label="Approved by (carrier or partner)"
        name="approval_party"
        autoComplete="off"
        maxLength={128}
        value={draft.approvalParty}
        onChange={(e) => {
          set('approvalParty')(e.target.value);
        }}
        error={errors.approvalParty}
        required
      />
      <TextField
        label="Approval reference"
        name="approval_reference"
        autoComplete="off"
        maxLength={128}
        value={draft.approvalReference}
        onChange={(e) => {
          set('approvalReference')(e.target.value);
        }}
        error={errors.approvalReference}
        required
      />
      <TextField
        label="Approval date"
        name="approval_date"
        type="date"
        value={draft.approvalDate}
        onChange={(e) => {
          set('approvalDate')(e.target.value);
        }}
        error={errors.approvalDate}
        required
      />
      <TextField
        label="Ends (optional)"
        name="expires_at"
        type="datetime-local"
        value={draft.expiresAt}
        onChange={(e) => {
          set('expiresAt')(e.target.value);
        }}
        error={errors.expiresAt}
        hint="When the external authorization ends; your time zone. Leave empty if it has no end."
      />
      <TextAreaField
        label="Note for the organizations"
        name="customer_note"
        rows={2}
        maxLength={500}
        value={draft.customerNote}
        onChange={(e) => {
          set('customerNote')(e.target.value);
        }}
        error={errors.customerNote}
        hint="Shown to each member organization (10 to 500 characters). Never name the other organizations."
        required
      />
    </fieldset>
  );
}

function serverTermsErrors(error: unknown): TermsErrors {
  const out: TermsErrors = {};
  for (const [key, name] of Object.entries(TERMS_FIELDS) as [keyof TermsDraft, string][]) {
    const message = fieldError(error, `/terms/${name}`);
    if (message !== undefined) out[key] = message;
  }
  return out;
}

/** Done: what the administrator is told after an operation was recorded. */
export function operationDone(what: string, result: SenderIdSharingOperationResult): string {
  if (result.abandoned) {
    return 'A step could no longer succeed, so the system abandoned the operation and its authorization. Nothing was shared; check the terms and record it again.';
  }
  if (result.completed) return `${what} Every step is done.`;
  return `${what} ${String(result.steps_completed)} of ${String(result.steps)} steps are done; the rest continue in the background.`;
}

/** Records a new authorization (mode "record") or renews one's terms (mode "renew"). */
export function SharingTermsDialog({
  mode,
  authorization,
  open,
  onClose,
  onDone,
}: {
  mode: 'record' | 'renew';
  authorization?: SenderIdSharingAuthorization;
  open: boolean;
  onClose: () => void;
  onDone: (message: string) => void;
}) {
  const { api } = useSession();
  const [senderId, setSenderId] = useState('');
  const [members, setMembers] = useState<Member[]>(
    authorization?.members.map((m) => ({ id: m.organization_id, name: m.organization_name })) ?? [],
  );
  const [draft, setDraft] = useState<TermsDraft>(
    authorization === undefined ? EMPTY_TERMS : termsDraft(authorization.terms),
  );
  const [reference, setReference] = useState('');
  const [errors, setErrors] = useState<TermsErrors>({});
  const [senderIdError, setSenderIdError] = useState<string | undefined>(undefined);
  const [membersError, setMembersError] = useState<string | undefined>(undefined);
  const [referenceError, setReferenceError] = useState<string | undefined>(undefined);
  const renew = mode === 'renew';
  const newMembers =
    authorization === undefined
      ? members.length
      : members.filter((m) => !authorization.members.some((x) => x.organization_id === m.id))
          .length;
  const referenceRequired = !renew || newMembers > 0;

  return (
    <ReasonDialog
      open={open}
      onClose={onClose}
      title={
        renew
          ? `Renew the terms of ${authorization?.comparison_key ?? ''}`
          : 'Record a sharing authorization'
      }
      description={
        renew
          ? 'New terms never end earlier than the current ones and keep every current holder. Holders suspended by an expiry are reinstated; new members’ pending requests are approved.'
          : 'The sender ID must be held by one organization, which must be a member. Each other member’s pending request for it is approved; a member without one can be approved later.'
      }
      confirmLabel={renew ? 'Renew terms' : 'Record authorization'}
      validate={() => {
        const termsErrors = validateTerms(draft, new Date());
        const sidError =
          !renew && senderId.trim() === '' ? 'Enter the sender ID exactly as held.' : undefined;
        const memberError = validateMembers(members.length);
        const refError =
          referenceRequired || reference.trim() !== ''
            ? validateProvisioningReference(reference.trim())
            : undefined;
        setErrors(termsErrors);
        setSenderIdError(sidError);
        setMembersError(memberError);
        setReferenceError(refError);
        return (
          termsValid(termsErrors) &&
          sidError === undefined &&
          memberError === undefined &&
          refError === undefined
        );
      }}
      run={async (reason) => {
        const organizationIds = members.map((m) => m.id);
        const terms = termsBody(draft);
        const result =
          renew && authorization !== undefined
            ? await api.renewSenderIdSharing(
                authorization.id,
                {
                  organizationIds,
                  terms,
                  provisioningReference: reference.trim() === '' ? undefined : reference.trim(),
                },
                reason,
              )
            : await api.recordSenderIdSharing(
                {
                  senderId: senderId.trim(),
                  organizationIds,
                  terms,
                  provisioningReference: reference.trim(),
                },
                reason,
              );
        onDone(
          operationDone(
            renew ? 'The new terms were recorded.' : 'The authorization was recorded.',
            result,
          ),
        );
      }}
      onError={(error) => {
        setErrors(serverTermsErrors(error));
        setSenderIdError(fieldError(error, '/sender_id'));
        setMembersError(fieldError(error, '/organization_ids'));
        setReferenceError(fieldError(error, '/provisioning_reference'));
      }}
    >
      {!renew && (
        <TextField
          label="Sender ID"
          name="sender_id"
          autoComplete="off"
          spellCheck={false}
          maxLength={32}
          value={senderId}
          onChange={(e) => {
            setSenderId(e.target.value);
            setSenderIdError(undefined);
          }}
          error={senderIdError}
          hint="Exactly as the organization holds it."
          required
        />
      )}
      <MemberPicker
        members={members}
        onChange={(next) => {
          setMembers(next);
          setMembersError(undefined);
        }}
        error={membersError}
      />
      <TermsFields
        draft={draft}
        errors={errors}
        onChange={(next, field) => {
          setDraft(next);
          setErrors((current) => ({ ...current, [field]: undefined }));
        }}
      />
      <TextField
        label={
          referenceRequired
            ? 'M360 provisioning reference'
            : 'M360 provisioning reference (optional)'
        }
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
        hint="Recorded with each member’s approval; never shown to customers."
        required={referenceRequired}
      />
    </ReasonDialog>
  );
}

/** Ends an active authorization, keeping one holder or none. */
export function EndSharingDialog({
  authorization,
  onClose,
  onDone,
}: {
  authorization: SenderIdSharingAuthorization | undefined;
  onClose: () => void;
  onDone: (message: string) => void;
}) {
  const { api } = useSession();
  const [keep, setKeep] = useState('');
  const [customerReason, setCustomerReason] = useState('');
  const [customerReasonError, setCustomerReasonError] = useState<string | undefined>(undefined);
  const holders = authorization?.holders ?? [];
  const revokes = holders.filter((h) => h.organization_id !== keep).length;

  return (
    <ReasonDialog
      open={authorization !== undefined}
      onClose={onClose}
      title={`End the sharing of ${authorization?.comparison_key ?? ''}?`}
      description="Every holder except the one kept has its sender ID revoked: queued messages with it are rejected and it cannot be undone. The holder kept becomes the only holder."
      confirmLabel="End authorization"
      confirmVariant="danger"
      validate={() => {
        const error = validateCustomerReason(customerReason.trim(), revokes > 0);
        setCustomerReasonError(error);
        return error === undefined;
      }}
      run={async (reason) => {
        if (authorization === undefined) return;
        const trimmed = customerReason.trim();
        const result = await api.endSenderIdSharing(
          authorization.id,
          {
            keepOrganizationId: keep === '' ? undefined : keep,
            customerReason: trimmed === '' ? undefined : trimmed,
          },
          reason,
        );
        onDone(operationDone('The authorization is ending.', result));
      }}
      onError={(error) => {
        setCustomerReasonError(fieldError(error, '/customer_reason'));
      }}
    >
      <SelectField
        label="Holder that keeps the sender ID"
        name="keep_organization_id"
        value={keep}
        onChange={(e) => {
          setKeep(e.target.value);
        }}
      >
        <option value="">None: revoke every holder</option>
        {holders.map((h) => (
          <option key={h.organization_id} value={h.organization_id}>
            {h.organization_name}
          </option>
        ))}
      </SelectField>
      <TextAreaField
        label={revokes > 0 ? 'Reason for the customers' : 'Reason for the customers (optional)'}
        name="customer_reason"
        rows={2}
        maxLength={MAX_CUSTOMER_REASON}
        value={customerReason}
        onChange={(e) => {
          setCustomerReason(e.target.value.replace(/[\r\n\t]+/g, ' '));
          setCustomerReasonError(undefined);
        }}
        error={customerReasonError}
        hint="Shown to each organization whose sender ID is revoked (10 to 500 characters)."
        required={revokes > 0}
      />
    </ReasonDialog>
  );
}

/** Abandons the operation in progress of an authorization. */
export function AbandonSharingDialog({
  authorization,
  onClose,
  onDone,
}: {
  authorization: SenderIdSharingAuthorization | undefined;
  onClose: () => void;
  onDone: (message: string) => void;
}) {
  const { api } = useSession();
  const preparing = authorization?.state === 'preparing';
  return (
    <ReasonDialog
      open={authorization !== undefined}
      onClose={onClose}
      title={`Abandon the operation of ${authorization?.comparison_key ?? ''}?`}
      description={
        preparing
          ? 'The authorization was not activated yet: it is abandoned with the operation.'
          : 'Steps already done are not undone. Recover with a renewal or by ending the authorization.'
      }
      confirmLabel="Abandon operation"
      confirmVariant="danger"
      run={async (reason) => {
        if (authorization === undefined) return;
        const result = await api.abandonSenderIdSharing(authorization.id, reason);
        onDone(
          result.authorization_abandoned
            ? 'The operation and its authorization were abandoned.'
            : 'The operation was abandoned.',
        );
      }}
    />
  );
}
