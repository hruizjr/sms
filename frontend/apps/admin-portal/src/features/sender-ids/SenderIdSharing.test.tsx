import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { SenderIdSharingAuthorization } from '../../lib/api/client';
import { click, replace, type } from '../../test/actions';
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
import { termsValid, validateMembers, validateTerms, EMPTY_TERMS } from './sharing';

// Synthetic organizations, sender IDs and references only (AGENTS.md rule 20).

const LIST = '/admin/v1/sender-id-sharing-authorizations';
const AUTH_ID = '01930000-0000-7000-8000-0000000000s1';
const OTHER_ORG = '01930000-0000-7000-8000-0000000000b2';
const REASON = 'Ticket OPS-120: partner approval on file';
const CUSTOMER_REASON = 'The shared use of this sender ID has ended.';

function authorization(
  extra: Partial<SenderIdSharingAuthorization> = {},
): SenderIdSharingAuthorization {
  return {
    id: AUTH_ID,
    comparison_key: 'examplegrp',
    state: 'active',
    created_at: '2026-12-12T01:00:00Z',
    activated_at: '2026-12-12T01:00:01Z',
    terms: {
      document_reference: 'DOC-1',
      document_description: 'Group brand letter',
      document_date: '2026-12-01',
      approval_party: 'Example Partner',
      approval_reference: 'APR-1',
      approval_date: '2026-12-02',
      customer_note: 'Shared within the Example group.',
      expires_at: '2027-06-30T16:00:00Z',
      recorded_at: '2026-12-12T01:00:00Z',
    },
    members: [
      { organization_id: ORG_ID, organization_name: 'Example Retail Co' },
      { organization_id: OTHER_ORG, organization_name: 'Example Foods Co' },
    ],
    holders: [
      {
        organization_id: ORG_ID,
        organization_name: 'Example Retail Co',
        sender_id: 'EXAMPLEGRP',
        status: 'approved',
        shared: true,
        authorized_until: '2027-06-30T16:00:00Z',
      },
      {
        organization_id: OTHER_ORG,
        organization_name: 'Example Foods Co',
        sender_id: 'ExampleGrp',
        status: 'approved',
        shared: true,
        authorized_until: '2027-06-30T16:00:00Z',
      },
    ],
    operations: [
      {
        id: 'op1',
        kind: 'share',
        state: 'completed',
        actor_type: 'admin',
        created_at: '2026-12-12T01:00:00Z',
        completed_at: '2026-12-12T01:00:02Z',
        steps: 2,
        steps_completed: 2,
      },
    ],
    ...extra,
  };
}

function handler(
  answer: (r: FakeRequest) => Response | undefined,
  session = sessionFor('super_admin'),
) {
  return (r: FakeRequest): Response => {
    if (r.path === '/admin/v1/session' && r.method === 'GET') return json(200, session);
    if (r.path === '/admin/v1/session/step-up') {
      return json(200, { fresh_mfa_until: '2026-12-12T04:05:00Z' });
    }
    return answer(r) ?? problem(404, 'not-found');
  };
}

