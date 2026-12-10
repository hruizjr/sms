import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { OptOut } from '../../lib/api/client';
import { CSRF, json, problem, signedIn, type Handler } from '../../test/fake-api';
import { renderApp } from '../../test/render';

// Synthetic numbers only (AGENTS.md rule 20).

const LIST = 'GET /portal/v1/opt-outs?limit=25';
const ADD = 'POST /portal/v1/opt-outs';
const ENTRY_ID = 'optout_06H1WH346HSF13TPPJR44P43PW';

function entry(overrides: Partial<OptOut> = {}): OptOut {
  return {
    id: ENTRY_ID,
    phone_number: '+639000000001',
    added_via: 'portal',
    added_by: 'sender@example.invalid',
    created_at: '2026-12-10T02:00:00Z',
    ...overrides,
  };
}

function list(entries: OptOut[], next: string | null = null): Handler {
  return () => json(200, { data: entries, next_cursor: next });
}

describe('opt-out list', () => {
  it('is in the navigation of every role', async () => {
    for (const role of ['owner', 'sender', 'viewer'] as const) {
      const { unmount } = renderApp('/opt-outs', signedIn(role, { [LIST]: list([]) }));
      const links = await screen.findAllByRole('link', { name: 'Opt-outs' });
      for (const link of links) expect(link).toHaveAttribute('href', '/opt-outs');
      expect(await screen.findByText('No opted-out numbers')).toBeInTheDocument();
      unmount();
    }
  });

  it('lets a viewer read the list, but not add or remove numbers', async () => {
    renderApp(
      '/opt-outs',
      signedIn('viewer', {
        [LIST]: list([
          entry(),
          entry({
            id: 'optout_2',
            phone_number: '+639000000002',
            added_via: 'api',
            added_by: '0d4sz1q7x6n2a8kmr5vbt3hc9w',
          }),
        ]),
      }),
    );
    const table = await screen.findByRole('table', { name: 'Opted-out numbers, newest first' });
    expect(within(table).getByText('+639000000001')).toBeInTheDocument();
    expect(within(table).getByText('sender@example.invalid')).toBeInTheDocument();
    expect(within(table).getByText('API key …vbt3hc9w')).toBeInTheDocument();
    expect(within(table).queryByRole('button', { name: /Remove/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add to opt-out list' })).not.toBeInTheDocument();
  });

  it('lets a sender add pasted numbers, reports the counts and reloads the list', async () => {
    let added = false;
    const { transport } = renderApp(
      '/opt-outs',
      signedIn('sender', {
        [LIST]: (r) => list(added ? [entry()] : [])(r),
        [ADD]: () => {
          added = true;
          return json(200, { added_count: 1, already_listed_count: 1, duplicate_count: 1 });
        },
      }),
    );
    expect(await screen.findByText('No opted-out numbers')).toBeInTheDocument();
    // A sender cannot remove numbers.
    fireEvent.change(screen.getByLabelText('Mobile numbers'), {
      target: { value: '09000000001\n09000000001, +639000000002' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add to opt-out list' }));
    expect(
      await screen.findByText('1 number added · 1 already on the list · 1 duplicate ignored.'),
    ).toBeInTheDocument();
    const add = transport.calls.find((c) => c.method === 'POST');
    // Numbers are sent as entered; the server normalizes them and removes duplicates.
    expect(add?.body).toEqual({
      phone_numbers: ['09000000001', '09000000001', '+639000000002'],
    });
    expect(add?.headers['X-CSRF-Token']).toBe(CSRF);
    const table = await screen.findByRole('table', { name: 'Opted-out numbers, newest first' });
    expect(within(table).queryByRole('button', { name: /Remove/ })).not.toBeInTheDocument();
  });

  it('shows invalid entries and adds nothing', async () => {
    renderApp(
      '/opt-outs',
      signedIn('sender', {
        [LIST]: list([]),
        [ADD]: () =>
          problem(400, 'validation-error', {
            errors: [
              { pointer: '/phone_numbers/1', code: 'invalid_phone_number', detail: 'Invalid.' },
            ],
          }),
      }),
    );
    fireEvent.change(await screen.findByLabelText('Mobile numbers'), {
      target: { value: '09000000001\n12345' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add to opt-out list' }));
    expect(
      await screen.findByText(
        '1 entry is not a valid Philippine mobile number (the first is “12345”). Nothing was added.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Mobile numbers')).toHaveAttribute('aria-invalid', 'true');
  });

  it('asks for at least one number before sending anything', async () => {
    const { transport } = renderApp('/opt-outs', signedIn('sender', { [LIST]: list([]) }));
    fireEvent.click(await screen.findByRole('button', { name: 'Add to opt-out list' }));
    expect(await screen.findByText('Enter at least one mobile number.')).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);
  });

  it('finds one number', async () => {
    const { transport } = renderApp(
      '/opt-outs',
      signedIn('viewer', {
        [LIST]: list([entry()]),
        'GET /portal/v1/opt-outs?limit=25&phone_number=09000000009': list([]),
      }),
    );
    await screen.findByRole('table', { name: 'Opted-out numbers, newest first' });
    fireEvent.change(screen.getByLabelText('Find a number'), {
      target: { value: '09000000009' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Search' }));
    expect(await screen.findByText('Number not found')).toBeInTheDocument();
    expect(transport.calls.at(-1)?.path).toBe(
      '/portal/v1/opt-outs?limit=25&phone_number=09000000009',
    );
  });

  it('lets an owner remove a number after confirming', async () => {
    const { transport } = renderApp(
      '/opt-outs',
      signedIn('owner', {
        [LIST]: list([entry()]),
        [`DELETE /portal/v1/opt-outs/${ENTRY_ID}`]: () => new Response(null, { status: 204 }),
      }),
    );
    fireEvent.click(
      await screen.findByRole('button', { name: 'Remove +639000000001 from the opt-out list' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Remove +639000000001?' });
    expect(dialog).toHaveTextContent('recorded in the audit log');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove number' }));
    expect(
      await screen.findByText('+639000000001 was removed from the opt-out list.'),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(screen.getByText('No opted-out numbers')).toBeInTheDocument();
    expect(transport.calls.at(-1)).toMatchObject({
      method: 'DELETE',
      headers: { 'X-CSRF-Token': CSRF },
    });
  });

  it('refreshes the list when the number was already removed', async () => {
    renderApp(
      '/opt-outs',
      signedIn('owner', {
        [LIST]: list([entry()]),
        [`DELETE /portal/v1/opt-outs/${ENTRY_ID}`]: () => problem(404, 'not-found'),
      }),
    );
    fireEvent.click(
      await screen.findByRole('button', { name: 'Remove +639000000001 from the opt-out list' }),
    );
    const dialog = await screen.findByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove number' }));
    expect(
      await screen.findByText('That number was already removed. The list has been refreshed.'),
    ).toBeInTheDocument();
  });

  it('reports a list that cannot be loaded, with a retry', async () => {
    let up = false;
    renderApp(
      '/opt-outs',
      signedIn('viewer', {
        [LIST]: (r) => (up ? list([entry()])(r) : problem(500, 'internal-error')),
      }),
    );
    expect(await screen.findByText('Could not load the opt-out list')).toBeInTheDocument();
    up = true;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(
      await screen.findByRole('table', { name: 'Opted-out numbers, newest first' }),
    ).toBeInTheDocument();
  });
});
