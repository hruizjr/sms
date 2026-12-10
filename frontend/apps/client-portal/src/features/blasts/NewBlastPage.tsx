import { Button, Card, Icon } from '@sms/ui';
import {
  useEffect,
  useId,
  useRef,
  useState,
  type ChangeEvent,
  type ReactNode,
  type SyntheticEvent,
} from 'react';
import { Alert } from '../../components/feedback/Alert';
import { Skeleton } from '../../components/feedback/Skeleton';
import { SelectField, TextAreaField } from '../../components/form/Field';
import { PageHeader } from '../../components/layout/PageHeader';
import {
  ApiError,
  NetworkError,
  type BlastCreateRequest,
  type BlastPreview,
} from '../../lib/api/client';
import { costProblem, costText } from '../../lib/money';
import { navigate } from '../../lib/router';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { encodingLabel, formatDateTime } from '../messages/status';
import { MAX_FILE_BYTES, MAX_RECIPIENTS, countText, parseRecipients } from './recipients';

const MAX_CHARACTERS = 1600;

type Fields = { senderId: string; body: string; pasted: string };
type FieldErrors = Partial<Record<'senderId' | 'body' | 'recipients', string>>;
type SenderIds = { status: 'loading' } | { status: 'error' } | { status: 'loaded'; ids: string[] };
/** Recipients read from a file replace the pasted ones until the file is removed. */
type RecipientFile = { name: string; entries: string[]; skippedHeader: string | undefined };

function characterCount(text: string): number {
  return Array.from(text).length;
}

function defaultKey(): string {
  return crypto.randomUUID();
}

export type NewBlastPageProps = {
  /** Generates idempotency keys; injectable for tests. */
  newIdempotencyKey?: () => string;
};

/** Send one message text to many recipients (Phase 4 Group 10). */
export function NewBlastPage({ newIdempotencyKey = defaultKey }: NewBlastPageProps) {
  const session = useSignedInSession();
  useEffect(() => {
    document.title = 'New blast · Client Portal';
  }, []);
  return (
    <div>
      <PageHeader
        breadcrumbs={[{ to: '/blasts', label: 'Blasts' }]}
        title="New blast"
        description="Send one message to up to 100,000 Philippine mobile numbers. Every recipient gets their own message with its own status."
      />
      {hasPermission(session, 'messages:send') ? (
        <BlastForm newIdempotencyKey={newIdempotencyKey} />
      ) : (
        <Alert tone="info" title="Your role cannot send messages">
          You can view your organization’s blasts. Ask an owner of your organization’s account if
          you need to send SMS.
        </Alert>
      )}
    </div>
  );
}

