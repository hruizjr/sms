import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { SecurityEvent } from '../../lib/api/client';
import { click, replace, type } from '../../test/actions';
import { json, problem, sessionFor, type FakeRequest } from '../../test/fake-api';
import { renderApp } from '../../test/render';

const EVENT_ID = '01930000-0000-7000-8000-0000000000e1';
const JUSTIFICATION = 'Investigating repeated failed sign-ins, ticket SEC-42';

function securityEvent(overrides: Partial<SecurityEvent> = {}): SecurityEvent {
  return {
    id: EVENT_ID,
    occurred_at: '2026-12-10T01:00:00Z',
    action: 'portal.sign_in',
    outcome: 'failure',
    source_ip_masked: '192.0.2.0/24',
    user_agent: 'Mozilla/5.0 (Test)',
    user_agent_truncated: false,
    details: { reason: 'unknown_account' },
    ...overrides,
  };
}

function handler(
  answer: (r: FakeRequest) => Response | undefined,
  session = sessionFor('operations'),
) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    return answer(r) ?? problem(404, 'not-found');
  };
}

async function table(): Promise<HTMLElement> {
  return screen.findByRole('table', { name: 'Security events' });
}

function query(path: string | undefined): URLSearchParams {
  return new URL(path ?? '', 'https://admin.example.invalid').searchParams;
}

