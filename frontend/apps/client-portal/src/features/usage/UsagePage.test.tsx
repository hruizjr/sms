import { fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { UsageSummary } from '../../lib/api/client';
import {
  json,
  problem,
  signedIn,
  usageFixture,
  usagePeriod,
  type Handler,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';
import { formatDay, formatMonth, quotaState } from './usage';

const USAGE = 'GET /portal/v1/usage';

function withUsage(role: 'owner' | 'sender' | 'viewer', answer: () => Response): Handler {
  return signedIn(role, { [USAGE]: answer });
}

const BUSY: UsageSummary = (() => {
  const u = usageFixture({
    today: usagePeriod('2026-11-28', 1200, 1560),
    this_month: usagePeriod('2026-11-01', 9000, 11000),
    quotas: [
      { metric: 'messages', period: 'day', limit: 1200, used: 1200 },
      { metric: 'segments', period: 'month', limit: 12000, used: 11000 },
      { metric: 'messages', period: 'month', limit: 100000, used: 9000 },
    ],
  });
  u.days[30] = u.today;
  u.days[28] = usagePeriod('2026-11-26', 300, 410);
  u.months[11] = u.this_month;
  u.months[10] = usagePeriod('2026-10-01', 7000, 8200);
  return u;
})();

describe('usage page', () => {
  it('is in the navigation of every role', async () => {
    for (const role of ['owner', 'sender', 'viewer'] as const) {
      const { unmount } = renderApp(
        '/messages',
        signedIn(role, {
          'GET /portal/v1/messages': () => json(200, { data: [], next_cursor: null }),
        }),
      );
      const links = await screen.findAllByRole('link', { name: 'Usage' });
      expect(links.length).toBeGreaterThan(0);
      for (const link of links) expect(link).toHaveAttribute('href', '/usage');
      unmount();
    }
  });

  it('shows accepted messages and segments, quotas with their use, and the history', async () => {
    renderApp(
      '/usage',
      withUsage('viewer', () => json(200, BUSY)),
    );
    expect(await screen.findByRole('heading', { level: 1, name: 'Usage' })).toBeInTheDocument();
    const today = await screen.findByRole('region', { name: 'Today' });
    expect(today).toHaveTextContent('Accepted messages1,200');
    expect(today).toHaveTextContent('Accepted SMS segments1,560');
    expect(screen.getByRole('region', { name: 'This month' })).toHaveTextContent('11,000');

    // The reached quota is announced, and each quota has a meter.
    const alert = screen.getByText('A usage quota is reached').closest('[role="status"]');
    expect(alert).not.toBeNull();
    expect(alert).toHaveTextContent('Daily messages');
    const meters = screen.getAllByRole('meter');
    expect(meters).toHaveLength(3);
    expect(meters[0]).toHaveAttribute('aria-valuetext', '1,200 of 1,200 used');
    const quotas = screen.getByRole('region', { name: 'Quotas' });
    expect(within(quotas).getByText('Reached')).toBeInTheDocument();
    expect(within(quotas).getByText('Near limit')).toBeInTheDocument(); // 11,000 of 12,000
    expect(within(quotas).getByText('Within limit')).toBeInTheDocument();
    expect(quotas).toHaveTextContent('1,000 remaining');

    // History: daily, newest first; then monthly.
    const history = screen.getByRole('region', { name: 'Usage history' });
    const rows = within(history).getAllByRole('row');
    expect(rows).toHaveLength(32); // header + 31 days
    expect(rows[1]).toHaveTextContent(`${formatDay('2026-11-28')}1,2001,560`);
    expect(rows[3]).toHaveTextContent(`${formatDay('2026-11-26')}300410`);
    fireEvent.click(within(history).getByRole('button', { name: 'Monthly' }));
    const monthRows = within(history).getAllByRole('row');
    expect(monthRows).toHaveLength(13);
    expect(monthRows[2]).toHaveTextContent(`${formatMonth('2026-10-01')}7,0008,200`);
    expect(within(history).getByRole('button', { name: 'Monthly' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );

    // Nothing financial or invented.
    for (const word of [
      /price/i,
      /balance/i,
      /cost/i,
      /₱|PHP/,
      /delivered messages/i,
      /billable/i,
    ]) {
      expect(document.body.textContent).not.toMatch(word);
    }
  });

  it('says when no quota is set and when nothing was accepted yet', async () => {
    renderApp(
      '/usage',
      withUsage('sender', () => json(200, usageFixture())),
    );
    expect(
      await screen.findByText(/No usage quotas are set for your organization/),
    ).toBeInTheDocument();
    expect(screen.queryAllByRole('meter')).toHaveLength(0);
    expect(screen.queryByText('A usage quota is reached')).not.toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'No messages accepted yet' })).toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    let calls = 0;
    renderApp(
      '/usage',
      withUsage('owner', () => {
        calls += 1;
        return calls === 1 ? problem(500, 'about:blank') : json(200, usageFixture());
      }),
    );
    expect(await screen.findByText('Usage could not be loaded')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('region', { name: 'Quotas' })).toBeInTheDocument();
  });

  it('classifies quota use', () => {
    expect(quotaState({ used: 0, limit: 10 })).toBe('ok');
    expect(quotaState({ used: 7, limit: 10 })).toBe('ok');
    expect(quotaState({ used: 8, limit: 10 })).toBe('near');
    expect(quotaState({ used: 10, limit: 10 })).toBe('reached');
    expect(quotaState({ used: 12, limit: 10 })).toBe('reached'); // a quota lowered during the period
  });
});
