import { Button, Card, Icon } from '@sms/ui';
import { useEffect, useRef, useState, type ReactNode, type SyntheticEvent } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { Skeleton } from '../../components/feedback/Skeleton';
import { SelectField, TextAreaField, TextField } from '../../components/form/Field';
import {
  ApiError,
  NetworkError,
  type MessageCreateRequest,
  type MessageEstimate,
} from '../../lib/api/client';
import { PageHeader } from '../../components/layout/PageHeader';
import { costProblem, costText } from '../../lib/money';
import { navigate } from '../../lib/router';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { encodingLabel, formatDateTime } from './status';

/** Philippine mobile numbers only (destination policy D-043), in E.164 form. */
const PH_MOBILE = /^\+639\d{9}$/;
const MAX_CHARACTERS = 1600;
export const ESTIMATE_DELAY_MS = 300;

type Fields = { to: string; senderId: string; body: string };
type FieldErrors = Partial<Record<keyof Fields, string>>;

type SenderIds = { status: 'loading' } | { status: 'error' } | { status: 'loaded'; ids: string[] };

type Estimate =
  | { status: 'idle' }
  | { status: 'pending' }
  | { status: 'ready'; value: MessageEstimate }
  | { status: 'error' };

/** The last estimate result, for the text it was computed for. */
type EstimateResult = { body: string; result: { value: MessageEstimate } | { error: true } };

function needsEstimate(body: string): boolean {
  return body !== '' && characterCount(body) <= MAX_CHARACTERS;
}

/** Removes spaces, dashes and brackets people type in phone numbers. */
function normalizeNumber(value: string): string {
  return value.replace(/[\s\-()]/g, '');
}

function characterCount(text: string): number {
  return Array.from(text).length;
}

function validate(fields: Fields): FieldErrors {
  const errors: FieldErrors = {};
  const to = normalizeNumber(fields.to);
  if (to === '') {
    errors.to = 'Enter the recipient’s mobile number.';
  } else if (!PH_MOBILE.test(to)) {
    errors.to =
      'Enter a Philippine mobile number in international format, for example +639171234567.';
  }
  if (fields.senderId === '') {
    errors.senderId = 'Choose a sender ID.';
  }
  const length = characterCount(fields.body);
  if (fields.body.trim() === '') {
    errors.body = 'Enter the message text.';
  } else if (length > MAX_CHARACTERS) {
    errors.body = `The message is ${String(length)} characters; the maximum is ${String(MAX_CHARACTERS)}.`;
  }
  return errors;
}

function defaultKey(): string {
  return crypto.randomUUID();
}

export type ComposePageProps = {
  /** Generates idempotency keys; injectable for tests. */
  newIdempotencyKey?: () => string;
};

export function ComposePage({ newIdempotencyKey = defaultKey }: ComposePageProps) {
  const session = useSignedInSession();
  useEffect(() => {
    document.title = 'Send SMS · Client Portal';
  }, []);

  return (
    <div>
      <PageHeader
        breadcrumbs={[{ to: '/messages', label: 'Messages' }]}
        title="Send SMS"
        description="Send one SMS to one Philippine mobile number. Acceptance is confirmed immediately; delivery is reported later by the provider."
      />
      {hasPermission(session, 'messages:send') ? (
        <ComposeForm newIdempotencyKey={newIdempotencyKey} />
      ) : (
        <Alert tone="info" title="Your role cannot send messages">
          You can view your organization’s messages. Ask an owner of your organization’s account if
          you need to send SMS.
        </Alert>
      )}
    </div>
  );
}

