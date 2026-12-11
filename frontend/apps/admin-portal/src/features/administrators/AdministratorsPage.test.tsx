import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { click, type } from '../../test/actions';
import {
  OWN_ID,
  adminUser,
  json,
  noContent,
  problem,
  sessionFor,
  type FakeRequest,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';

const LINK_TOKEN = 'setup-link-token-for-tests';
const ME = adminUser({ id: OWN_ID, email: 'super-admin@example.invalid', role: 'super_admin' });
const OPS = adminUser({ id: 'a2', email: 'ops@example.invalid' });
const INVITED = adminUser({
  id: 'a3',
  email: 'invited@example.invalid',
  role: 'finance',
  status: 'invited',
  mfa_enrolled: false,
  activated_at: undefined,
  last_sign_in_at: undefined,
  setup_link_expires_at: '2026-12-12T00:00:00Z',
});

function handler(users = [ME, OPS, INVITED], session = sessionFor()) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    if (r.path === '/admin/v1/admin-users' && r.method === 'GET') return json(200, { data: users });
    return problem(404, 'not-found');
  };
}

/** The table row of an administrator (the email also appears in the row's button label). */
function row(email: string): HTMLElement {
  const tr =
    screen
      .getAllByText(email)
      .map((e) => e.closest('tr'))
      .find((e) => e !== null) ?? null;
  if (tr === null) throw new Error(`no row for ${email}`);
  return tr;
}

