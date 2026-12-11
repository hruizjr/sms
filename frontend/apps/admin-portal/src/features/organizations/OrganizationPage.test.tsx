import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type {
  OrganizationQuotas,
  OrganizationRateLimits,
  RateLimitPolicy,
} from '../../lib/api/client';
import { click, replace, type } from '../../test/actions';
import {
  ORG_ID,
  json,
  organization,
  problem,
  sessionFor,
  type FakeRequest,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';
import { parseOptionalQuota, parseWholeNumber } from './numbers';

const BASE = `/admin/v1/organizations/${ORG_ID}`;
const REASON = 'Ticket OPS-77: customer approved';
const KEY_ID = 'k1';

function policy(
  operation: 'submit' | 'read',
  extra: Partial<RateLimitPolicy> = {},
): RateLimitPolicy {
  return { operation, requests_per_second: 20, capacity: 100, is_default: true, ...extra };
}

const LIMITS: OrganizationRateLimits = {
  organization: [policy('submit'), policy('read')],
  api_keys: [
    {
      id: KEY_ID,
      label: 'Billing system',
      scopes: ['messages:send'],
      created_at: '2026-12-01T01:00:00Z',
      policies: [
        policy('submit', { requests_per_second: 10, capacity: 50 }),
        policy('read', { requests_per_second: 2, capacity: 4, is_default: false }),
      ],
    },
  ],
};

const QUOTAS: OrganizationQuotas = {
  quotas: { daily_messages: 1000 },
  today: { period_start: '2026-12-10', messages: 3, segments: 5 },
  this_month: { period_start: '2026-12-01', messages: 10, segments: 12 },
};

function handler(
  answer: (r: FakeRequest) => Response | undefined,
  session = sessionFor('operations'),
) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    return answer(r) ?? problem(404, 'not-found');
  };
}

async function openReasonDialog(button: string, title: string) {
  await click(await screen.findByRole('button', { name: button }));
  return screen.findByRole('dialog', { name: title });
}