function ComposeForm({ newIdempotencyKey }: { newIdempotencyKey: () => string }) {
  const { api } = useSession();
  const [fields, setFields] = useState<Fields>({ to: '', senderId: '', body: '' });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [senderIds, setSenderIds] = useState<SenderIds>({ status: 'loading' });
  const [senderReload, setSenderReload] = useState(0);
  const [estimateResult, setEstimateResult] = useState<EstimateResult | undefined>(undefined);
  const [reviewing, setReviewing] = useState(false);
  const [sending, setSending] = useState(false);
  const [failure, setFailure] = useState<{ title: string; detail: string } | undefined>(undefined);

  // One idempotency key per intended send: reused on every retry of the same content, replaced
  // when the content changes. A repeated click or a retry after a lost response therefore cannot
  // create a second message (ADR-0018).
  const intent = useRef<{ content: string; key: string } | undefined>(undefined);
  const inFlight = useRef(false);
  const reviewRef = useRef<HTMLDivElement>(null);

  // Move focus (and the viewport, on small screens) to the review step when it opens.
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

  // Character count and segment estimate from the platform's shared segmentation (debounced).
  useEffect(() => {
    const body = fields.body;
    if (!needsEstimate(body)) return;
    let active = true;
    const timer = window.setTimeout(() => {
      api.estimateMessage(body).then(
        (value) => {
          if (active) setEstimateResult({ body, result: { value } });
        },
        () => {
          if (active) setEstimateResult({ body, result: { error: true } });
        },
      );
    }, ESTIMATE_DELAY_MS);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [api, fields.body]);
  const estimate: Estimate = !needsEstimate(fields.body)
    ? { status: 'idle' }
    : estimateResult?.body !== fields.body
      ? { status: 'pending' }
      : 'value' in estimateResult.result
        ? { status: 'ready', value: estimateResult.result.value }
        : { status: 'error' };

  function update(name: keyof Fields, value: string) {
    setFields((f) => ({ ...f, [name]: value }));
    setErrors((e) => ({ ...e, [name]: undefined }));
  }

  function request(): MessageCreateRequest {
    return { to: normalizeNumber(fields.to), sender_id: fields.senderId, body: fields.body };
  }

  function onReview(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const found = validate(fields);
    setErrors(found);
    setFailure(undefined);
    if (Object.keys(found).length === 0) setReviewing(true);
  }

  async function send() {
    if (inFlight.current) return; // a second click while the first request is in flight
    inFlight.current = true;
    setSending(true);
    setFailure(undefined);
    const body = request();
    const content = JSON.stringify(body);
    if (intent.current?.content !== content) {
      intent.current = { content, key: newIdempotencyKey() };
    }
    try {
      const { message } = await api.createMessage(body, intent.current.key);
      intent.current = undefined;
      navigate(`/messages/${message.id}?sent=1`);
    } catch (error: unknown) {
      handleSendError(error);
    } finally {
      inFlight.current = false;
      setSending(false);
    }
  }

  function handleSendError(error: unknown) {
    if (error instanceof ApiError) {
      const detail = error.problem?.detail ?? 'The message was not accepted.';
      switch (error.problemType) {
        case 'validation-error': {
          const found: FieldErrors = {};
          for (const e of error.problem?.errors ?? []) {
            if (e.pointer === '/to') found.to = e.detail;
            if (e.pointer === '/sender_id') found.senderId = e.detail;
            if (e.pointer === '/body') found.body = e.detail;
          }
          setErrors(found);
          setReviewing(false);
          setFailure({ title: 'Check the highlighted fields', detail });
          return;
        }
        case 'recipient-opted-out':
          setReviewing(false);
          setFailure({
            title: 'The recipient has opted out',
            detail:
              'This number is on an opt-out list, so it cannot receive messages from your organization. Nothing was sent.',
          });
          return;
        case 'sender-id-not-approved':
        case 'destination-not-supported':
        case 'message-too-long':
          setReviewing(false);
          setFailure({ title: error.problem?.title ?? 'Message not accepted', detail });
          return;
        case 'idempotency-request-in-progress':
          setFailure({
            title: 'Your message is still being processed',
            detail: 'Wait a moment, then select Send message again. No duplicate will be created.',
          });
          return;
        case 'idempotency-key-reused':
          intent.current = undefined;
          setFailure({ title: 'Please send again', detail });
          return;
        case 'forbidden':
          setReviewing(false);
          setFailure({ title: 'You cannot send messages', detail });
          return;
        case 'rate-limited':
          // Nothing was stored; the same request key is kept, so sending again is safe.
          setFailure({
            title: 'Too many messages at once',
            detail: `Your organization is sending faster than its limit allows. Nothing was sent. Wait ${waitText(error.retryAfterSeconds)}, then select Send message again.`,
          });
          return;
        case 'quota-exceeded':
          // reason message_exceeds_quota: waiting cannot help (no Retry-After); quota_exhausted: it can.
          setFailure({
            title: 'Usage quota reached',
            detail:
              error.problem?.reason === 'message_exceeds_quota'
                ? 'This message is larger than a usage quota of your organization allows, so it cannot be sent. Nothing was sent. Shorten the message, or see Usage for your quotas.'
                : error.retryAfterSeconds === undefined
                  ? 'Sending this message would exceed a usage quota of your organization. Nothing was sent. See Usage for your quotas.'
                  : `Sending this message would exceed a usage quota of your organization. Nothing was sent. You can send again from ${resumeText(error.retryAfterSeconds)}. See Usage for your quotas.`,
          });
          return;
        case 'rate-not-configured':
          setReviewing(false);
          setFailure({
            title: 'Your organization cannot send yet',
            detail:
              'No rate per SMS segment is set for your organization, so the message was refused. Nothing was sent. Contact the platform to set it up.',
          });
          return;
        case 'insufficient-credit':
          // Nothing was stored; the same request key is kept, so sending again after a top-up is safe.
          setFailure({
            title: 'Not enough credit',
            detail:
              'Your available balance does not cover this message, so it was refused. Nothing was sent or reserved. See Billing for your balance, or contact the platform to top up.',
          });
          return;
        case 'service-unavailable':
          setFailure({
            title: 'The service is busy',
            detail: 'Nothing was sent. Wait a moment, then select Send message again.',
          });
          return;
      }
      if (error.status === 401) return; // the session ended; the sign-in page is shown centrally
    }
    // A lost response or a server error: the message may or may not have been accepted. Keep the
    // same key so that sending again is safe.
    setFailure({
      title: error instanceof NetworkError ? 'Connection problem' : 'Something went wrong',
      detail:
        'We could not confirm whether your message was accepted. Select Send message again: it is sent with the same request key, so it cannot create a duplicate.',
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

  const characters = characterCount(fields.body);
  const segmentsText =
    estimate.status === 'ready'
      ? `${encodingLabel(estimate.value.encoding)} · ${String(estimate.value.segment_count)} ${
          estimate.value.segment_count === 1 ? 'segment' : 'segments'
        }`
      : estimate.status === 'pending'
        ? 'Calculating segments…'
        : estimate.status === 'error'
          ? 'Segment estimate unavailable'
          : '';

  return (
    <div className="space-y-6">
      <Steps reviewing={reviewing} />
      <div className="grid items-start gap-6 lg:grid-cols-3">
        <Card
          heading="Compose"
          description="Recipient, sender ID and message text"
          className="lg:col-span-2"
        >
          <form noValidate onSubmit={onReview} className="space-y-5">
            {failure !== undefined && (
              <Alert tone="error" title={failure.title}>
                {failure.detail}
              </Alert>
            )}
            <div className="grid gap-5 sm:grid-cols-2">
              <TextField
                label="Recipient mobile number"
                type="tel"
                name="to"
                inputMode="tel"
                autoComplete="off"
                placeholder="+639171234567"
                value={fields.to}
                onChange={(e) => {
                  update('to', e.target.value);
                }}
                disabled={reviewing}
                error={errors.to}
                hint="One Philippine mobile number in international format (+639…)."
              />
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
            </div>
            <TextAreaField
              label="Message"
              name="body"
              rows={7}
              value={fields.body}
              onChange={(e) => {
                update('body', e.target.value);
              }}
              disabled={reviewing}
              error={errors.body}
              hint={
                <span
                  aria-live="polite"
                  data-testid="message-counter"
                  className="flex flex-wrap justify-between gap-x-4 gap-y-1"
                >
                  <span className="tabular-nums">
                    {characters} / {MAX_CHARACTERS} characters
                  </span>
                  {segmentsText !== '' && <span className="tabular-nums">{segmentsText}</span>}
                </span>
              }
            />
            {!reviewing && (
              <div className="flex justify-end border-t border-border pt-4">
                <Button type="submit">
                  Review message
                  <Icon name="chevronRight" />
                </Button>
              </div>
            )}
          </form>
        </Card>

        {reviewing ? (
          <div ref={reviewRef} tabIndex={-1} className="focus:outline-none lg:sticky lg:top-8">
            <Card
              heading="Review and send"
              description="Check the details before sending."
              className="ring-1 ring-primary/30"
            >
              <dl className="divide-y divide-border">
                <ReviewRow term="Recipients">
                  <span className="tabular-nums">1 ({normalizeNumber(fields.to)})</span>
                </ReviewRow>
                <ReviewRow term="Sender ID">{fields.senderId}</ReviewRow>
                <ReviewRow term="Message">
                  <span className="block max-h-40 overflow-y-auto rounded-control border border-border bg-surface-subtle px-3 py-2 break-words whitespace-pre-wrap">
                    {fields.body}
                  </span>
                </ReviewRow>
                <ReviewRow term="Segments">
                  {estimate.status === 'ready'
                    ? `${String(estimate.value.segment_count)} · ${encodingLabel(estimate.value.encoding)}`
                    : 'Calculated by the platform on submission'}
                </ReviewRow>
                <ReviewRow term="Estimated cost">
                  {estimate.status === 'ready'
                    ? costText(estimate.value.cost)
                    : 'Calculated by the platform on submission'}
                </ReviewRow>
              </dl>
              {estimate.status === 'ready' && <CreditWarning cost={estimate.value.cost} />}
              <p className="mt-4 text-xs text-text-muted">
                Acceptance means the platform stored your message for sending; delivery is reported
                later by the provider.
              </p>
              <div className="mt-4 flex flex-col gap-2">
                <Button loading={sending} onClick={() => void send()}>
                  {!sending && <Icon name="send" />}
                  {sending ? 'Sending…' : 'Send message'}
                </Button>
                <Button
                  variant="secondary"
                  disabled={sending}
                  onClick={() => {
                    setReviewing(false);
                  }}
                >
                  Edit
                </Button>
              </div>
            </Card>
          </div>
        ) : (
          <Card heading="Sending guidelines">
            <ul className="space-y-3 text-text-muted">
              <Guideline>One recipient per message; Philippine mobile numbers only.</Guideline>
              <Guideline>
                Up to {MAX_CHARACTERS} characters. Long messages are split into segments; characters
                outside GSM-7 switch the whole message to Unicode (UCS-2), which fits fewer
                characters per segment.
              </Guideline>
              <Guideline>
                Each send has its own request key, so a repeated click or a retry never creates a
                duplicate message.
              </Guideline>
            </ul>
          </Card>
        )}
      </div>
    </div>
  );
}

/** Where the sender is in the two-step flow; the current step is marked for assistive technology. */
function Steps({ reviewing }: { reviewing: boolean }) {
  const steps = ['Compose', 'Review and send'];
  const current = reviewing ? 1 : 0;
  return (
    <ol aria-label="Progress" className="flex flex-wrap items-center gap-x-3 gap-y-2 text-sm">
      {steps.map((label, i) => {
        const done = i < current;
        const active = i === current;
        return (
          <li
            key={label}
            aria-current={active ? 'step' : undefined}
            className="flex items-center gap-2"
          >
            {i > 0 && <span aria-hidden="true" className="h-px w-6 bg-border-strong" />}
            <span
              aria-hidden="true"
              className={`flex size-6 items-center justify-center rounded-full text-xs font-semibold ${
                active
                  ? 'bg-primary text-primary-foreground'
                  : done
                    ? 'bg-primary-subtle text-primary'
                    : 'border border-border-strong text-text-muted'
              }`}
            >
              {done ? <Icon name="check" className="size-3.5" /> : i + 1}
            </span>
            <span className={active ? 'font-medium text-text' : 'text-text-muted'}>
              <span className="sr-only">Step {i + 1}: </span>
              {label}
              {done && <span className="sr-only"> (completed)</span>}
            </span>
          </li>
        );
      })}
    </ol>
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

/** "1 second" or "N seconds" for a short wait. */
function waitText(seconds: number | undefined): string {
  const n = seconds ?? 1;
  return n === 1 ? '1 second' : `${String(n)} seconds`;
}

/** When a quota allows sending again, in Philippine Time (from a Retry-After in seconds). */
function resumeText(seconds: number): string {
  return formatDateTime(new Date(Date.now() + seconds * 1000).toISOString(), 'short');
}

/** A warning in the review when the server's estimate says sending would be refused for credit now. */
function CreditWarning({ cost }: { cost: MessageEstimate['cost'] }) {
  const problem = costProblem(cost);
  if (problem === undefined) return null;
  return (
    <div className="mt-4">
      <Alert tone="warning" title={problem.title}>
        {problem.detail}
      </Alert>
    </div>
  );
}
