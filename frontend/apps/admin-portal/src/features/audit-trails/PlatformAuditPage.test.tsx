import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { AuditEvent } from '../../lib/api/client';
import { click, type } from '../../test/actions';
import { OWN_ID, json, problem, sessionFor, type FakeRequest } from '../../test/fake-api';
import { renderApp } from '../../test/render';

const RECORD_ID = '01930000-0000-7000-8000-0000000000a1';
const JUSTIFICATION = 'Checking a suspicious suspension, ticket SEC-43';

function auditEvent(overrides: Partial<AuditEvent> = {}): AuditEvent {
  return {
    id: RECORD_ID,
    occurred_at: '2026-12-10T02:00:00Z',
    actor_type: 'admin',
    actor_admin_id: OWN_ID,
    actor_email: 'operations@example.invalid',
    actor_role: 'operations',
    action: 'tenant.suspend',
    outcome: 'success',
    fresh_mfa: true,
    reason: 'Customer requested a temporary suspension',
    target_type: 'tenant',
    target_id: 'o1',
    source_ip: '198.51.100.0/24',
    user_agent: 'Mozilla/5.0 (Test)',
    user_agent_truncated: false,
    details: {},
    ...overrides,
  };
}

function handler(
  answer: (r: FakeRequest) => Response | undefined,
  session = sessionFor('super_admin'),
) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    return answer(r) ?? problem(404, 'not-found');
  };
}

describe('platform audit page', () => {
  it('lists records with the actor, action, reason and masked address', async () => {
    renderApp(
      '/platform-audit',
      handler((r) =>
        r.path.startsWith('/admin/v1/platform-audit-events')
          ? json(200, {
              data: [
                auditEvent(),
                auditEvent({
                  id: 'a2',
                  actor_type: 'anonymous',
                  actor_email: undefined,
                  actor_role: undefined,
                  action: 'some.future_action',
                  outcome: 'denied',
                  fresh_mfa: false,
                  reason: undefined,
                  target_type: undefined,
                  target_id: undefined,
                  source_ip: undefined,
                  user_agent: '<b>bold</b>',
                }),
              ],
            })
          : undefined,
      ),
    );
    expect(await screen.findByText('Organization suspended')).toBeInTheDocument();
    await waitFor(() => {
      expect(document.title).toBe('Admin · Platform audit');
    });
    expect(screen.getByText('operations@example.invalid')).toBeInTheDocument();
    expect(screen.getByText('Fresh MFA')).toBeInTheDocument();
    expect(screen.getByText('Customer requested a temporary suspension')).toBeInTheDocument();
    expect(screen.getByText('tenant: o1')).toBeInTheDocument();
    expect(screen.getByText('198.51.100.0/24')).toBeInTheDocument();
    // An action this version does not know is shown as its code.
    expect(screen.getByText('some.future_action')).toBeInTheDocument();
    expect(screen.getByText('Not signed in')).toBeInTheDocument();
    expect(screen.getByText('<b>bold</b>')).toBeInTheDocument();
    expect(document.querySelector('main b')).toBeNull();
    expect(screen.getByRole('link', { name: 'Platform audit' })).toBeInTheDocument();
  });

  it('filters by action, outcome and period', async () => {
    const { transport } = renderApp(
      '/platform-audit',
      handler((r) =>
        r.path.startsWith('/admin/v1/platform-audit-events') ? json(200, { data: [] }) : undefined,
      ),
    );
    expect(await screen.findByText('No records')).toBeInTheDocument();
    expect(transport.calls.at(-1)?.path).toBe('/admin/v1/platform-audit-events');
    await type(screen.getByLabelText('Action'), 'tenant.suspend');
    await type(screen.getByLabelText('Outcome'), 'denied');
    await type(screen.getByLabelText('Period'), '1h');
    await click(screen.getByRole('button', { name: 'Search' }));
    expect(await screen.findByText('No matching records')).toBeInTheDocument();
    const params = new URL(transport.calls.at(-1)?.path ?? '', 'https://admin.example.invalid')
      .searchParams;
    expect(params.get('action')).toBe('tenant.suspend');
    expect(params.get('outcome')).toBe('denied');
    expect(Date.parse(params.get('before') ?? '') - Date.parse(params.get('from') ?? '')).toBe(
      60 * 60 * 1000,
    );
  });

  it('reveals a record’s full address with a justification', async () => {
    const { transport } = renderApp(
      '/platform-audit',
      handler((r) => {
        if (
          r.path.startsWith('/admin/v1/platform-audit-events?') ||
          r.path === '/admin/v1/platform-audit-events'
        ) {
          return json(200, { data: [auditEvent()] });
        }
        if (r.path === `/admin/v1/platform-audit-events/${RECORD_ID}/source-ip`) {
          return json(200, { source_ip: '198.51.100.23' });
        }
        return undefined;
      }),
    );
    await screen.findByText('198.51.100.0/24');
    await click(screen.getByRole('button', { name: /^Reveal full address of the record/ }));
    const dialog = await screen.findByRole('dialog', { name: 'Reveal full source address' });
    await type(within(dialog).getByLabelText('Justification'), JUSTIFICATION);
    await click(within(dialog).getByRole('button', { name: 'Reveal address' }));
    const shown = await screen.findByRole('dialog', { name: 'Full source address' });
    expect(within(shown).getByText('198.51.100.23')).toBeInTheDocument();
    const sent = transport.calls.filter((c) => c.path.endsWith('/source-ip'));
    expect(sent).toHaveLength(1);
    expect(sent[0]?.method).toBe('POST');
    expect(sent[0]?.body).toEqual({ justification: JUSTIFICATION });
  });

  it('is not available to Operations', async () => {
    const { transport } = renderApp(
      '/platform-audit',
      handler(() => undefined, sessionFor('operations')),
    );
    expect(await screen.findByText('Not available for your role')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Platform audit' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Security events' })).toBeInTheDocument();
    expect(transport.calls.some((c) => c.path.startsWith('/admin/v1/platform-audit-events'))).toBe(
      false,
    );
  });
});