describe('administrators page', () => {
  it('lists administrators with role and status, without actions on one’s own row', async () => {
    renderApp('/administrators', handler());
    await screen.findAllByText('ops@example.invalid');
    await waitFor(() => {
      expect(document.title).toBe('Admin · Administrators');
    });
    expect(within(row('invited@example.invalid')).getByText('Invited')).toBeInTheDocument();
    expect(within(row('invited@example.invalid')).getByText('Never')).toBeInTheDocument();
    expect(within(row('super-admin@example.invalid')).getByText('You')).toBeInTheDocument();
    expect(within(row('super-admin@example.invalid')).queryByRole('button')).toBeNull();
    expect(
      within(row('ops@example.invalid')).getByRole('button', { name: /Manage/ }),
    ).toBeInTheDocument();
  });

  it('shows loading, error with retry, and empty states', async () => {
    let mode: 'error' | 'empty' = 'error';
    renderApp('/administrators', (r) => {
      if (r.path === '/admin/v1/admin-users') {
        return mode === 'error' ? problem(500, 'internal-error') : json(200, { data: [] });
      }
      return handler()(r);
    });
    expect(await screen.findByText('Loading administrators…')).toBeInTheDocument();
    expect(await screen.findByText('Not loaded')).toBeInTheDocument();
    mode = 'empty';
    await click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('No administrators')).toBeInTheDocument();
  });

  it('hides management controls without admin_users:manage', async () => {
    const readOnly = sessionFor('super_admin', {
      permissions: sessionFor().permissions.filter((p) => p !== 'admin_users:manage'),
    });
    renderApp('/administrators', handler(undefined, readOnly));
    await screen.findAllByText('ops@example.invalid');
    expect(screen.queryByRole('button', { name: 'Invite administrator' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Manage/ })).toBeNull();
  });

  it('explains the page to a role without access and loads nothing', async () => {
    const { transport } = renderApp(
      '/administrators',
      handler(undefined, sessionFor('operations')),
    );
    expect(await screen.findByText('Not available for your role')).toBeInTheDocument();
    expect(transport.calls.some((c) => c.path === '/admin/v1/admin-users')).toBe(false);
  });

  it('invites an administrator and shows the setup link once', async () => {
    const { transport } = renderApp('/administrators', (r) => {
      if (r.path === '/admin/v1/admin-users' && r.method === 'POST') {
        return json(201, {
          admin_user: adminUser({ id: 'a9', email: 'new@example.invalid', status: 'invited' }),
          setup_link: { token: LINK_TOKEN, expires_at: '2026-12-11T00:00:00Z' },
        });
      }
      return handler()(r);
    });
    await click(await screen.findByRole('button', { name: 'Invite administrator' }));
    const dialog = await screen.findByRole('dialog', { name: 'Invite an administrator' });
    await click(within(dialog).getByRole('button', { name: 'Invite' }));
    expect(within(dialog).getByText('Enter an email address.')).toBeInTheDocument();
    expect(within(dialog).getByText('Choose a role.')).toBeInTheDocument();

    await type(within(dialog).getByLabelText('Email address'), 'new@example.invalid');
    await type(within(dialog).getByLabelText('Role'), 'operations');
    await type(within(dialog).getByLabelText('Reason'), 'New operations team member');
    await click(within(dialog).getByRole('button', { name: 'Invite' }));

    const shown = await screen.findByRole('dialog', { name: 'Setup link' });
    const url = `${window.location.origin}/setup#${LINK_TOKEN}`;
    expect(within(shown).getByText(url)).toBeInTheDocument();
    expect(transport.calls.find((c) => c.method === 'POST')?.body).toEqual({
      email: 'new@example.invalid',
      role: 'operations',
      reason: 'New operations team member',
    });
    const done = within(shown).getByRole('button', { name: 'Done' });
    expect(done).toBeDisabled();
    await click(within(shown).getByRole('checkbox'));
    await click(done);
    expect(document.querySelector('[data-sensitive]')).toBeNull();
    expect(document.body.textContent).not.toContain(LINK_TOKEN);
  });

  it('shows a used email address on its field', async () => {
    renderApp('/administrators', (r) =>
      r.method === 'POST' ? problem(409, 'email-in-use') : handler()(r),
    );
    await click(await screen.findByRole('button', { name: 'Invite administrator' }));
    const dialog = await screen.findByRole('dialog', { name: 'Invite an administrator' });
    await type(within(dialog).getByLabelText('Email address'), 'ops@example.invalid');
    await type(within(dialog).getByLabelText('Role'), 'finance');
    await type(within(dialog).getByLabelText('Reason'), 'Second account for Finance');
    await click(within(dialog).getByRole('button', { name: 'Invite' }));
    expect(
      await within(dialog).findByText(
        'This email address is already used by an administrator, or was.',
      ),
    ).toBeInTheDocument();
  });

  it('offers the actions of each status, and changes a role with a reason', async () => {
    const { transport } = renderApp('/administrators', (r) => {
      if (r.path === '/admin/v1/admin-users/a2/role-change') return noContent();
      return handler()(r);
    });
    await screen.findAllByText('invited@example.invalid');
    await click(within(row('invited@example.invalid')).getByRole('button', { name: /Manage/ }));
    let manage = await screen.findByRole('dialog', { name: 'invited@example.invalid' });
    const invitedActions = within(within(manage).getByRole('list', { name: 'Actions' }))
      .getAllByRole('button')
      .map((b) => b.textContent);
    expect(invitedActions).toEqual([
      'Change role',
      'Reset password and authenticator',
      'Revoke invitation',
      'Disable',
    ]);
    await click(within(manage).getByRole('button', { name: 'Close' }));

    await click(within(row('ops@example.invalid')).getByRole('button', { name: /Manage/ }));
    manage = await screen.findByRole('dialog', { name: 'ops@example.invalid' });
    await click(within(manage).getByRole('button', { name: 'Change role' }));
    const dialog = await screen.findByRole('dialog', { name: 'Change role: ops@example.invalid' });
    await type(within(dialog).getByLabelText('New role'), 'finance');
    await type(within(dialog).getByLabelText('Reason'), 'Moved to the finance team');
    await click(within(dialog).getByRole('button', { name: 'Change role' }));
    expect(
      await screen.findByText('Done: change role for ops@example.invalid.'),
    ).toBeInTheDocument();
    expect(transport.calls.find((c) => c.path.endsWith('/role-change'))?.body).toEqual({
      role: 'finance',
      reason: 'Moved to the finance team',
    });
  });

  it('resets credentials and shows the new setup link once', async () => {
    renderApp('/administrators', (r) => {
      if (r.path === '/admin/v1/admin-users/a2/credential-reset') {
        return json(200, { token: LINK_TOKEN, expires_at: '2026-12-11T00:00:00Z' });
      }
      return handler()(r);
    });
    await screen.findAllByText('ops@example.invalid');
    await click(within(row('ops@example.invalid')).getByRole('button', { name: /Manage/ }));
    const manage = await screen.findByRole('dialog', { name: 'ops@example.invalid' });
    await click(within(manage).getByRole('button', { name: 'Reset password and authenticator' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Reset password and authenticator: ops@example.invalid',
    });
    await type(within(dialog).getByLabelText('Reason'), 'Lost phone and forgot password');
    await click(within(dialog).getByRole('button', { name: 'Reset and create setup link' }));
    const shown = await screen.findByRole('dialog', { name: 'Setup link' });
    expect(within(shown).getByText(new RegExp(LINK_TOKEN))).toBeInTheDocument();
  });

  it('reports a refusal such as the last Super Admin', async () => {
    renderApp('/administrators', (r) =>
      r.method === 'POST' ? problem(409, 'last-super-admin') : handler()(r),
    );
    await screen.findAllByText('ops@example.invalid');
    await click(within(row('ops@example.invalid')).getByRole('button', { name: /Manage/ }));
    const manage = await screen.findByRole('dialog', { name: 'ops@example.invalid' });
    await click(within(manage).getByRole('button', { name: 'Disable' }));
    const dialog = await screen.findByRole('dialog', { name: 'Disable: ops@example.invalid' });
    await type(within(dialog).getByLabelText('Reason'), 'Left the company today');
    await click(within(dialog).getByRole('button', { name: 'Disable administrator' }));
    expect(
      await within(dialog).findByText(
        'This would leave no active Super Admin, so it is not allowed.',
      ),
    ).toBeInTheDocument();
  });
});
