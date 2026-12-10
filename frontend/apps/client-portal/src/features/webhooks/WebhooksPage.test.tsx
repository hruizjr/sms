import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { WebhookDelivery, WebhookEndpoint } from '../../lib/api/client';
import { CSRF, json, problem, signedIn } from '../../test/fake-api';
import { renderApp } from '../../test/render';

const BASE = '/portal/v1/webhook-endpoints';
const LIST = `GET ${BASE}`;
const ID = 'whep_068FQ0JZ8X1Q2T7N5M4K3J2H1G';
const SECRET = `whsec_${'A'.repeat(43)}=`;
const PASSWORD = 'owner password for tests';

function endpoint(overrides: Partial<WebhookEndpoint> = {}): WebhookEndpoint {
  return {
    id: ID,
    url: 'https://hooks.example.com/sms-status',
    description: 'Order system',
    enabled: true,
    created_at: '2026-12-10T08:00:00Z',
    updated_at: '2026-12-10T08:00:00Z',
    secret_rotated_at: null,
    ...overrides,
  };
}

function delivery(overrides: Partial<WebhookDelivery> = {}): WebhookDelivery {
  return {
    id: 'whdl_068FQ0JZ8X1Q2T7N5M4K3J2H1A',
    event_id: 'evt_068FQ0JZ8X1Q2T7N5M4K3J2H1B',
    event_type: 'message.status_changed',
    message_id: 'msg_06H1WH346HSF13TPPJR44P43PW',
    status: 'delivered',
    state: 'delivered',
    attempt_count: 1,
    last_response_status: 200,
    last_error: null,
    last_attempt_at: '2026-12-10T08:01:00Z',
    next_attempt_at: null,
    completed_at: '2026-12-10T08:01:00Z',
    created_at: '2026-12-10T08:00:59Z',
    ...overrides,
  };
}

const list = (data: WebhookEndpoint[], available = true) =>
  json(200, { data, callbacks_available: available });

