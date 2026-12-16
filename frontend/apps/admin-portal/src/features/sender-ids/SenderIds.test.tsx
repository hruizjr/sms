import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { OrganizationSenderIds, SenderIdQueueEntry } from '../../lib/api/client';
import { click, type } from '../../test/actions';
import {
  CSRF,
  ORG_ID,
  json,
  organization,
  problem,
  sessionFor,
  type FakeRequest,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';
import { validateCustomerReason, validateProvisioningReference } from './senderIds';

// Synthetic organizations and sender IDs only (AGENTS.md rule 20).

const QUEUE = '/admin/v1/sender-id-requests';
const BASE = `/admin/v1/organizations/${ORG_ID}`;
const REQUEST_ID = '01930000-0000-7000-8000-0000000000r1';
const OTHER_ORG = '01930000-0000-7000-8000-0000000000b2';
const REASON = 'Ticket OPS-91: documents checked';
const CUSTOMER_REASON = 'The brand documents do not match your organization.';

function entry(extra: Partial<SenderIdQueueEntry> = {}): SenderIdQueueEntry {
  return {
    request_id: REQUEST_ID,
    organization_id: ORG_ID,
    organization_name: 'Example Retail Co',
    organization_status: 'active',
    sender_id: 'EXAMPLECO',
    purpose: 'Order confirmations and delivery updates',
    requested_at: '2026-12-11T01:00:00Z',
    conflicts: [],
    ...extra,
  };
}

const SENDER_IDS: OrganizationSenderIds = {
  sender_ids: [
    {
      sender_id: 'HELD',
      status: 'approved',
      approval_generation: 2,
      status_changed_at: '2026-12-10T01:00:00Z',
      dispatchable: true,
      shared: false,
    },
    {
      sender_id: 'PAUSED',
      status: 'suspended',
      approval_generation: 1,
      status_changed_at: '2026-12-10T02:00:00Z',
      dispatchable: false,
      shared: false,
    },
  ],
  requests: [
    {
      id: REQUEST_ID,
      sender_id: 'EXAMPLECO',
      purpose: 'Order confirmations and delivery updates',
      status: 'pending',
      source: 'portal',
      created_at: '2026-12-11T01:00:00Z',
    },
  ],
  history: [
    {
      id: 'h1',
      sender_id: 'PAUSED',
      event: 'suspended',
      status_before: 'approved',
      status_after: 'suspended',
      approval_generation: 1,
      actor_type: 'platform_operator',
      source: 'admin',
      customer_reason: 'Under review after a complaint.',
      occurred_at: '2026-12-10T02:00:00Z',
    },
    {
      id: 'h2',
      sender_id: 'HELD',
      event: 'approved',
      status_after: 'approved',
      approval_generation: 2,
      actor_type: 'platform_operator',
      source: 'admin',
      provisioning_reference: 'M360-REF-1',
      occurred_at: '2026-12-10T01:00:00Z',
    },
  ],
};

function handler(
  answer: (r: FakeRequest) => Response | undefined,
  session = sessionFor('operations'),
) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    if (r.path === '/admin/v1/session/step-up') {
      return json(200, { fresh_mfa_until: '2026-12-11T04:05:00Z' });
    }
    return answer(r) ?? problem(404, 'not-found');
  };
}