function BlastForm({ newIdempotencyKey }: { newIdempotencyKey: () => string }) {
  const { api } = useSession();
  const fileId = useId();
  const [fields, setFields] = useState<Fields>({ senderId: '', body: '', pasted: '' });
  const [file, setFile] = useState<RecipientFile | undefined>(undefined);
  const [fileError, setFileError] = useState<string | undefined>(undefined);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [senderIds, setSenderIds] = useState<SenderIds>({ status: 'loading' });
  const [senderReload, setSenderReload] = useState(0);
  const [preview, setPreview] = useState<BlastPreview | undefined>(undefined);
  const [checking, setChecking] = useState(false);
  const [sending, setSending] = useState(false);
  const [failure, setFailure] = useState<{ title: string; detail: string } | undefined>(undefined);
  // One idempotency key per intended blast: reused on every retry of the same content (ADR-0018), so
  // a repeated click or a retry after a lost response cannot create a second blast.
  const intent = useRef<{ content: string; key: string } | undefined>(undefined);
  const inFlight = useRef(false);
  const reviewRef = useRef<HTMLDivElement>(null);
  const reviewing = preview !== undefined;

  useEffect(() => {
    if (reviewing) reviewRef.current?.focus();
  }, [reviewing]);

  useEffect(() => {
    let active = true;
    api.listSenderIds().then(
      (ids) => {
        if (!active) return;
        setSenderIds({ status: 'loaded', ids });
        if (ids.length === 1 && ids[0] !== undefined) {
          const only = ids[0];
          setFields((f) => (f.senderId === '' ? { ...f, senderId: only } : f));
        }
      },
      () => {
        if (active) setSenderIds({ status: 'error' });
      },
    );
    return () => {
      active = false;
    };
  }, [api, senderReload]);

  const entries = file?.entries ?? parseRecipients(fields.pasted, 'pasted').entries;

  function update(name: keyof Fields, value: string) {
    setFields((f) => ({ ...f, [name]: value }));
    setErrors((e) => ({ ...e, [name === 'pasted' ? 'recipients' : name]: undefined }));
  }

  async function onFile(event: ChangeEvent<HTMLInputElement>) {
    const chosen = event.target.files?.[0];
    event.target.value = ''; // choosing the same file again reads it again
    setFileError(undefined);
    setErrors((e) => ({ ...e, recipients: undefined }));
    if (chosen === undefined) return;
    if (chosen.size > MAX_FILE_BYTES) {
      setFileError('The file is larger than 3 MB. Split it into smaller blasts.');
      return;
    }
    try {
      const parsed = parseRecipients(await chosen.text(), 'csv');
      if (parsed.entries.length === 0) {
        setFileError(
          'The file holds no phone numbers. Put one number per line, or in the first column.',
        );
        return;
      }
      setFile({ name: chosen.name, ...parsed });
    } catch {
      setFileError('The file could not be read. Save it as CSV or plain text and try again.');
    }
  }

  function request(): BlastCreateRequest {
    return { sender_id: fields.senderId, body: fields.body, recipients: entries };
  }

  async function onReview(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const found: FieldErrors = {};
    if (fields.senderId === '') found.senderId = 'Choose a sender ID.';
    const length = characterCount(fields.body);
    if (fields.body.trim() === '') found.body = 'Enter the message text.';
    else if (length > MAX_CHARACTERS) {
      found.body = `The message is ${String(length)} characters; the maximum is ${String(MAX_CHARACTERS)}.`;
    }
    if (entries.length === 0) found.recipients = 'Add the recipients’ mobile numbers.';
    else if (entries.length > MAX_RECIPIENTS) {
      found.recipients = `There are ${countText(entries.length, 'entry', 'entries')}; one blast takes at most ${MAX_RECIPIENTS.toLocaleString('en-PH')}. Split the list into several blasts.`;
    }
    setErrors(found);
    setFailure(undefined);
    if (Object.keys(found).length > 0) return;
    setChecking(true);
    try {
      setPreview(await api.previewBlast(request()));
    } catch (error: unknown) {
      handleError(error, 'review');
    } finally {
      setChecking(false);
    }
  }

  async function send() {
    if (inFlight.current) return;
    inFlight.current = true;
    setSending(true);
    setFailure(undefined);
    const body = request();
    const content = JSON.stringify(body);
    if (intent.current?.content !== content) {
      intent.current = { content, key: newIdempotencyKey() };
    }
    try {
      const { blast } = await api.createBlast(body, intent.current.key);
      intent.current = undefined;
      navigate(`/blasts/${blast.id}?sent=1`);
    } catch (error: unknown) {
      handleError(error, 'send');
    } finally {
      inFlight.current = false;
      setSending(false);
    }
  }

  function handleError(error: unknown, step: 'review' | 'send') {
    if (error instanceof ApiError) {
      const detail = error.problem?.detail ?? 'The blast was not accepted.';
      switch (error.problemType) {
        case 'validation-error': {
          const found: FieldErrors = {};
          for (const e of error.problem?.errors ?? []) {
            if (e.pointer === '/sender_id') found.senderId = e.detail;
            if (e.pointer === '/body') found.body = e.detail;
            if (e.pointer?.startsWith('/recipients') === true) {
              found.recipients ??=
                e.pointer === '/recipients'
                  ? e.detail
                  : 'Some entries are not valid mobile numbers. Select Review blast to see them.';
            }
          }
          setErrors(found);
          setPreview(undefined);
          setFailure({ title: 'Check the highlighted fields', detail });
          return;
        }
        case 'recipient-opted-out':
          setPreview(undefined);
          setFailure({
            title: 'Every recipient has opted out',
            detail:
              'All the numbers are on an opt-out list, so the blast would send nothing. Nothing was sent.',
          });
          return;
        case 'sender-id-not-approved':
        case 'message-too-long':
          setPreview(undefined);
          setFailure({ title: error.problem?.title ?? 'Blast not accepted', detail });
          return;
        case 'payload-too-large':
          setPreview(undefined);
          setFailure({
            title: 'The recipient list is too large',
            detail: 'Split the list into several blasts.',
          });
          return;
        case 'idempotency-request-in-progress':
          setFailure({
            title: 'Your blast is still being processed',
            detail: 'Wait a moment, then select Send blast again. No duplicate will be created.',
          });
          return;
        case 'idempotency-key-reused':
          intent.current = undefined;
          setFailure({ title: 'Please send again', detail });
          return;
        case 'forbidden':
          setPreview(undefined);
          setFailure({ title: 'You cannot send messages', detail });
          return;
        case 'rate-limited':
          setFailure({
            title: 'Too many requests at once',
            detail: `Your organization is sending faster than its limit allows. Nothing was sent. Wait ${String(error.retryAfterSeconds ?? 1)} seconds, then try again.`,
          });
          return;
        case 'quota-exceeded':
          // The whole blast is refused (G10-4): blast_exceeds_quota cannot succeed by waiting.
          setFailure({
            title: 'Usage quota reached',
            detail:
              error.problem?.reason === 'blast_exceeds_quota'
                ? 'This blast alone is larger than a usage quota of your organization, so it cannot be sent. Nothing was sent. Send it in smaller blasts, or see Usage for your quotas.'
                : error.retryAfterSeconds === undefined
                  ? 'This blast would exceed a usage quota of your organization. Nothing was sent. See Usage for your quotas.'
                  : `This blast would exceed a usage quota of your organization. Nothing was sent. You can send it from ${formatDateTime(new Date(Date.now() + error.retryAfterSeconds * 1000).toISOString(), 'short')}, or send fewer recipients now. See Usage for your quotas.`,
          });
          return;
        case 'rate-not-configured':
          setPreview(undefined);
          setFailure({
            title: 'Your organization cannot send yet',
            detail:
              'No rate per SMS segment is set for your organization, so the blast was refused. Nothing was sent. Contact the platform to set it up.',
          });
          return;
        case 'insufficient-credit':
          // The whole blast is refused (G13-4); the same request key is kept, so sending again after a top-up is safe.
          setFailure({
            title: 'Not enough credit',
            detail:
              'Your available balance does not cover the whole blast, so it was refused. Nothing was sent or reserved. Send it to fewer recipients, see Billing for your balance, or contact the platform to top up.',
          });
          return;
        case 'service-unavailable':
          setFailure({
            title: 'The service is busy',
            detail: 'Nothing was sent. Wait a moment, then try again.',
          });
          return;
      }
      if (error.status === 401) return; // the session ended; the sign-in page is shown centrally
    }
    if (step === 'review') {
      setFailure({
        title: error instanceof NetworkError ? 'Connection problem' : 'Something went wrong',
        detail: 'The blast could not be checked. Nothing was sent. Try again.',
      });
      return;
    }
    // A lost response or a server error: the blast may or may not have been accepted. The same key is
    // kept, so sending again is safe.
    setFailure({
      title: error instanceof NetworkError ? 'Connection problem' : 'Something went wrong',
      detail:
        'We could not confirm whether your blast was accepted. Select Send blast again: it is sent with the same request key, so it cannot create a duplicate.',
    });
  }

  if (senderIds.status === 'loading') {
    return <Skeleton lines={3} label="Loading sender IDs…" />;
  }
  if (senderIds.status === 'error') {
    return (
      <Alert
        tone="error"
        title="Could not load your sender IDs"
        action={
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setSenderIds({ status: 'loading' });
              setSenderReload((n) => n + 1);
            }}
          >
            Try again
          </Button>
        }
      >
        The form needs your approved sender IDs. Try again.
      </Alert>
    );
  }
  if (senderIds.ids.length === 0) {
    return (
      <Alert tone="info" title="No approved sender ID">
        Your organization has no approved sender ID yet, so it cannot send SMS. Contact support to
        request one.
      </Alert>
    );
  }

  const canSend =
    preview?.invalid_count === 0 && preview.sender_id_approved && preview.recipient_count > 0;
  const creditProblem = preview === undefined ? undefined : costProblem(preview.cost);

  return (
    <div className="grid items-start gap-6 lg:grid-cols-3">
      <Card
        heading="Compose"
        description="Sender ID, message text and recipients"
        className="lg:col-span-2"
      >
        <form noValidate onSubmit={(e) => void onReview(e)} className="space-y-5">
          {failure !== undefined && (
            <Alert tone="error" title={failure.title}>
              {failure.detail}
            </Alert>
          )}
          <SelectField
            label="Sender ID"
            name="sender_id"
            value={fields.senderId}
            onChange={(e) => {
              update('senderId', e.target.value);
            }}
            disabled={reviewing}
            error={errors.senderId}
            hint="Only your organization’s approved sender IDs are listed."
          >
            <option value="">Choose a sender ID</option>
            {senderIds.ids.map((id) => (
              <option key={id} value={id}>
                {id}
              </option>
            ))}
          </SelectField>
          <TextAreaField
            label="Message"
            name="body"
            rows={5}
            value={fields.body}
            onChange={(e) => {
              update('body', e.target.value);
            }}
            disabled={reviewing}
            error={errors.body}
            hint={
              <span aria-live="polite" className="tabular-nums">
                {characterCount(fields.body)} / {MAX_CHARACTERS} characters · segments are shown in
                the review
              </span>
            }
          />
          {file === undefined ? (
            <TextAreaField
              label="Recipients"
              name="recipients"
              rows={6}
              value={fields.pasted}
              placeholder={'+639171234567\n09181234567'}
              onChange={(e) => {
                update('pasted', e.target.value);
              }}
              disabled={reviewing}
              error={errors.recipients}
              hint={
                <span aria-live="polite">
                  One number per line, or separated by commas.{' '}
                  {entries.length > 0 && (
                    <span className="tabular-nums">
                      {countText(entries.length, 'entry', 'entries')}.
                    </span>
                  )}
                </span>
              }
            />
          ) : (
            <div className="space-y-1.5">
              <p className="text-sm font-medium text-text">Recipients</p>
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-control border border-border bg-surface-subtle px-3 py-2">
                <p className="min-w-0 text-sm text-text">
                  <span className="font-medium break-all">{file.name}</span>
                  <span className="text-text-muted tabular-nums">
                    {' '}
                    · {countText(file.entries.length, 'entry', 'entries')}
                    {file.skippedHeader !== undefined && ' (header row skipped)'}
                  </span>
                </p>
                {!reviewing && (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      setFile(undefined);
                    }}
                  >
                    Remove file
                  </Button>
                )}
              </div>
              {errors.recipients !== undefined && (
                <p className="text-xs font-medium text-danger">{errors.recipients}</p>
              )}
            </div>
          )}
          {!reviewing && (
            <div className="space-y-1.5">
              <label htmlFor={fileId} className="block text-sm font-medium text-text">
                Or upload a file
              </label>
              <input
                id={fileId}
                type="file"
                accept=".csv,.txt,text/csv,text/plain"
                onChange={(e) => void onFile(e)}
                aria-describedby={`${fileId}-hint`}
                className="block w-full text-sm text-text-muted file:mr-3 file:rounded-control file:border file:border-border-strong file:bg-surface file:px-3 file:py-1.5 file:text-sm file:font-medium file:text-text hover:file:bg-surface-subtle"
              />
              <p id={`${fileId}-hint`} className="text-xs text-text-muted">
                CSV or text, up to 3 MB: one number per line, or numbers in the first column.
              </p>
              {fileError !== undefined && (
                <p role="alert" className="text-xs font-medium text-danger">
                  {fileError}
                </p>
              )}
            </div>
          )}
          {!reviewing && (
            <div className="flex justify-end border-t border-border pt-4">
              <Button type="submit" loading={checking}>
                {checking ? 'Checking…' : 'Review blast'}
                {!checking && <Icon name="chevronRight" />}
              </Button>
            </div>
          )}
        </form>
      </Card>

      {preview !== undefined ? (
        <div ref={reviewRef} tabIndex={-1} className="focus:outline-none lg:sticky lg:top-8">
          <Card
            heading="Review and send"
            description="Check the details before sending."
            className="ring-1 ring-primary/30"
          >
            {preview.invalid_count > 0 && (
              <div className="mb-4">
                <Alert tone="error" title="Some entries are not valid">
                  {countText(preview.invalid_count, 'entry is', 'entries are')} not a valid
                  Philippine mobile number. A blast with invalid entries is not sent. Correct or
                  remove them, then review again.
                </Alert>
                <InvalidList preview={preview} />
              </div>
            )}
            {preview.invalid_count === 0 && preview.recipient_count === 0 && (
              <div className="mb-4">
                <Alert tone="error" title="Every recipient has opted out">
                  All the numbers are on an opt-out list, so the blast would send nothing.
                </Alert>
              </div>
            )}
            {!preview.sender_id_approved && (
              <div className="mb-4">
                <Alert tone="error" title="Sender ID not approved">
                  This sender ID is not approved for your organization. Choose another one.
                </Alert>
              </div>
            )}
            <dl className="divide-y divide-border">
              <ReviewRow term="Recipients">
                <span className="tabular-nums">
                  {countText(preview.recipient_count, 'recipient', 'recipients')}
                </span>
                {preview.duplicate_count > 0 && (
                  <span className="block text-xs text-text-muted tabular-nums">
                    {countText(preview.duplicate_count, 'duplicate', 'duplicates')} removed (each
                    number gets one message)
                  </span>
                )}
                {preview.opted_out_count > 0 && (
                  <span className="block text-xs text-text-muted tabular-nums">
                    {countText(preview.opted_out_count, 'number', 'numbers')} skipped: on an opt-out
                    list (not sent, not counted against quotas)
                  </span>
                )}
              </ReviewRow>
              <ReviewRow term="Sender ID">{fields.senderId}</ReviewRow>
              <ReviewRow term="Message">
                <span className="block max-h-40 overflow-y-auto rounded-control border border-border bg-surface-subtle px-3 py-2 break-words whitespace-pre-wrap">
                  {fields.body}
                </span>
              </ReviewRow>
              <ReviewRow term="Segments">
                <span className="tabular-nums">
                  {preview.segment_count} per message · {encodingLabel(preview.encoding)}
                </span>
                <span className="block text-xs text-text-muted tabular-nums">
                  {countText(preview.total_segments, 'segment', 'segments')} in total
                </span>
              </ReviewRow>
              <ReviewRow term="Estimated cost">{costText(preview.cost)}</ReviewRow>
            </dl>
            {creditProblem !== undefined && preview.invalid_count === 0 && (
              <div className="mt-4">
                <Alert tone="warning" title={creditProblem.title}>
                  {creditProblem.detail}
                </Alert>
              </div>
            )}
            <p className="mt-4 text-xs text-text-muted">
              The whole blast is accepted or refused at once, against your usage quotas and your
              available credit; its full estimated cost is reserved when it is accepted. Delivery is
              reported per recipient, later, by the provider.
            </p>
            <div className="mt-4 flex flex-col gap-2">
              <Button loading={sending} disabled={!canSend} onClick={() => void send()}>
                {!sending && <Icon name="send" />}
                {sending
                  ? 'Sending…'
                  : `Send blast to ${countText(preview.recipient_count, 'recipient', 'recipients')}`}
              </Button>
              <Button
                variant="secondary"
                disabled={sending}
                onClick={() => {
                  setPreview(undefined);
                }}
              >
                Edit
              </Button>
            </div>
          </Card>
        </div>
      ) : (
        <Card heading="How blasts work">
          <ul className="space-y-3 text-text-muted">
            <Guideline>Philippine mobile numbers only; 09… and 639… are accepted.</Guideline>
            <Guideline>Duplicate numbers are removed: each number gets one message.</Guideline>
            <Guideline>
              Numbers on an opt-out list are skipped: they are shown in the review and the report,
              but not sent.
            </Guideline>
            <Guideline>
              The whole blast is refused if any entry is invalid or if it would exceed a usage
              quota. Nothing is half-sent.
            </Guideline>
            <Guideline>Every recipient’s status is shown on the blast and in its report.</Guideline>
          </ul>
        </Card>
      )}
    </div>
  );
}