describe('sender ID sharing', () => {
  it('lists authorizations with terms, members, holders and operations', async () => {
    renderApp(
      '/sender-id-sharing',
      handler((r) => (r.path === LIST ? json(200, { data: [authorization()] }) : undefined)),
    );
    const list = await screen.findByRole('list', { name: 'Sharing authorizations' });
    expect(within(list).getByText('examplegrp')).toBeInTheDocument();
    expect(within(list).getByText('Active')).toBeInTheDocument();
    expect(within(list).getByText(/DOC-1/)).toBeInTheDocument();
    const holders = within(list).getByRole('table', { name: 'Holders of examplegrp' });
    expect(within(holders).getAllByText('Shared')).toHaveLength(2);
    expect(within(list).getByText(/2 of 2 steps/)).toBeInTheDocument();
    expect(
      within(list).getByRole('button', { name: 'Renew the terms of examplegrp' }),
    ).toBeInTheDocument();
  });

  it('offers no changes to Operations', async () => {
    renderApp(
      '/sender-id-sharing',
      handler(
        (r) => (r.path === LIST ? json(200, { data: [authorization()] }) : undefined),
        sessionFor('operations'),
      ),
    );
    await screen.findByText('examplegrp');
    expect(screen.queryByRole('button', { name: 'Record authorization' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Renew the terms/ })).not.toBeInTheDocument();
  });

  it('records an authorization with members, terms, a reference, a reason and fresh MFA', async () => {
    let fresh = false;
    const { transport } = renderApp(
      '/sender-id-sharing',
      handler((r) => {
        if (r.path === LIST && r.method === 'GET') return json(200, { data: [] });
        if (r.path.startsWith('/admin/v1/organizations')) {
          return json(200, {
            data: [
              organization(),
              organization({ id: OTHER_ORG, display_name: 'Example Foods Co' }),
            ],
          });
        }
        if (r.path === LIST && r.method === 'POST') {
          if (!fresh) {
            fresh = true;
            return problem(403, 'step-up-required');
          }
          return json(201, {
            authorization_id: AUTH_ID,
            operation_id: 'op1',
            steps: 2,
            steps_completed: 2,
            completed: true,
            abandoned: false,
          });
        }
        return undefined;
      }),
    );
    expect(await screen.findByText('No sharing authorizations')).toBeInTheDocument();
    await click(screen.getByRole('button', { name: 'Record authorization' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a sharing authorization' });

    await click(within(dialog).getByRole('button', { name: 'Record authorization' }));
    expect(within(dialog).getByText('Choose at least 2 organizations.')).toBeInTheDocument();
    expect(transport.calls.some((c) => c.method === 'POST')).toBe(false);

    await type(within(dialog).getByLabelText(/^Sender ID/), 'EXAMPLEGRP');
    await click(within(dialog).getByRole('button', { name: 'Search' }));
    await click(await within(dialog).findByRole('button', { name: 'Add Example Retail Co' }));
    await click(within(dialog).getByRole('button', { name: 'Add Example Foods Co' }));
    await type(within(dialog).getByLabelText(/^Document reference/), 'DOC-1');
    await type(within(dialog).getByLabelText(/^Document description/), 'Group brand letter');
    await replace(within(dialog).getByLabelText(/^Document date/), '2026-12-01');
    await type(within(dialog).getByLabelText(/^Approved by/), 'Example Partner');
    await type(within(dialog).getByLabelText(/^Approval reference/), 'APR-1');
    await replace(within(dialog).getByLabelText(/^Approval date/), '2026-12-02');
    await type(
      within(dialog).getByLabelText(/^Note for the organizations/),
      'Shared within the Example group.',
    );
    await type(within(dialog).getByLabelText(/M360 provisioning reference/), 'M360-REF-7');
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'Record authorization' }));
    const mfa = await screen.findByRole('dialog', { name: 'Confirm with your authenticator' });
    await type(within(mfa).getByLabelText('Authenticator code'), '123456');
    await click(within(mfa).getByRole('button', { name: 'Confirm' }));

    expect(
      await screen.findByText('The authorization was recorded. Every step is done.'),
    ).toBeInTheDocument();
    const sent = transport.calls.filter((c) => c.path === LIST && c.method === 'POST');
    expect(sent).toHaveLength(2);
    expect(sent[1]?.headers['X-CSRF-Token']).toBe(CSRF);
    expect(sent[1]?.body).toEqual({
      sender_id: 'EXAMPLEGRP',
      organization_ids: [ORG_ID, OTHER_ORG],
      terms: {
        document_reference: 'DOC-1',
        document_description: 'Group brand letter',
        document_date: '2026-12-01',
        approval_party: 'Example Partner',
        approval_reference: 'APR-1',
        approval_date: '2026-12-02',
        customer_note: 'Shared within the Example group.',
      },
      provisioning_reference: 'M360-REF-7',
      reason: REASON,
    });
  });

  it('ends an authorization keeping one holder, with a reason for the customers', async () => {
    const { transport } = renderApp(
      '/sender-id-sharing',
      handler((r) => {
        if (r.path === LIST) return json(200, { data: [authorization()] });
        if (r.path === `${LIST}/${AUTH_ID}/end`) {
          return json(200, {
            authorization_id: AUTH_ID,
            steps: 2,
            steps_completed: 1,
            completed: false,
            abandoned: false,
          });
        }
        return undefined;
      }),
    );
    await click(await screen.findByRole('button', { name: 'End the sharing of examplegrp' }));
    const dialog = await screen.findByRole('dialog', { name: 'End the sharing of examplegrp?' });
    await replace(within(dialog).getByLabelText('Holder that keeps the sender ID'), ORG_ID);
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'End authorization' }));
    expect(within(dialog).getByText('Enter the reason the customer will see.')).toBeInTheDocument();

    await type(within(dialog).getByLabelText(/^Reason for the customers/), CUSTOMER_REASON);
    await click(within(dialog).getByRole('button', { name: 'End authorization' }));
    expect(
      await screen.findByText(
        'The authorization is ending. 1 of 2 steps are done; the rest continue in the background.',
      ),
    ).toBeInTheDocument();
    const sent = transport.calls.find((c) => c.path === `${LIST}/${AUTH_ID}/end`);
    expect(sent?.body).toEqual({
      keep_organization_id: ORG_ID,
      customer_reason: CUSTOMER_REASON,
      reason: REASON,
    });
  });

  it('shows a sharing conflict in the dialog', async () => {
    renderApp(
      '/sender-id-sharing',
      handler((r) => {
        if (r.path === LIST) return json(200, { data: [authorization()] });
        if (r.path === `${LIST}/${AUTH_ID}/end`) return problem(409, 'sharing-conflict');
        return undefined;
      }),
    );
    await click(await screen.findByRole('button', { name: 'End the sharing of examplegrp' }));
    const dialog = await screen.findByRole('dialog', { name: 'End the sharing of examplegrp?' });
    await type(within(dialog).getByLabelText(/^Reason for the customers/), CUSTOMER_REASON);
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'End authorization' }));
    expect(await within(dialog).findByText(/sharing does not allow this now/)).toBeInTheDocument();
  });

  it('abandons an operation in progress', async () => {
    const preparing = authorization({
      state: 'preparing',
      activated_at: undefined,
      operations: [
        {
          id: 'op1',
          kind: 'share',
          state: 'in_progress',
          actor_type: 'admin',
          created_at: '2026-12-12T01:00:00Z',
          steps: 2,
          steps_completed: 0,
        },
      ],
    });
    const { transport } = renderApp(
      '/sender-id-sharing',
      handler((r) => {
        if (r.path === LIST) return json(200, { data: [preparing] });
        if (r.path === `${LIST}/${AUTH_ID}/abandon`) {
          return json(200, { operation_id: 'op1', kind: 'share', authorization_abandoned: true });
        }
        return undefined;
      }),
    );
    expect(await screen.findByText(/Steps continue in the background/)).toBeInTheDocument();
    await click(screen.getByRole('button', { name: 'Abandon the operation of examplegrp' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Abandon the operation of examplegrp?',
    });
    await type(within(dialog).getByLabelText(/^Reason$/), REASON);
    await click(within(dialog).getByRole('button', { name: 'Abandon operation' }));
    expect(
      await screen.findByText('The operation and its authorization were abandoned.'),
    ).toBeInTheDocument();
    expect(transport.calls.find((c) => c.path.endsWith('/abandon'))?.body).toEqual({
      reason: REASON,
    });
  });

  it('checks the terms and the members as the server does', () => {
    const now = new Date('2026-12-12T00:00:00Z');
    expect(termsValid(validateTerms(EMPTY_TERMS, now))).toBe(false);
    const ok = {
      documentReference: 'DOC-1',
      documentDescription: 'Letter',
      documentDate: '2026-12-01',
      approvalParty: 'Partner',
      approvalReference: 'APR-1',
      approvalDate: '2026-12-02',
      customerNote: 'Shared within the group.',
      expiresAt: '',
    };
    expect(termsValid(validateTerms(ok, now))).toBe(true);
    expect(validateTerms({ ...ok, customerNote: 'short' }, now).customerNote).toBe(
      'Enter at least 10 characters.',
    );
    expect(validateTerms({ ...ok, expiresAt: '2026-01-01T00:00' }, now).expiresAt).toBe(
      'Choose a time in the future.',
    );
    expect(validateMembers(1)).toBe('Choose at least 2 organizations.');
    expect(validateMembers(51)).toBe('Choose at most 50 organizations.');
    expect(validateMembers(2)).toBeUndefined();
  });
});