describe('security events page', () => {
  it('lists events of the last 24 hours with masked addresses and the user agent as text', async () => {
    const { transport } = renderApp(
      '/security-events',
      handler((r) =>
        r.path.startsWith('/admin/v1/security-events?')
          ? json(200, {
              data: [
                securityEvent({
                  user_agent: '<img src=x onerror=alert(1)> \\u202Eevil',
                  user_agent_truncated: true,
                }),
              ],
            })
          : undefined,
      ),
    );
    const list = await table();
    await waitFor(() => {
      expect(document.title).toBe('Admin · Security events');
    });
    expect(within(list).getByText('Client portal sign-in')).toBeInTheDocument();
    expect(within(list).getByText('192.0.2.0/24')).toBeInTheDocument();
    expect(within(list).getByText('Failure')).toBeInTheDocument();
    expect(within(list).getByText('reason: unknown_account')).toBeInTheDocument();
    // DG-5 acceptance test 7: markup in a user agent is shown as text, never interpreted.
    expect(
      within(list).getByText(/<img src=x onerror=alert\(1\)> \\u202Eevil/),
    ).toBeInTheDocument();
    expect(within(list).getByText('(shortened)')).toBeInTheDocument();
    expect(document.querySelector('img')).toBeNull();

    const params = query(
      transport.calls.find((c) => c.path.startsWith('/admin/v1/security-events'))?.path,
    );
    const from = Date.parse(params.get('from') ?? '');
    const before = Date.parse(params.get('before') ?? '');
    expect(before - from).toBe(24 * 60 * 60 * 1000);
  });

  it('filters by period, event, outcome and source network, and pages with the cursor', async () => {
    const { transport } = renderApp(
      '/security-events',
      handler((r) => {
        if (!r.path.startsWith('/admin/v1/security-events?')) return undefined;
        if (r.path.includes('cursor=c1')) {
          return json(200, {
            data: [
              securityEvent({ id: 'e2', action: 'admin.sign_in_throttled', outcome: 'denied' }),
            ],
          });
        }
        return json(200, { data: [securityEvent()], next_cursor: 'c1' });
      }),
    );
    await table();
    await click(screen.getByRole('button', { name: 'Show more' }));
    await waitFor(async () => {
      expect(within(await table()).getByText('Admin sign-in throttled')).toBeInTheDocument();
    });
    expect(within(await table()).getByText('Client portal sign-in')).toBeInTheDocument();

    await replace(screen.getByLabelText('Period'), '7d');
    await type(screen.getByLabelText('Event'), 'admin.sign_in');
    await type(screen.getByLabelText('Outcome'), 'failure');
    await type(screen.getByLabelText(/^Source network/), ' 192.0.2.0/24 ');
    await click(screen.getByRole('button', { name: 'Search' }));
    await waitFor(() => {
      expect(query(transport.calls.at(-1)?.path).get('source_prefix')).toBe('192.0.2.0/24');
    });
    const params = query(transport.calls.at(-1)?.path);
    expect(params.get('action')).toBe('admin.sign_in');
    expect(params.get('outcome')).toBe('failure');
    expect(params.has('cursor')).toBe(false);
    expect(Date.parse(params.get('before') ?? '') - Date.parse(params.get('from') ?? '')).toBe(
      7 * 24 * 60 * 60 * 1000,
    );
  });

  it('asks for a network, not an address, and shows the server’s prefix error', async () => {
    const { transport } = renderApp(
      '/security-events',
      handler((r) => {
        if (!r.path.startsWith('/admin/v1/security-events?')) return undefined;
        if (r.path.includes('source_prefix=')) {
          return problem(400, 'validation-error', {
            errors: [
              {
                parameter: 'source_prefix',
                code: 'invalid_prefix',
                detail: 'Use a masked network: IPv4 /24 or wider, IPv6 /48 or wider.',
              },
            ],
          });
        }
        return json(200, { data: [] });
      }),
    );
    expect(await screen.findByText('No security events')).toBeInTheDocument();
    const field = screen.getByLabelText(/^Source network/);
    const calls = transport.calls.length;
    await type(field, '192.0.2.7');
    await click(screen.getByRole('button', { name: 'Search' }));
    expect(
      screen.getByText('Enter a network such as 203.0.113.0/24 or 2001:db8:1::/48.'),
    ).toBeInTheDocument();
    expect(transport.calls).toHaveLength(calls);

    await replace(field, '192.0.2.7/32');
    await click(screen.getByRole('button', { name: 'Search' }));
    expect(
      await screen.findByText('Use a masked network: IPv4 /24 or wider, IPv6 /48 or wider.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Not loaded')).toBeInTheDocument();
  });

  it('reveals a full address with a justification and fresh MFA, and forgets it on close', async () => {
    let fresh = false;
    const { transport } = renderApp(
      '/security-events',
      handler((r) => {
        if (r.path.startsWith('/admin/v1/security-events?')) {
          return json(200, { data: [securityEvent()] });
        }
        if (r.path === `/admin/v1/security-events/${EVENT_ID}/source-ip`) {
          return fresh ? json(200, { source_ip: '192.0.2.1' }) : problem(403, 'step-up-required');
        }
        if (r.path === '/admin/v1/session/step-up') {
          fresh = true;
          return json(200, { fresh_mfa_until: '2026-12-10T04:05:00Z' });
        }
        return undefined;
      }),
    );
    await screen.findByText('192.0.2.0/24');
    await click(screen.getByRole('button', { name: /^Reveal full address of the event/ }));
    const dialog = await screen.findByRole('dialog', { name: 'Reveal full source address' });
    await click(within(dialog).getByRole('button', { name: 'Reveal address' }));
    expect(within(dialog).getByText('Enter the reason for this action.')).toBeInTheDocument();
    await type(within(dialog).getByLabelText('Justification'), JUSTIFICATION);
    await click(within(dialog).getByRole('button', { name: 'Reveal address' }));

    const mfa = await screen.findByRole('dialog', { name: 'Confirm with your authenticator' });
    await type(within(mfa).getByLabelText('Authenticator code'), '123456');
    await click(within(mfa).getByRole('button', { name: 'Confirm' }));

    const shown = await screen.findByRole('dialog', { name: 'Full source address' });
    expect(within(shown).getByText('192.0.2.1')).toBeInTheDocument();
    const sent = transport.calls.filter((c) => c.path.endsWith('/source-ip'));
    expect(sent).toHaveLength(2);
    expect(sent[1]?.body).toEqual({ justification: JUSTIFICATION });

    await click(within(shown).getByRole('button', { name: 'Close' }));
    await waitFor(() => {
      expect(screen.queryByText('192.0.2.1')).toBeNull();
    });
    // The list still shows only the masked prefix.
    expect(screen.getByText('192.0.2.0/24')).toBeInTheDocument();
  });

  it('shows the server’s justification error', async () => {
    renderApp(
      '/security-events',
      handler((r) => {
        if (r.path.startsWith('/admin/v1/security-events?')) {
          return json(200, { data: [securityEvent()] });
        }
        if (r.path.endsWith('/source-ip')) {
          return problem(400, 'validation-error', {
            errors: [
              {
                pointer: '/justification',
                code: 'invalid_justification',
                detail: 'The justification must not contain control characters.',
              },
            ],
          });
        }
        return undefined;
      }),
    );
    await screen.findByText('192.0.2.0/24');
    await click(screen.getByRole('button', { name: /^Reveal full address/ }));
    const dialog = await screen.findByRole('dialog', { name: 'Reveal full source address' });
    await type(within(dialog).getByLabelText('Justification'), JUSTIFICATION);
    await click(within(dialog).getByRole('button', { name: 'Reveal address' }));
    expect(
      await within(dialog).findByText('The justification must not contain control characters.'),
    ).toBeInTheDocument();
  });

  it('hides the reveal without its permission and events without an address show a dash', async () => {
    const session = sessionFor('operations', {
      permissions: ['tenants:read', 'security_events:read'],
    });
    renderApp(
      '/security-events',
      handler(
        (r) =>
          r.path.startsWith('/admin/v1/security-events?')
            ? json(200, {
                data: [
                  securityEvent(),
                  securityEvent({
                    id: 'e2',
                    source_ip_masked: undefined,
                    action: 'opt_out.platform_add',
                    outcome: 'success',
                  }),
                ],
              })
            : undefined,
        session,
      ),
    );
    await screen.findByText('192.0.2.0/24');
    expect(screen.queryByRole('button', { name: /^Reveal/ })).toBeNull();
    expect(screen.getByText('No source address')).toBeInTheDocument();
  });

  it('is not shown to Finance and loads nothing', async () => {
    const { transport } = renderApp(
      '/security-events',
      handler(() => undefined, sessionFor('finance')),
    );
    expect(await screen.findByText('Not available for your role')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Security events' })).toBeNull();
    expect(transport.calls.some((c) => c.path.startsWith('/admin/v1/security-events'))).toBe(false);
  });

  it('shows the error state and tries again', async () => {
    let fail = true;
    renderApp(
      '/security-events',
      handler((r) => {
        if (!r.path.startsWith('/admin/v1/security-events?')) return undefined;
        return fail ? problem(500, 'internal-error') : json(200, { data: [] });
      }),
    );
    expect(await screen.findByText('Not loaded')).toBeInTheDocument();
    fail = false;
    await click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('No security events')).toBeInTheDocument();
  });
});