describe('Status callbacks page', () => {
  it('shows an empty state with an add action, and the owner-only navigation item', async () => {
    renderApp('/webhooks', signedIn('owner', { [LIST]: () => list([]) }));
    const empty = await screen.findByRole('region', { name: 'No callback endpoints yet' });
    expect(within(empty).getByRole('button', { name: 'Add endpoint' })).toBeInTheDocument();
    expect(
      within(screen.getByRole('navigation', { name: 'Main' })).getByRole('link', {
        name: 'Status callbacks',
      }),
    ).toHaveAttribute('aria-current', 'page');
  });

  it('tells senders that only owners manage callbacks, without calling the API', async () => {
    const { transport } = renderApp('/webhooks', signedIn('sender'));
    expect(
      await screen.findByText('Only organization owners can manage status callbacks'),
    ).toBeInTheDocument();
    expect(transport.calls.some((c) => c.path.startsWith(BASE))).toBe(false);
    expect(
      within(screen.getByRole('navigation', { name: 'Main' })).queryByRole('link', {
        name: 'Status callbacks',
      }),
    ).toBeNull();
  });

  it('adds an endpoint after password confirmation and shows the secret once', async () => {
    const { transport } = renderApp(
      '/webhooks',
      signedIn('owner', {
        [LIST]: () => list([]),
        [`POST ${BASE}`]: () =>
          json(
            201,
            { webhook_endpoint: endpoint(), secret: SECRET },
            { 'Cache-Control': 'no-store' },
          ),
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Add endpoint' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add callback endpoint' });
    fireEvent.change(within(dialog).getByLabelText('Endpoint URL'), {
      target: { value: ' https://hooks.example.com/sms-status ' },
    });
    fireEvent.change(within(dialog).getByLabelText('Description (optional)'), {
      target: { value: 'Order system' },
    });
    fireEvent.change(within(dialog).getByLabelText('Your current password'), {
      target: { value: PASSWORD },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Add endpoint' }));
    await screen.findByRole('region', { name: 'Endpoint added' });
    expect(screen.getByDisplayValue(SECRET)).toBeInTheDocument();
    const create = transport.calls.find((c) => c.method === 'POST' && c.path === BASE);
    expect(create?.body).toEqual({
      url: 'https://hooks.example.com/sms-status',
      description: 'Order system',
      current_password: PASSWORD,
    });
    expect(create?.headers['X-CSRF-Token']).toBe(CSRF);
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    await waitFor(() => {
      expect(screen.queryByDisplayValue(SECRET)).toBeNull();
    });
    expect(
      screen.getByRole('heading', { name: 'https://hooks.example.com/sms-status' }),
    ).toBeInTheDocument();
  });

  it('checks the URL before sending and shows the server’s field errors', async () => {
    const { transport } = renderApp(
      '/webhooks',
      signedIn('owner', {
        [LIST]: () => list([]),
        [`POST ${BASE}`]: () =>
          problem(400, 'validation-error', {
            errors: [
              {
                pointer: '/url',
                code: 'invalid_value',
                detail: 'The URL’s host must be a public address.',
              },
            ],
          }),
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Add endpoint' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add callback endpoint' });
    fireEvent.change(within(dialog).getByLabelText('Endpoint URL'), {
      target: { value: 'http://hooks.example.com' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Add endpoint' }));
    expect(
      await within(dialog).findByText('The URL must start with https://.'),
    ).toBeInTheDocument();
    expect(within(dialog).getByText('Enter your current password to confirm.')).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);

    fireEvent.change(within(dialog).getByLabelText('Endpoint URL'), {
      target: { value: 'https://10.0.0.1/hook' },
    });
    fireEvent.change(within(dialog).getByLabelText('Your current password'), {
      target: { value: PASSWORD },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Add endpoint' }));
    expect(
      await within(dialog).findByText('The URL’s host must be a public address.'),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText('Your current password')).toHaveValue('');
  });

  it('disables an endpoint, sends a test event and shows the delivery log', async () => {
    const { transport } = renderApp(
      '/webhooks',
      signedIn('owner', {
        [LIST]: () => list([endpoint()]),
        [`POST ${BASE}/${ID}/test-events`]: () => json(202, { event_id: 'evt_1' }),
        [`PATCH ${BASE}/${ID}`]: () => json(200, endpoint({ enabled: false })),
        [`GET ${BASE}/${ID}/deliveries?limit=25`]: () =>
          json(200, {
            data: [
              delivery(),
              delivery({
                id: 'whdl_2',
                event_type: 'webhook.test',
                message_id: null,
                status: null,
                state: 'pending',
                attempt_count: 2,
                last_response_status: 500,
                last_error: 'http_status',
                next_attempt_at: '2026-12-10T08:05:00Z',
                completed_at: null,
              }),
            ],
            next_cursor: null,
          }),
      }),
    );
    fireEvent.click(
      await screen.findByRole('button', {
        name: 'Send a test event to https://hooks.example.com/sms-status',
      }),
    );
    expect(await screen.findByText(/Test event queued/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Show delivery log' }));
    const table = await screen.findByRole('table', { name: 'Delivery log, most recent first' });
    expect(within(table).getByText('Status: Delivered')).toBeInTheDocument();
    expect(within(table).getByText('Test event')).toBeInTheDocument();
    expect(within(table).getByText('Error response (HTTP 500)')).toBeInTheDocument();
    expect(
      within(table).getByRole('link', { name: 'msg_06H1WH346HSF13TPPJR44P43PW' }),
    ).toHaveAttribute('href', '/messages/msg_06H1WH346HSF13TPPJR44P43PW');

    fireEvent.click(
      screen.getByRole('button', { name: 'Disable https://hooks.example.com/sms-status' }),
    );
    expect(await screen.findByText('Disabled')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.method === 'PATCH')?.body).toEqual({ enabled: false });
    expect(
      screen.getByRole('button', {
        name: 'Send a test event to https://hooks.example.com/sms-status',
      }),
    ).toBeDisabled();
  });

  it('replaces the secret after password confirmation and deletes an endpoint', async () => {
    const { transport } = renderApp(
      '/webhooks',
      signedIn('owner', {
        [LIST]: () => list([endpoint()]),
        [`POST ${BASE}/${ID}/secret-rotations`]: () =>
          json(200, {
            webhook_endpoint: endpoint({ secret_rotated_at: '2026-12-10T09:00:00Z' }),
            secret: SECRET,
          }),
        [`DELETE ${BASE}/${ID}`]: () => new Response(null, { status: 204 }),
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Replace secret' }));
    const dialog = await screen.findByRole('dialog', { name: 'Replace signing secret?' });
    fireEvent.change(within(dialog).getByLabelText('Your current password'), {
      target: { value: PASSWORD },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Replace secret' }));
    await screen.findByRole('region', { name: 'Signing secret replaced' });
    expect(screen.getByDisplayValue(SECRET)).toBeInTheDocument();
    expect(transport.calls.find((c) => c.path.endsWith('/secret-rotations'))?.body).toEqual({
      current_password: PASSWORD,
    });
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));

    fireEvent.click(
      screen.getByRole('button', { name: 'Delete https://hooks.example.com/sms-status' }),
    );
    const confirm = await screen.findByRole('dialog', { name: 'Delete callback endpoint?' });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Delete endpoint' }));
    expect(await screen.findByText('Endpoint deleted.')).toBeInTheDocument();
    expect(
      await screen.findByRole('region', { name: 'No callback endpoints yet' }),
    ).toBeInTheDocument();
  });

  it('explains when callbacks are not available and hides the add action', async () => {
    renderApp('/webhooks', signedIn('owner', { [LIST]: () => list([endpoint()], false) }));
    expect(await screen.findByText('Status callbacks are not available yet')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add endpoint' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Replace secret' })).toBeDisabled();
  });

  it('disables adding at the limit of 5 endpoints', async () => {
    const five = Array.from({ length: 5 }, (_, i) =>
      endpoint({ id: `whep_${String(i)}`, url: `https://hooks.example.com/${String(i)}` }),
    );
    renderApp('/webhooks', signedIn('owner', { [LIST]: () => list(five) }));
    expect(await screen.findByRole('button', { name: 'Add endpoint' })).toBeDisabled();
    expect(screen.getByText(/5 of 5/)).toBeInTheDocument();
  });
});
