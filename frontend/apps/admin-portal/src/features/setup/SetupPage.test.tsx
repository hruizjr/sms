import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { click, type } from '../../test/actions';
import { json, problem, recoveryCodes, TOTP_SECRET, TOTP_URI } from '../../test/fake-api';
import { renderApp } from '../../test/render';
import { validateConfirmation, validateNewPassword } from './password';

const TOKEN = 'setup-token-for-tests';

function start() {
  return json(200, {
    email: 'new-admin@example.invalid',
    role: 'operations',
    expires_at: '2026-12-11T02:00:00Z',
    enrolment: { secret: TOTP_SECRET, otpauth_uri: TOTP_URI },
  });
}

describe('setup page', () => {
  it('reads the token from the fragment, removes it from the address and completes the setup', async () => {
    const codes = recoveryCodes('su');
    const { transport } = renderApp(`/setup#${TOKEN}`, (r) => {
      if (r.path === '/admin/v1/setup/start') return start();
      if (r.path === '/admin/v1/setup/completion') return json(200, { recovery_codes: codes });
      return problem(401, 'unauthenticated');
    });
    expect(await screen.findByRole('heading', { name: 'Set up your account' })).toBeInTheDocument();
    expect(window.location.hash).toBe('');
    expect(window.location.href).not.toContain(TOKEN);
    expect(transport.calls.some((c) => c.path.startsWith('/admin/v1/setup'))).toBe(false);

    await click(screen.getByRole('button', { name: 'Start setup' }));
    expect(await screen.findByText('new-admin@example.invalid')).toBeInTheDocument();
    await type(screen.getByLabelText('New password'), 'a long passphrase here');
    await type(screen.getByLabelText('Repeat the new password'), 'a long passphrase here');
    await type(screen.getByLabelText('Authenticator code'), '246810');
    await click(screen.getByRole('button', { name: 'Set up my account' }));

    const list = await screen.findByRole('list', { name: 'Recovery codes' });
    expect(within(list).getAllByRole('listitem')).toHaveLength(10);
    expect(document.querySelector('[data-sensitive="totp-key"]')).toBeNull();
    expect(transport.calls.find((c) => c.path === '/admin/v1/setup/start')?.body).toEqual({
      token: TOKEN,
    });
    const completion = transport.calls.find((c) => c.path === '/admin/v1/setup/completion');
    expect(completion?.body).toEqual({
      token: TOKEN,
      password: 'a long passphrase here',
      totp_code: '246810',
    });
    // No session exists: the request carried no CSRF token.
    expect(completion?.headers['X-CSRF-Token']).toBeUndefined();

    await click(screen.getByRole('checkbox'));
    await click(screen.getByRole('button', { name: 'Continue' }));
    expect(await screen.findByText('Your account is ready')).toBeInTheDocument();
    expect(document.body.textContent).not.toContain(codes[0]);
    await click(screen.getByRole('button', { name: 'Go to sign-in' }));
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
  });

  it('checks the password and the code before sending', async () => {
    const { transport } = renderApp(`/setup#${TOKEN}`, (r) =>
      r.path === '/admin/v1/setup/start' ? start() : problem(401, 'unauthenticated'),
    );
    await click(await screen.findByRole('button', { name: 'Start setup' }));
    await type(await screen.findByLabelText('New password'), 'too short');
    await type(screen.getByLabelText('Repeat the new password'), 'different');
    await click(screen.getByRole('button', { name: 'Set up my account' }));
    expect(screen.getByText('Use at least 12 characters.')).toBeInTheDocument();
    expect(screen.getByText('The passwords do not match.')).toBeInTheDocument();
    expect(screen.getByLabelText('Authenticator code')).toHaveAttribute('aria-invalid', 'true');
    expect(transport.calls.some((c) => c.path === '/admin/v1/setup/completion')).toBe(false);
  });

  it('shows a wrong code next to the code field', async () => {
    renderApp(`/setup#${TOKEN}`, (r) => {
      if (r.path === '/admin/v1/setup/start') return start();
      if (r.path === '/admin/v1/setup/completion') return problem(422, 'invalid-code');
      return problem(401, 'unauthenticated');
    });
    await click(await screen.findByRole('button', { name: 'Start setup' }));
    await type(await screen.findByLabelText('New password'), 'a long passphrase here');
    await type(screen.getByLabelText('Repeat the new password'), 'a long passphrase here');
    await type(screen.getByLabelText('Authenticator code'), '111111');
    await click(screen.getByRole('button', { name: 'Set up my account' }));
    expect(await screen.findByText(/The code is not correct/)).toBeInTheDocument();
    expect(screen.getByLabelText('Authenticator code')).toHaveValue('');
  });

  it('explains an invalid or used link', async () => {
    renderApp(`/setup#${TOKEN}`, (r) =>
      r.path === '/admin/v1/setup/start'
        ? problem(404, 'setup-link-invalid')
        : problem(401, 'unauthenticated'),
    );
    await click(await screen.findByRole('button', { name: 'Start setup' }));
    expect(await screen.findByText('This setup link cannot be used')).toBeInTheDocument();
  });

  it('explains a link without a token', async () => {
    renderApp('/setup', () => problem(401, 'unauthenticated'));
    expect(await screen.findByText('This setup link cannot be used')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Start setup' })).toBeNull();
  });
});

describe('password rules', () => {
  it('needs 12 characters and at most 128 bytes', () => {
    expect(validateNewPassword('')).toBe('Enter a new password.');
    expect(validateNewPassword('a'.repeat(11))).toMatch(/at least 12/);
    expect(validateNewPassword('a'.repeat(12))).toBeUndefined();
    expect(validateNewPassword('a'.repeat(128))).toBeUndefined();
    expect(validateNewPassword('a'.repeat(129))).toMatch(/at most 128 bytes/);
    // 12 characters of 4 bytes each is 48 bytes; 33 such characters is 132 bytes.
    expect(validateNewPassword('😀'.repeat(12))).toBeUndefined();
    expect(validateNewPassword('😀'.repeat(33))).toMatch(/at most 128 bytes/);
    expect(validateConfirmation('abc', '')).toMatch(/again/);
    expect(validateConfirmation('abc', 'abd')).toMatch(/do not match/);
    expect(validateConfirmation('abc', 'abc')).toBeUndefined();
  });
});
