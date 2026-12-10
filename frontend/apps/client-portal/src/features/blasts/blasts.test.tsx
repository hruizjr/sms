import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Blast, BlastPreview, BlastRecipient } from '../../lib/api/client';
import {
  CSRF,
  costFixture,
  json,
  problem,
  signedIn,
  type FakeRequest,
  type Handler,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';

// Synthetic numbers only (AGENTS.md rule 20).

const BLAST_ID = 'blast_06H1WH346HSF13TPPJR44P43PW';

function blastFixture(overrides: Partial<Blast> = {}): Blast {
  return {
    id: BLAST_ID,
    sender_id: 'EXAMPLECO',
    encoding: 'gsm7',
    segment_count: 1,
    recipient_count: 4,
    duplicate_count: 1,
    opted_out_count: 0,
    messages_created: 4,
    status: 'completed',
    channel: 'portal',
    accepted_at: '2026-12-09T08:00:00Z',
    status_counts: [
      { status: 'accepted', count: 0 },
      { status: 'provider_accepted', count: 0 },
      { status: 'submission_uncertain', count: 0 },
      { status: 'delivered', count: 3 },
      { status: 'undelivered', count: 1 },
      { status: 'unknown', count: 0 },
      { status: 'rejected', count: 0 },
      { status: 'failed', count: 0 },
    ],
    ...overrides,
  };
}

function previewFixture(overrides: Partial<BlastPreview> = {}): BlastPreview {
  return {
    recipient_count: 2,
    duplicate_count: 1,
    opted_out_count: 0,
    invalid_count: 0,
    invalid_recipients: [],
    encoding: 'gsm7',
    characters: 5,
    max_characters: 1600,
    segment_count: 1,
    total_segments: 2,
    sender_id_approved: true,
    cost: costFixture({ estimated_cost: '0.7000' }),
    ...overrides,
  };
}

function recipient(position: number, overrides: Partial<BlastRecipient> = {}): BlastRecipient {
  return {
    position,
    to: `+63900000000${String(position)}`,
    message_id: `msg_06H1WH346HSF13TPPJR44P43P${String(position)}`,
    status: 'delivered',
    status_category: 'final',
    status_reason: null,
    status_updated_at: '2026-12-09T08:00:05Z',
    ...overrides,
  };
}

function keys() {
  let n = 0;
  return () => {
    n += 1;
    return `key-${String(n)}`;
  };
}

const SENDER_IDS = 'GET /portal/v1/sender-ids';
const PREVIEW = 'POST /portal/v1/blast-previews';
const CREATE = 'POST /portal/v1/blasts';
const GET = `GET /portal/v1/blasts/${BLAST_ID}`;
const RECIPIENTS = `GET /portal/v1/blasts/${BLAST_ID}/recipients?limit=50`;

function composeRoutes(extra: Record<string, Handler> = {}): Record<string, Handler> {
  return {
    [SENDER_IDS]: () => json(200, { data: ['EXAMPLECO'] }),
    [PREVIEW]: () => json(200, previewFixture()),
    [GET]: () => json(200, blastFixture()),
    [RECIPIENTS]: () => json(200, { data: [recipient(1)], next_cursor: null }),
    ...extra,
  };
}

async function fill(recipients: string, body = 'Hello') {
  fireEvent.change(await screen.findByLabelText('Message'), { target: { value: body } });
  fireEvent.change(screen.getByLabelText('Recipients'), { target: { value: recipients } });
}

function calls(all: FakeRequest[], key: string) {
  return all.filter((c) => `${c.method} ${c.path}` === key);
}

describe('blasts', () => {
  it('is in the navigation of every role', async () => {
    for (const role of ['owner', 'sender', 'viewer'] as const) {
      const { unmount } = renderApp(
        '/blasts',
        signedIn(role, {
          'GET /portal/v1/blasts?limit=25': () => json(200, { data: [], next_cursor: null }),
        }),
      );
      const links = await screen.findAllByRole('link', { name: 'Blasts' });
      for (const link of links) expect(link).toHaveAttribute('href', '/blasts');
      unmount();
    }
  });

  it('lists blasts with their status as text', async () => {
    renderApp(
      '/blasts',
      signedIn('viewer', {
        'GET /portal/v1/blasts?limit=25': () =>
          json(200, {
            data: [
              blastFixture(),
              blastFixture({ id: 'blast_2', status: 'processing', channel: 'api' }),
            ],
            next_cursor: null,
          }),
      }),
    );
    const table = await screen.findByRole('table', { name: 'Blasts, newest first' });
    expect(within(table).getByText('Completed')).toBeInTheDocument();
    expect(within(table).getByText('Processing')).toBeInTheDocument();
    expect(within(table).getByRole('link', { name: BLAST_ID })).toHaveAttribute(
      'href',
      `/blasts/${BLAST_ID}`,
    );
    // A viewer cannot send.
    expect(screen.queryByRole('link', { name: /New blast/ })).not.toBeInTheDocument();
  });

  it('reviews on the server, confirms with counts, and sends once with an idempotency key', async () => {
    const { transport } = renderApp(
      '/blasts/new',
      signedIn(
        'sender',
        composeRoutes({
          [CREATE]: () => json(202, blastFixture({ status: 'processing', messages_created: 0 })),
        }),
      ),
      keys(),
    );
    await fill('09000000001\n+639000000002, 09000000001');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    const review = await screen.findByRole('heading', { name: 'Review and send' });
    const card = review.closest('section') ?? document.body;
    expect(within(card).getByText('2 recipients')).toBeInTheDocument();
    expect(within(card).getByText(/1 duplicate removed/)).toBeInTheDocument();
    expect(within(card).getByText('₱0.7000 at ₱0.3500 per segment')).toBeInTheDocument();
    // The entries are sent as entered; the server normalizes and removes duplicates.
    expect(calls(transport.calls, PREVIEW)[0]?.body).toEqual({
      sender_id: 'EXAMPLECO',
      body: 'Hello',
      recipients: ['09000000001', '+639000000002', '09000000001'],
    });
    const send = screen.getByRole('button', { name: 'Send blast to 2 recipients' });
    fireEvent.click(send);
    fireEvent.click(send);
    await screen.findByRole('heading', { level: 1, name: 'Blast details' });
    const creates = calls(transport.calls, CREATE);
    expect(creates).toHaveLength(1);
    expect(creates[0]?.headers['Idempotency-Key']).toBe('key-1');
    expect(creates[0]?.headers['X-CSRF-Token']).toBe(CSRF);
    expect(window.location.pathname).toBe(`/blasts/${BLAST_ID}`);
    expect(screen.getByText('Blast accepted')).toBeInTheDocument();
  });

  it('shows opted-out numbers as skipped in the review', async () => {
    renderApp(
      '/blasts/new',
      signedIn(
        'sender',
        composeRoutes({
          [PREVIEW]: () =>
            json(
              200,
              previewFixture({ recipient_count: 1, opted_out_count: 1, total_segments: 1 }),
            ),
        }),
      ),
    );
    await fill('09000000001\n09000000002');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    const review = await screen.findByRole('heading', { name: 'Review and send' });
    const card = review.closest('section') ?? document.body;
    expect(within(card).getByText('1 recipient')).toBeInTheDocument();
    expect(within(card).getByText(/1 number skipped: on an opt-out list/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Send blast to 1 recipient' })).toBeEnabled();
  });

  it('does not allow sending when every recipient has opted out', async () => {
    renderApp(
      '/blasts/new',
      signedIn(
        'sender',
        composeRoutes({
          [PREVIEW]: () =>
            json(
              200,
              previewFixture({
                recipient_count: 0,
                duplicate_count: 0,
                opted_out_count: 2,
                total_segments: 0,
              }),
            ),
        }),
      ),
    );
    await fill('09000000001\n09000000002');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    expect(await screen.findByText('Every recipient has opted out')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Send blast to 0 recipients' })).toBeDisabled();
  });

  it('shows the opted-out count of a blast', async () => {
    renderApp(
      `/blasts/${BLAST_ID}`,
      signedIn('viewer', {
        [GET]: () => json(200, blastFixture({ opted_out_count: 2 })),
        [RECIPIENTS]: () => json(200, { data: [recipient(1)], next_cursor: null }),
      }),
    );
    expect(await screen.findByText(/2 skipped: opted out/)).toBeInTheDocument();
  });

  it('lists invalid entries and does not allow sending', async () => {
    renderApp(
      '/blasts/new',
      signedIn(
        'sender',
        composeRoutes({
          [PREVIEW]: () =>
            json(
              200,
              previewFixture({
                recipient_count: 1,
                duplicate_count: 0,
                invalid_count: 1,
                invalid_recipients: [{ index: 1, value: '12345', code: 'invalid_phone_number' }],
              }),
            ),
        }),
      ),
    );
    await fill('+639000000001\n12345');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    expect(await screen.findByText('Some entries are not valid')).toBeInTheDocument();
    const row = screen.getByRole('row', { name: /12345/ });
    expect(within(row).getByText('2')).toBeInTheDocument();
    expect(within(row).getByText('Not a phone number')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Send blast/ })).toBeDisabled();
  });

  it('validates before review without calling the server', async () => {
    const { transport } = renderApp('/blasts/new', signedIn('sender', composeRoutes()));
    await screen.findByLabelText('Message');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    expect(await screen.findByText('Enter the message text.')).toBeInTheDocument();
    expect(screen.getByText('Add the recipients’ mobile numbers.')).toBeInTheDocument();
    expect(calls(transport.calls, PREVIEW)).toHaveLength(0);
  });

  it('explains a blast larger than a quota, without a retry time', async () => {
    renderApp(
      '/blasts/new',
      signedIn(
        'sender',
        composeRoutes({
          [CREATE]: () => problem(429, 'quota-exceeded', { reason: 'blast_exceeds_quota' }),
        }),
      ),
      keys(),
    );
    await fill('+639000000001');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    fireEvent.click(await screen.findByRole('button', { name: /Send blast/ }));
    expect(await screen.findByText('Usage quota reached')).toBeInTheDocument();
    expect(screen.getByText(/This blast alone is larger than a usage quota/)).toBeInTheDocument();
  });

  it('warns when the blast costs more than the available balance, and explains the refusal', async () => {
    renderApp(
      '/blasts/new',
      signedIn(
        'sender',
        composeRoutes({
          [PREVIEW]: () =>
            json(
              200,
              previewFixture({
                cost: costFixture({
                  estimated_cost: '0.7000',
                  available_balance: '0.3500',
                  sufficient: false,
                }),
              }),
            ),
          [CREATE]: () => problem(402, 'insufficient-credit'),
        }),
      ),
      keys(),
    );
    await fill('+639000000001\n+639000000002');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    const review = await screen.findByRole('heading', { name: 'Review and send' });
    const card = review.closest('section') ?? document.body;
    expect(within(card).getByText('Not enough credit')).toBeInTheDocument();
    expect(within(card).getByText(/available balance of ₱0.3500/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Send blast/ }));
    expect(await screen.findByText(/does not cover the whole blast/)).toBeInTheDocument();
  });

  it('explains that the organization has no rate yet', async () => {
    renderApp(
      '/blasts/new',
      signedIn('sender', composeRoutes({ [CREATE]: () => problem(402, 'rate-not-configured') })),
      keys(),
    );
    await fill('+639000000001');
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    fireEvent.click(await screen.findByRole('button', { name: /Send blast/ }));
    expect(await screen.findByText('Your organization cannot send yet')).toBeInTheDocument();
  });

  it('reads recipients from a CSV file', async () => {
    const { transport } = renderApp('/blasts/new', signedIn('sender', composeRoutes()));
    fireEvent.change(await screen.findByLabelText('Message'), { target: { value: 'Hello' } });
    const file = new File(['phone\n+639000000001\n09000000002\n'], 'list.csv', {
      type: 'text/csv',
    });
    fireEvent.change(screen.getByLabelText('Or upload a file'), { target: { files: [file] } });
    expect(await screen.findByText('list.csv')).toBeInTheDocument();
    expect(screen.getByText(/2 entries \(header row skipped\)/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Review blast' }));
    await screen.findByRole('heading', { name: 'Review and send' });
    expect(calls(transport.calls, PREVIEW)[0]?.body).toMatchObject({
      recipients: ['+639000000001', '09000000002'],
    });
  });

  it('tells a viewer that their role cannot send', async () => {
    renderApp('/blasts/new', signedIn('viewer', composeRoutes()));
    expect(await screen.findByText('Your role cannot send messages')).toBeInTheDocument();
  });

  it('shows counts, progress, recipients with a filter, and the CSV report link', async () => {
    const { transport } = renderApp(
      '/blasts/' + BLAST_ID,
      signedIn(
        'viewer',
        composeRoutes({
          [RECIPIENTS]: () =>
            json(200, {
              data: [
                recipient(1),
                recipient(2, { status: 'undelivered', status_category: 'final' }),
              ],
              next_cursor: null,
            }),
          [`GET /portal/v1/blasts/${BLAST_ID}/recipients?limit=50&status=undelivered`]: () =>
            json(200, { data: [recipient(2, { status: 'undelivered' })], next_cursor: null }),
        }),
      ),
    );
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Blast details' }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole('progressbar', { name: 'Messages handed to the provider' }),
    ).toHaveAttribute('aria-valuenow', '4');
    expect(screen.getByRole('link', { name: /Download report/ })).toHaveAttribute(
      'href',
      `/portal/v1/blasts/${BLAST_ID}/reports`,
    );
    const table = await screen.findByRole('table', { name: 'Recipients of the blast' });
    expect(within(table).getByRole('link', { name: '+639000000001' })).toHaveAttribute(
      'href',
      '/messages/msg_06H1WH346HSF13TPPJR44P43P1',
    );
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'undelivered' } });
    await waitFor(() => {
      expect(
        calls(
          transport.calls,
          `GET /portal/v1/blasts/${BLAST_ID}/recipients?limit=50&status=undelivered`,
        ),
      ).toHaveLength(1);
    });
  });

  it('shows a not-found message for an unknown blast', async () => {
    renderApp('/blasts/blast_unknown', signedIn('viewer'));
    expect(await screen.findByText('Blast not found')).toBeInTheDocument();
  });
});
