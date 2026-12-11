import { screen, waitFor, within } from '@testing-library/react';
import { click, type } from '../test/actions';
import { describe, expect, it } from 'vitest';
import {
  CSRF,
  adminUser,
  json,
  noContent,
  preMfaSession,
  problem,
  recoveryCodes,
  sessionFor,
  TOTP_SECRET,
  TOTP_URI,
  type FakeRequest,
} from '../test/fake-api';
import { renderApp } from '../test/render';

const users = [adminUser({ id: 'a2', email: 'ops@example.invalid' })];

/** Answers the routes every signed-in page needs. */
function signedIn(session = sessionFor()) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    if (r.path === '/admin/v1/admin-users') return json(200, { data: users });
    if (r.path.startsWith('/admin/v1/organizations')) return json(200, { data: [] });
    if (r.path === '/admin/v1/me/recovery-codes') return json(200, { remaining: 10 });
    if (r.path === '/admin/v1/me/sessions') return json(200, { data: [] });
    if (r.path === '/admin/v1/session' && r.method === 'DELETE') return noContent();
    return problem(404, 'not-found');
  };
}

describe('session states', () => {
  it('shows the sign-in page without a session, with the admin title', async () => {
    renderApp('/administrators', () => problem(401, 'unauthenticated', { status: 401 }));
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    await waitFor(() => {
      expect(document.title).toBe('Admin · Sign in');
    });
    expect(screen.getByText('Platform administration')).toBeInTheDocument();
  });

  it('offers a retry when the server cannot be reached', async () => {
    let fail = true;
    renderApp('/', (r) => {
      if (fail) throw new TypeError('offline');
      return signedIn()(r);
    });
    expect(await screen.findByText('Platform administration is not available')).toBeInTheDocument();
    fail = false;
    await click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('heading', { name: 'Organizations' })).toBeInTheDocument();
  });

  it('signs in with a password and an authenticator code', async () => {
    let session: 'none' | 'pre' | 'full' = 'none';
    const { transport } = renderApp('/', (r) => {
      if (r.path === '/admin/v1/session' && r.method === 'GET') {
        return session === 'full' ? json(200, sessionFor()) : problem(401, 'unauthenticated');
      }
      if (r.path === '/admin/v1/session' && r.method === 'POST') {
        session = 'pre';
        return json(201, preMfaSession());
      }
      if (r.path === '/admin/v1/session/second-factor') {
        session = 'full';
        return json(200, sessionFor());
      }
      return signedIn()(r);
    });
    await type(await screen.findByLabelText('Email address'), 'super-admin@example.invalid');
    await type(screen.getByLabelText('Password'), 'correct horse battery');
    await click(screen.getByRole('button', { name: 'Continue' }));

    expect(
      await screen.findByRole('heading', { name: 'Enter your authenticator code' }),
    ).toBeInTheDocument();
    await type(screen.getByLabelText('Authenticator code'), '123456');
    await click(screen.getByRole('button', { name: 'Sign in' }));

    expect(await screen.findByRole('heading', { name: 'Organizations' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/organizations');
    const second = transport.calls.find((c) => c.path === '/admin/v1/session/second-factor');
    expect(second?.body).toEqual({ totp_code: '123456' });
    expect(second?.headers['X-CSRF-Token']).toBe(CSRF);
  });

  it('reports a refused password the same way for every cause', async () => {
    renderApp('/', (r) =>
      r.method === 'POST' ? problem(401, 'invalid-credentials') : problem(401, 'unauthenticated'),
    );
    await type(await screen.findByLabelText('Email address'), 'x@example.invalid');
    await type(screen.getByLabelText('Password'), 'wrong password!');
    await click(screen.getByRole('button', { name: 'Continue' }));
    expect(
      await screen.findByText('The email address or password is not correct.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Password')).toHaveValue('');
  });

  it('validates the sign-in fields before sending', async () => {
    const { transport } = renderApp('/', () => problem(401, 'unauthenticated'));
    await click(await screen.findByRole('button', { name: 'Continue' }));
    expect(screen.getByText('Enter your email address.')).toBeInTheDocument();
    expect(screen.getByText('Enter your password.')).toBeInTheDocument();
    expect(transport.calls.filter((c) => c.method === 'POST')).toHaveLength(0);
  });
});

describe('second factor', () => {
  it('accepts a recovery code instead, and keeps the session on a wrong code', async () => {
    let attempts = 0;
    const { transport } = renderApp('/', (r) => {
      if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, preMfaSession());
      if (r.path === '/admin/v1/session/second-factor') {
        attempts++;
        return attempts === 1 ? problem(401, 'invalid-credentials') : json(200, sessionFor());
      }
      return signedIn()(r);
    });
    await click(await screen.findByRole('button', { name: 'Use a recovery code instead' }));
    await type(screen.getByLabelText('Recovery code'), 'rc00-wrong');
    await click(screen.getByRole('button', { name: 'Sign in' }));
    expect(
      await screen.findByText('The recovery code is not correct, or it was already used.'),
    ).toBeInTheDocument();
    await type(screen.getByLabelText('Recovery code'), 'rc01-abcd-efgh');
    await click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByRole('heading', { name: 'Organizations' })).toBeInTheDocument();
    const bodies = transport.calls
      .filter((c) => c.path === '/admin/v1/session/second-factor')
      .map((c) => c.body);
    expect(bodies).toEqual([{ recovery_code: 'rc00-wrong' }, { recovery_code: 'rc01-abcd-efgh' }]);
  });

  it('validates a TOTP code locally', async () => {
    const { transport } = renderApp('/', (r) =>
      r.method === 'GET' ? json(200, preMfaSession()) : noContent(),
    );
    await type(await screen.findByLabelText('Authenticator code'), '12ab');
    await click(screen.getByRole('button', { name: 'Sign in' }));
    expect(screen.getByLabelText('Authenticator code')).toHaveAttribute('aria-invalid', 'true');
    expect(transport.calls.filter((c) => c.method === 'POST')).toHaveLength(0);
  });

  it('returns to sign-in when the pre-MFA session expired', async () => {
    renderApp('/', (r) =>
      r.method === 'GET' ? json(200, preMfaSession()) : problem(401, 'unauthenticated'),
    );
    await type(await screen.findByLabelText('Authenticator code'), '123456');
    await click(screen.getByRole('button', { name: 'Sign in' }));
    expect(
      await screen.findByText('Your session has ended. Please sign in again.'),
    ).toBeInTheDocument();
  });

  it('cancels by signing out', async () => {
    const { transport } = renderApp('/', (r) =>
      r.method === 'GET' ? json(200, preMfaSession()) : noContent(),
    );
    await click(await screen.findByRole('button', { name: 'Cancel' }));
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    expect(
      transport.calls.some((c) => c.method === 'DELETE' && c.path === '/admin/v1/session'),
    ).toBe(true);
  });
});

