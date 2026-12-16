import type { BadgeTone, IconName } from '@sms/ui';
import type { SenderIdSharingTerms } from '../../lib/api/client';
import { characterCount } from '../../lib/text';

/*
 * Labels and rules of sender ID sharing authorizations (Phase 4 Group 8, pull request 8.5b; G8-69, G8-79,
 * TD-3, TD-17). The server may add values later, so an unknown one is shown as its code.
 */

const STATE_LABELS: Record<string, { label: string; tone: BadgeTone; icon: IconName } | undefined> =
  {
    preparing: { label: 'Preparing', tone: 'info', icon: 'clock' },
    active: { label: 'Active', tone: 'success', icon: 'check' },
    ended: { label: 'Ended', tone: 'neutral', icon: 'ban' },
    abandoned: { label: 'Abandoned', tone: 'warning', icon: 'ban' },
  };

export function sharingStateLabel(state: string): {
  label: string;
  tone: BadgeTone;
  icon: IconName;
} {
  return STATE_LABELS[state] ?? { label: state, tone: 'neutral', icon: 'info' };
}

const OPERATION_LABELS: Record<string, string | undefined> = {
  share: 'Share',
  renew_terms: 'Renew terms',
  end_authorization: 'End',
  expire: 'Expiry',
};

export function operationLabel(kind: string): string {
  return OPERATION_LABELS[kind] ?? kind;
}

const OPERATION_STATE_LABELS: Record<string, string | undefined> = {
  in_progress: 'In progress',
  completed: 'Completed',
  abandoned: 'Abandoned',
};

export function operationStateLabel(state: string): string {
  return OPERATION_STATE_LABELS[state] ?? state;
}

export const MIN_MEMBERS = 2;
export const MAX_MEMBERS = 50;

// eslint-disable-next-line no-control-regex -- the rule is precisely "no control characters"
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;

/** The terms as typed; dates are YYYY-MM-DD, the expiry a local date and time (or empty for none). */
export type TermsDraft = {
  documentReference: string;
  documentDescription: string;
  documentDate: string;
  approvalParty: string;
  approvalReference: string;
  approvalDate: string;
  customerNote: string;
  expiresAt: string;
};

export const EMPTY_TERMS: TermsDraft = {
  documentReference: '',
  documentDescription: '',
  documentDate: '',
  approvalParty: '',
  approvalReference: '',
  approvalDate: '',
  customerNote: '',
  expiresAt: '',
};

export type TermsErrors = Partial<Record<keyof TermsDraft, string>>;

/** The server's field names of the terms, for its field errors (`/terms/<name>`). */
export const TERMS_FIELDS: Record<keyof TermsDraft, string> = {
  documentReference: 'document_reference',
  documentDescription: 'document_description',
  documentDate: 'document_date',
  approvalParty: 'approval_party',
  approvalReference: 'approval_reference',
  approvalDate: 'approval_date',
  customerNote: 'customer_note',
  expiresAt: 'expires_at',
};

function text(value: string, min: number, max: number, empty: string): string | undefined {
  if (value === '') return empty;
  const length = characterCount(value);
  if (length < min) return `Enter at least ${String(min)} characters.`;
  if (length > max) return `Use at most ${String(max)} characters.`;
  if (CONTROL.test(value)) return 'Use one line of text, without line breaks or tabs.';
  return undefined;
}

const DATE = /^\d{4}-\d{2}-\d{2}$/;

/** Checks the terms as the server does; `now` is the current time (an expiry must be later). */
export function validateTerms(draft: TermsDraft, now: Date): TermsErrors {
  const errors: TermsErrors = {
    documentReference: text(
      draft.documentReference.trim(),
      1,
      128,
      'Enter the document’s reference.',
    ),
    documentDescription: text(draft.documentDescription.trim(), 1, 500, 'Describe the document.'),
    documentDate: DATE.test(draft.documentDate) ? undefined : 'Enter the document’s date.',
    approvalParty: text(
      draft.approvalParty.trim(),
      1,
      128,
      'Enter the carrier or partner that approved the sharing.',
    ),
    approvalReference: text(
      draft.approvalReference.trim(),
      1,
      128,
      'Enter the approval’s reference.',
    ),
    approvalDate: DATE.test(draft.approvalDate) ? undefined : 'Enter the approval’s date.',
    customerNote: text(
      draft.customerNote.trim(),
      10,
      500,
      'Enter the note the organizations will see.',
    ),
  };
  if (draft.expiresAt !== '') {
    const expires = new Date(draft.expiresAt);
    if (Number.isNaN(expires.getTime())) errors.expiresAt = 'Enter a valid date and time.';
    else if (expires.getTime() <= now.getTime()) errors.expiresAt = 'Choose a time in the future.';
  }
  return errors;
}

/** Whether the terms have no error. */
export function termsValid(errors: TermsErrors): boolean {
  return (Object.keys(TERMS_FIELDS) as (keyof TermsDraft)[]).every(
    (key) => errors[key] === undefined,
  );
}

/** The terms to send; the expiry (a local date and time) becomes an instant. */
export function termsBody(draft: TermsDraft): SenderIdSharingTerms {
  return {
    document_reference: draft.documentReference.trim(),
    document_description: draft.documentDescription.trim(),
    document_date: draft.documentDate,
    approval_party: draft.approvalParty.trim(),
    approval_reference: draft.approvalReference.trim(),
    approval_date: draft.approvalDate,
    customer_note: draft.customerNote.trim(),
    ...(draft.expiresAt === '' ? {} : { expires_at: new Date(draft.expiresAt).toISOString() }),
  };
}

/** A draft from recorded terms (renewal starts from the current terms). */
export function termsDraft(terms: SenderIdSharingTerms): TermsDraft {
  return {
    documentReference: terms.document_reference,
    documentDescription: terms.document_description,
    documentDate: terms.document_date,
    approvalParty: terms.approval_party,
    approvalReference: terms.approval_reference,
    approvalDate: terms.approval_date,
    customerNote: terms.customer_note,
    expiresAt: terms.expires_at === undefined ? '' : localDateTime(terms.expires_at),
  };
}

/** An instant as the value of a datetime-local input, in the browser's time zone. */
export function localDateTime(iso: string): string {
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${String(d.getFullYear())}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** The members' count rule; undefined when acceptable. */
export function validateMembers(count: number): string | undefined {
  if (count < MIN_MEMBERS) return `Choose at least ${String(MIN_MEMBERS)} organizations.`;
  if (count > MAX_MEMBERS) return `Choose at most ${String(MAX_MEMBERS)} organizations.`;
  return undefined;
}
