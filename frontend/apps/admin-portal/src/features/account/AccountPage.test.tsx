import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { click, type } from '../../test/actions';
import {
  json,
  noContent,
  problem,
  recoveryCodes,
  sessionFor,
  type FakeRequest,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';

const OTHER = {
  id: 'sess-2',
  current: false,
  created_at: '2026-12-09T01:00:00Z',
  last_seen_at: '2026-12-09T02:00:00Z',
  expires_at: '2026-12-09T13:00:00Z',
  source_ip: '192.0.2.x',
  user_agent: 'Firefox on Linux',
  mfa_method: 'totp',
};
const CURRENT = { ...OTHER, id: 'sess-1', current: true, user_agent: 'Chrome on macOS' };

function base(r: FakeRequest): Response {
  if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, sessionFor());
  if (r.path === '/admin/v1/me/recovery-codes' && r.method === 'GET')
    return json(200, { remaining: 7 });
  if (r.path === '/admin/v1/me/sessions') return json(200, { data: [CURRENT, OTHER] });
  return problem(404, 'not-found');
}

describe('account page', () => {
  it('shows the profile, the recovery code count and the sessions', async () => {
    renderApp('/account', base);
    expect(await screen.findByRole('heading', { name: 'Your account' })).toBeInTheDocument();
    await waitFor(() => {
      expect(document.title).toBe('Admin · Your account');
    });
    expect(screen.getAllByText('super-admin@example.invalid').length).toBeGreaterThan(0);
    expect(await screen.findByText('7')).toBeInTheDocument();
    expect(await screen.findByText('Firefox on Linux')).toBeInTheDocument();
    expect(screen.getByText('This session')).toBeInTheDocument();
    // Only the other session can be signed out here; this one through the Sign out button.
    expect(
      within(screen.getByText('Chrome on macOS').closest('li') ?? document.body).queryByRole(
        'button',
      ),
    ).toBeNull();
    expect(
      within(screen.getByText('Firefox on Linux').closest('li') ?? document.body).getByRole(
        'button',
        { name: 'Sign out' },
      ),
    ).toBeInTheDocument();
  });

  it('shows errors with a retry', async () => {
    let fail = true;
    renderApp('/account', (r) => {
      if (fail && r.path === '/admin/v1/me/recovery-codes') return problem(500, 'internal-error');
      return base(r);
    });
    expect(await screen.findByText('Not loaded')).toBeInTheDocument();
    fail = false;
    await click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('7')).toBeInTheDocument();
  });

  it('replaces the recovery codes after fresh MFA, and drops them when done', async () => {
    const codes = recoveryCodes('nw');
    let fresh = false;
    const { transport } = renderApp('/account', (r) => {
      if (r.path === '/admin/v1/me/recovery-codes' && r.method === 'POST') {
        return fresh ? json(200, { recovery_codes: codes }) : problem(403, 'step-up-required');
      }
      if (r.path === '/admin/v1/session/step-up') {
        fresh = true;
        return json(200, { fresh_mfa_until: '2026-12-10T04:05:00Z' });
      }
      return base(r);
    });
    await click(await screen.findByRole('button', { name: 'Replace recovery codes' }));
    const dialog = await screen.findByRole('dialog', { name: 'Replace your recovery codes' });
    await click(within(dialog).getByRole('button', { name: 'Replace codes' }));
    expect(within(dialog).getByText('Enter the reason for this action.')).toBeInTheDocument();

    await type(within(dialog).getByLabelText('Reason'), 'Codes printed on a lost sheet');
    await click(within(dialog).getByRole('button', { name: 'Replace codes' }));
    const mfa = await screen.findByRole('dialog', { name: 'Confirm with your authenticator' });
    await type(within(mfa).getByLabelText('Authenticator code'), '135790');
    await click(within(mfa).getByRole('button', { name: 'Confirm' }));

    const shown = await screen.findByRole('dialog', { name: 'Your new recovery codes' });
    expect(within(shown).getAllByRole('listitem')).toHaveLength(10);
    const posts = transport.calls.filter(
      (c) => c.path === '/admin/v1/me/recovery-codes' && c.method === 'POST',
    );
    expect(posts).toHaveLength(2); // refused once for fresh MFA, then sent again
    expect(posts[1]?.body).toEqual({ reason: 'Codes printed on a lost sheet' });
    expect(transport.calls.find((c) => c.path === '/admin/v1/session/step-up')?.body).toEqual({
      totp_code: '135790',
    });

    await click(within(shown).getByRole('checkbox'));
    await click(within(shown).getByRole('button', { name: 'Done' }));
    expect(document.querySelector('[data-sensitive]')).toBeNull();
    expect(document.body.textContent).not.toContain(codes[0]);
  });

  it('reports a cancelled fresh MFA without sending again', async () => {
    const { transport } = renderApp('/account', (r) =>
      r.path === '/admin/v1/me/recovery-codes' && r.method === 'POST'
        ? problem(403, 'step-up-required')
        : base(r),
    );
    await click(await screen.findByRole('button', { name: 'Replace recovery codes' }));
    const dialog = await screen.findByRole('dialog', { name: 'Replace your recovery codes' });
    await type(within(dialog).getByLabelText('Reason'), 'Routine replacement of codes');
    await click(within(dialog).getByRole('button', { name: 'Replace codes' }));
    const mfa = await screen.findByRole('dialog', { name: 'Confirm with your authenticator' });
    await click(within(mfa).getByRole('button', { name: 'Cancel' }));
    expect(
      await within(dialog).findByText(/needs a current authenticator code/),
    ).toBeInTheDocument();
    expect(
      transport.calls.filter(
        (c) => c.path === '/admin/v1/me/recovery-codes' && c.method === 'POST',
      ),
    ).toHaveLength(1);
  });

  it('changes the password, and shows a wrong current password on its field', async () => {
    let attempts = 0;
    const { transport } = renderApp('/account', (r) => {
      if (r.path === '/admin/v1/me/password') {
        attempts++;
        return attempts === 1 ? problem(401, 'invalid-credentials') : noContent();
      }
      return base(r);
    });
    await click(await screen.findByRole('button', { name: 'Change password' }));
    const dialog = await screen.findByRole('dialog', { name: 'Change your password' });
    await type(within(dialog).getByLabelText('Current password'), 'old password wrong');
    await type(within(dialog).getByLabelText('New password'), 'a brand new passphrase');
    await type(within(dialog).getByLabelText('Repeat the new password'), 'a brand new passphrase');
    await type(within(dialog).getByLabelText('Reason'), 'Scheduled password rotation');
    await click(within(dialog).getByRole('button', { name: 'Change password' }));
    expect(
      await within(dialog).findByText('The current password is not correct.'),
    ).toBeInTheDocument();
    // The session continues: a wrong password is an answer, not an ended session.
    expect(screen.queryByRole('heading', { name: 'Sign in' })).toBeNull();

    await type(within(dialog).getByLabelText('Current password'), 'old password right');
    await click(within(dialog).getByRole('button', { name: 'Change password' }));
    expect(await screen.findByText('Your password was changed')).toBeInTheDocument();
    const last = transport.calls.filter((c) => c.path === '/admin/v1/me/password').at(-1);
    expect(last?.body).toEqual({
      current_password: 'old password right',
      new_password: 'a brand new passphrase',
      reason: 'Scheduled password rotation',
    });
  });

  it('signs out another session', async () => {
    let revoked = false;
    const { transport } = renderApp('/account', (r) => {
      if (r.path === '/admin/v1/me/sessions/sess-2' && r.method === 'DELETE') {
        revoked = true;
        return noContent();
      }
      if (r.path === '/admin/v1/me/sessions')
        return json(200, { data: revoked ? [CURRENT] : [CURRENT, OTHER] });
      return base(r);
    });
    await screen.findByText('Firefox on Linux');
    const item = screen.getByText('Firefox on Linux').closest('li');
    await click(within(item ?? document.body).getByRole('button', { name: 'Sign out' }));
    const dialog = await screen.findByRole('dialog', { name: 'Sign out this session?' });
    await click(within(dialog).getByRole('button', { name: 'Sign out session' }));
    await screen.findByText('Chrome on macOS');
    expect(screen.queryByText('Firefox on Linux')).toBeNull();
    expect(
      transport.calls.some(
        (c) => c.method === 'DELETE' && c.path === '/admin/v1/me/sessions/sess-2',
      ),
    ).toBe(true);
  });
});