describe('authenticator enrolment after an MFA reset', () => {
  it('shows the key once, confirms it and shows the recovery codes once', async () => {
    const codes = recoveryCodes('en');
    const { transport } = renderApp('/', (r) => {
      if (r.path === '/admin/v1/session' && r.method === 'GET')
        return json(200, preMfaSession(false));
      if (r.path === '/admin/v1/session/mfa-enrolment') {
        return json(201, { secret: TOTP_SECRET, otpauth_uri: TOTP_URI });
      }
      if (r.path === '/admin/v1/session/mfa-enrolment/confirmation') {
        return json(200, { session: sessionFor(), recovery_codes: codes });
      }
      return signedIn()(r);
    });
    expect(
      await screen.findByRole('heading', { name: 'Set up your authenticator' }),
    ).toBeInTheDocument();
    // Nothing is created until the administrator asks for it.
    expect(transport.calls.some((c) => c.path === '/admin/v1/session/mfa-enrolment')).toBe(false);
    await click(screen.getByRole('button', { name: 'Show my new key' }));

    expect(await screen.findByRole('img', { name: /QR code/ })).toBeInTheDocument();
    expect(
      document.querySelector('[data-sensitive="totp-key"]')?.textContent.replace(/\s/g, ''),
    ).toBe(TOTP_SECRET);
    await type(screen.getByLabelText('Authenticator code'), '654321');
    await click(screen.getByRole('button', { name: 'Confirm and sign in' }));

    const list = await screen.findByRole('list', { name: 'Recovery codes' });
    expect(within(list).getAllByRole('listitem')).toHaveLength(10);
    expect(document.querySelector('[data-sensitive="totp-key"]')).toBeNull();
    await click(screen.getByRole('checkbox'));
    await click(screen.getByRole('button', { name: 'Continue to platform administration' }));

    expect(await screen.findByRole('heading', { name: 'Organizations' })).toBeInTheDocument();
    expect(document.querySelector('[data-sensitive]')).toBeNull();
    expect(document.body.textContent).not.toContain(codes[0]);
  });
});

describe('shell', () => {
  it('shows the environment from the session and hides navigation without permission', async () => {
    renderApp('/', signedIn(sessionFor('finance', { environment: 'production' })));
    expect(await screen.findByRole('heading', { name: 'Organizations' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/organizations');
    expect(screen.getAllByText('Production').length).toBeGreaterThan(0);
    const nav = screen.getByRole('navigation', { name: 'Main' });
    expect(within(nav).queryByRole('link', { name: /Administrators/ })).toBeNull();
    expect(within(nav).getByRole('link', { name: /Organizations/ })).toHaveAttribute(
      'aria-current',
      'page',
    );
  });

  it('starts on the account page without any other page’s permission', async () => {
    renderApp('/', signedIn(sessionFor('finance', { permissions: [] })));
    expect(await screen.findByRole('heading', { name: 'Your account' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/account');
    const nav = screen.getByRole('navigation', { name: 'Main' });
    expect(within(nav).queryByRole('link', { name: /Organizations/ })).toBeNull();
    expect(within(nav).getByRole('link', { name: /Your account/ })).toHaveAttribute(
      'aria-current',
      'page',
    );
  });

  it('warns in restricted mode and when recovery codes run low', async () => {
    renderApp(
      '/account',
      signedIn(sessionFor('super_admin', { restricted_mode: true, recovery_codes_remaining: 1 })),
    );
    expect(await screen.findByText('Restricted mode')).toBeInTheDocument();
    expect(screen.getByText('You are running out of recovery codes')).toBeInTheDocument();
  });

  it('returns to sign-in with a notice when the session ends', async () => {
    let ended = false;
    renderApp('/administrators', (r) => (ended ? problem(401, 'unauthenticated') : signedIn()(r)));
    expect(await screen.findByRole('heading', { name: 'Administrators' })).toBeInTheDocument();
    ended = true;
    await click(screen.getByRole('link', { name: /Your account/ }));
    expect(
      await screen.findByText('Your session has ended. Please sign in again.'),
    ).toBeInTheDocument();
  });

  it('shows a not-found page for unknown paths', async () => {
    renderApp('/nowhere', signedIn());
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
  });

  it('signs out', async () => {
    const { transport } = renderApp('/administrators', signedIn());
    await screen.findByRole('heading', { name: 'Administrators' });
    await click(screen.getByRole('button', { name: 'Sign out' }));
    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    });
    expect(transport.calls.some((c) => c.method === 'DELETE')).toBe(true);
  });
});