describe('organization page', () => {
  it('shows the organization and loads nothing audited until asked', async () => {
    const { transport } = renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => (r.path === BASE ? json(200, organization()) : undefined)),
    );
    expect(await screen.findByRole('heading', { name: 'Example Retail Co' })).toBeInTheDocument();
    await waitFor(() => {
      expect(document.title).toBe('Admin · Example Retail Co');
    });
    expect(screen.getByRole('button', { name: 'Suspend' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Show rate limits' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Show quotas' })).toBeInTheDocument();
    expect(
      transport.calls.some((c) => c.path.includes('/rate-limits') || c.path.includes('/quotas')),
    ).toBe(false);
  });

  it('says when the organization does not exist', async () => {
    renderApp(
      `/organizations/${ORG_ID}`,
      handler(() => undefined),
    );
    expect(await screen.findByText('Organization not found')).toBeInTheDocument();
  });

  it('suspends with a reason, asking for fresh MFA when the server requires it', async () => {
    let fresh = false;
    const { transport } = renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => {
        if (r.path === BASE) return json(200, organization());
        if (r.path === `${BASE}/suspend`) {
          return fresh
            ? json(200, organization({ status: 'suspended' }))
            : problem(403, 'step-up-required');
        }
        if (r.path === '/admin/v1/session/step-up') {
          fresh = true;
          return json(200, { fresh_mfa_until: '2026-12-10T04:05:00Z' });
        }
        return undefined;
      }),
    );
    const dialog = await openReasonDialog('Suspend', 'Suspend the organization');
    await click(within(dialog).getByRole('button', { name: 'Suspend' }));
    expect(within(dialog).getByText('Enter the reason for this action.')).toBeInTheDocument();
    await type(within(dialog).getByLabelText('Reason'), REASON);
    await click(within(dialog).getByRole('button', { name: 'Suspend' }));

    const mfa = await screen.findByRole('dialog', { name: 'Confirm with your authenticator' });
    await type(within(mfa).getByLabelText('Authenticator code'), '123456');
    await click(within(mfa).getByRole('button', { name: 'Confirm' }));

    expect(await screen.findByText('The organization is suspended.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reactivate' })).toBeInTheDocument();
    const sent = transport.calls.filter((c) => c.path === `${BASE}/suspend`);
    expect(sent).toHaveLength(2);
    expect(sent[1]?.body).toEqual({ reason: REASON });
  });

  it('shows the current status when another administrator changed it meanwhile', async () => {
    let status: 'pending' | 'active' = 'pending';
    renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => {
        if (r.path === BASE) return json(200, organization({ status }));
        if (r.path === `${BASE}/activate`) {
          status = 'active';
          return problem(409, 'invalid-state');
        }
        return undefined;
      }),
    );
    const dialog = await openReasonDialog('Activate', 'Activate the organization');
    await type(within(dialog).getByLabelText('Reason'), REASON);
    await click(within(dialog).getByRole('button', { name: 'Activate' }));
    expect(await screen.findByText('The status changed meanwhile')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Suspend' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: 'Activate the organization' })).toBeNull();
  });

  it('shows, changes and resets rate limits', async () => {
    const { transport } = renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => {
        if (r.path === BASE) return json(200, organization());
        if (r.path === `${BASE}/rate-limits`) return json(200, LIMITS);
        if (r.path === `${BASE}/rate-limits/submit` && r.method === 'PUT') {
          return json(200, {
            previous: policy('submit'),
            current: policy('submit', {
              requests_per_second: 50,
              capacity: 200,
              is_default: false,
            }),
            changed: true,
          });
        }
        if (r.path === `${BASE}/api-keys/${KEY_ID}/rate-limits/read/reset`) {
          return json(200, {
            previous: policy('read', { requests_per_second: 2, capacity: 4, is_default: false }),
            current: policy('read', { requests_per_second: 10, capacity: 50 }),
            changed: true,
          });
        }
        return undefined;
      }),
    );
    await click(await screen.findByRole('button', { name: 'Show rate limits' }));
    await screen.findByText('Every API key and portal user of the organization together.');
    const key = await screen.findByRole('region', { name: 'API key “Billing system”' });
    expect(within(key).getByText('Override')).toBeInTheDocument();
    expect(within(key).getByText(/2 per second, bursts of 4/)).toBeInTheDocument();

    const dialog = await openReasonDialog(
      'Change message submissions limit of The organization',
      'Change the rate limit',
    );
    const rate = within(dialog).getByLabelText('Requests per second');
    expect(rate).toHaveValue('20');
    await type(rate, '0000');
    await type(within(dialog).getByLabelText('Reason'), REASON);
    await click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(within(dialog).getByText(/Enter a number from 1 to 10,000/)).toBeInTheDocument();

    await click(within(dialog).getByRole('button', { name: 'Cancel' }));
    const again = await openReasonDialog(
      'Change message submissions limit of The organization',
      'Change the rate limit',
    );
    const field = within(again).getByLabelText('Requests per second');
    await replace(field, '50');
    await replace(within(again).getByLabelText('Burst size'), '200');
    await type(within(again).getByLabelText('Reason'), REASON);
    await click(within(again).getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Saved: 50 per second, bursts of 200.')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.method === 'PUT')?.body).toEqual({
      requests_per_second: 50,
      capacity: 200,
      reason: REASON,
    });

    const reset = await openReasonDialog(
      'Reset to default message reads limit of API key “Billing system”',
      'Reset to the default',
    );
    await type(within(reset).getByLabelText('Reason'), REASON);
    await click(within(reset).getByRole('button', { name: 'Reset' }));
    expect(
      await screen.findByText('The default applies again: 10 per second, bursts of 50.'),
    ).toBeInTheDocument();
  });

  it('shows quotas with usage and replaces them, an empty field removing a quota', async () => {
    const { transport } = renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => {
        if (r.path === BASE) return json(200, organization());
        if (r.path === `${BASE}/quotas` && r.method === 'GET') return json(200, QUOTAS);
        if (r.path === `${BASE}/quotas` && r.method === 'PUT') {
          return json(200, {
            previous: QUOTAS.quotas,
            current: { monthly_segments: 20000 },
            changed: true,
          });
        }
        return undefined;
      }),
    );
    await click(await screen.findByRole('button', { name: 'Show quotas' }));
    expect(await screen.findByText('1,000')).toBeInTheDocument();
    expect(screen.getAllByText('No quota')).toHaveLength(3);
    expect(screen.getByText(/3 messages accepted in Dec 10, 2026/)).toBeInTheDocument();
    expect(screen.getByText(/12 segments accepted in December 2026/)).toBeInTheDocument();

    const dialog = await openReasonDialog('Change quotas', 'Change the quotas');
    const daily = within(dialog).getByLabelText('Messages per day');
    expect(daily).toHaveValue('1000');
    await replace(daily, '');
    await type(within(dialog).getByLabelText('Segments per month'), '20,000');
    await type(within(dialog).getByLabelText('Reason'), REASON);
    await click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The quotas are saved.')).toBeInTheDocument();
    expect(transport.calls.find((c) => c.method === 'PUT')?.body).toEqual({
      monthly_segments: 20000,
      reason: REASON,
    });
  });

  it('shows Finance the quotas read-only, and neither status changes nor rate limits', async () => {
    renderApp(
      `/organizations/${ORG_ID}`,
      handler((r) => {
        if (r.path === BASE) return json(200, organization());
        if (r.path === `${BASE}/quotas`) return json(200, QUOTAS);
        return undefined;
      }, sessionFor('finance')),
    );
    await screen.findByRole('heading', { name: 'Example Retail Co' });
    expect(screen.queryByRole('button', { name: 'Suspend' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Show rate limits' })).toBeNull();
    await click(screen.getByRole('button', { name: 'Show quotas' }));
    await screen.findByText('1,000');
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Change quotas' })).toBeNull();
    });
  });
});

describe('number fields', () => {
  it('accepts whole numbers within the bounds, with thousands separators', () => {
    expect(parseWholeNumber('1,000', 1, 10_000)).toEqual({ value: 1000 });
    expect(parseWholeNumber(' 20 ', 1, 100)).toEqual({ value: 20 });
    expect(parseWholeNumber('', 1, 100)).toEqual({ error: 'Enter a number.' });
    expect(parseWholeNumber('1.5', 1, 100)).toEqual({
      error: 'Enter a whole number, without decimals.',
    });
    expect(parseWholeNumber('-1', 1, 100)).toEqual({
      error: 'Enter a whole number, without decimals.',
    });
    expect(parseWholeNumber('0', 1, 100)).toEqual({ error: 'Enter a number from 1 to 100.' });
    expect(parseOptionalQuota('')).toEqual({ value: undefined });
    expect(parseOptionalQuota('1000000000001')).toEqual({
      error: 'Enter a number from 1 to 1,000,000,000,000.',
    });
  });
});