const CODE_TEXT: Record<string, string> = {
  invalid_phone_number: 'Not a phone number',
  destination_not_supported: 'Not a Philippine mobile number',
};

function InvalidList({ preview }: { preview: BlastPreview }) {
  return (
    <div className="mt-3">
      <table className="w-full text-left text-sm">
        <caption className="mb-1 text-left text-xs text-text-muted">
          {preview.invalid_count > preview.invalid_recipients.length
            ? `The first ${String(preview.invalid_recipients.length)} invalid entries`
            : 'Invalid entries'}
        </caption>
        <thead>
          <tr className="text-xs text-text-muted">
            <th scope="col" className="py-1 pr-3 font-medium">
              Entry
            </th>
            <th scope="col" className="py-1 pr-3 font-medium">
              Value
            </th>
            <th scope="col" className="py-1 font-medium">
              Problem
            </th>
          </tr>
        </thead>
        <tbody>
          {preview.invalid_recipients.map((r) => (
            <tr key={r.index} className="border-t border-border">
              <td className="py-1 pr-3 tabular-nums">{r.index + 1}</td>
              <td className="max-w-32 truncate py-1 pr-3 font-mono text-xs">{r.value}</td>
              <td className="py-1 text-text-muted">{CODE_TEXT[r.code] ?? r.code}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ReviewRow({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1 py-3 first:pt-0">
      <dt className="text-xs font-medium text-text-muted">{term}</dt>
      <dd className="min-w-0 text-sm text-text">{children}</dd>
    </div>
  );
}

function Guideline({ children }: { children: ReactNode }) {
  return (
    <li className="flex gap-2">
      <Icon name="check" className="mt-0.5 text-success" />
      <span>{children}</span>
    </li>
  );
}
