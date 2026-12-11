import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { click, type } from '../../test/actions';
import {
  CSRF,
  ORG_ID,
  json,
  organization,
  problem,
  sessionFor,
  type FakeRequest,
} from '../../test/fake-api';
import { renderApp } from '../../test/render';

function handler(
  answer: (r: FakeRequest) => Response | undefined,
  session = sessionFor('operations'),
) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    return answer(r) ?? problem(404, 'not-found');
  };
}

describe('organizations page', () => {
  it('lists organizations with their status and links to each', async () => {
    renderApp(
      '/organizations',
      handler((r) =>
        r.path === '/admin/v1/organizations'
          ? json(200, {
              data: [
                organization(),
                organization({
                  id: 'o2',
                  display_name: 'Example Logistics Inc',
                  status: 'pending',
                }),
              ],
            })
          : undefined,
      ),
    );
    const link = await screen.findByRole('link', { name: 'Example Retail Co' });
    expect(link).toHaveAttribute('href', `/organizations/${ORG_ID}`);
    await waitFor(() => {
      expect(document.title).toBe('Admin · Organizations');
    });
    const row = screen.getByRole('link', { name: 'Example Logistics Inc' }).closest('tr');
    expect(row).not.toBeNull();
    expect(within(row as HTMLElement).getByText('Pending')).toBeInTheDocument();
  });

  it('filters by status and name, and pages with the cursor', async () => {
    const { transport } = renderApp(
      '/organizations',
      handler((r) => {
        if (!r.path.startsWith('/admin/v1/organizations')) return undefined;
        if (r.path.includes('cursor=c1')) {
          return json(200, { data: [organization({ id: 'o3', display_name: 'Third Org' })] });
        }
        return json(200, { data: [organization()], next_cursor: 'c1' });
      }),
    );
    await screen.findByRole('link', { name: 'Example Retail Co' });
    await click(screen.getByRole('button', { name: 'Show more' }));
    expect(await screen.findByRole('link', { name: 'Third Org' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Example Retail Co' })).toBeInTheDocument();

    await type(screen.getByLabelText('Status'), 'suspended');
    await type(screen.getByLabelText('Name contains'), ' retail ');
    await click(screen.getByRole('button', { name: 'Search' }));
    await waitFor(() => {
      expect(transport.calls.at(-1)?.path).toBe(
        '/admin/v1/organizations?status=suspended&q=retail',
      );
    });
  });

  it('shows the empty and error states', async () => {
    let fail = true;
    renderApp(
      '/organizations',
      handler((r) => {
        if (r.path !== '/admin/v1/organizations') return undefined;
        return fail ? problem(500, 'internal-error') : json(200, { data: [] });
      }),
    );
    expect(await screen.findByText('Not loaded')).toBeInTheDocument();
    fail = false;
    await click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('No organizations')).toBeInTheDocument();
  });

  it('creates an organization without a reason and opens it', async () => {
    const { transport } = renderApp(
      '/organizations',
      handler((r) => {
        if (r.path === '/admin/v1/organizations' && r.method === 'GET')
          return json(200, { data: [] });
        if (r.path === '/admin/v1/organizations' && r.method === 'POST') {
          return json(201, organization({ status: 'pending', display_name: 'New Org' }));
        }
        if (r.path === `/admin/v1/organizations/${ORG_ID}`) {
          return json(200, organization({ status: 'pending', display_name: 'New Org' }));
        }
        return undefined;
      }),
    );
    await click(await screen.findByRole('button', { name: 'Create organization' }));
    const dialog = await screen.findByRole('dialog', { name: 'Create an organization' });
    await click(within(dialog).getByRole('button', { name: 'Create' }));
    expect(within(dialog).getByText('Enter the organization’s name.')).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);

    await type(within(dialog).getByLabelText('Organization name'), '  New Org  ');
    await click(within(dialog).getByRole('button', { name: 'Create' }));
    expect(await screen.findByRole('heading', { name: 'New Org' })).toBeInTheDocument();
    expect(window.location.pathname).toBe(`/organizations/${ORG_ID}`);
    const post = transport.calls.find((c) => c.method === 'POST');
    expect(post?.body).toEqual({ display_name: 'New Org' });
    expect(post?.headers['X-CSRF-Token']).toBe(CSRF);
  });

  it('hides creation without tenants:create (Finance)', async () => {
    renderApp(
      '/organizations',
      handler(
        (r) =>
          r.path === '/admin/v1/organizations' ? json(200, { data: [organization()] }) : undefined,
        sessionFor('finance'),
      ),
    );
    await screen.findByRole('link', { name: 'Example Retail Co' });
    expect(screen.queryByRole('button', { name: 'Create organization' })).toBeNull();
  });
});