describe('sender ID review queue', () => {
  it('lists pending requests with their conflicts; Finance does not see the page', async () => {
    renderApp(
      '/sender-id-requests',
      handler((r) =>
        r.path === QUEUE
          ? json(200, {
              data: [
                entry({
                  current_status: 'revoked',
                  customer_reference: 'TICKET-7',
                  conflicts: [
                    {
                      organization_id: OTHER_ORG,
                      organization_name: 'Other Bank Co',
                      sender_id: 'ExampleCo',
                      status: 'approved',
                    },
                  ],
                }),
              ],
            })
          : undefined,
      ),
    );
    const list = await screen.findByRole('list', { name: 'Pending sender ID requests' });
    expect(within(list).getByRole('heading', { name: 'EXAMPLECO' })).toBeInTheDocument();
    expect(within(list).getByRole('link', { name: 'Example Retail Co' })).toHaveAttribute(
      'href',
      `/organizations/${ORG_ID}`,
    );
    expect(within(list).getByText('TICKET-7')).toBeInTheDocument();
    expect(within(list).getByText('Revoked')).toBeInTheDocument();
    expect(within(list).getByText('Other organizations use this sender ID')).toBeInTheDocument();
    expect(within(list).getByRole('link', { name: 'Other Bank Co' })).toBeInTheDocument();
    expect(within(list).getByText('ExampleCo')).toBeInTheDocument();
    await waitFor(() => {
      expect(document.title).toBe('Admin · Sender ID requests');
    });
  });

  it('is not offered to Finance', async () => {
    renderApp(
      '/sender-id-requests',
      handler(() => undefined, sessionFor('finance')),
    );
    expect(await screen.findByText('Not available for your role')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Sender ID requests' })).not.toBeInTheDocument();
  });

  it('approves with M360’s reference, a reason and fresh MFA', async () => {
    let fresh = false;
    const { transport } = renderApp(
      '/sender-id-requests',
      handler((r) => {
        if (r.path === QUEUE) return json(200, { data: [entry()] });
        if (r.path === `${BASE}/sender-id-requests/${REQUEST_ID}/approve`) {
          if (!fresh) {
            fresh = true;
            return problem(403, 'step-up-required');
          }
          return json(200, { sender_id: 'EXAMPLECO', status_after: 'approved' });
        }
        return undefined;
      }),
    );
    await click(
      await screen.findByRole('button', { name: 'Approve EXAMPLECO for Example Retail Co' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Approve EXAMPLECO?' });
    await click(within(dialog).getByRole('button', { name: 'Approve' }));
    expect(
      within(dialog).getByText('Enter M360’s provisioning reference for this sender ID.'),
    ).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);

    await type(within(dialog).getByLabelText(/M360 provisioning reference/), 'M360-REF-9');
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'Approve' }));
    const mfa = await screen.findByRole('dialog', { name: 'Confirm with your authenticator' });
    await type(within(mfa).getByLabelText('Authenticator code'), '123456');
    await click(within(mfa).getByRole('button', { name: 'Confirm' }));

    expect(await screen.findByText('EXAMPLECO was approved.')).toBeInTheDocument();
    expect(await screen.findByText('No pending requests')).toBeInTheDocument();
    const sent = transport.calls.filter((c) => c.path.endsWith('/approve'));
    expect(sent).toHaveLength(2);
    expect(sent[1]?.body).toEqual({ reason: REASON, provisioning_reference: 'M360-REF-9' });
    expect(sent[1]?.headers['X-CSRF-Token']).toBe(CSRF);
  });

  it('shows a conflict and keeps the request in the queue', async () => {
    renderApp(
      '/sender-id-requests',
      handler((r) => {
        if (r.path === QUEUE) return json(200, { data: [entry()] });
        if (r.path.endsWith('/approve')) return problem(409, 'sender-id-conflict');
        return undefined;
      }),
    );
    await click(
      await screen.findByRole('button', { name: 'Approve EXAMPLECO for Example Retail Co' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Approve EXAMPLECO?' });
    await type(within(dialog).getByLabelText(/M360 provisioning reference/), 'M360-REF-9');
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'Approve' }));
    expect(
      await within(dialog).findByText(/Another organization holds this sender ID/),
    ).toBeInTheDocument();
  });

  it('rejects with a reason for the customer', async () => {
    const { transport } = renderApp(
      '/sender-id-requests',
      handler((r) => {
        if (r.path === QUEUE) return json(200, { data: [entry()] });
        if (r.path.endsWith('/reject')) return json(200, { sender_id: 'EXAMPLECO' });
        return undefined;
      }),
    );
    await click(
      await screen.findByRole('button', { name: 'Reject EXAMPLECO for Example Retail Co' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Reject the request for EXAMPLECO?' });
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'Reject request' }));
    expect(within(dialog).getByText('Enter the reason the customer will see.')).toBeInTheDocument();
    await type(within(dialog).getByLabelText(/^Reason for the customer/), CUSTOMER_REASON);
    await click(within(dialog).getByRole('button', { name: 'Reject request' }));
    expect(await screen.findByText('The request for EXAMPLECO was rejected.')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.path.endsWith('/reject'))?.body).toEqual({
      reason: REASON,
      customer_reason: CUSTOMER_REASON,
    });
  });

  it('reloads when the request is no longer pending', async () => {
    let decided = false;
    renderApp(
      '/sender-id-requests',
      handler((r) => {
        if (r.path === QUEUE) return json(200, { data: decided ? [] : [entry()] });
        if (r.path.endsWith('/reject')) {
          decided = true;
          return problem(409, 'invalid-state');
        }
        return undefined;
      }),
    );
    await click(
      await screen.findByRole('button', { name: 'Reject EXAMPLECO for Example Retail Co' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Reject the request for EXAMPLECO?' });
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await type(within(dialog).getByLabelText(/^Reason for the customer/), CUSTOMER_REASON);
    await click(within(dialog).getByRole('button', { name: 'Reject request' }));
    expect(await screen.findByText('The request changed meanwhile')).toBeInTheDocument();
    expect(await screen.findByText('No pending requests')).toBeInTheDocument();
  });

  it('pages with Show more', async () => {
    const { transport } = renderApp(
      '/sender-id-requests',
      handler((r) => {
        if (r.path === QUEUE) return json(200, { data: [entry()], next_cursor: 'C1' });
        if (r.path === `${QUEUE}?cursor=C1`) {
          return json(200, { data: [entry({ request_id: 'r2', sender_id: 'SECOND' })] });
        }
        return undefined;
      }),
    );
    await click(await screen.findByRole('button', { name: 'Show more' }));
    expect(await screen.findByRole('heading', { name: 'SECOND' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'EXAMPLECO' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(transport.calls.filter((c) => c.path.startsWith(QUEUE))).toHaveLength(2);
  });
});

describe('organization sender IDs', () => {
  function orgHandler(answer: (r: FakeRequest) => Response | undefined = () => undefined) {
    return handler((r) => {
      if (r.path === BASE) return json(200, organization());
      if (r.path === `${BASE}/sender-ids` && r.method === 'GET') return json(200, SENDER_IDS);
      return answer(r);
    });
  }

  it('loads nothing audited until asked, then shows held sender IDs, requests and history', async () => {
    const { transport } = renderApp(`/organizations/${ORG_ID}`, orgHandler());
    await click(await screen.findByRole('button', { name: 'Show sender IDs' }));
    expect(transport.calls.filter((c) => c.path === `${BASE}/sender-ids`)).toHaveLength(1);
    const held = await screen.findByRole('table', { name: 'Held sender IDs' });
    expect(within(held).getByText('HELD')).toBeInTheDocument();
    expect(within(held).getByRole('button', { name: 'Suspend HELD' })).toBeInTheDocument();
    expect(within(held).getByRole('button', { name: 'Revoke HELD' })).toBeInTheDocument();
    expect(within(held).getByRole('button', { name: 'Reinstate PAUSED' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve EXAMPLECO' })).toBeInTheDocument();
    expect(
      screen.getByText('Reason given to the customer: Under review after a complaint.'),
    ).toBeInTheDocument();
    expect(screen.getByText('M360-REF-1')).toBeInTheDocument();
    // History names no administrator.
    expect(screen.getAllByText(/Platform administrator · admin portal/)).toHaveLength(2);
  });

  it('shows no decisions to a role without sender_ids:approve', async () => {
    const session = sessionFor('super_admin', {
      permissions: ['tenants:read', 'sender_ids:read'],
    });
    renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => {
        if (r.path === BASE) return json(200, organization());
        if (r.path === `${BASE}/sender-ids`) return json(200, SENDER_IDS);
        return undefined;
      }, session),
    );
    await click(await screen.findByRole('button', { name: 'Show sender IDs' }));
    await screen.findByRole('table', { name: 'Held sender IDs' });
    expect(
      screen.queryByRole('button', { name: /^(Suspend|Revoke|Reinstate|Approve|Reject) / }),
    ).not.toBeInTheDocument();
  });

  it('suspends a sender ID with reasons and reloads', async () => {
    const { transport } = renderApp(
      `/organizations/${ORG_ID}`,
      orgHandler((r) =>
        r.path === `${BASE}/sender-ids/suspend`
          ? json(200, { sender_id: 'HELD', status_after: 'suspended' })
          : undefined,
      ),
    );
    await click(await screen.findByRole('button', { name: 'Show sender IDs' }));
    await click(await screen.findByRole('button', { name: 'Suspend HELD' }));
    const dialog = await screen.findByRole('dialog', { name: 'Suspend HELD?' });
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await type(within(dialog).getByLabelText(/^Reason for the customer/), CUSTOMER_REASON);
    await click(within(dialog).getByRole('button', { name: 'Suspend' }));
    expect(await screen.findByText('HELD was suspended.')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.path === `${BASE}/sender-ids/suspend`)?.body).toEqual({
      sender_id: 'HELD',
      reason: REASON,
      customer_reason: CUSTOMER_REASON,
    });
    await waitFor(() => {
      expect(transport.calls.filter((c) => c.path === `${BASE}/sender-ids`)).toHaveLength(2);
    });
  });

  it('reinstates without a customer reason', async () => {
    const { transport } = renderApp(
      `/organizations/${ORG_ID}`,
      orgHandler((r) =>
        r.path === `${BASE}/sender-ids/reinstate` ? json(200, { sender_id: 'PAUSED' }) : undefined,
      ),
    );
    await click(await screen.findByRole('button', { name: 'Show sender IDs' }));
    await click(await screen.findByRole('button', { name: 'Reinstate PAUSED' }));
    const dialog = await screen.findByRole('dialog', { name: 'Reinstate PAUSED?' });
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'Reinstate' }));
    expect(await screen.findByText('PAUSED was reinstated.')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.path === `${BASE}/sender-ids/reinstate`)?.body).toEqual({
      sender_id: 'PAUSED',
      reason: REASON,
    });
  });
});

describe('sender ID field rules', () => {
  it('checks the customer reason and the provisioning reference', () => {
    expect(validateCustomerReason('', false)).toBeUndefined();
    expect(validateCustomerReason('', true)).toBe('Enter the reason the customer will see.');
    expect(validateCustomerReason('too short', true)).toBe('Enter at least 10 characters.');
    expect(validateCustomerReason('x'.repeat(501), true)).toBe('Use at most 500 characters.');
    expect(validateCustomerReason('ten chars\tand more', true)).toBe(
      'Use one line of text, without line breaks or tabs.',
    );
    expect(validateProvisioningReference('')).toBeDefined();
    expect(validateProvisioningReference('x'.repeat(129))).toBe('Use at most 128 characters.');
    expect(validateProvisioningReference('M360-REF-1')).toBeUndefined();
  });
});
