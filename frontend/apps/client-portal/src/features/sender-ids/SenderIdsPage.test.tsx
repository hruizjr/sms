import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { SenderIdRequest, SenderIdStatus } from '../../lib/api/client';
import { CSRF, json, problem, signedIn, type Handler } from '../../test/fake-api';
import { renderApp } from '../../test/render';

// Synthetic sender IDs and organizations only (AGENTS.md rule 20).

const STATUSES = 'GET /portal/v1/sender-id-statuses';
const REQUESTS = 'GET /portal/v1/sender-id-requests?limit=25';
const CREATE = 'POST /portal/v1/sender-id-requests';
const REQUEST_ID = '0193a3c0-0000-7000-8000-000000000001';

function senderId(overrides: Partial<SenderIdStatus> = {}): SenderIdStatus {
  return {
    sender_id: 'EXAMPLECO',
    status: 'approved',
    dispatchable: true,
    status_changed_at: '2026-12-10T02:00:00Z',
    shared: false,
    ...overrides,
  };
}

function request(overrides: Partial<SenderIdRequest> = {}): SenderIdRequest {
  return {
    id: REQUEST_ID,
    sender_id: 'NEWBRAND',
    purpose: 'Order confirmations and delivery updates',
    status: 'pending',
    created_at: '2026-12-11T01:00:00Z',
    ...overrides,
  };
}

function routes(
  statuses: SenderIdStatus[],
  requests: SenderIdRequest[],
  next?: string,
): Record<string, Handler> {
  return {
    [STATUSES]: () => json(200, { data: statuses }),
    [REQUESTS]: () =>
      json(200, next === undefined ? { data: requests } : { data: requests, next_cursor: next }),
  };
}

