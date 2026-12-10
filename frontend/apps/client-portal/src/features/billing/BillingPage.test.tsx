import { fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { BillingEntry, BillingSummary } from '../../lib/api/client';
import { json, problem, signedIn, type Handler } from '../../test/fake-api';
import { renderApp } from '../../test/render';
import { availableEffect } from './billing';

const SUMMARY = 'GET /portal/v1/billing';
const ENTRIES = 'GET /portal/v1/billing/entries?limit=25';
const MORE = 'GET /portal/v1/billing/entries?limit=25&cursor=next-1';

function summary(overrides: Partial<BillingSummary> = {}): BillingSummary {
  return {
    currency: 'PHP',
    available_balance: '12345.6500',
    reserved_balance: '0.7000',
    rate: { per_segment: '0.3500', since: '2026-12-01T00:00:00Z' },
    ...overrides,
  };
}

function entry(n: number, overrides: Partial<BillingEntry> = {}): BillingEntry {
  return {
    id: `0193a0c0-0000-7000-8000-00000000000${String(n)}`,
    type: 'reservation',
    amount: '0.3500',
    available_after: '12345.6500',
    reserved_after: '0.7000',
    message_id: null,
    blast_id: null,
    reference: null,
    reason: null,
    created_at: '2026-12-10T02:00:00Z',
    ...overrides,
  };
}

function routes(extra: Record<string, () => Response> = {}): Handler {
  return signedIn('owner', {
    [SUMMARY]: () => json(200, summary()),
    [ENTRIES]: () =>
      json(200, {
        data: [
          entry(1, { message_id: 'msg_06H1WH346HSF13TPPJR44P43PW' }),
          entry(2, { type: 'charge', blast_id: 'blast_06H1WH346HSF13TPPJR44P43PW' }),
          entry(3, { type: 'top_up', amount: '1000.0000', reference: 'INV-2026-001' }),
        ],
        next_cursor: 'next-1',
      }),
    [MORE]: () =>
      json(200, {
        data: [entry(4, { type: 'adjustment', amount: '-5.0000', reason: 'duplicate top-up' })],
        next_cursor: null,
      }),
    ...extra,
  });
}

function at(rows: HTMLElement[], index: number): HTMLElement {
  const row = rows[index];
  if (row === undefined) throw new Error(`no row ${String(index)}`);
  return row;
}

describe('billing page', () => {
  it('is in the navigation of owners only', async () => {
    for (const role of ['owner', 'sender', 'viewer'] as const) {
      const { unmount } = renderApp(
        '/messages',
        signedIn(role, {
          'GET /portal/v1/messages': () => json(200, { data: [], next_cursor: null }),
        }),
      );
      await screen.findAllByRole('link', { name: 'Messages' });
      const links = screen.queryAllByRole('link', { name: 'Billing' });
      if (role === 'owner') {
        expect(links.length).toBeGreaterThan(0);
        for (const link of links) expect(link).toHaveAttribute('href', '/billing');
      } else {
        expect(links).toHaveLength(0);
      }
      unmount();
    }
  });

  it('shows the balance, rate and transactions as the server sent them, and loads more', async () => {
    const { transport } = renderApp('/billing', routes());
    expect(await screen.findByRole('heading', { level: 1, name: 'Billing' })).toBeInTheDocument();
    expect(await screen.findByRole('region', { name: 'Available balance' })).toHaveTextContent(
      '₱12,345.6500',
    );
    expect(screen.getByRole('region', { name: 'Reserved' })).toHaveTextContent('₱0.7000');
    expect(screen.getByRole('region', { name: 'Rate per SMS segment' })).toHaveTextContent(
      '₱0.3500',
    );

    const table = screen.getByRole('table');
    const rows = within(table).getAllByRole('row');
    expect(rows).toHaveLength(4); // header + 3 entries
    expect(rows[1]).toHaveTextContent('Reserved');
    expect(within(at(rows, 1)).getByRole('link')).toHaveAttribute(
      'href',
      '/messages/msg_06H1WH346HSF13TPPJR44P43PW',
    );
    expect(rows[2]).toHaveTextContent('Charged');
    expect(within(at(rows, 2)).getByRole('link')).toHaveAttribute(
      'href',
      '/blasts/blast_06H1WH346HSF13TPPJR44P43PW',
    );
    expect(rows[3]).toHaveTextContent('Top-up');
    expect(rows[3]).toHaveTextContent('+₱1,000.0000');
    expect(rows[3]).toHaveTextContent('Reference INV-2026-001');

    fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
    expect(await screen.findByText('duplicate top-up')).toBeInTheDocument();
    expect(screen.getByText('−₱5.0000')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
    expect(transport.calls.map((c) => `${c.method} ${c.path}`)).toContain(MORE);
  });

  it('warns when no rate is set or the balance is used up, and shows an empty history', async () => {
    const { unmount } = renderApp(
      '/billing',
      routes({
        [SUMMARY]: () =>
          json(
            200,
            summary({ rate: null, available_balance: '0.0000', reserved_balance: '0.0000' }),
          ),
        [ENTRIES]: () => json(200, { data: [], next_cursor: null }),
      }),
    );
    expect(await screen.findByText('No rate is set for your organization')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Rate per SMS segment' })).toHaveTextContent(
      'Not set',
    );
    expect(screen.getByText('No transactions yet')).toBeInTheDocument();
    unmount();

    renderApp(
      '/billing',
      routes({ [SUMMARY]: () => json(200, summary({ available_balance: '0.0000' })) }),
    );
    expect(await screen.findByText('Your available balance is used up')).toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    let attempt = 0;
    renderApp(
      '/billing',
      routes({
        [SUMMARY]: () => {
          attempt += 1;
          return attempt === 1 ? problem(500, 'internal') : json(200, summary());
        },
      }),
    );
    expect(await screen.findByText('Billing could not be loaded')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('region', { name: 'Available balance' })).toBeInTheDocument();
  });

  it('tells a sender that only owners can see billing, without calling the server', async () => {
    const { transport } = renderApp('/billing', signedIn('sender', {}));
    expect(await screen.findByText('You cannot view billing')).toBeInTheDocument();
    expect(transport.calls.filter((c) => c.path.startsWith('/portal/v1/billing'))).toHaveLength(0);
  });
});

describe('availableEffect', () => {
  it('describes how each entry type changes the available balance', () => {
    expect(availableEffect('top_up', '1.0000')).toBe('in');
    expect(availableEffect('release', '1.0000')).toBe('in');
    expect(availableEffect('reservation', '1.0000')).toBe('out');
    expect(availableEffect('charge', '1.0000')).toBe('none');
    expect(availableEffect('adjustment', '1.0000')).toBe('in');
    expect(availableEffect('adjustment', '-1.0000')).toBe('out');
  });
});