describe('sender IDs', () => {
  it('shows every role the sender IDs and requests, with the platform’s reason', async () => {
    renderApp(
      '/sender-ids',
      signedIn(
        'viewer',
        routes(
          [
            senderId(),
            senderId({
              sender_id: 'PAUSED',
              status: 'suspended',
              dispatchable: false,
              customer_reason: 'Under review after a complaint.',
            }),
          ],
          [
            request({
              status: 'rejected',
              customer_reason: 'The brand is not yours.',
              decided_at: '2026-12-11T02:00:00Z',
            }),
          ],
        ),
      ),
    );
    const ids = await screen.findByRole('table', { name: 'Your organization’s sender IDs' });
    expect(within(ids).getByText('EXAMPLECO')).toBeInTheDocument();
    expect(within(ids).getByText('Suspended')).toBeInTheDocument();
    expect(within(ids).getByText('Under review after a complaint.')).toBeInTheDocument();
    const requests = screen.getByRole('table', {
      name: 'Sender ID requests, newest first, Philippine Time',
    });
    expect(within(requests).getByText('Rejected')).toBeInTheDocument();
    expect(within(requests).getByText('The brand is not yours.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Request a sender ID' })).not.toBeInTheDocument();
    expect(within(requests).queryByRole('button', { name: /Withdraw/ })).not.toBeInTheDocument();
    expect(
      screen.getByText('Only owners of your organization can request sender IDs.'),
    ).toBeInTheDocument();
  });

  it('marks a sender ID shared under an authorization without naming anyone else', async () => {
    renderApp(
      '/sender-ids',
      signedIn(
        'viewer',
        routes(
          [
            senderId({
              sender_id: 'SHAREDCO',
              shared: true,
              authorized_until: '2027-06-30T16:00:00Z',
            }),
            senderId({ sender_id: 'OPENENDED', shared: true }),
          ],
          [],
        ),
      ),
    );
    const ids = await screen.findByRole('table', { name: 'Your organization’s sender IDs' });
    expect(within(ids).getAllByText('Shared (authorized)')).toHaveLength(2);
    expect(within(ids).getByText(/Used under a sharing authorization until/)).toBeInTheDocument();
    expect(within(ids).getByText('Used under a sharing authorization.')).toBeInTheDocument();
  });

  it('shows empty states', async () => {
    renderApp('/sender-ids', signedIn('sender', routes([], [])));
    expect(await screen.findByText('No sender IDs yet')).toBeInTheDocument();
    expect(screen.getByText('No requests yet')).toBeInTheDocument();
  });

  it('lets an owner request a sender ID', async () => {
    let created = false;
    const { transport } = renderApp(
      '/sender-ids',
      signedIn('owner', {
        [STATUSES]: () => json(200, { data: [] }),
        [REQUESTS]: () => json(200, { data: created ? [request()] : [] }),
        [CREATE]: () => {
          created = true;
          return json(201, request({ customer_reference: 'TICKET-1' }));
        },
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Request a sender ID' }));
    const dialog = await screen.findByRole('dialog', { name: 'Request a sender ID' });
    fireEvent.change(within(dialog).getByLabelText(/^Sender ID/), {
      target: { value: 'NEWBRAND' },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Purpose/), {
      target: { value: ' Order confirmations and delivery updates ' },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Your reference/), {
      target: { value: 'TICKET-1' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Send request' }));
    expect(
      await screen.findByText('Your request for NEWBRAND was sent for review.'),
    ).toBeInTheDocument();
    const post = transport.calls.find((c) => c.method === 'POST');
    expect(post?.body).toEqual({
      sender_id: 'NEWBRAND',
      purpose: 'Order confirmations and delivery updates',
      customer_reference: 'TICKET-1',
    });
    expect(post?.headers['X-CSRF-Token']).toBe(CSRF);
    const requests = await screen.findByRole('table', {
      name: 'Sender ID requests, newest first, Philippine Time',
    });
    expect(within(requests).getByText('Pending review')).toBeInTheDocument();
  });

  it('checks the form before sending and shows the server’s conflicts', async () => {
    const { transport } = renderApp(
      '/sender-ids',
      signedIn('owner', {
        ...routes([], []),
        [CREATE]: () => problem(409, 'sender-id-request-pending'),
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Request a sender ID' }));
    const dialog = await screen.findByRole('dialog', { name: 'Request a sender ID' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Send request' }));
    expect(await within(dialog).findByText('Enter the sender ID.')).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);

    fireEvent.change(within(dialog).getByLabelText(/^Sender ID/), {
      target: { value: 'NEWBRAND' },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Purpose/), { target: { value: 'short' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Send request' }));
    expect(
      await within(dialog).findByText(/Describe what it will be used for/),
    ).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);

    fireEvent.change(within(dialog).getByLabelText(/^Purpose/), {
      target: { value: 'Order confirmations' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Send request' }));
    expect(
      await within(dialog).findByText('A request for this sender ID is already pending.'),
    ).toBeInTheDocument();
  });

  it('lets an owner withdraw a pending request', async () => {
    let withdrawn = false;
    const { transport } = renderApp(
      '/sender-ids',
      signedIn('owner', {
        [STATUSES]: () => json(200, { data: [] }),
        [REQUESTS]: () => json(200, { data: [request(withdrawn ? { status: 'withdrawn' } : {})] }),
        [`POST /portal/v1/sender-id-requests/${REQUEST_ID}/withdrawals`]: () => {
          withdrawn = true;
          return new Response(null, { status: 204 });
        },
      }),
    );
    fireEvent.click(
      await screen.findByRole('button', { name: 'Withdraw the request for NEWBRAND' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Withdraw this request?' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Withdraw request' }));
    expect(await screen.findByText('Your request for NEWBRAND was withdrawn.')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.method === 'POST')?.headers['X-CSRF-Token']).toBe(CSRF);
    await waitFor(() => {
      expect(
        screen.queryByRole('button', { name: /Withdraw the request/ }),
      ).not.toBeInTheDocument();
    });
  });

  it('loads more requests', async () => {
    renderApp(
      '/sender-ids',
      signedIn('viewer', {
        ...routes([], [request()], 'CURSOR1'),
        'GET /portal/v1/sender-id-requests?limit=25&cursor=CURSOR1': () =>
          json(200, { data: [request({ id: 'other', sender_id: 'OLDER', status: 'approved' })] }),
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    expect(await screen.findByText('OLDER')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
  });

  it('offers a retry when loading fails', async () => {
    renderApp('/sender-ids', signedIn('viewer', { [STATUSES]: () => problem(500, 'internal') }));
    expect(await screen.findByText('Sender IDs could not be loaded')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});
